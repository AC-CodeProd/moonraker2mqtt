package network

import (
	"context"
	"net"
	"net/netip"
	"testing"

	"github.com/soypat/lneto/dhcp/dhcpv4"
	"github.com/soypat/lneto/ethernet"
	"github.com/soypat/lneto/ipv4"
	"github.com/soypat/lneto/tcp"
	"github.com/soypat/lneto/x/xnet"
)

func TestPortalLinkAddressesRepliesToClient(t *testing.T) {
	var ap, client xnet.StackAsync
	apIP := [4]byte{192, 168, 4, 1}
	apMAC, clientMAC := [6]byte{2, 0, 0, 0, 0, 1}, [6]byte{2, 0, 0, 0, 0, 2}
	for _, cfg := range []struct {
		stack *xnet.StackAsync
		name  string
		ip    [4]byte
		mac   [6]byte
	}{{&ap, "moonraker-setup", apIP, apMAC}, {&client, "client1", [4]byte{}, clientMAC}} {
		if err := cfg.stack.Reset(xnet.StackConfig{Hostname: cfg.name, MTU: 1500, StaticAddress4: cfg.ip, HardwareAddress: cfg.mac, RandSeed: 17, MaxActiveTCPPorts: TCPPorts, MaxActiveUDPPorts: UDPPorts, PassivePeers: PassivePeers, AcceptIPv4Broadcast: true}); err != nil {
			t.Fatal(err)
		}
	}
	ap.SetSubnet4(apIP, 24) // Matches the radio stack's StaticSubnet handling.
	ConfigurePortalLink(&ap)
	var dhcp dhcpv4.Server
	if err := dhcp.Configure(dhcpv4.ServerConfig{ServerAddr: apIP, Gateway: apIP, Subnet: ipv4.PrefixFrom(apIP, 24)}); err != nil {
		t.Fatal(err)
	}
	if err := ap.RegisterUDP4(&dhcp, [4]byte{}, dhcpv4.DefaultClientPort); err != nil {
		t.Fatal(err)
	}
	if err := client.StartDHCPv4Request([4]byte{}); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 1536)
	for _, side := range []struct {
		source, dest *xnet.StackAsync
		mac          [6]byte
	}{
		{&client, &ap, ethernet.BroadcastAddr()}, {&ap, &client, clientMAC},
		{&client, &ap, ethernet.BroadcastAddr()}, {&ap, &client, clientMAC},
	} {
		n, err := side.source.EgressEthernet(buf)
		if err != nil || n < 34 || [6]byte(buf[:6]) != side.mac {
			t.Fatalf("DHCP frame n=%d, Ethernet destination=%x, want %x, error=%v", n, buf[:6], side.mac, err)
		}
		if err := side.dest.IngressEthernet(buf[:n]); err != nil {
			t.Fatal(err)
		}
	}
	lease, err := client.ResultDHCP()
	if err != nil || lease.AssignedAddr4 == [4]byte{} || lease.AssignedAddr4 == apIP {
		t.Fatalf("DHCP lease: %+v, %v", lease, err)
	}
	if err := client.AssimilateDHCPResults(lease); err != nil {
		t.Fatal(err)
	}
	addr := netip.AddrFrom4(apIP)
	if err := client.StartResolveHardwareAddress6(addr); err != nil {
		t.Fatal(err)
	}
	for _, side := range []struct {
		source, dest *xnet.StackAsync
		mac          [6]byte
	}{
		{&client, &ap, ethernet.BroadcastAddr()}, {&ap, &client, clientMAC},
	} {
		n, err := side.source.EgressEthernet(buf)
		if err != nil || n < 42 || [6]byte(buf[:6]) != side.mac || buf[12] != 8 || buf[13] != 6 {
			t.Fatalf("ARP frame n=%d, Ethernet destination=%x, want %x, error=%v", n, buf[:6], side.mac, err)
		}
		if err := side.dest.IngressEthernet(buf[:n]); err != nil {
			t.Fatal(err)
		}
	}
	client.SetGatewayHardwareAddr(apMAC)
	portal := netip.AddrPortFrom(addr, 80)
	sock, err := GoStack(&ap).SocketNetip(context.Background(), "tcp4", xnet.AF_INET, xnet.SOCK_STREAM, portal, netip.AddrPort{})
	if err != nil {
		t.Fatal(err)
	}
	listener := sock.(net.Listener)
	t.Cleanup(func() {
		if err := listener.Close(); err != nil {
			t.Error(err)
		}
	})
	var connection tcp.Conn
	if err := connection.Configure(tcp.ConnConfig{RxBuf: make([]byte, 1024), TxBuf: make([]byte, 1024), TxPacketQueueSize: 4, RWBackoff: BackoffPoll}); err != nil {
		t.Fatal(err)
	}
	if err := client.DialTCP(&connection, 54321, portal); err != nil {
		t.Fatal(err)
	}
	n, err := client.EgressEthernet(buf)
	if err != nil || n < 54 || [6]byte(buf[:6]) != apMAC || buf[47]&0x16 != 0x02 {
		t.Fatalf("expected SYN to AP: n=%d err=%v", n, err)
	}
	if err := ap.IngressEthernet(buf[:n]); err != nil {
		t.Fatal(err)
	}
	n, err = ap.EgressEthernet(buf)
	if err != nil || n < 54 || buf[47]&0x16 != 0x12 {
		t.Fatalf("expected SYN-ACK from AP: n=%d err=%v", n, err)
	}
	if got := [6]byte(buf[:6]); got != clientMAC {
		t.Fatalf("portal SYN-ACK Ethernet destination = %x; want client %x", got, clientMAC)
	}
	if err := client.IngressEthernet(buf[:n]); err != nil {
		t.Fatal(err)
	}
	n, err = client.EgressEthernet(buf)
	if err != nil || n < 54 || buf[47]&0x17 != 0x10 {
		t.Fatalf("expected final ACK from client: n=%d err=%v", n, err)
	}
	if err := ap.IngressEthernet(buf[:n]); err != nil {
		t.Fatal(err)
	}
}

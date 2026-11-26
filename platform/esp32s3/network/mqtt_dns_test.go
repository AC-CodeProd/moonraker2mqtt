package network

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/soypat/lneto"
	"github.com/soypat/lneto/dns"
	"github.com/soypat/lneto/ethernet"
	"github.com/soypat/lneto/ipv4"
	"github.com/soypat/lneto/udp"
	"github.com/soypat/lneto/x/xnet"
)

const dnsHost = "broker.example"

var dnsServer = netip.MustParseAddr("192.0.2.53")
var dnsAnswer = netip.MustParseAddr("192.0.2.23")
var dnsOldAnswer = netip.MustParseAddr("192.0.2.99")

func mqttDNSFixture(t *testing.T) (*xnet.StackAsync, *MQTTDNS) {
	t.Helper()
	s := new(xnet.StackAsync)
	if err := s.Reset(xnet.StackConfig{Hostname: "test", RandSeed: 17, MTU: ethernet.MaxMTU, HardwareAddress: [6]byte{2, 0, 0, 0, 0, 1}, MaxActiveUDPPorts: UDPPorts}); err != nil {
		t.Fatal(err)
	}
	dhcp := xnet.DHCPResults{AssignedAddr4: [4]byte{192, 0, 2, 100}, DNSServers: []netip.Addr{dnsServer}}
	if err := s.AssimilateDHCPResults(&dhcp); err != nil {
		t.Fatal(err)
	}
	s.SetGatewayHardwareAddr([6]byte{2, 0, 0, 0, 0, 2})
	return s, NewMQTTDNS(s, dhcp.DNSServers)
}

// Done is first read by the synchronous waiter after admission. No pump has
// run yet, so the fixture chooses exactly when egress can happen.
type dnsBarrier struct {
	context.Context
	entered chan struct{}
}

func (c dnsBarrier) Done() <-chan struct{} {
	select {
	case <-c.entered:
	default:
		close(c.entered)
	}
	return c.Context.Done()
}

type dnsResult struct {
	ip  netip.Addr
	err error
}

func dnsWait[T any](t *testing.T, c <-chan T) T {
	t.Helper()
	select {
	case v := <-c:
		return v
	case <-time.After(2 * time.Second):
		t.Fatal("DNS fixture barrier timed out")
		var z T
		return z
	}
}
func startDNS(t *testing.T, ctx context.Context, lookup func(context.Context) (netip.Addr, error)) (<-chan dnsResult, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithCancel(ctx)
	entered := make(chan struct{})
	result := make(chan dnsResult, 1)
	joined := make(chan struct{})
	t.Cleanup(func() { cancel(); dnsWait(t, joined) })
	go func() { defer close(joined); ip, err := lookup(dnsBarrier{ctx, entered}); result <- dnsResult{ip, err} }()
	dnsWait(t, entered)
	return result, cancel
}

type dnsQuery struct{ port, id uint16 }

func pumpDNS(t *testing.T, s *xnet.StackAsync, want bool) dnsQuery {
	t.Helper()
	q, ok := takeDNS(t, s)
	if ok != want {
		t.Fatalf("egress=%v want %v, query=%v", ok, want, q)
	}
	return q
}

func takeDNS(t *testing.T, s *xnet.StackAsync) (dnsQuery, bool) {
	t.Helper()
	var b [ethernet.MaxFrameLength]byte
	n, err := s.EgressEthernet(b[:])
	if err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		return dnsQuery{}, false
	}
	eth, err := ethernet.NewFrame(b[:n])
	if err != nil {
		t.Fatal(err)
	}
	ip, err := ipv4.NewFrame(eth.Payload())
	if err != nil {
		t.Fatal(err)
	}
	u, err := udp.NewFrame(ip.Payload())
	if err != nil {
		t.Fatal(err)
	}
	f, err := dns.NewFrame(u.Payload())
	if err != nil {
		t.Fatal(err)
	}
	if *ip.DestinationAddr() != dnsServer.As4() || u.DestinationPort() != dns.ServerPort || f.Flags().IsResponse() {
		t.Fatal("expected DHCP resolver UDP query")
	}
	var msg dns.Message
	msg.LimitResourceDecoding(1, 0, 0, 1)
	if _, _, err := msg.Decode(u.Payload()); err != nil || len(msg.Questions) != 1 || !msg.Questions[0].Name.EqualString(dnsHost) || msg.Questions[0].Type != dns.TypeA {
		t.Fatalf("wrong DNS question: %v, %v", msg.Questions, err)
	}
	return dnsQuery{u.SourcePort(), f.TxID()}, true
}

func dnsReply(t *testing.T, s *xnet.StackAsync, q dnsQuery, answer netip.Addr, code dns.RCode) {
	t.Helper()
	var frame [ethernet.MaxFrameLength]byte
	eth, _ := ethernet.NewFrame(frame[:])
	eth.SetEtherType(ethernet.TypeIPv4)
	*eth.SourceHardwareAddr() = [6]byte{2, 0, 0, 0, 0, 2}
	*eth.DestinationHardwareAddr() = s.HardwareAddr()
	ip, _ := ipv4.NewFrame(eth.Payload())
	ip.SetVersionAndIHL(4, 5)
	ip.SetTTL(64)
	ip.SetProtocol(lneto.IPProtoUDP)
	*ip.SourceAddr() = dnsServer.As4()
	*ip.DestinationAddr() = s.Addr4()
	u, _ := udp.NewFrame(eth.Payload()[20:])
	u.SetSourcePort(dns.ServerPort)
	u.SetDestinationPort(q.port)
	name := dns.MustNewName(dnsHost)
	msg := dns.Message{Questions: []dns.Question{{Name: name, Type: dns.TypeA, Class: dns.ClassINET}}}
	if answer.IsValid() {
		r := dns.NewResource(name, dns.TypeA, dns.ClassINET, 60, answer.AsSlice())
		msg.Answers = []dns.Resource{r}
	}
	payload, err := msg.AppendTo(frame[42:42], q.id, dns.HeaderFlags(0x8180)|dns.HeaderFlags(code))
	if err != nil {
		t.Fatal(err)
	}
	length := uint16(8 + len(payload))
	u.SetLength(length)
	ip.SetTotalLength(20 + length)
	ip.SetCRC(ip.CalculateHeaderCRC())
	var crc lneto.CRC791
	ip.CRCWriteUDPPseudo(&crc, length)
	sum := crc.PayloadSum16(u.RawData()[:length])
	if sum == 0 {
		sum = 0xffff
	}
	u.SetCRC(sum)
	if err := s.IngressEthernet(frame[:14+20+length]); err != nil {
		t.Fatal(err)
	}
}

func TestMQTTDNSCancelAndReuse(t *testing.T) {
	s, d := mqttDNSFixture(t)
	lookup := func(ctx context.Context) (netip.Addr, error) { return d.Lookup(ctx, dnsHost) }
	pre, stop := context.WithCancel(context.Background())
	stop()
	if ip, err := lookup(pre); ip.IsValid() || !errors.Is(err, context.Canceled) {
		t.Fatalf("already canceled: %v %v", ip, err)
	}
	pumpDNS(t, s, false)
	for range 3 * UDPPorts {
		result, cancel := startDNS(t, context.Background(), lookup)
		cancel()
		// Test the pause/cancel race even if the waiter hasn't returned yet.
		pumpDNS(t, s, false)
		if r := dnsWait(t, result); r.ip.IsValid() || !errors.Is(r.err, context.Canceled) {
			t.Fatalf("pending cancel: %+v", r)
		}
		pumpDNS(t, s, false)
	}
	result, cancel := startDNS(t, context.Background(), lookup)
	old := pumpDNS(t, s, true)
	cancel()
	if r := dnsWait(t, result); r.ip.IsValid() || !errors.Is(r.err, context.Canceled) {
		t.Fatalf("in-flight cancel: %+v", r)
	}
	pumpDNS(t, s, false)
	result, _ = startDNS(t, context.Background(), lookup)
	fresh := pumpDNS(t, s, true)
	if old.port != fresh.port || old.id == fresh.id {
		t.Fatalf("expected stable transport and new ID: %v %v", old, fresh)
	}
	dnsReply(t, s, old, dnsOldAnswer, 0)
	dnsReply(t, s, fresh, dnsAnswer, 0)
	if r := dnsWait(t, result); r.ip != dnsAnswer || r.err != nil {
		t.Fatalf("late generation won: %+v", r)
	}
	pumpDNS(t, s, false)
	// Exactly one of the two public wrapper slots should have been consumed.
	c := new(dns.Client)
	if err := c.StartResolve(nextTestPort(fresh.port), 1, dns.ResolveConfig{}); err != nil {
		t.Fatal(err)
	}
	if err := s.RegisterUDP4(c, dnsServer.As4(), dns.ServerPort); err != nil {
		t.Fatalf("second wrapper unavailable: %v", err)
	}
	another := new(dns.Client)
	if err := another.StartResolve(nextTestPort(c.LocalPort()), 2, dns.ResolveConfig{}); err != nil {
		t.Fatal(err)
	}
	if err := s.RegisterUDP4(another, dnsServer.As4(), dns.ServerPort); !errors.Is(err, lneto.ErrExhausted) {
		t.Fatalf("third wrapper: %v", err)
	}
}

func nextTestPort(p uint16) uint16 {
	if p == 65000 {
		return 64999
	}
	return 65000
}

func nextDNS(t *testing.T, s *xnet.StackAsync, limit time.Duration) dnsQuery {
	t.Helper()
	end := time.Now().Add(limit)
	for time.Now().Before(end) {
		if q, ok := takeDNS(t, s); ok {
			return q
		}
		time.Sleep(PollInterval)
	}
	t.Fatal("retry did not reach the Ethernet pump")
	return dnsQuery{}
}

func TestMQTTDNSRetryAndErrors(t *testing.T) {
	s, d := mqttDNSFixture(t)
	lookup := func(ctx context.Context) (netip.Addr, error) { return d.Lookup(ctx, dnsHost) }
	result, _ := startDNS(t, context.Background(), lookup)
	old := pumpDNS(t, s, true)
	dnsReply(t, s, old, netip.Addr{}, dns.RCodeServerFailure)
	new := nextDNS(t, s, time.Second)
	if new.port != old.port || new.id == old.id {
		t.Fatalf("retry changed port or reused ID: %v %v", old, new)
	}
	dnsReply(t, s, old, dnsOldAnswer, 0)
	dnsReply(t, s, new, dnsAnswer, 0)
	if r := dnsWait(t, result); r.ip != dnsAnswer || r.err != nil {
		t.Fatalf("retry with stale reply: %+v", r)
	}
	result, _ = startDNS(t, context.Background(), lookup)
	for i := range 3 {
		q := nextDNS(t, s, time.Second)
		code := dns.RCodeServerFailure
		if i == 2 {
			code = dns.RCodeRefused
		}
		dnsReply(t, s, q, netip.Addr{}, code)
	}
	if r := dnsWait(t, result); r.ip.IsValid() || !errors.Is(r.err, dns.RCodeRefused) {
		t.Fatalf("last DNS error lost: %+v", r)
	}
	pumpDNS(t, s, false)
}

func TestMQTTDNSSilentRetryAndGlobalDeadline(t *testing.T) {
	t.Run("silent_retry", func(t *testing.T) {
		s, d := mqttDNSFixture(t)
		ctx, cancel := context.WithTimeout(context.Background(), 7*time.Second)
		defer cancel()
		result, _ := startDNS(t, ctx, func(ctx context.Context) (netip.Addr, error) { return d.Lookup(ctx, dnsHost) })
		q := pumpDNS(t, s, true)
		retry := nextDNS(t, s, 6*time.Second)
		if q.port != retry.port || q.id == retry.id {
			t.Fatalf("silent retry changed socket or reused ID: %v %v", q, retry)
		}
		dnsReply(t, s, retry, dnsAnswer, 0)
		if r := dnsWait(t, result); r.ip != dnsAnswer || r.err != nil {
			t.Fatalf("reply after silent retry: %+v", r)
		}
	})
	t.Run("global_budget", func(t *testing.T) {
		s, d := mqttDNSFixture(t)
		ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
		defer cancel()
		result, _ := startDNS(t, ctx, func(ctx context.Context) (netip.Addr, error) { return d.Lookup(ctx, dnsHost) })
		q := pumpDNS(t, s, true)
		// Force a retry inside this same deadline, then let the final attempt
		// find the parent deadline before its own five-second bound.
		dnsReply(t, s, q, netip.Addr{}, dns.RCodeServerFailure)
		retry := nextDNS(t, s, time.Second)
		if retry.id == q.id {
			t.Fatal("retry reused ID")
		}
		if r := dnsWait(t, result); r.ip.IsValid() || !errors.Is(r.err, context.DeadlineExceeded) {
			t.Fatalf("global deadline: %+v", r)
		}
		pumpDNS(t, s, false)
		dnsReply(t, s, retry, dnsOldAnswer, 0)
		pumpDNS(t, s, false)
	})
}

func TestMQTTStartupOwnedDialDNSAndLiteral(t *testing.T) {
	s, d := mqttDNSFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	end, _ := ctx.Deadline()
	sentinel := errors.New("TCP seam sentinel")
	var got netip.AddrPort
	dial := func(ctx context.Context, a netip.AddrPort) (net.Conn, error) {
		if now, ok := ctx.Deadline(); !ok || !now.Equal(end) {
			t.Error("dial got a renewed or absent deadline")
		}
		got = a
		return nil, sentinel
	}
	// Use nil as the resolver receiver: literals must work without DNS or a
	// registration. The native station uses this same method at startup.
	var noDNS *MQTTDNS
	a := netip.MustParseAddrPort("192.0.2.84:1883")
	if _, err := DialOwnedIPv4(ctx, a.String(), noDNS.Lookup, dial); !errors.Is(err, sentinel) || got != a {
		t.Fatalf("literal: %v %v", got, err)
	}
	got = netip.AddrPort{}
	if _, err := DialOwnedIPv4(ctx, dnsHost+":1883", noDNS.Lookup, dial); !errors.Is(err, errMQTTNoDNS) || got.IsValid() {
		t.Fatalf("missing DHCP DNS: %v %v", got, err)
	}
	pumpDNS(t, s, false)
	result, _ := startDNS(t, ctx, func(ctx context.Context) (netip.Addr, error) {
		_, err := DialOwnedIPv4(ctx, dnsHost+":1883", d.Lookup, dial)
		return netip.Addr{}, err
	})
	q := pumpDNS(t, s, true)
	dnsReply(t, s, q, dnsAnswer, 0)
	if r := dnsWait(t, result); !errors.Is(r.err, sentinel) || got != netip.AddrPortFrom(dnsAnswer, 1883) {
		t.Fatalf("named dial: %v %+v", got, r)
	}
	got = netip.AddrPort{}
	result, stop := startDNS(t, ctx, func(ctx context.Context) (netip.Addr, error) {
		_, err := DialOwnedIPv4(ctx, dnsHost+":1883", d.Lookup, dial)
		return netip.Addr{}, err
	})
	pumpDNS(t, s, true)
	stop()
	if r := dnsWait(t, result); !errors.Is(r.err, context.Canceled) || got.IsValid() {
		t.Fatalf("named cancel: %v %+v", got, r)
	}
	pumpDNS(t, s, false)
}

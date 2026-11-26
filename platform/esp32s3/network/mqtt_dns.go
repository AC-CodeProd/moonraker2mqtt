package network

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strconv"
	"sync"
	"time"

	"github.com/soypat/lneto"
	"github.com/soypat/lneto/dns"
	"github.com/soypat/lneto/x/xnet"
)

// MQTTDNS owns one UDP registration per station stack. Its mux identity never
// changes; the unregistered dns.Client inside it can retire each query.
type MQTTDNS struct {
	stack       *xnet.StackAsync
	server      netip.Addr
	register    sync.Once
	registerErr error
	port, seed  uint16
	id          uint64 // stable StackNode identity, independent of transaction IDs
	mtu         int

	mu         sync.Mutex // shared only with the synchronous ingress/egress callbacks
	client     dns.Client
	active     context.Context
	deadline   time.Time
	attemptErr error
	issued     uint32
}

func NewMQTTDNS(stack *xnet.StackAsync, servers []netip.Addr) *MQTTDNS {
	d := &MQTTDNS{stack: stack}
	// Match AssimilateDHCPResults: only the first advertised server is used.
	if len(servers) > 0 {
		d.server = servers[0]
	}
	return d
}

func (d *MQTTDNS) LocalPort() uint16     { return d.port }
func (d *MQTTDNS) Protocol() uint64      { return uint64(lneto.IPProtoUDP) }
func (d *MQTTDNS) ConnectionID() *uint64 { return &d.id }

func (d *MQTTDNS) live() bool {
	return d.active != nil && d.active.Err() == nil && time.Now().Before(d.deadline) && d.attemptErr == nil
}

func (d *MQTTDNS) Demux(b []byte, offset int) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.live() {
		return nil
	}
	err := d.client.Demux(b, offset)
	d.attemptErr = err
	return err
}

func (d *MQTTDNS) Encapsulate(b []byte, ipOffset, offset int) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.live() {
		return 0, nil
	}
	// This admission hands one frame to the pump; retirement cannot recall it.
	n, err := d.client.Encapsulate(b, ipOffset, offset)
	d.attemptErr = err
	return n, err
}

var errMQTTNoDNS = errors.New("MQTT DNS: no DHCP IPv4 DNS server")
var errMQTTNoAnswer = errors.New("MQTT DNS: no IPv4 address in answer")
var errMQTTDNSTimeout = errors.New("MQTT DNS: query timed out")
var errMQTTDNSIDs = errors.New("MQTT DNS: transaction IDs exhausted for station stack")

func (d *MQTTDNS) Lookup(ctx context.Context, host string) (netip.Addr, error) {
	if err := ctx.Err(); err != nil {
		return netip.Addr{}, err
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		return addr, nil
	}
	if d == nil || !d.server.Is4() || d.server.IsUnspecified() {
		return netip.Addr{}, errMQTTNoDNS
	}
	name, err := dns.NewName(host)
	if err != nil {
		return netip.Addr{}, err
	}
	d.register.Do(func() {
		rnd := d.stack.Prand32()
		d.port = 49152 + uint16(rnd>>16)%16384
		d.seed = uint16(rnd)
		d.mtu = d.stack.MTU()
		d.registerErr = d.stack.RegisterUDP4(d, d.server.As4(), dns.ServerPort)
	})
	if err = ctx.Err(); err != nil {
		return netip.Addr{}, err
	}
	if d.registerErr != nil {
		return netip.Addr{}, d.registerErr
	}

	// The MQTT lifecycle already serializes startup. Do not queue/attach a
	// concurrent lookup to this generation, including between retries.
	d.mu.Lock()
	if d.active != nil {
		d.mu.Unlock()
		return netip.Addr{}, errors.New("MQTT DNS: concurrent lookup")
	}
	d.active = ctx
	d.mu.Unlock()
	defer func() {
		d.mu.Lock()
		d.client.Abort()
		d.active = nil
		d.deadline = time.Time{}
		d.attemptErr = nil
		d.mu.Unlock()
	}()

	var opt dns.Resource
	opt.SetEDNS0(uint16(d.mtu)-100, 0, 0, nil) // same allowance as StackAsync DNS
	cfg := dns.ResolveConfig{Questions: []dns.Question{{Name: name, Type: dns.TypeA, Class: dns.ClassINET}}, Additional: []dns.Resource{opt}, EnableRecursion: true}
	tick := time.NewTicker(PollInterval)
	defer tick.Stop()
	for range 3 { // unchanged per-attempt limit/count; parent dial deadline wins
		if err = ctx.Err(); err != nil {
			break
		}
		d.mu.Lock()
		// Never alias a delayed reply on this port after the 16-bit ID wraps.
		if d.issued == 1<<16 {
			d.mu.Unlock()
			return netip.Addr{}, errMQTTDNSIDs
		}
		id := d.seed + uint16(d.issued)
		d.issued++
		d.deadline = time.Now().Add(5 * time.Second)
		if end, ok := ctx.Deadline(); ok && end.Before(d.deadline) {
			d.deadline = end
		}
		d.attemptErr = nil
		err = d.client.StartResolve(d.port, id, cfg)
		d.mu.Unlock()
		if err != nil {
			break
		}
		var ip netip.Addr
		ip, err = d.result(ctx, tick.C, host)
		if err == nil {
			return ip, nil
		}
		if errors.Is(err, context.DeadlineExceeded) {
			break
		}
	}
	if e := ctx.Err(); e != nil {
		err = e
	}
	return netip.Addr{}, err
}

func (d *MQTTDNS) result(ctx context.Context, ticks <-chan time.Time, host string) (netip.Addr, error) {
	for {
		if err := ctx.Err(); err != nil {
			return netip.Addr{}, err
		}
		d.mu.Lock()
		expired := !time.Now().Before(d.deadline)
		err := d.attemptErr
		_, done := d.client.ResponseFlags()
		var addrs [4]netip.Addr
		var n uint16
		if !expired && done && err == nil {
			n, err = d.client.ResponseAnswerLookup(addrs[:], host)
		}
		d.mu.Unlock()
		if expired {
			if end, ok := ctx.Deadline(); ok && !time.Now().Before(end) {
				return netip.Addr{}, context.DeadlineExceeded
			}
			return netip.Addr{}, errMQTTDNSTimeout
		}
		if err != nil {
			return netip.Addr{}, err
		}
		if done {
			if n == 0 || !addrs[0].Is4() {
				return netip.Addr{}, errMQTTNoAnswer
			}
			if err := ctx.Err(); err != nil {
				return netip.Addr{}, err
			}
			return addrs[0], nil
		}
		select {
		case <-ctx.Done():
			return netip.Addr{}, ctx.Err()
		case <-ticks:
		}
	}
}

// DialOwnedIPv4 keeps one context through resolution and TCP admission.
func DialOwnedIPv4(ctx context.Context, address string, lookup func(context.Context, string) (netip.Addr, error), dial func(context.Context, netip.AddrPort) (net.Conn, error)) (net.Conn, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	host, portText, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return nil, errors.New("invalid owned TCP port")
	}
	ip, err := lookup(ctx, host)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !ip.Is4() {
		return nil, errors.New("owned native dial requires IPv4")
	}
	return dial(ctx, netip.AddrPortFrom(ip, uint16(port)))
}

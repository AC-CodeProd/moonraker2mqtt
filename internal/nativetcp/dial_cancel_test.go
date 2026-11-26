package nativetcp

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/soypat/lneto/ethernet"
	"github.com/soypat/lneto/tcp"
	"github.com/soypat/lneto/x/xnet"
)

// Model a parent whose Done closes before cancellation reaches its child.
type heldDialPropagation struct {
	context.Context
	release <-chan struct{}
}

// Hide the standard library's private context key so it uses AfterFunc.
func (c heldDialPropagation) Value(any) any { return nil }

func (c heldDialPropagation) AfterFunc(f func()) func() bool {
	return context.AfterFunc(c.Context, func() {
		<-c.release
		f()
	})
}

// Hold the real production pump gate. Do not cancel until the DialAddr
// goroutine is in DialAddr waiting on that gate, beyond the early check.
func TestPublicOwnerPumpAdmissionCancellation(t *testing.T) {
	for _, tc := range []struct {
		name string
		stop func() (context.Context, context.CancelFunc)
	}{
		{"cancel", func() (context.Context, context.CancelFunc) { return context.WithCancel(context.Background()) }},
		{"deadline", func() (context.Context, context.CancelFunc) {
			return context.WithTimeout(context.Background(), 500*time.Millisecond)
		}},
		{"deadline_before_propagation", func() (context.Context, context.CancelFunc) {
			return context.WithTimeout(context.Background(), 500*time.Millisecond)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &PublicStack{Stack: new(xnet.StackAsync)}
			if err := s.Stack.Reset(xnet.StackConfig{Hostname: "review", RandSeed: 42, MTU: 1500, StaticAddress4: [4]byte{192, 0, 2, 100}, HardwareAddress: [6]byte{2, 0, 0, 0, 0, 1}, MaxActiveTCPPorts: 2}); err != nil {
				t.Fatal(err)
			}
			s.Stack.SetSubnet4([4]byte{192, 0, 2, 0}, 24)
			o, err := s.NewOwner()
			if err != nil {
				t.Fatal(err)
			}
			var frame [1600]byte
			if n, e := s.Stack.EgressEthernet(frame[:]); n != 0 || e != nil {
				t.Fatalf("dirty control: %d %v", n, e)
			}
			held, release, joined := make(chan struct{}), make(chan struct{}), make(chan struct{})
			go func() { defer close(joined); s.Pump(func() { close(held); <-release }) }()
			<-held
			released := false
			defer func() {
				if !released {
					close(release)
				}
				<-joined
			}()
			ctx, cancel := tc.stop()
			defer cancel()
			if tc.name == "deadline_before_propagation" {
				propagate := make(chan struct{})
				defer close(propagate)
				ctx = heldDialPropagation{Context: ctx, release: propagate}
			}
			beforeID := *o.conn.ConnectionID()
			target := netip.MustParseAddrPort("192.0.2.55:1883")
			result := make(chan dialResult, 1)
			go func() { c, e := o.DialAddr(ctx, target); result <- dialResult{c, e} }()
			waitDialMutex(t)
			if ctx.Err() != nil {
				t.Fatal("context expired before the pump wait was observed")
			}
			if tc.name == "cancel" {
				cancel()
			}
			<-ctx.Done()
			close(release)
			released = true
			<-joined
			select {
			case r := <-result:
				if r.conn != nil || !errors.Is(r.err, ctx.Err()) {
					t.Errorf("got (%v, %v), want (nil, %v)", r.conn, r.err, ctx.Err())
				}
			case <-time.After(time.Second):
				t.Fatal("dial did not return after pump resumed")
			}
			n, e := s.Stack.EgressEthernet(frame[:])
			if e != nil {
				t.Fatal(e)
			}
			if n != 0 {
				f, err := ethernet.NewFrame(frame[:n])
				if err != nil {
					t.Fatal(err)
				}
				t.Errorf("dial admitted after %v: generation=%d, pending frame EtherType %#x (%d bytes), ARP target %v", ctx.Err(), o.generation, uint16(f.EtherTypeOrSize()), n, frame[min(n, 38):min(n, 42)])
			}
			if o.generation != 0 {
				t.Errorf("dial generation advanced after %v: %d", ctx.Err(), o.generation)
			}
			if id := *o.conn.ConnectionID(); id != beforeID {
				t.Errorf("fresh native storage mutated: connection ID %d -> %d", beforeID, id)
			}
		})
	}
}

type dialResult struct {
	conn net.Conn
	err  error
}

// Tests run serially; only their dial goroutine can be waiting in DialAddr.
func waitDialMutex(t *testing.T) {
	t.Helper()
	var trace [65536]byte
	for end := time.Now().Add(time.Second); time.Now().Before(end); {
		n := runtime.Stack(trace[:], true)
		for _, g := range strings.Split(string(trace[:n]), "\n\n") {
			if strings.Contains(g, "[sync.Mutex.Lock]") && strings.Contains(g, ".(*PublicOwner).DialAddr(") {
				return
			}
		}
		runtime.Gosched()
	}
	t.Fatal("dial did not reach the held mutex")
}

// Complete a real in-memory handshake while publication is held. ARP/SYN
// already admitted before cancellation are outside this assertion.
func TestPublicOwnerEstablishedCancellationBeforePublish(t *testing.T) {
	f := fixture(t)
	f.paused.Store(true)
	f.a.Pump(func() {})
	o, err := f.a.NewOwner()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := o.Retire(); err != nil {
			t.Error(err)
		}
	})
	f.b.Pump(func() { err = f.b.Stack.ListenTCP4(&f.peers[0], 8080) })
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan dialResult, 1)
	go func() {
		c, err := o.DialAddr(ctx, netip.MustParseAddrPort("192.0.2.2:8080"))
		result <- dialResult{c, err}
	}()
	until := time.Now().Add(time.Second)
	for !o.conn.AwaitingSynSend() && time.Now().Before(until) {
		runtime.Gosched()
	}
	if !o.conn.AwaitingSynSend() {
		t.Fatal("dial was not admitted with the pump paused")
	}
	func() {
		o.mu.Lock()
		defer o.mu.Unlock()
		f.paused.Store(false)
		waitDialMutex(t)
		if o.conn.State() != tcp.StateEstablished {
			t.Fatal("dial blocked before establishment")
		}
		cancel()
	}()
	select {
	case r := <-result:
		if r.conn != nil || !errors.Is(r.err, context.Canceled) {
			t.Fatalf("published expired dial: conn=%v err=%v", r.conn, r.err)
		}
	case <-time.After(time.Second):
		t.Fatal("dial did not return after publication unlocked")
	}
	if o.active || o.generation != 1 || !o.conn.State().IsClosed() {
		t.Fatalf("admitted generation was not aborted: active=%v generation=%d state=%v", o.active, o.generation, o.conn.State())
	}
	// Reuse the same owner directly, without a Retire to hide any leaked state.
	fresh := f.dial(t, o, 0)
	if _, err := fresh.Write([]byte("ok")); err != nil {
		t.Fatal(err)
	}
	if err := f.peers[0].SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	var got [2]byte
	if _, err := io.ReadFull(&f.peers[0], got[:]); err != nil || string(got[:]) != "ok" {
		t.Fatal(got, err)
	}
}

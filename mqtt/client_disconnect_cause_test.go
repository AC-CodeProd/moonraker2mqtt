//go:build natiu && !tinygo && go1.25

package mqtt

import (
	"bufio"
	"errors"
	"io"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"moonraker2mqtt/config"
	"moonraker2mqtt/logger"
)

type disconnectWriteObservation struct {
	at  time.Time
	n   int
	err error
}

type disconnectProbeConn struct {
	net.Conn
	// Only the owner goroutine accesses requested after CONNECT.
	requested               time.Time
	offset                  time.Duration
	entered                 chan time.Time
	written                 chan disconnectWriteObservation
	firstCloseGate          chan struct{}
	closes                  atomic.Int32
	closeEnter, closeReturn [2]chan time.Time
}

func (p *disconnectProbeConn) SetWriteDeadline(d time.Time) error {
	p.requested = d
	return p.Conn.SetWriteDeadline(d)
}

func (p *disconnectProbeConn) Write(b []byte) (int, error) {
	if len(b) != 2 || b[0] != 0xe0 || b[1] != 0 {
		return p.Conn.Write(b)
	}
	p.entered <- p.requested
	// Model a small independent transport offset, then record the actual
	// net.Pipe.Write return. Do not inject or fabricate the Write error.
	if p.offset != 0 {
		if err := p.Conn.SetWriteDeadline(p.requested.Add(p.offset)); err != nil {
			return 0, err
		}
	}
	n, err := p.Conn.Write(b)
	p.written <- disconnectWriteObservation{at: time.Now(), n: n, err: err}
	return n, err
}

func (p *disconnectProbeConn) Close() error {
	i := p.closes.Add(1) - 1
	if i < 2 {
		p.closeEnter[i] <- time.Now()
	}
	// In the held case, delay the owner after Write returns but before
	// its reply. The timer-side Close remains independent.
	if i == 0 && p.firstCloseGate != nil {
		<-p.firstCloseGate
	}
	err := p.Conn.Close()
	if i < 2 {
		p.closeReturn[i] <- time.Now()
	}
	return err
}

func disconnectProbeTake[T any](t *testing.T, what string, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	default:
		t.Fatalf("OBSERVATION_MISSING %s", what)
		var zero T
		return zero
	}
}

func disconnectProbeJoined(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

func TestDisconnectWriteCause(t *testing.T) {
	for _, mode := range []string{"near_error_held", "early_error", "near_error_unheld", "timeout_then_write_error", "equal_deadlines", "success"} {
		t.Run(mode, func(t *testing.T) { synctest.Test(t, func(t *testing.T) { testDisconnectWriteCause(t, mode) }) })
	}
}

func testDisconnectWriteCause(t *testing.T, mode string) {
	const budget = 10 * time.Second
	a, b := net.Pipe()
	defer func() { _ = a.Close() }()
	defer func() { _ = b.Close() }()
	p := &disconnectProbeConn{Conn: a, entered: make(chan time.Time, 1), written: make(chan disconnectWriteObservation, 1)}
	for i := range p.closeEnter {
		p.closeEnter[i], p.closeReturn[i] = make(chan time.Time, 1), make(chan time.Time, 1)
	}
	var release sync.Once
	unblock := func() {
		release.Do(func() {
			if p.firstCloseGate != nil {
				close(p.firstCloseGate)
			}
		})
	}
	defer unblock()
	switch mode {
	case "near_error_held":
		p.firstCloseGate = make(chan struct{})
		p.offset = -time.Millisecond
	case "near_error_unheld":
		p.offset = -time.Millisecond
	case "early_error":
		p.offset = -time.Second
	case "timeout_then_write_error":
		p.offset = time.Millisecond
	}
	peer := make(chan error, 1)
	go func() {
		r := bufio.NewReader(b)
		packet, err := readPacket(r)
		if err == nil && packet.header != 0x10 {
			err = errors.New("not CONNECT")
		}
		if err == nil {
			_, err = b.Write([]byte{0x20, 2, 0, 0})
		}
		if err == nil && mode == "success" {
			packet, err = readPacket(r)
			if err == nil && (packet.header != 0xe0 || len(packet.data) != 0) {
				err = errors.New("not DISCONNECT")
			}
		}
		peer <- err
	}()
	c := NewNatiuClient(config.DefaultConfig().MQTT, logger.NewSerial(io.Discard, logger.ERROR))
	c.dial = func(string, string) (net.Conn, error) { return p, nil }
	if err := c.Connect(); err != nil || !c.IsConnected() {
		t.Fatalf("SETUP connect: %v", err)
	}
	g := c.lifecycle.active
	exits := [...]chan struct{}{c.lifecycle.rxExit, c.lifecycle.dispatchExit, c.lifecycle.cancelExit}
	type publicObservation struct {
		at     time.Time
		err    error
		joined int
		clean  bool
	}
	public := make(chan publicObservation, 1)
	start := time.Now()
	go func() {
		err := c.Disconnect()
		v := publicObservation{at: time.Now(), err: err, clean: len(c.controls) == 0 && len(c.controlReplies) == 0}
		for _, ch := range [...]chan struct{}{g.rxDone, g.dispatchDone, g.cancelDone, exits[0], exits[1], exits[2]} {
			if disconnectProbeJoined(ch) {
				v.joined++
			}
		}
		public <- v
	}()
	synctest.Wait()
	if deadline := disconnectProbeTake(t, "final Write entry", p.entered); deadline.Sub(start) != budget {
		t.Fatalf("SETUP budget: %v", deadline.Sub(start))
	}
	var w disconnectWriteObservation
	var firstEnter, abortEnter, abortReturn time.Time
	switch mode {
	case "near_error_held":
		time.Sleep(budget - time.Microsecond)
		synctest.Wait()
		w = disconnectProbeTake(t, "pre-timer Write error", p.written)
		firstEnter = disconnectProbeTake(t, "owner Close entry", p.closeEnter[0])
		if w.n != 0 || !errors.Is(w.err, os.ErrDeadlineExceeded) || w.at.Sub(start) != budget+p.offset || firstEnter.Before(w.at) || !firstEnter.Before(start.Add(budget)) || len(p.closeReturn[0]) != 0 || len(public) != 0 || disconnectProbeJoined(g.rxDone) {
			t.Fatalf("UNEXPECTED pre-timer ordering: write=%+v ownerClose=%v", w, firstEnter.Sub(start))
		}
		time.Sleep(time.Microsecond)
		synctest.Wait()
		abortEnter = disconnectProbeTake(t, "timer Close entry", p.closeEnter[1])
		abortReturn = disconnectProbeTake(t, "timer Close return", p.closeReturn[1])
		if abortEnter.Sub(start) != budget || abortReturn.Before(abortEnter) || len(public) != 0 || len(p.closeReturn[0]) != 0 || disconnectProbeJoined(g.rxDone) || len(c.controlReplies) != 0 {
			t.Fatalf("UNEXPECTED timer/owner ordering: enter=%v return=%v", abortEnter.Sub(start), abortReturn.Sub(start))
		}
		unblock()
	case "timeout_then_write_error", "equal_deadlines":
		if len(p.written) != 0 || len(p.closeEnter[0]) != 0 || len(public) != 0 {
			t.Fatal("UNEXPECTED write completed before timer")
		}
		time.Sleep(budget - time.Microsecond)
		synctest.Wait()
		if len(p.written) != 0 || len(p.closeEnter[0]) != 0 || len(public) != 0 {
			t.Fatal("UNEXPECTED write or close before timer")
		}
		time.Sleep(time.Microsecond)
	case "early_error", "near_error_unheld":
		time.Sleep(budget + p.offset)
	}
	synctest.Wait()
	if mode != "near_error_held" {
		w = disconnectProbeTake(t, "final Write return", p.written)
	}
	got := disconnectProbeTake(t, "public Disconnect return", public)
	if err := disconnectProbeTake(t, "peer result", peer); err != nil {
		t.Fatalf("SETUP peer: %v", err)
	}
	if mode != "near_error_held" {
		firstEnter = disconnectProbeTake(t, "first Close entry", p.closeEnter[0])
	}
	firstReturn := disconnectProbeTake(t, "first Close return", p.closeReturn[0])
	if got.joined != 6 || !got.clean || got.at.Before(w.at) || got.at.Before(firstReturn) {
		t.Fatalf("UNEXPECTED join: %d/6 queues_empty=%t", got.joined, got.clean)
	}
	stamp := func(at time.Time) time.Duration { return at.Sub(start) }
	isTimeout := got.err != nil && got.err.Error() == "MQTT control timeout" && !errors.Is(got.err, w.err)
	switch mode {
	case "near_error_held":
		if errors.Is(got.err, w.err) {
			t.Logf("CONTROL_OK cause_preserved write=%q@%v public=%q@%v joins=6/6 queues=0/0", w.err, stamp(w.at), got.err, stamp(got.at))
			return
		}
		if isTimeout {
			t.Fatalf("EXACT_RED write=%q@%v owner_close=%v..%v timer_close=%v..%v owner_pending_at_timer=true public=%q@%v cause_preserved=false joins=6/6 queues=0/0", w.err, stamp(w.at), stamp(firstEnter), stamp(firstReturn), stamp(abortEnter), stamp(abortReturn), got.err, stamp(got.at))
		}
		t.Fatalf("UNEXPECTED public error: %v", got.err)
	case "early_error", "near_error_unheld":
		if w.n != 0 || !errors.Is(w.err, os.ErrDeadlineExceeded) || stamp(w.at) != budget+p.offset || firstEnter.Before(w.at) || !errors.Is(got.err, w.err) || stamp(got.at) >= budget {
			t.Fatalf("UNEXPECTED early control: write=%v@%v public=%v@%v", w.err, stamp(w.at), got.err, stamp(got.at))
		}
	case "timeout_then_write_error":
		if w.n != 0 || !errors.Is(w.err, io.ErrClosedPipe) || stamp(firstEnter) != budget || w.at.Before(firstEnter) || stamp(w.at) >= budget+p.offset || !isTimeout {
			t.Fatalf("UNEXPECTED timeout-only control: close=%v write=%v@%v public=%v", stamp(firstEnter), w.err, stamp(w.at), got.err)
		}
	case "equal_deadlines":
		// The pipe can fail at the shared cutoff either by its own deadline
		// or by Close. Neither error is strictly before the control deadline.
		if w.n != 0 || (!errors.Is(w.err, os.ErrDeadlineExceeded) && !errors.Is(w.err, io.ErrClosedPipe)) || stamp(w.at) != budget || stamp(firstEnter) != budget || !isTimeout {
			t.Fatalf("UNEXPECTED equal deadlines: close=%v write=%v@%v public=%v", stamp(firstEnter), w.err, stamp(w.at), got.err)
		}
	case "success":
		if w.n != 2 || w.err != nil || got.err != nil || firstEnter.Before(w.at) || stamp(got.at) >= budget {
			t.Fatalf("UNEXPECTED success: write=%d,%v public=%v", w.n, w.err, got.err)
		}
	}
	t.Logf("CONTROL_OK mode=%s first_close=%v write=%q@%v public=%q@%v joins=6/6 queues=0/0", mode, stamp(firstEnter), disconnectErrorLabel(w.err), stamp(w.at), disconnectErrorLabel(got.err), stamp(got.at))
}

func disconnectErrorLabel(err error) string {
	if err == nil {
		return "nil"
	}
	return err.Error()
}

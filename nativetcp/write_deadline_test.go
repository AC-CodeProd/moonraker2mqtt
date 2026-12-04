package nativetcp

import (
	"errors"
	"io"
	"net"
	"os"
	"testing"
	"time"
)

func TestAdvanceDeadlineOfPendingPublicWrite(t *testing.T) {
	f, owner, conn := closeFixture(t)
	f.paused.Store(true)
	f.a.Pump(func() {})
	old := time.Now().Add(2 * time.Second)
	if err := conn.SetWriteDeadline(old); err != nil {
		t.Fatal(err)
	}
	type result struct {
		n   int
		err error
		at  time.Time
	}
	var wrote, set result
	written, updated := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(written)
		n, err := conn.Write(make([]byte, len(owner.tx)+1))
		wrote = result{n, err, time.Now()}
	}()
	// The original deadline bounds cleanup even if the new setter regresses.
	defer func() { <-written; f.paused.Store(false) }()
	until := time.Now().Add(500 * time.Millisecond)
	for owner.conn.FreeOutput() != 0 && time.Now().Before(until) {
		time.Sleep(time.Millisecond)
	}
	if owner.conn.FreeOutput() != 0 {
		t.Fatal("write did not fill the paused fixture")
	}
	select {
	case <-written:
		t.Fatalf("write not pending: %+v", wrote)
	default:
	}
	early := time.Now().Add(100 * time.Millisecond)
	go func() {
		defer close(updated)
		err := conn.SetWriteDeadline(early)
		set = result{err: err, at: time.Now()}
	}()
	defer func() { <-updated }()
	select {
	case <-updated:
		if set.err != nil || !set.at.Before(early) {
			t.Fatalf("setter failed to return before new deadline: %+v", set)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("setter waited for the blocked write")
	}
	select {
	case <-written:
		var timeout net.Error
		if wrote.n != len(owner.tx) || !errors.Is(wrote.err, os.ErrDeadlineExceeded) || !errors.As(wrote.err, &timeout) || !timeout.Timeout() || wrote.at.Before(early) || !wrote.at.Before(old) || !set.at.Before(wrote.at) {
			t.Fatalf("write did not honor the advanced deadline: %+v", wrote)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("pending write ignored the advanced deadline")
	}
	t.Logf("setter before new expiry; write returned n=%d err=%v, new expiry +%v", wrote.n, wrote.err, wrote.at.Sub(early))
	// Retire only after independently observing the result. Both the old handle
	// and the re-dial exercise the public generation boundary.
	f.paused.Store(false)
	if err := owner.Retire(); err != nil {
		t.Fatal(err)
	}
	next := f.dial(t, owner, 0)
	if err := conn.SetWriteDeadline(time.Now().Add(-time.Second)); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("stale setter: %v", err)
	}
	if n, err := next.Write([]byte("new")); n != 3 || err != nil {
		t.Fatalf("new generation: %d %v", n, err)
	}
	if err := f.peers[0].SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	var got [3]byte
	if _, err := io.ReadFull(&f.peers[0], got[:]); err != nil || string(got[:]) != "new" {
		t.Fatalf("new peer got %q: %v", got, err)
	}
}

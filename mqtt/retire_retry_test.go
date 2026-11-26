//go:build natiu && !tinygo

package mqtt

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"moonraker2mqtt/config"
	"moonraker2mqtt/internal/shutdown"
	"moonraker2mqtt/logger"
)

type retireRetryOwner struct {
	startupNativeDialFixture
	retire func() error
}

func (o retireRetryOwner) Retire() error { return o.retire() }

type retireRetryConn struct {
	net.Conn
	oldDeadline time.Time
	oldSetters  atomic.Int32
}

func (c *retireRetryConn) SetWriteDeadline(d time.Time) error {
	if d.Equal(c.oldDeadline) {
		c.oldSetters.Add(1)
	}
	return c.Conn.SetWriteDeadline(d)
}

func TestNatiuRetireRetryAfterEstablishedMQTT(t *testing.T) {
	a, b := net.Pipe()
	wire := &retireRetryConn{Conn: a, oldDeadline: time.Now().Add(-time.Second)}
	if err := b.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	peer, peerDone := make(chan error, 1), make(chan struct{})
	t.Cleanup(func() {
		_ = a.Close()
		_ = b.Close()
		joinSameBootFixture(t, peerDone)
	})
	go func() {
		defer close(peerDone)
		p, err := readPacket(bufio.NewReader(b))
		if err == nil && p.header != 0x10 {
			err = fmt.Errorf("want CONNECT, got header %#x", p.header)
		}
		if err == nil {
			_, err = b.Write([]byte{0x20, 2, 0, 0}) // CONNACK
		}
		peer <- err
	}()

	ctx, budget := shutdown.WithBudget(context.Background())
	c := NewNatiuClient(config.DefaultConfig().MQTT, logger.NewSerial(io.Discard, logger.ERROR))
	if err := c.initMQTT(); err != nil {
		t.Fatal(err)
	}
	sentinel := errors.New("first native retire failed")
	dials, retires := 0, 0
	assertJoined := func(name string, done <-chan struct{}) {
		t.Helper()
		select {
		case <-done:
		default:
			t.Errorf("%s not joined (dials=%d retires=%d)", name, dials, retires)
		}
	}
	var g *mqttGeneration // Read-only join witness; API calls drive retirement.
	c.lifecycle.native = retireRetryOwner{
		startupNativeDialFixture: startupNativeDialFixture{startup: func(context.Context, string, string) (net.Conn, error) {
			dials++
			if dials != 1 {
				return nil, errors.New("unexpected second dial")
			}
			return wire, nil
		}},
		retire: func() error {
			retires++
			if g == nil {
				return errors.New("Retire before the fixture established a generation")
			}
			assertJoined("RX", g.rxDone)
			assertJoined("dispatch", g.dispatchDone)
			assertJoined("cancel", g.cancelDone)
			assertJoined("budget", g.budgetDone)
			if retires == 1 {
				return sentinel
			}
			return nil
		},
	}
	if err := c.ConnectStartupContext(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-peer; err != nil || !c.IsConnected() {
		t.Fatalf("handshake: connected=%v peer=%v", c.IsConnected(), err)
	}
	g = c.lifecycle.active
	_ = b.Close()
	joinSameBootFixture(t, g.rxDone)
	if err := c.ConnectStartupContext(ctx); err != sentinel || dials != 1 || retires != 1 {
		t.Fatalf("first reconnect: err=%v dials=%d retires=%d; want exact sentinel, 1, 1", err, dials, retires)
	}
	t.Log("RETIRE_RETRY: first Retire joined the generation, returned the exact sentinel and prevented a dial")
	budget.Start(wire.oldDeadline) // The retired watcher must not apply this deadline.
	if err := c.Disconnect(); err != nil || dials != 1 || retires != 2 || c.IsConnected() {
		t.Fatalf("disconnect: err=%v dials=%d retires=%d connected=%v", err, dials, retires, c.IsConnected())
	}
	assertJoined("RX worker", c.lifecycle.rxExit)
	assertJoined("dispatch worker", c.lifecycle.dispatchExit)
	assertJoined("cancel worker", c.lifecycle.cancelExit)
	if wire.oldSetters.Load() != 0 {
		t.Error("retired transport received the old deadline")
	}
	t.Logf("RETIRE_RETRY: dials=%d retires=%d; workers joined and no old deadline", dials, retires)
}

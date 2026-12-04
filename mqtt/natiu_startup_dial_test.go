//go:build natiu && !tinygo

package mqtt

import (
	"context"
	"errors"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"moonraker2mqtt/config"
	"moonraker2mqtt/logger"
)

func TestNatiuHostedStartupDialContext(t *testing.T) {
	cfg := config.DefaultConfig().MQTT
	cfg.Host = "not-on-the-network.invalid."
	c := NewNatiuClient(cfg, logger.NewSerial(io.Discard, logger.ERROR))
	ctx, cancel := context.WithCancel(context.Background())
	entered := make(chan struct{})
	resolverDone := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	legacy := errors.New("historical dial sentinel")
	c.dial = func(string, string) (net.Conn, error) { return nil, legacy }
	resolver := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		first := false
		once.Do(func() { first = true; close(entered) })
		if first {
			defer close(resolverDone)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-release:
			return nil, errors.New("fixture released the pre-socket resolver")
		}
	}}
	c.startupDial = (&net.Dialer{Resolver: resolver}).DialContext
	result := make(chan error, 1)
	joined := make(chan struct{})
	go func() { defer close(joined); result <- c.ConnectStartupContext(ctx) }()
	t.Cleanup(func() {
		cancel()
		close(release)
		select {
		case <-joined:
		case <-time.After(2 * time.Second):
			t.Error("startup caller did not join")
			return
		}
		if err := c.Disconnect(); err != nil {
			t.Error(err)
		}
	})
	select {
	case <-entered:
	case err := <-result:
		t.Fatalf("startup returned before pre-socket resolver: %v", err)
	case <-time.After(time.Second):
		t.Fatal("startup did not reach pre-socket resolver")
	}
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("real dial lost cancellation: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("startup did not exit after cancellation")
	}
	select {
	case <-resolverDone:
	case <-time.After(time.Second):
		t.Fatal("pre-socket resolver did not observe cancellation")
	}
	if err := c.ConnectContext(context.Background()); !errors.Is(err, legacy) {
		t.Fatalf("historical dial unexpectedly changed: %v", err)
	}
}

type startupNativeDialFixture struct {
	ordinary, startup func(context.Context, string, string) (net.Conn, error)
}

func (f startupNativeDialFixture) DialContext(ctx context.Context, n, a string) (net.Conn, error) {
	return f.ordinary(ctx, n, a)
}
func (f startupNativeDialFixture) DialStartupContext(ctx context.Context, n, a string) (net.Conn, error) {
	return f.startup(ctx, n, a)
}
func (f startupNativeDialFixture) Retire() error { return nil }

func TestNatiuNativeStartupSelectsCancelableOwner(t *testing.T) {
	cfg := config.DefaultConfig().MQTT
	cfg.Host, cfg.Port = "broker.example", 1883
	c := NewNatiuClient(cfg, logger.NewSerial(io.Discard, logger.ERROR))
	if err := c.initMQTT(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := c.Disconnect(); err != nil {
			t.Error(err)
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	end, _ := ctx.Deadline()
	legacy := errors.New("ordinary native path")
	startup := errors.New("startup native path")
	c.lifecycle.native = startupNativeDialFixture{
		ordinary: func(context.Context, string, string) (net.Conn, error) { return nil, legacy },
		startup: func(ctx context.Context, n, a string) (net.Conn, error) {
			if d, ok := ctx.Deadline(); !ok || !d.Equal(end) || n != "tcp" || a != "broker.example:1883" {
				t.Error("startup owner lost endpoint or parent deadline")
			}
			return nil, startup
		},
	}
	if err := c.ConnectStartupContext(ctx); !errors.Is(err, startup) {
		t.Fatalf("native startup route: %v", err)
	}
	if err := c.ConnectContext(ctx); !errors.Is(err, legacy) {
		t.Fatalf("native legacy route: %v", err)
	}
}

//go:build lowmem && natiu && !tinygo

package bridge

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"sync"
	"testing"
	"time"

	"moonraker2mqtt/config"
	"moonraker2mqtt/logger"
	"moonraker2mqtt/mqtt"
	wire "moonraker2mqtt/websocket/wire/lowmem"
)

func shutdownAwait[T any](t *testing.T, c <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-c:
		return v
	case <-time.After(3 * time.Second):
		t.Fatalf("timeout: %s", what)
		var zero T
		return zero
	}
}

type shutdownLog struct {
	logger.Logger
	unexpected chan string
}

func (l shutdownLog) Error(format string, args ...any) {
	l.unexpected <- fmt.Sprintf(format, args...)
}

type shutdownClient struct {
	selectLegacyOrder bool
	*mqtt.NatiuClient
	legacy                                                      chan context.CancelFunc
	notificationHeld, releaseNotification, notificationReturned chan struct{}
	stoppedHeld, releaseStopped                                 chan struct{}
	stoppedResult                                               chan error
	disconnectResult                                            chan error
	publishFailure                                              chan error
}

// On the original context route the test waits for the real peer EOF before
// releasing the stopped callback: select the historical interleaving explicitly.
func (c *shutdownClient) ConnectContext(ctx context.Context) error {
	if c.selectLegacyOrder {
		// The test forwards cancellation only once the stopped Publish has
		// passed IsConnected, selecting attempted-write rather than skip.
		gated, cancel := context.WithCancel(context.WithoutCancel(ctx))
		c.legacy <- cancel
		ctx = gated
	}
	return c.NatiuClient.ConnectContext(ctx)
}

func (c *shutdownClient) Publish(topic string, p []byte, qos byte, retain bool, retries int) error {
	notification := topic == "shutdown/notifications/notify_shutdown_test"
	stopped := topic == "shutdown/state" && string(p) == "ws_stopped"
	if stopped {
		close(c.stoppedHeld)
		<-c.releaseStopped
	}
	err := c.NatiuClient.Publish(topic, p, qos, retain, retries)
	if err != nil {
		c.publishFailure <- err
	}
	if stopped {
		c.stoppedResult <- err
	}
	if notification {
		close(c.notificationHeld)
		<-c.releaseNotification
		close(c.notificationReturned)
	}
	return err
}

func (c *shutdownClient) Disconnect() error {
	var ordering error
	select {
	case <-c.notificationHeld:
		select {
		case <-c.notificationReturned:
		default:
			ordering = errors.New("MQTT disconnect entered before the active WebSocket notification returned")
		}
	default:
	}
	err := errors.Join(ordering, c.NatiuClient.Disconnect())
	c.disconnectResult <- err
	return err
}

func TestBridgeMQTTShutdownOrder(t *testing.T) {
	for _, mode := range []string{"cancel_with_active_notification", "peer_close_while_active", "cancel_waiting_for_connack"} {
		t.Run(mode, func(t *testing.T) {
			l, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer pipelineClose(t, l)
			if err := l.(*net.TCPListener).SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
				t.Fatal(err)
			}
			cfg := config.DefaultConfig()
			cfg.MQTT.Host = "127.0.0.1"
			cfg.MQTT.Port = l.Addr().(*net.TCPAddr).Port
			cfg.MQTT.TopicPrefix = "shutdown"
			cfg.MQTT.QoS, cfg.MQTT.CommandsEnabled = 0, false
			cfg.Moonraker.CallInterval, cfg.Moonraker.AutoReconnect = 60, false
			blockedStartup := mode == "cancel_waiting_for_connack"
			if !blockedStartup {
				s := &fakeMoonService{address: "127.0.0.1:0"}
				s.start(t)
				defer s.stop(t)
				host, port, e := net.SplitHostPort(s.address)
				if e != nil {
					t.Fatal(e)
				}
				cfg.Moonraker.Host = host
				cfg.Moonraker.Port, err = strconv.Atoi(port)
				if err != nil {
					t.Fatal(err)
				}
				runShutdownCase(t, l, cfg, s, mode)
			} else {
				runShutdownCase(t, l, cfg, nil, mode)
			}
		})
	}
}

func runShutdownCase(t *testing.T, l net.Listener, cfg *config.Config, s *fakeMoonService, mode string) {
	t.Helper()
	log := shutdownLog{logger.NewSerial(io.Discard, logger.WARN), make(chan string, 16)}
	c := &shutdownClient{
		NatiuClient: mqtt.NewNatiuClient(cfg.MQTT, log), selectLegacyOrder: mode == "cancel_with_active_notification", legacy: make(chan context.CancelFunc, 1),
		notificationHeld: make(chan struct{}), releaseNotification: make(chan struct{}), notificationReturned: make(chan struct{}),
		stoppedHeld: make(chan struct{}), releaseStopped: make(chan struct{}),
		stoppedResult: make(chan error, 1), disconnectResult: make(chan error, 1), publishFailure: make(chan error, 16),
	}
	app := New(cfg, c, log)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	var stopOnce, notificationOnce sync.Once
	releaseStopped := func() { stopOnce.Do(func() { close(c.releaseStopped) }) }
	releaseNotification := func() { notificationOnce.Do(func() { close(c.releaseNotification) }) }
	go func() { done <- app.Run(ctx); close(done) }()
	peer, err := l.Accept()
	defer func() {
		releaseNotification()
		releaseStopped()
		cancel()
		select {
		case interrupt := <-c.legacy:
			interrupt()
		default:
		}
		// The test checks App.Run's result; cleanup only waits for its exit.
		_ = shutdownAwait(t, done, "App.Run cleanup")
		if peer != nil {
			pipelineClose(t, peer)
		}
	}()
	if err != nil {
		t.Fatal(err)
	}
	if err := peer.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	r := bufio.NewReader(peer)
	h, packet, err := readOfflinePacket(r)
	if err != nil || h != 0x10 || len(packet) < 10 || string(packet[:7]) != "\x00\x04MQTT\x04" {
		t.Fatalf("expected valid MQTT CONNECT: %x %x %v", h, packet, err)
	}
	if s == nil {
		// Hold CONNACK; cancellation must close the peer and return well before the
		// 10s handshake deadline, with the startup error still attributable to ctx.
		cancel()
		if _, err := r.ReadByte(); !errors.Is(err, io.EOF) {
			t.Fatalf("cancelled CONNECT peer: %v", err)
		}
		if err := shutdownAwait(t, done, "cancelled CONNECT"); !errors.Is(err, context.Canceled) {
			t.Fatalf("startup return: %v", err)
		}
		if err := shutdownAwait(t, c.disconnectResult, "startup cleanup"); err != nil {
			t.Fatal(err)
		}
		return
	}
	if err := writeOfflinePacket(peer, []byte{0x20, 2, 0, 0}); err != nil {
		t.Fatal(err)
	}
	publication := func() (string, string) {
		t.Helper()
		h, p, err := readOfflinePacket(r)
		if err != nil || h>>4 != 3 || len(p) < 2 {
			t.Fatalf("expected PUBLISH, header=%x error=%v", h, err)
		}
		n := int(binary.BigEndian.Uint16(p))
		if n > len(p)-2 {
			t.Fatalf("invalid PUBLISH topic length %d", n)
		}
		return string(p[2 : 2+n]), string(p[2+n:])
	}
	for _, want := range []string{"shutdown/state=ws_connecting", "shutdown/state=ws_connected", "shutdown/server/info", "shutdown/printer/info"} {
		topic, p := publication()
		if topic != want && topic+"="+p != want {
			t.Fatalf("mqtt bootstrap: got %s=%s, want %s", topic, p, want)
		}
	}
	if mode == "peer_close_while_active" {
		s.mu.Lock()
		conn := s.conn
		s.mu.Unlock()
		if err := conn.AbortTransport(); err != nil {
			t.Fatal(err)
		}
		shutdownAwait(t, c.stoppedHeld, "peer-close callback")
		releaseStopped()
	} else {
		s.mu.Lock()
		conn := s.conn
		s.mu.Unlock()
		if err := wire.JSON.Send(conn, map[string]any{"jsonrpc": "2.0", "method": "notify_shutdown_test", "params": []any{"sentinel"}}); err != nil {
			t.Fatal(err)
		}
		shutdownAwait(t, c.notificationHeld, "active notification callback after local write")
		if topic, p := publication(); topic != "shutdown/notifications/notify_shutdown_test" || p != `["sentinel"]` {
			t.Fatalf("unexpected notification %s=%s", topic, p)
		}
		cancel()
		shutdownAwait(t, c.stoppedHeld, "shutdown stopped callback")
		select {
		case interrupt := <-c.legacy:
			interrupt()
			// The selected legacy sequence must reach actual socket closure, not
			// an inference from competing goroutine timestamps or a sleep.
			if _, e := r.Peek(1); !errors.Is(e, io.EOF) {
				t.Fatalf("legacy cancellation did not reach peer EOF: %v", e)
			}
		default:
		}
		releaseStopped()
	}
	if err := shutdownAwait(t, c.stoppedResult, "stopped Publish return"); err != nil {
		t.Fatalf("shutdown stopped publication failed: %v", err)
	}
	if topic, p := publication(); topic != "shutdown/state" || p != "ws_stopped" {
		t.Fatalf("unexpected stopped publication %s=%s", topic, p)
	}
	releaseNotification()
	cancel()
	if h, p, err := readOfflinePacket(r); h != 0xe0 || len(p) != 0 || err != nil {
		t.Fatalf("expected final MQTT DISCONNECT: %x %x %v", h, p, err)
	}
	if _, err := r.ReadByte(); !errors.Is(err, io.EOF) {
		t.Fatalf("peer after DISCONNECT: %v", err)
	}
	if err := shutdownAwait(t, done, "App.Run exit"); err != nil {
		t.Fatal(err)
	}
	if err := shutdownAwait(t, c.disconnectResult, "MQTT Disconnect return"); err != nil {
		t.Fatal(err)
	}
	select {
	case e := <-log.unexpected:
		t.Fatal(e)
	default:
	}
	select {
	case e := <-c.publishFailure:
		t.Fatal(e)
	default:
	}
}

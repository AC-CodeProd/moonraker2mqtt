package network

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"testing"
	"time"
)

// The fake resolver succeeds at the handoff, after the caller has stopped.
func TestDialOwnedIPv4HandoffCancellation(t *testing.T) {
	for _, deadline := range []bool{false, true} {
		t.Run(map[bool]string{false: "cancel", true: "deadline"}[deadline], func(t *testing.T) {
			ctx, stop := context.WithCancel(context.Background())
			if deadline {
				stop()
				ctx, stop = context.WithTimeout(context.Background(), 50*time.Millisecond)
			}
			defer stop()
			dial := false
			lookup := func(ctx context.Context, _ string) (netip.Addr, error) {
				if deadline {
					<-ctx.Done()
				} else {
					stop()
				}
				return dnsAnswer, nil
			}
			_, err := DialOwnedIPv4(ctx, dnsHost+":1883", lookup, func(context.Context, netip.AddrPort) (net.Conn, error) {
				dial = true
				return nil, errors.New("unexpected TCP admission")
			})
			if dial || !errors.Is(err, ctx.Err()) {
				t.Fatalf("dial invoked=%v, got %v, want %v", dial, err, ctx.Err())
			}
		})
	}
}

//go:build tinygo && esp32s3

package esp32s3

import (
	"context"
	"moonraker2mqtt/internal/nativetcp"
	"moonraker2mqtt/platform/esp32s3/network"
	"net"
	"net/netip"
)

type radioDialStorage struct {
	radio *radioLink
	owner *nativetcp.PublicOwner
}

// newNativeDialOwner uses the application adapter and the selected lneto stack.
// The stock TinyGo netdev backend remains untouched for setup HTTP traffic.
func (n *radioLink) newNativeDialOwner() (nativetcp.Owner, error) {
	if !n.connected() || n.StackBerkeley == nil {
		return nil, network.ErrDown
	}
	owner, err := n.publicTCP.NewOwner()
	if err != nil {
		return nil, err
	}
	return &radioDialStorage{radio: n, owner: owner}, nil
}
func (d *radioDialStorage) DialContext(ctx context.Context, _, address string) (net.Conn, error) {
	return d.dial(ctx, address, func(_ context.Context, host string) (netip.Addr, error) {
		return d.radio.GetHostByName(host)
	})
}

func (d *radioDialStorage) DialStartupContext(ctx context.Context, _, address string) (net.Conn, error) {
	return d.dial(ctx, address, d.radio.mqttDNS.Lookup)
}

func (d *radioDialStorage) dial(ctx context.Context, address string, lookup func(context.Context, string) (netip.Addr, error)) (net.Conn, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !d.radio.connected() {
		return nil, network.ErrDown
	}
	return network.DialOwnedIPv4(ctx, address, lookup, d.owner.DialAddr)
}
func (d *radioDialStorage) Retire() error { return d.owner.Retire() }

package network

import "github.com/soypat/lneto/x/xnet"

// ConfigurePortalLink removes the default broadcast fallback for the isolated
// AP, which has no upstream gateway. The pinned stack deliberately skips its
// passive peer lookup for frames already marked broadcast. Use the AP's own
// MAC as the fallback so replies to learned peers are rewritten to the client;
// packets with an unknown destination are not broadcast. DHCP and ARP set
// their link destinations explicitly.
func ConfigurePortalLink(stack *xnet.StackAsync) {
	stack.SetGatewayHardwareAddr(stack.HardwareAddr())
}

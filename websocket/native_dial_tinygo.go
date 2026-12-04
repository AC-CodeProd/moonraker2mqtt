//go:build tinygo

package websocket

import "moonraker2mqtt/nativetcp"

func newNativeDialOwner() (nativeDialOwner, error) { return nativetcp.New() }

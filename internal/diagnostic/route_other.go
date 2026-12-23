//go:build !windows && !linux

package diagnostic

import (
	"context"
	"net/netip"
)

func probeHop(context.Context, netip.Addr, []byte, int, int) (hopReply, error) {
	return hopReply{}, ErrRouteUnsupported
}

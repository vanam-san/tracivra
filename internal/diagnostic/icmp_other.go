//go:build !windows && !linux && !darwin

package diagnostic

import (
	"context"
	"net/netip"
	"time"
)

func echo(context.Context, netip.Addr, []byte, int) (time.Duration, bool, error) {
	return 0, false, ErrICMPUnavailable
}

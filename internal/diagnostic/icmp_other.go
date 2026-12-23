//go:build !windows && !linux && !darwin

package diagnostic

import (
	"context"
	"fmt"
	"net/netip"
	"time"
)

func echo(context.Context, netip.Addr, []byte, int) (time.Duration, bool, error) {
	return 0, false, fmt.Errorf("ICMP is unavailable on this platform")
}

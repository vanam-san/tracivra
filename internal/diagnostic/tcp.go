package diagnostic

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"time"

	"tracivra/internal/target"
)

// TCPResult is a TCP connect time. It is never an ICMP measurement.
type TCPResult struct {
	Address string  `json:"address"`
	Port    int     `json:"port"`
	Status  string  `json:"status"`
	Millis  float64 `json:"connect_ms,omitempty"`
	Error   string  `json:"error,omitempty"`
}

func (r TCPResult) String() string {
	line := fmt.Sprintf("TCP connect to %s: %s", net.JoinHostPort(r.Address, strconv.Itoa(r.Port)), r.Status)
	if r.Status == "connected" {
		return line + fmt.Sprintf("\nTCP connect time: %.1f ms", r.Millis)
	}
	return line + "\n" + r.Error
}

func TCPConnect(ctx context.Context, t target.Target, port int, family, resolver string) (TCPResult, error) {
	if port < 1 || port > 65535 {
		return TCPResult{}, fmt.Errorf("port must be between 1 and 65535")
	}
	address, _, err := destination(ctx, t, family, resolver)
	if err != nil {
		return TCPResult{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	result := TCPResult{Address: address.String(), Port: port}
	started := time.Now()
	conn, err := new(net.Dialer).DialContext(ctx, "tcp", net.JoinHostPort(result.Address, strconv.Itoa(port)))
	if err != nil {
		result.Status, result.Error = networkStatus(err), err.Error()
		return result, nil
	}
	result.Status, result.Millis = "connected", millis(time.Since(started))
	return result, conn.Close()
}

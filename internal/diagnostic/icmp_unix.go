//go:build linux || darwin

package diagnostic

import (
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"net"
	"net/netip"
	"os"
	"time"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
	"golang.org/x/net/ipv6"
)

func echo(ctx context.Context, address netip.Addr, payload []byte, sequence int) (time.Duration, bool, error) {
	network, bind, protocol := "udp4", "0.0.0.0", 1
	var request, reply icmp.Type = ipv4.ICMPTypeEcho, ipv4.ICMPTypeEchoReply
	if address.Is6() {
		network, bind, protocol = "udp6", "::", 58
		request, reply = ipv6.ICMPTypeEchoRequest, ipv6.ICMPTypeEchoReply
	}
	conn, err := icmp.ListenPacket(network, bind)
	if err != nil {
		return 0, false, fmt.Errorf("ICMP socket unavailable; check OS ping permissions: %w", err)
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return 0, false, err
	}
	if _, err := rand.Read(payload); err != nil {
		return 0, false, err
	}
	packet, err := (&icmp.Message{Type: request, Body: &icmp.Echo{ID: os.Getpid() & 0xffff, Seq: sequence, Data: payload}}).Marshal(nil)
	if err != nil {
		return 0, false, err
	}
	started := time.Now()
	if _, err := conn.WriteTo(packet, &net.UDPAddr{IP: address.AsSlice(), Zone: address.Zone()}); err != nil {
		return 0, false, err
	}
	buffer := make([]byte, 2048)
	for {
		size, peer, err := conn.ReadFrom(buffer)
		if err != nil {
			if ctx.Err() == context.Canceled {
				return 0, true, ctx.Err()
			}
			if e, ok := err.(net.Error); ok && e.Timeout() || ctx.Err() == context.DeadlineExceeded {
				return 0, true, errEchoTimeout
			}
			return 0, true, err
		}
		from, ok := peer.(*net.UDPAddr)
		if !ok || !from.IP.Equal(net.IP(address.AsSlice())) {
			continue
		}
		message, err := icmp.ParseMessage(protocol, buffer[:size])
		if err == nil && message.Type == reply {
			if body, ok := message.Body.(*icmp.Echo); ok && body.Seq == sequence && bytes.Equal(body.Data, payload) {
				return time.Since(started), true, nil
			}
		}
	}
}

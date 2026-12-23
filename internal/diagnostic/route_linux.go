package diagnostic

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"net/netip"
	"time"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
	"golang.org/x/net/ipv6"
	"golang.org/x/sys/unix"
)

// probeHop uses an unprivileged ICMP datagram socket. Linux reports expired
// probes on the socket's error queue, so no raw socket is needed.
func probeHop(ctx context.Context, address netip.Addr, payload []byte, ttl, sequence int) (hopReply, error) {
	family, protocol := unix.AF_INET, unix.IPPROTO_ICMP
	var request, answer icmp.Type = ipv4.ICMPTypeEcho, ipv4.ICMPTypeEchoReply
	if address.Is6() {
		family, protocol = unix.AF_INET6, unix.IPPROTO_ICMPV6
		request, answer = ipv6.ICMPTypeEchoRequest, ipv6.ICMPTypeEchoReply
	}
	fd, err := unix.Socket(family, unix.SOCK_DGRAM|unix.SOCK_CLOEXEC|unix.SOCK_NONBLOCK, protocol)
	if err != nil {
		return hopReply{}, fmt.Errorf("ICMP socket unavailable; check OS ping permissions: %w", err)
	}
	defer unix.Close(fd)
	var to unix.Sockaddr
	if address.Is4() {
		if err = unix.SetsockoptInt(fd, unix.IPPROTO_IP, unix.IP_RECVERR, 1); err == nil {
			err = unix.SetsockoptInt(fd, unix.IPPROTO_IP, unix.IP_TTL, ttl)
		}
		to = &unix.SockaddrInet4{Addr: address.As4()}
	} else {
		if err = unix.SetsockoptInt(fd, unix.IPPROTO_IPV6, unix.IPV6_RECVERR, 1); err == nil {
			err = unix.SetsockoptInt(fd, unix.IPPROTO_IPV6, unix.IPV6_UNICAST_HOPS, ttl)
		}
		destination := &unix.SockaddrInet6{Addr: address.As16()}
		if zone := address.Zone(); zone != "" {
			if iface, lookupErr := net.InterfaceByName(zone); lookupErr == nil {
				destination.ZoneId = uint32(iface.Index)
			}
		}
		to = destination
	}
	if err != nil {
		return hopReply{}, fmt.Errorf("set probe hop limit: %w", err)
	}
	packet, err := (&icmp.Message{Type: request, Body: &icmp.Echo{Seq: sequence & 0xffff, Data: payload}}).Marshal(nil)
	if err != nil {
		return hopReply{}, err
	}
	started := time.Now()
	if err := unix.Sendto(fd, packet, 0, to); err != nil {
		return hopReply{}, fmt.Errorf("send route probe: %w", err)
	}
	deadline, _ := ctx.Deadline()
	buffer, control := make([]byte, 1500), make([]byte, 512)
	for {
		remaining := time.Until(deadline)
		if ctx.Err() != nil || remaining <= 0 {
			return hopReply{}, errEchoTimeout
		}
		// Wake regularly so cancellation is noticed.
		wait := min(remaining, 100*time.Millisecond)
		poll := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
		if _, err := unix.Poll(poll, int(wait/time.Millisecond)+1); err != nil && err != unix.EINTR {
			return hopReply{}, err
		}
		if poll[0].Revents&unix.POLLERR != 0 {
			_, size, _, _, err := unix.Recvmsg(fd, buffer, control, unix.MSG_ERRQUEUE)
			if err != nil {
				continue
			}
			if hop, ok := parseHopError(control[:size]); ok {
				return hopReply{address: hop, rtt: time.Since(started), reached: hop == address.WithZone("")}, nil
			}
			continue
		}
		if poll[0].Revents&unix.POLLIN != 0 {
			size, _, err := unix.Recvfrom(fd, buffer, 0)
			if err != nil {
				continue
			}
			number := 1
			if address.Is6() {
				number = 58
			}
			message, err := icmp.ParseMessage(number, buffer[:size])
			if err != nil || message.Type != answer {
				continue
			}
			if echo, ok := message.Body.(*icmp.Echo); ok && echo.Seq == sequence&0xffff && bytes.Equal(echo.Data, payload) {
				return hopReply{address: address, rtt: time.Since(started), reached: true}, nil
			}
		}
	}
}

// parseHopError reads sock_extended_err and the sockaddr of the router after it.
func parseHopError(control []byte) (netip.Addr, bool) {
	messages, err := unix.ParseSocketControlMessage(control)
	if err != nil {
		return netip.Addr{}, false
	}
	for _, message := range messages {
		data := message.Data
		if len(data) < 24 || (data[4] != unix.SO_EE_ORIGIN_ICMP && data[4] != unix.SO_EE_ORIGIN_ICMP6) {
			continue
		}
		switch binary.NativeEndian.Uint16(data[16:]) {
		case unix.AF_INET:
			return netip.AddrFrom4([4]byte(data[20:24])), true
		case unix.AF_INET6:
			if len(data) >= 40 {
				return netip.AddrFrom16([16]byte(data[24:40])), true
			}
		}
	}
	return netip.Addr{}, false
}

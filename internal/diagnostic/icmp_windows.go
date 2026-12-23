package diagnostic

import (
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"net/netip"
	"runtime"
	"strconv"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var ipHelper = windows.NewLazySystemDLL("iphlpapi.dll")
var icmpCreate = ipHelper.NewProc("IcmpCreateFile")
var icmp6Create = ipHelper.NewProc("Icmp6CreateFile")
var icmpSend = ipHelper.NewProc("IcmpSendEcho")
var icmp6Send = ipHelper.NewProc("Icmp6SendEcho2")
var icmpClose = ipHelper.NewProc("IcmpCloseHandle")

// ipOptions mirrors IP_OPTION_INFORMATION.
type ipOptions struct {
	ttl, tos, flags, size uint8
	data                  *byte
}

const (
	statusTTLExpired    = 11013
	statusTTLReassembly = 11014
)

type echoReply struct {
	address netip.Addr
	status  uint32
	rtt     time.Duration
}

func echo(ctx context.Context, address netip.Addr, payload []byte, _ int) (time.Duration, bool, error) {
	reply, sent, err := sendEcho(ctx, address, payload, 128)
	if err == nil && reply.status != 0 {
		err = fmt.Errorf("ICMP status %d", reply.status)
	}
	return reply.rtt, sent, err
}

func probeHop(ctx context.Context, address netip.Addr, payload []byte, ttl, _ int) (hopReply, error) {
	started := time.Now()
	reply, _, err := sendEcho(ctx, address, payload, uint8(ttl))
	elapsed := time.Since(started)
	if err != nil {
		return hopReply{}, err
	}
	if reply.rtt == 0 {
		// Windows reports whole milliseconds; use the call time for faster hops.
		reply.rtt = min(elapsed, time.Millisecond)
	}
	switch reply.status {
	case 0:
		return hopReply{address: reply.address, rtt: reply.rtt, reached: true}, nil
	case statusTTLExpired, statusTTLReassembly:
		return hopReply{address: reply.address, rtt: reply.rtt}, nil
	}
	// Other states, such as unreachable, come from a router that did answer.
	return hopReply{address: reply.address, rtt: reply.rtt}, nil
}

func sendEcho(ctx context.Context, address netip.Addr, payload []byte, ttl uint8) (echoReply, bool, error) {
	options := ipOptions{ttl: ttl}
	deadline, _ := ctx.Deadline()
	remaining := time.Until(deadline)
	if remaining <= 0 || ctx.Err() != nil {
		return echoReply{}, false, errEchoTimeout
	}
	timeout := uintptr((remaining + time.Millisecond - 1) / time.Millisecond)
	open := icmpCreate
	if address.Is6() {
		open = icmp6Create
	}
	handle, _, err := open.Call()
	if handle == 0 || handle == uintptr(windows.InvalidHandle) {
		return echoReply{}, false, fmt.Errorf("open Windows ICMP handle: %w", err)
	}
	defer icmpClose.Call(handle)
	buffer := make([]byte, len(payload)+128)
	var replies uintptr
	statusOffset := 4
	if address.Is4() {
		ip := address.As4()
		replies, _, err = icmpSend.Call(handle, uintptr(binary.LittleEndian.Uint32(ip[:])), uintptr(unsafe.Pointer(&payload[0])), uintptr(len(payload)),
			uintptr(unsafe.Pointer(&options)), uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)), timeout)
	} else {
		source := windows.RawSockaddrInet6{Family: windows.AF_INET6}
		destination := windows.RawSockaddrInet6{Family: windows.AF_INET6, Addr: address.As16()}
		if zone := address.Zone(); zone != "" {
			index, parseErr := strconv.ParseUint(zone, 10, 32)
			if parseErr != nil {
				iface, lookupErr := net.InterfaceByName(zone)
				if lookupErr != nil {
					return echoReply{}, false, lookupErr
				}
				index = uint64(iface.Index)
			}
			destination.Scope_id = uint32(index)
		}
		// IPV6_ADDRESS_EX precedes Status and RoundTripTime in the reply buffer.
		statusOffset = 28
		replies, _, err = icmp6Send.Call(handle, 0, 0, 0, uintptr(unsafe.Pointer(&source)), uintptr(unsafe.Pointer(&destination)),
			uintptr(unsafe.Pointer(&payload[0])), uintptr(len(payload)), uintptr(unsafe.Pointer(&options)), uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)), timeout)
		runtime.KeepAlive(source)
		runtime.KeepAlive(destination)
	}
	runtime.KeepAlive(payload)
	runtime.KeepAlive(&options)
	if ctx.Err() == context.Canceled {
		return echoReply{}, true, ctx.Err()
	}
	if replies == 0 {
		if err == windows.Errno(11010) {
			return echoReply{}, true, errEchoTimeout
		}
		if err == windows.ERROR_ACCESS_DENIED || err == windows.ERROR_INVALID_PARAMETER {
			return echoReply{}, false, fmt.Errorf("Windows ICMP unavailable: %w", err)
		}
		return echoReply{}, true, fmt.Errorf("Windows ICMP: %w", err)
	}
	reply := echoReply{
		status: binary.LittleEndian.Uint32(buffer[statusOffset:]),
		rtt:    time.Duration(binary.LittleEndian.Uint32(buffer[statusOffset+4:])) * time.Millisecond,
	}
	if address.Is4() {
		reply.address = netip.AddrFrom4([4]byte(buffer[:4]))
	} else {
		reply.address = netip.AddrFrom16([16]byte(buffer[6:22]))
	}
	return reply, true, nil
}

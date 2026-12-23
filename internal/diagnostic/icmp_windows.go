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

func echo(ctx context.Context, address netip.Addr, payload []byte, _ int) (time.Duration, bool, error) {
	deadline, _ := ctx.Deadline()
	remaining := time.Until(deadline)
	if remaining <= 0 || ctx.Err() != nil {
		return 0, false, errEchoTimeout
	}
	timeout := uintptr((remaining + time.Millisecond - 1) / time.Millisecond)
	open := icmpCreate
	if address.Is6() {
		open = icmp6Create
	}
	handle, _, err := open.Call()
	if handle == 0 || handle == uintptr(windows.InvalidHandle) {
		return 0, false, fmt.Errorf("open Windows ICMP handle: %w", err)
	}
	defer icmpClose.Call(handle)
	buffer := make([]byte, len(payload)+128)
	var replies uintptr
	statusOffset := 4
	if address.Is4() {
		ip := address.As4()
		replies, _, err = icmpSend.Call(handle, uintptr(binary.LittleEndian.Uint32(ip[:])), uintptr(unsafe.Pointer(&payload[0])), uintptr(len(payload)),
			0, uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)), timeout)
	} else {
		source := windows.RawSockaddrInet6{Family: windows.AF_INET6}
		destination := windows.RawSockaddrInet6{Family: windows.AF_INET6, Addr: address.As16()}
		if zone := address.Zone(); zone != "" {
			index, parseErr := strconv.ParseUint(zone, 10, 32)
			if parseErr != nil {
				iface, lookupErr := net.InterfaceByName(zone)
				if lookupErr != nil {
					return 0, false, lookupErr
				}
				index = uint64(iface.Index)
			}
			destination.Scope_id = uint32(index)
		}
		// IPV6_ADDRESS_EX precedes Status and RoundTripTime in the reply buffer.
		statusOffset = 28
		replies, _, err = icmp6Send.Call(handle, 0, 0, 0, uintptr(unsafe.Pointer(&source)), uintptr(unsafe.Pointer(&destination)),
			uintptr(unsafe.Pointer(&payload[0])), uintptr(len(payload)), 0, uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)), timeout)
		runtime.KeepAlive(source)
		runtime.KeepAlive(destination)
	}
	runtime.KeepAlive(payload)
	if ctx.Err() == context.Canceled {
		return 0, true, ctx.Err()
	}
	if replies == 0 {
		if err == windows.Errno(11010) {
			return 0, true, errEchoTimeout
		}
		if err == windows.ERROR_ACCESS_DENIED || err == windows.ERROR_INVALID_PARAMETER {
			return 0, false, fmt.Errorf("Windows ICMP unavailable: %w", err)
		}
		return 0, true, fmt.Errorf("Windows ICMP: %w", err)
	}
	if status := binary.LittleEndian.Uint32(buffer[statusOffset:]); status != 0 {
		return 0, true, fmt.Errorf("ICMP status %d", status)
	}
	rtt := binary.LittleEndian.Uint32(buffer[statusOffset+4:])
	return time.Duration(rtt) * time.Millisecond, true, nil
}

package target

import (
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/net/idna"
)

type Target struct {
	Display string
	Name    string
	IP      netip.Addr
}

func Parse(input string) (Target, error) {
	if strings.ContainsFunc(input, unicode.IsControl) {
		return Target{}, fmt.Errorf("target contains a control character")
	}
	host := strings.TrimSpace(input)
	if strings.Contains(host, "://") {
		address, err := url.Parse(host)
		if err != nil || address.Hostname() == "" || address.User != nil {
			return Target{}, fmt.Errorf("enter a URL with a valid hostname and no credentials")
		}
		if port := address.Port(); strings.HasSuffix(address.Host, ":") || (port != "" && !validPort(port)) {
			return Target{}, fmt.Errorf("target port must be between 1 and 65535")
		}
		host = address.Hostname()
		if strings.HasPrefix(address.Host, "[") && !isIPv6(host) {
			return Target{}, fmt.Errorf("brackets require an IPv6 address")
		}
	} else if name, port, err := net.SplitHostPort(host); err == nil {
		if !validPort(port) {
			return Target{}, fmt.Errorf("target port must be between 1 and 65535")
		}
		host = name
		if strings.HasPrefix(strings.TrimSpace(input), "[") && !isIPv6(host) {
			return Target{}, fmt.Errorf("brackets require an IPv6 address")
		}
	} else if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		host = host[1 : len(host)-1]
		if !isIPv6(host) {
			return Target{}, fmt.Errorf("brackets require an IPv6 address")
		}
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		return Target{Display: host, IP: ip}, nil
	}
	name, err := idna.Lookup.ToASCII(host)
	name = strings.ToLower(strings.TrimSuffix(name, "."))
	if err != nil || len(name) == 0 || len(name) > 253 {
		return Target{}, fmt.Errorf("enter a valid hostname or IP address")
	}
	if strings.Contains(name, ".") && !strings.ContainsFunc(name, func(r rune) bool {
		return r != '.' && (r < '0' || r > '9')
	}) {
		return Target{}, fmt.Errorf("invalid IPv4 address")
	}
	for _, label := range strings.Split(name, ".") {
		if len(label) == 0 || len(label) > 63 || strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") ||
			strings.ContainsFunc(label, func(r rune) bool {
				return (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-'
			}) {
			return Target{}, fmt.Errorf("hostname contains an invalid DNS label")
		}
	}
	return Target{Display: host, Name: name}, nil
}

func validPort(port string) bool {
	value, err := strconv.ParseUint(port, 10, 16)
	return err == nil && value != 0
}

func isIPv6(host string) bool {
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.Is6()
}

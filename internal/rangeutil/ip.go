package rangeutil

import (
	"fmt"
	"net"
	"strings"
)

// IPRange holds parsed IPv4 bounds (inclusive).
type IPRange struct {
	Start net.IP
	End   net.IP
	CIDR  *net.IPNet
}

// ParseIPRange accepts CIDR (192.168.1.0/24) or range (192.168.1.1-192.168.1.254).
func ParseIPRange(s string) (*IPRange, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, fmt.Errorf("empty IP range")
	}

	if strings.Contains(s, "/") {
		_, ipNet, err := net.ParseCIDR(s)
		if err != nil {
			return nil, fmt.Errorf("invalid CIDR %q: %w", s, err)
		}
		start := ipNet.IP.To4()
		if start == nil {
			return nil, fmt.Errorf("only IPv4 CIDR is supported")
		}
		end := lastIP(ipNet)
		return &IPRange{Start: start, End: end, CIDR: ipNet}, nil
	}

	if strings.Contains(s, "-") {
		parts := strings.SplitN(s, "-", 2)
		start := net.ParseIP(strings.TrimSpace(parts[0])).To4()
		end := net.ParseIP(strings.TrimSpace(parts[1])).To4()
		if start == nil || end == nil {
			return nil, fmt.Errorf("invalid IP range %q", s)
		}
		if compareIP(start, end) > 0 {
			return nil, fmt.Errorf("start IP must be <= end IP")
		}
		return &IPRange{Start: start, End: end}, nil
	}

	ip := net.ParseIP(s).To4()
	if ip == nil {
		return nil, fmt.Errorf("invalid IP %q", s)
	}
	return &IPRange{Start: ip, End: ip}, nil
}

func lastIP(n *net.IPNet) net.IP {
	ip := make(net.IP, len(n.IP))
	copy(ip, n.IP)
	for i := range ip {
		ip[i] |= ^n.Mask[i]
	}
	return ip.To4()
}

func compareIP(a, b net.IP) int {
	for i := 0; i < 4; i++ {
		if a[i] < b[i] {
			return -1
		}
		if a[i] > b[i] {
			return 1
		}
	}
	return 0
}

// Contains reports whether ip is inside the range.
func (r *IPRange) Contains(ip net.IP) bool {
	ip = ip.To4()
	if ip == nil {
		return false
	}
	if r.CIDR != nil {
		return r.CIDR.Contains(ip)
	}
	return compareIP(ip, r.Start) >= 0 && compareIP(ip, r.End) <= 0
}

// Each yields every IPv4 in the range (use with care on large ranges).
func (r *IPRange) Each(fn func(net.IP) bool) {
	ip := make(net.IP, 4)
	copy(ip, r.Start)
	for {
		if !fn(ip) {
			return
		}
		if ip.Equal(r.End) {
			return
		}
		incIP(ip)
	}
}

func incIP(ip net.IP) {
	for i := 3; i >= 0; i-- {
		ip[i]++
		if ip[i] != 0 {
			return
		}
	}
}

// Count returns approximate host count.
func (r *IPRange) Count() int {
	n := 0
	r.Each(func(net.IP) bool {
		n++
		return true
	})
	return n
}

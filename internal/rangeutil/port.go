package rangeutil

import (
	"fmt"
	"strconv"
	"strings"
)

// PortRange is a set of allowed ports.
type PortRange struct {
	ports map[int]struct{}
	all   bool
	min   int
	max   int
}

// ParsePortRange accepts "80", "80,443", "1-1024", "5000-5010", or "*" / "all".
func ParsePortRange(s string) (*PortRange, error) {
	s = strings.TrimSpace(s)
	if s == "" || s == "*" || strings.EqualFold(s, "all") {
		return &PortRange{all: true, min: 1, max: 65535}, nil
	}

	pr := &PortRange{ports: make(map[int]struct{})}
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if strings.Contains(part, "-") {
			bounds := strings.SplitN(part, "-", 2)
			lo, err1 := strconv.Atoi(strings.TrimSpace(bounds[0]))
			hi, err2 := strconv.Atoi(strings.TrimSpace(bounds[1]))
			if err1 != nil || err2 != nil || lo < 1 || hi > 65535 || lo > hi {
				return nil, fmt.Errorf("invalid port range %q", part)
			}
			for p := lo; p <= hi; p++ {
				pr.ports[p] = struct{}{}
			}
			continue
		}
		p, err := strconv.Atoi(part)
		if err != nil || p < 1 || p > 65535 {
			return nil, fmt.Errorf("invalid port %q", part)
		}
		pr.ports[p] = struct{}{}
	}
	if len(pr.ports) == 0 {
		return nil, fmt.Errorf("empty port range")
	}
	return pr, nil
}

// Contains reports whether port is allowed.
func (pr *PortRange) Contains(port int) bool {
	if pr.all {
		return port >= 1 && port <= 65535
	}
	_, ok := pr.ports[port]
	return ok
}

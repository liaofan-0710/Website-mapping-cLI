package output

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/liuchao/website-mapping-cli/internal/mdns"
)

// FormatText writes human-readable output matching the task example style.
func FormatText(w io.Writer, res *mdns.ScanResult) error {
	if _, err := fmt.Fprintln(w, "services:"); err != nil {
		return err
	}

	services := append([]mdns.ServiceRecord(nil), res.Services...)
	sort.Slice(services, func(i, j int) bool {
		if services[i].Port != services[j].Port {
			return services[i].Port < services[j].Port
		}
		return services[i].ServiceName < services[j].ServiceName
	})

	for _, s := range services {
		proto := s.Proto
		if proto == "" {
			proto = "tcp"
		}
		svcLabel := s.ServiceName
		if svcLabel == "" {
			svcLabel = serviceLabelFromType(s.ServiceType)
		}
		if _, err := fmt.Fprintf(w, "%d/%s %s:\n", s.Port, proto, svcLabel); err != nil {
			return err
		}
		name := s.Instance
		if name == "" {
			name = s.Hostname
		}
		if _, err := fmt.Fprintf(w, "Name=%s\n", name); err != nil {
			return err
		}
		if s.IPv4 != nil {
			if _, err := fmt.Fprintf(w, "IPv4=%s\n", s.IPv4); err != nil {
				return err
			}
		}
		if s.IPv6 != nil {
			if _, err := fmt.Fprintf(w, "IPv6=%s\n", s.IPv6); err != nil {
				return err
			}
		}
		if s.Hostname != "" {
			if _, err := fmt.Fprintf(w, "Hostname=%s\n", s.Hostname); err != nil {
				return err
			}
		}
		if s.TTL > 0 {
			if _, err := fmt.Fprintf(w, "TTL=%d\n", s.TTL); err != nil {
				return err
			}
		}
		keys := sortedKeys(s.TXT)
		for _, k := range keys {
			v := s.TXT[k]
			if _, err := fmt.Fprintf(w, "%s=%s\n", k, v); err != nil {
				return err
			}
		}
		if _, err := fmt.Fprintln(w); err != nil {
			return err
		}
	}

	if _, err := fmt.Fprintln(w, "answers:"); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(w, "PTR:"); err != nil {
		return err
	}
	ptrs := append([]string(nil), res.PTRs...)
	sort.Strings(ptrs)
	seen := make(map[string]struct{})
	for _, p := range ptrs {
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		if _, err := fmt.Fprintln(w, p); err != nil {
			return err
		}
	}
	for _, s := range services {
		st := s.ServiceType
		if !strings.HasPrefix(st, "_") {
			continue
		}
		if _, ok := seen[st]; ok {
			continue
		}
		seen[st] = struct{}{}
		if _, err := fmt.Fprintln(w, st); err != nil {
			return err
		}
	}
	return nil
}

func serviceLabelFromType(t string) string {
	t = strings.TrimSuffix(t, ".local")
	parts := strings.Split(strings.Trim(t, "."), ".")
	if len(parts) > 0 {
		return strings.TrimPrefix(parts[0], "_")
	}
	return "unknown"
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

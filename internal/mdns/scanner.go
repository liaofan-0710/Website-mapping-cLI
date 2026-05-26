package mdns

import (
	"context"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/miekg/dns"
	"github.com/liuchao/website-mapping-cli/internal/rangeutil"
)

// Options configures an mDNS scan.
type Options struct {
	IPRange    *rangeutil.IPRange
	PortRange  *rangeutil.PortRange
	Iface      string
	Timeout    time.Duration
	Concurrency int
	ExtraTypes []string
}

// Scanner discovers mDNS services within IP/port constraints.
type Scanner struct {
	client *Client
	opts   Options
}

// NewScanner creates a scanner with the given options.
func NewScanner(opts Options) (*Scanner, error) {
	if opts.Timeout == 0 {
		opts.Timeout = 4 * time.Second
	}
	if opts.Concurrency == 0 {
		opts.Concurrency = 32
	}
	client, err := NewClient(opts.Iface)
	if err != nil {
		return nil, err
	}
	client.Timeout = opts.Timeout
	return &Scanner{client: client, opts: opts}, nil
}

func (s *Scanner) Close() error {
	return s.client.Close()
}

// Run executes multicast browse plus unicast per-IP probing.
func (s *Scanner) Run(ctx context.Context) (*ScanResult, error) {
	result := &ScanResult{}
	var mu sync.Mutex
	add := func(rec *ServiceRecord) {
		if rec == nil || rec.Port == 0 {
			return
		}
		if !s.opts.PortRange.Contains(rec.Port) {
			return
		}
		hasIP := false
		if rec.IPv4 != nil && s.opts.IPRange.Contains(rec.IPv4) {
			hasIP = true
		}
		if !hasIP && rec.IPv6 != nil {
			// link-local IPv6 still useful for banner output
			hasIP = rec.IPv6.IsLinkLocalUnicast() || s.opts.IPRange.Contains(rec.IPv6)
		}
		if !hasIP {
			return
		}
		key := s.client.dedupeKey(*rec)
		if !s.client.markSeen(key) {
			return
		}
		mu.Lock()
		result.Services = append(result.Services, *rec)
		mu.Unlock()
	}

	serviceTypes, err := s.discoverServiceTypes(ctx, multicastAddr())
	if err != nil {
		serviceTypes = defaultServiceTypes()
	}
	serviceTypes = append(serviceTypes, s.opts.ExtraTypes...)
	serviceTypes = uniqueStrings(serviceTypes)

	var ptrMu sync.Mutex
	ptrSet := make(map[string]struct{})

	for _, st := range serviceTypes {
		select {
		case <-ctx.Done():
			return result, ctx.Err()
		default:
		}
		instances, _ := s.enumerateInstances(st, multicastAddr())
		for _, inst := range instances {
			ptrMu.Lock()
			ptrSet[st] = struct{}{}
			ptrMu.Unlock()
			rec, err := s.client.ResolveInstance(inst, st, multicastAddr())
			if err == nil {
				add(rec)
			}
		}
	}

	// Unicast mDNS to each IP in range (limited hosts for /24 and smaller batches)
	s.unicastSweep(ctx, serviceTypes, add)

	for p := range ptrSet {
		result.PTRs = append(result.PTRs, p)
	}
	return result, nil
}

func (s *Scanner) discoverServiceTypes(ctx context.Context, dest *net.UDPAddr) ([]string, error) {
	name := "_services._dns-sd._udp.local."
	rrs, err := s.client.QueryPTR(name, dest)
	if err != nil {
		return nil, err
	}
	var types []string
	for _, rr := range rrs {
		if ptr, ok := rr.(*dns.PTR); ok {
			t := strings.TrimSuffix(ptr.Ptr, ".")
			if strings.HasSuffix(t, ".local") {
				types = append(types, t)
			}
		}
	}
	return types, nil
}

func (s *Scanner) enumerateInstances(serviceType string, dest *net.UDPAddr) ([]string, error) {
	if !strings.HasSuffix(serviceType, ".") {
		serviceType += "."
	}
	rrs, err := s.client.QueryPTR(serviceType, dest)
	if err != nil {
		return nil, err
	}
	var instances []string
	for _, rr := range rrs {
		if ptr, ok := rr.(*dns.PTR); ok {
			instances = append(instances, strings.TrimSuffix(ptr.Ptr, "."))
		}
	}
	return instances, nil
}

func (s *Scanner) unicastSweep(ctx context.Context, types []string, add func(*ServiceRecord)) {
	sem := make(chan struct{}, s.opts.Concurrency)
	var wg sync.WaitGroup

	s.opts.IPRange.Each(func(ip net.IP) bool {
		select {
		case <-ctx.Done():
			return false
		default:
		}
		dest := unicastAddr(ip)
		wg.Add(1)
		sem <- struct{}{}
		go func(ip net.IP, dest *net.UDPAddr) {
			defer wg.Done()
			defer func() { <-sem }()
			for _, st := range types {
				instances, err := s.enumerateInstances(st, dest)
				if err != nil {
					continue
				}
				for _, inst := range instances {
					rec, err := s.client.ResolveInstance(inst, st, dest)
					if err != nil {
						continue
					}
					if rec.IPv4 == nil {
						rec.IPv4 = ip
					}
					add(rec)
				}
			}
		}(ip, dest)
		return true
	})
	wg.Wait()
}

func defaultServiceTypes() []string {
	return []string{
		"_workstation._tcp.local",
		"_http._tcp.local",
		"_https._tcp.local",
		"_smb._tcp.local",
		"_device-info._tcp.local",
		"_afpovertcp._tcp.local",
		"_qdiscover._tcp.local",
		"_ftp._tcp.local",
		"_ssh._tcp.local",
		"_printer._tcp.local",
		"_ipp._tcp.local",
		"_airplay._tcp.local",
		"_raop._tcp.local",
		"_hap._tcp.local",
		"_googlecast._tcp.local",
		"_companion-link._tcp.local",
		"_homekit._tcp.local",
	}
}

func uniqueStrings(in []string) []string {
	seen := make(map[string]struct{})
	var out []string
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if !strings.HasSuffix(s, ".local") {
			if strings.HasSuffix(s, ".") {
				s = strings.TrimSuffix(s, ".") + ".local"
			} else {
				s += ".local"
			}
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

// ListenPassive collects multicast responses for a duration (supplement).
func (s *Scanner) ListenPassive(ctx context.Context, d time.Duration) error {
	deadline := time.Now().Add(d)
	buf := make([]byte, 9000)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		_ = s.client.UDP.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
		n, _, err := s.client.UDP.ReadFromUDP(buf)
		if err != nil {
			continue
		}
		msg := new(dns.Msg)
		if err := msg.Unpack(buf[:n]); err != nil {
			continue
		}
		_ = msg // passive parsing could extend discovery
	}
	return nil
}

// ValidateNetwork warns if range is huge.
func ValidateNetwork(ipr *rangeutil.IPRange) error {
	if c := ipr.Count(); c > 4096 {
		return fmt.Errorf("IP range contains %d hosts; consider a smaller range for unicast sweep", c)
	}
	return nil
}

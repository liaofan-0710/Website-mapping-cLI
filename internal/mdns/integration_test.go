package mdns

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/liuchao/website-mapping-cli/internal/rangeutil"
)

// TestIntegration_MDNSMulticast probes the local link for mDNS (skipped without network).
func TestIntegration_MDNSMulticast(t *testing.T) {
	if testing.Short() {
		t.Skip("short mode")
	}

	ipr, err := localSubnetRange()
	if err != nil {
		t.Skipf("no local subnet: %v", err)
	}
	pr, _ := rangeutil.ParsePortRange("*")

	sc, err := NewScanner(Options{
		IPRange:     ipr,
		PortRange:   pr,
		Timeout:     3 * time.Second,
		Concurrency: 16,
	})
	if err != nil {
		t.Skipf("client init: %v", err)
	}
	defer sc.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()

	result, err := sc.Run(ctx)
	if err != nil && ctx.Err() != nil {
		t.Fatalf("scan: %v", err)
	}

	t.Logf("discovered %d service(s)", len(result.Services))
	for i, s := range result.Services {
		if i >= 5 {
			t.Logf("... and %d more", len(result.Services)-5)
			break
		}
		ip := ""
		if s.IPv4 != nil {
			ip = s.IPv4.String()
		}
		t.Logf("  %d/%s %s ip=%s host=%s txt_keys=%d", s.Port, s.Proto, s.ServiceName, ip, s.Hostname, len(s.TXT))
	}
	// no hard assert on count: LAN may have zero mDNS devices
}

func localSubnetRange() (*rangeutil.IPRange, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok || ipNet.IP.To4() == nil {
				continue
			}
			ones, _ := ipNet.Mask.Size()
			if ones >= 16 && ones <= 24 {
				return rangeutil.ParseIPRange(ipNet.String())
			}
		}
	}
	return rangeutil.ParseIPRange("127.0.0.1/32")
}

func TestResolveInstance_KeyDedupe(t *testing.T) {
	c := &Client{Seen: make(map[string]struct{})}
	rec := ServiceRecord{IPv4: net.ParseIP("1.2.3.4"), Port: 80, ServiceType: "_http._tcp.local"}
	if !c.markSeen(c.dedupeKey(rec)) {
		t.Fatal("first should be new")
	}
	if c.markSeen(c.dedupeKey(rec)) {
		t.Fatal("duplicate should be rejected")
	}
}

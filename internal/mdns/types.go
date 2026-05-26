package mdns

import "net"

// ServiceRecord is a resolved mDNS service instance with deep metadata.
type ServiceRecord struct {
	ServiceType string // e.g. _http._tcp.local
	Port        int
	Proto       string // tcp / udp
	ServiceName string // short name from SRV/PTR, e.g. workstation
	Instance    string // display name
	IPv4        net.IP
	IPv6        net.IP
	Hostname    string
	TTL         uint32
	TXT         map[string]string
	HostTarget  string
}

// ScanResult aggregates discovered assets.
type ScanResult struct {
	Services []ServiceRecord
	PTRs     []string
}

package mdns

import (
	"context"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/miekg/dns"
	"golang.org/x/net/ipv4"
)

const (
	mdnsPort     = "5353"
	mdnsGroup    = "224.0.0.251"
	mdnsDomain   = "local."
	defaultIface = ""
)

// Client performs multicast and unicast mDNS queries.
type Client struct {
	Conn     *dns.Conn
	UDP      *net.UDPConn
	Iface    *net.Interface
	Timeout  time.Duration
	Seen     map[string]struct{}
	seenMu   sync.Mutex
}

// NewClient binds a UDP socket for mDNS on the given interface (empty = default).
func NewClient(ifaceName string) (*Client, error) {
	iface, err := resolveInterface(ifaceName)
	if err != nil {
		return nil, err
	}

	lc := net.ListenConfig{}
	var listenAddr string
	if iface != nil {
		addrs, _ := iface.Addrs()
		for _, a := range addrs {
			if ipNet, ok := a.(*net.IPNet); ok && ipNet.IP.To4() != nil {
				listenAddr = ipNet.IP.String() + ":0"
				break
			}
		}
	}
	if listenAddr == "" {
		listenAddr = "0.0.0.0:0"
	}

	pc, err := lc.ListenPacket(context.Background(), "udp4", listenAddr)
	if err != nil {
		return nil, fmt.Errorf("listen udp: %w", err)
	}
	udp := pc.(*net.UDPConn)

	if iface != nil {
		_ = joinMulticast(udp, iface)
	}

	return &Client{
		UDP:     udp,
		Iface:   iface,
		Timeout: 3 * time.Second,
		Seen:    make(map[string]struct{}),
	}, nil
}

func resolveInterface(name string) (*net.Interface, error) {
	if name == "" {
		ifaces, err := net.Interfaces()
		if err != nil {
			return nil, err
		}
		for _, iface := range ifaces {
			if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
				continue
			}
			if iface.Flags&net.FlagMulticast != 0 {
				return &iface, nil
			}
		}
		return nil, nil
	}
	return net.InterfaceByName(name)
}

func joinMulticast(conn *net.UDPConn, iface *net.Interface) error {
	if iface == nil {
		return nil
	}
	p := ipv4.NewPacketConn(conn)
	group := net.ParseIP(mdnsGroup)
	if group == nil {
		return fmt.Errorf("invalid multicast group")
	}
	return p.JoinGroup(iface, &net.UDPAddr{IP: group})
}

func (c *Client) Close() error {
	if c.UDP != nil {
		return c.UDP.Close()
	}
	return nil
}

func (c *Client) exchange(msg *dns.Msg, dest *net.UDPAddr) (*dns.Msg, error) {
	replies, err := c.exchangeAll(msg, dest, 1)
	if err != nil {
		return nil, err
	}
	if len(replies) == 0 {
		return nil, fmt.Errorf("no mDNS response")
	}
	return replies[0], nil
}

func (c *Client) exchangeAll(msg *dns.Msg, dest *net.UDPAddr, minAnswers int) ([]*dns.Msg, error) {
	deadline := time.Now().Add(c.Timeout)
	if err := c.UDP.SetDeadline(deadline); err != nil {
		return nil, err
	}
	buf, err := msg.Pack()
	if err != nil {
		return nil, err
	}
	if _, err = c.UDP.WriteToUDP(buf, dest); err != nil {
		return nil, err
	}

	var replies []*dns.Msg
	resp := make([]byte, 9000)
	for time.Now().Before(deadline) {
		n, _, err := c.UDP.ReadFromUDP(resp)
		if err != nil {
			if len(replies) > 0 {
				break
			}
			if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
				break
			}
			continue
		}
		reply := new(dns.Msg)
		if err := reply.Unpack(resp[:n]); err != nil {
			continue
		}
		if reply.Id != msg.Id {
			continue
		}
		replies = append(replies, reply)
		if len(replies) >= minAnswers && len(collectRR(replies)) > 0 {
			// brief extra wait for additional records
			_ = c.UDP.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
		}
	}
	if len(replies) == 0 {
		return nil, fmt.Errorf("no mDNS response")
	}
	return replies, nil
}

func collectRR(msgs []*dns.Msg) []dns.RR {
	var out []dns.RR
	for _, m := range msgs {
		out = append(out, m.Answer...)
		out = append(out, m.Extra...)
	}
	return out
}

func multicastAddr() *net.UDPAddr {
	return &net.UDPAddr{IP: net.ParseIP(mdnsGroup), Port: 5353}
}

func unicastAddr(ip net.IP) *net.UDPAddr {
	return &net.UDPAddr{IP: ip.To4(), Port: 5353}
}

func newQuery(name string, qtype uint16) *dns.Msg {
	m := new(dns.Msg)
	m.SetQuestion(dns.Fqdn(name), qtype)
	m.Question[0].Qclass = dns.ClassINET
	m.RecursionDesired = false
	return m
}

// QueryPTR queries PTR records and returns targets.
func (c *Client) QueryPTR(name string, dest *net.UDPAddr) ([]dns.RR, error) {
	m := newQuery(name, dns.TypePTR)
	replies, err := c.exchangeAll(m, dest, 1)
	if err != nil {
		return nil, err
	}
	return collectRR(replies), nil
}

// ResolveInstance resolves SRV/TXT/A/AAAA for a service instance FQDN.
func (c *Client) ResolveInstance(instanceFQDN, serviceType string, dest *net.UDPAddr) (*ServiceRecord, error) {
	srvName := instanceFQDN
	if !strings.HasSuffix(srvName, ".") {
		srvName += "."
	}

	m := new(dns.Msg)
	m.SetQuestion(srvName, dns.TypeSRV)
	m.Question = append(m.Question, dns.Question{Name: srvName, Qtype: dns.TypeTXT, Qclass: dns.ClassINET})

	reply, err := c.exchange(m, dest)
	if err != nil {
		return nil, err
	}

	rec := &ServiceRecord{
		ServiceType: serviceType,
		Instance:    strings.TrimSuffix(instanceFQDN, "."+serviceType),
		TXT:         make(map[string]string),
		Proto:       "tcp",
	}

	var hostTarget string
	for _, rr := range append(reply.Answer, reply.Extra...) {
		switch v := rr.(type) {
		case *dns.SRV:
			rec.Port = int(v.Port)
			hostTarget = strings.TrimSuffix(v.Target, ".")
			rec.HostTarget = hostTarget
			rec.TTL = v.Hdr.Ttl
			if strings.HasPrefix(serviceType, "_") {
				parts := strings.SplitN(strings.TrimSuffix(serviceType, ".local"), ".", 3)
				if len(parts) >= 1 {
					rec.ServiceName = strings.TrimPrefix(parts[0], "_")
				}
			}
		case *dns.TXT:
			rec.TTL = v.Hdr.Ttl
			for _, s := range v.Txt {
				parseTXTLine(rec.TXT, s)
			}
		case *dns.A:
			rec.IPv4 = v.A
			rec.TTL = v.Hdr.Ttl
		case *dns.AAAA:
			rec.IPv6 = v.AAAA
			rec.TTL = v.Hdr.Ttl
		}
	}

	if hostTarget != "" && (rec.IPv4 == nil || rec.IPv6 == nil) {
		c.fillHostAddrs(hostTarget, dest, rec)
	}
	if rec.Hostname == "" && hostTarget != "" {
		rec.Hostname = hostTarget
		if !strings.HasSuffix(rec.Hostname, ".local") {
			rec.Hostname += ".local"
		}
	}
	if rec.Instance == "" {
		rec.Instance = strings.TrimSuffix(instanceFQDN, ".")
	}
	return rec, nil
}

func (c *Client) fillHostAddrs(host string, dest *net.UDPAddr, rec *ServiceRecord) {
	hostFQDN := dns.Fqdn(host)
	m := new(dns.Msg)
	m.SetQuestion(hostFQDN, dns.TypeA)
	m.Question = append(m.Question, dns.Question{Name: hostFQDN, Qtype: dns.TypeAAAA, Qclass: dns.ClassINET})
	reply, err := c.exchange(m, dest)
	if err != nil {
		return
	}
	for _, rr := range append(reply.Answer, reply.Extra...) {
		switch v := rr.(type) {
		case *dns.A:
			rec.IPv4 = v.A
		case *dns.AAAA:
			rec.IPv6 = v.AAAA
		}
	}
}

func parseTXTLine(m map[string]string, line string) {
	line = strings.TrimSpace(line)
	if line == "" {
		return
	}
	for _, part := range splitTXTRecord(line) {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if idx := strings.IndexByte(part, '='); idx >= 0 {
			m[part[:idx]] = part[idx+1:]
		} else {
			m[part] = ""
		}
	}
}

// splitTXTRecord splits "a=1,b=2" style mDNS TXT blobs.
func splitTXTRecord(s string) []string {
	if !strings.Contains(s, ",") || !strings.Contains(s, "=") {
		return []string{s}
	}
	var parts []string
	var b strings.Builder
	depth := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case ',':
			if depth == 0 {
				parts = append(parts, b.String())
				b.Reset()
				continue
			}
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		}
		b.WriteByte(c)
	}
	if b.Len() > 0 {
		parts = append(parts, b.String())
	}
	return parts
}

func (c *Client) dedupeKey(rec ServiceRecord) string {
	ip := rec.IPv4.String()
	if rec.IPv4 == nil {
		ip = rec.IPv6.String()
	}
	return fmt.Sprintf("%s|%d|%s", ip, rec.Port, rec.ServiceType)
}

func (c *Client) markSeen(key string) bool {
	c.seenMu.Lock()
	defer c.seenMu.Unlock()
	if _, ok := c.Seen[key]; ok {
		return false
	}
	c.Seen[key] = struct{}{}
	return true
}

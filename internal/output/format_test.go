package output

import (
	"bytes"
	"net"
	"strings"
	"testing"

	"github.com/liuchao/website-mapping-cli/internal/mdns"
)

func TestFormatText_BannerDepth(t *testing.T) {
	res := &mdns.ScanResult{
		Services: []mdns.ServiceRecord{
			{
				Port:        5000,
				Proto:       "tcp",
				ServiceName: "qdiscover",
				Instance:    "slw-nas",
				IPv4:        net.ParseIP("192.168.1.10"),
				IPv6:        net.ParseIP("fe80::265e:beff:fe69:a313"),
				Hostname:    "slw-nas.local",
				TTL:         10,
				ServiceType: "_qdiscover._tcp.local",
				TXT: map[string]string{
					"accessType":   "https",
					"accessPort":   "86",
					"model":        "TS-X64",
					"displayModel": "TS-464C",
					"fwVer":        "5.2.9",
					"fwBuildNum":   "20260214",
				},
			},
			{
				Port:        445,
				ServiceName: "smb",
				Instance:    "slw-nas",
				IPv4:        net.ParseIP("192.168.1.10"),
				Hostname:    "slw-nas.local",
				TTL:         10,
				ServiceType: "_smb._tcp.local",
				TXT:         map[string]string{"path": "/"},
			},
		},
		PTRs: []string{"_qdiscover._tcp.local", "_smb._tcp.local"},
	}

	var buf bytes.Buffer
	if err := FormatText(&buf, res); err != nil {
		t.Fatal(err)
	}
	out := buf.String()

	checks := []string{
		"services:",
		"5000/tcp qdiscover:",
		"Name=slw-nas",
		"IPv4=192.168.1.10",
		"IPv6=fe80::265e:beff:fe69:a313",
		"Hostname=slw-nas.local",
		"TTL=10",
		"accessType=https",
		"model=TS-X64",
		"fwBuildNum=20260214",
		"445/tcp smb:",
		"path=/",
		"answers:",
		"PTR:",
		"_qdiscover._tcp.local",
	}
	for _, want := range checks {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q\n---\n%s", want, out)
		}
	}
}

func TestFormatJSON_RoundTrip(t *testing.T) {
	res := &mdns.ScanResult{
		Services: []mdns.ServiceRecord{{
			Port: 9, ServiceName: "workstation", IPv4: net.ParseIP("10.0.0.1"),
		}},
	}
	var buf bytes.Buffer
	if err := FormatJSON(&buf, res); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `"Port": 9`) {
		t.Fatalf("json: %s", buf.String())
	}
}

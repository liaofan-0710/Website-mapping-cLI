package rangeutil

import (
	"net"
	"testing"
)

func TestParseIPRangeCIDR(t *testing.T) {
	r, err := ParseIPRange("192.168.1.0/24")
	if err != nil {
		t.Fatal(err)
	}
	if !r.Contains(net.ParseIP("192.168.1.100")) {
		t.Fatal("expected contain")
	}
	if r.Contains(net.ParseIP("192.168.2.1")) {
		t.Fatal("expected not contain")
	}
}

func TestParseIPRangeDash(t *testing.T) {
	r, err := ParseIPRange("10.0.0.1-10.0.0.3")
	if err != nil {
		t.Fatal(err)
	}
	if r.Count() != 3 {
		t.Fatalf("count=%d", r.Count())
	}
}

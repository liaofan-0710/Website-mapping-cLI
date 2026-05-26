package rangeutil

import "testing"

func TestParseIPRange_Invalid(t *testing.T) {
	cases := []string{"", "not-an-ip", "256.1.1.1/24", "10.0.0.5-10.0.0.1"}
	for _, c := range cases {
		if _, err := ParseIPRange(c); err == nil {
			t.Fatalf("expected error for %q", c)
		}
	}
}

func TestParsePortRange_Invalid(t *testing.T) {
	cases := []string{"0", "70000", "abc", "10-"}
	for _, c := range cases {
		if _, err := ParsePortRange(c); err == nil {
			t.Fatalf("expected error for %q", c)
		}
	}
}

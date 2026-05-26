package rangeutil

import "testing"

func TestParsePortRange(t *testing.T) {
	pr, err := ParsePortRange("9,445,5000-5010")
	if err != nil {
		t.Fatal(err)
	}
	if !pr.Contains(9) || !pr.Contains(445) || !pr.Contains(5005) {
		t.Fatal("missing ports")
	}
	if pr.Contains(50011) {
		t.Fatal("should not contain 50011")
	}
}

func TestParsePortAll(t *testing.T) {
	pr, _ := ParsePortRange("*")
	if !pr.Contains(5353) {
		t.Fatal("all ports")
	}
}

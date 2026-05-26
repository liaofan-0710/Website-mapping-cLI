package mdns

import "testing"

func TestParseTXTCommaSeparated(t *testing.T) {
	m := make(map[string]string)
	parseTXTLine(m, "accessType=https,accessPort=86,model=TS-X64,fwVer=5.2.9")
	if m["model"] != "TS-X64" || m["accessPort"] != "86" {
		t.Fatalf("got %#v", m)
	}
}

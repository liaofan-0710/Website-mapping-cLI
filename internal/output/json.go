package output

import (
	"encoding/json"
	"io"

	"github.com/liuchao/website-mapping-cli/internal/mdns"
)

// FormatJSON writes structured scan results.
func FormatJSON(w io.Writer, res *mdns.ScanResult) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(res)
}

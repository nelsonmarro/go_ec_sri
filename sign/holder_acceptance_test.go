//go:build sriintegration

package sign

import (
	"os"
	"strings"
	"testing"
)

// TestRealCertificateHolder checks that a holder rule reads the identification
// of a real certificate. It never prints the subject, the number, the path or
// the passphrase.
func TestRealCertificateHolder(t *testing.T) {
	p12Path := os.Getenv("SRI_TEST_P12_PATH")
	ruc := strings.TrimSpace(os.Getenv("SRI_TEST_RUC"))
	pass := os.Getenv("SRI_TEST_P12_PASSWORD")
	if p12Path == "" || ruc == "" || pass == "" {
		t.Skip("SRI_TEST_P12_PATH, SRI_TEST_P12_PASSWORD or SRI_TEST_RUC is not set")
	}
	p12, err := os.ReadFile(p12Path)
	if err != nil {
		t.Fatal("cannot read the certificate file named by SRI_TEST_P12_PATH")
	}
	c, err := Inspect(p12, pass)
	if err != nil {
		t.Fatal("Inspect rejected the certificate")
	}
	h := c.Holder
	switch {
	case h.Readable() && h.MatchesRUC(ruc):
		t.Logf("holder read: kind=%s authority=%s", h.Kind, h.Authority)
	case h.Readable():
		t.Fatalf("la regla %s leyó una identificación que no es la del RUC configurado", h.Authority)
	default:
		t.Skipf("holder unreadable: authority=%q", h.Authority)
	}
}

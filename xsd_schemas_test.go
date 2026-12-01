package sri

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const (
	debitNoteXSD          = "NotaDebito_V1.0.0.xsd"
	deliveryGuideXSD      = "GuiaRemision_V1.1.0.xsd"
	purchaseSettlementXSD = "LiquidacionCompra_V1.1.0.xsd"
)

func TestOfficialXSDChecksums(t *testing.T) {
	want := map[string]string{
		debitNoteXSD:          "f40323adef667a2d95de75a611272a78b73a7f82711201bd7a7a52d3bb353fd6",
		deliveryGuideXSD:      "4777fd94b5f7b108da3db0dd3d2c71d1539ced221cba246ebeaa40fb17f3dee1",
		purchaseSettlementXSD: "58c9cd96edf93d92ef6692cd028e689080257c9ba2941fe04fe1d426ebc4b5b6",
	}
	for name, sum := range want {
		data, err := os.ReadFile(filepath.Join("testdata", "xsd", name))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		h := sha256.Sum256(data)
		if got := hex.EncodeToString(h[:]); got != sum {
			t.Errorf("%s: sha256 = %s, want %s", name, got, sum)
		}
	}
}

// TestNewSchemasCompile checks that xmllint compiles each schema: validating
// an empty document must fail with exit code 3 (validity error), not 5 (the
// schema did not compile).
func TestNewSchemasCompile(t *testing.T) {
	xmllint, err := exec.LookPath("xmllint")
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("xmllint not installed (package libxml2-utils): required in CI")
		}
		t.Skip("xmllint not installed (package libxml2-utils)")
	}
	doc := filepath.Join(t.TempDir(), "x.xml")
	if err := os.WriteFile(doc, []byte("<x/>"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{debitNoteXSD, deliveryGuideXSD, purchaseSettlementXSD} {
		out, err := exec.Command(xmllint, "--noout", "--nonet", "--schema", filepath.Join("testdata", "xsd", name), doc).CombinedOutput()
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 3 {
			t.Errorf("%s: err = %v, want exit code 3\n%s", name, err, out)
		}
	}
}

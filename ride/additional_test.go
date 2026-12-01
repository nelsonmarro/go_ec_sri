package ride

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	sri "github.com/nelsonmarro/go_ec_sri"
)

const additionalTitle = "Información adicional"

var additionalDocs = []struct {
	name, golden, key, root string
	render                  renderFunc
}{
	{"invoice", "invoice_01.golden.xml", "1811202601179000000200110010010000000011234567810", "factura", renderers["invoice"].render},
	{"credit note", "credit_note_04.golden.xml", "1811202604179000000200110010010000000041234567816", "notaCredito", renderers["credit note"].render},
	{"debit note", "debit_note_05.golden.xml", "2011202605179000000200110010010000000051234567812", "notaDebito", renderDebitNote},
	{"purchase settlement", "purchase_settlement_03.golden.xml", "2011202603179000000200110010010000000031234567816", "liquidacionCompra", renderSettlement},
	{"delivery guide", "delivery_guide_06.golden.xml", "2011202606179000000200110010010000000041234567810", "guiaRemision", renderGuide},
	{"withholding", "withholding_07.golden.xml", "1811202607179000000200110010010000000071234567813", "comprobanteRetencion", renderers["withholding"].render},
}

// withAdditional adds an <infoAdicional> block before the root's closing tag.
func withAdditional(t *testing.T, golden, key, root string, fields ...[2]string) []byte {
	t.Helper()
	var b strings.Builder
	b.WriteString("<infoAdicional>")
	for _, f := range fields {
		b.WriteString(`<campoAdicional nombre="` + f[0] + `">` + f[1] + `</campoAdicional>`)
	}
	b.WriteString("</infoAdicional></" + root + ">")
	bare := strings.Replace(string(testdata(t, "golden", golden)), "</"+root+">", b.String(), 1)
	require.Contains(t, bare, "<infoAdicional>")
	return authorizedBytes(t, key, []byte(bare))
}

func TestAdditionalInfoIsPrintedInEveryRIDE(t *testing.T) {
	for _, d := range additionalDocs {
		t.Run(d.name, func(t *testing.T) {
			x := withAdditional(t, d.golden, d.key, d.root, [2]string{"Email", "cliente@ejemplo.com"}, [2]string{"Teléfono", "022000000"})
			texts := render1(t, d.render, x)
			i := debitIndexOf(texts, additionalTitle)
			require.GreaterOrEqual(t, i, 0, "title")
			assert.Equal(t, []string{additionalTitle, "Email: cliente@ejemplo.com", "Teléfono: 022000000"}, texts[i:i+3])
		})
	}
}

func TestNoAdditionalInfoMeansNoBlock(t *testing.T) {
	files := []string{"invoice_01.xml", "credit_note_04.xml", "debit_note_05.xml", "purchase_settlement_03.xml", "delivery_guide_06.xml", "withholding_07.xml"}
	for i, d := range additionalDocs {
		t.Run(d.name, func(t *testing.T) {
			assert.NotContains(t, render1(t, d.render, testdata(t, "authorized", files[i])), additionalTitle)
		})
	}
}

func TestLongAdditionalValueIsPrintedWhole(t *testing.T) {
	var words []string
	for len(strings.Join(words, " ")) < 300 {
		words = append(words, "observacion")
	}
	long := strings.Join(words, " ")
	for _, d := range additionalDocs {
		t.Run(d.name, func(t *testing.T) {
			texts := render1(t, d.render, withAdditional(t, d.golden, d.key, d.root, [2]string{"Nota", long}))
			i := debitIndexOf(texts, additionalTitle)
			require.GreaterOrEqual(t, i, 0)
			assert.Greater(t, len(long), 299)
			got := strings.Join(texts[i+1:], " ")
			assert.Contains(t, got, "Nota: "+long)
		})
	}
}

func TestAdditionalBlockHelperEmpty(t *testing.T) {
	assert.Empty(t, additionalInfoRows(newMetrics(), nil))
}

func authorizedBytes(t *testing.T, key string, bare []byte) []byte {
	t.Helper()
	x, err := sri.AuthorizedXML(sri.Authorization{Status: sri.StatusAuthorized, AccessKey: key, Number: key,
		Date: time.Date(2026, 11, 18, 15, 30, 0, 0, time.UTC), Environment: sri.EnvironmentTest, XML: bare})
	require.NoError(t, err)
	return x
}

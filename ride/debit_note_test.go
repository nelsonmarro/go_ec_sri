package ride

import (
	"bytes"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	sri "github.com/nelsonmarro/go_ec_sri"
)

func renderDebitNote(w *bytes.Buffer, x []byte, o Options) error { return DebitNote(w, x, o) }

func TestDebitNoteRendersPDF(t *testing.T) {
	var out bytes.Buffer
	require.NoError(t, DebitNote(&out, testdata(t, "authorized", "debit_note_05.xml"), Options{Logo: logoPNG(t)}))
	assert.True(t, bytes.HasPrefix(out.Bytes(), []byte("%PDF")))
	assert.Greater(t, out.Len(), 2000)
}

func TestDebitNotePrintsTheAuthorizedData(t *testing.T) {
	texts := render1(t, renderDebitNote, testdata(t, "authorized", "debit_note_05.xml"))
	for _, want := range []string{
		"NOTA DE DÉBITO", "No. 001-001-000000009", "2011202605179000000200110010010000000091234567811", "20/11/2026 10:00:00",
		"AMBIENTE: PRUEBAS", "R.U.C.: 1790000002001", "Identificación: 1790000000001", "Fecha Emisión: 20/11/2026",
		"Comprobante que se modifica", "FACTURA 001-001-000000007", "Fecha de emisión: 18/11/2026",
	} {
		assert.Contains(t, texts, want)
	}
}

// The reasons come as one run per cell: the reason text, then its amount,
// between the column titles and the payment block.
func TestDebitNoteReasonsRowsInOrder(t *testing.T) {
	texts := render1(t, renderDebitNote, testdata(t, "authorized", "debit_note_05.xml"))
	start, end := -1, -1
	for i, s := range texts {
		switch s {
		case "Valor de la modificación":
			start = i + 1
		case "Forma de pago":
			end = i
		}
	}
	require.True(t, start > 0 && end > start, "table not found: %v", texts)
	assert.Equal(t, []string{"Intereses por mora", "10.00", "Gastos de cobranza", "5.00"}, texts[start:end])
}

// The totals block: labels first, then their values, in the order of the VAT
// rows; a debit note has no discount row.
func TestDebitNoteTotalsInOrder(t *testing.T) {
	texts := render1(t, renderDebitNote, testdata(t, "authorized", "debit_note_05.xml"))
	i := debitIndexOf(texts, "Subtotal 15 %")
	require.GreaterOrEqual(t, i, 0)
	want := []string{
		"Subtotal 15 %", "Subtotal 0 %", "Subtotal sin impuestos", "IVA 15 %", "VALOR TOTAL",
		"10.00", "5.00", "15.00", "1.50", "16.50",
	}
	require.LessOrEqual(t, i+len(want), len(texts))
	assert.Equal(t, want, texts[i:i+len(want)])
	assert.NotContains(t, texts, "Descuento")
	assert.Contains(t, texts, "20 - TRANSFERENCIA U OTROS CON EL SISTEMA")
	assert.Contains(t, texts, "FINANCIERO")
}

func TestDebitNoteTotalsRows(t *testing.T) {
	p, err := sri.ParseDebitNote(testdata(t, "authorized", "debit_note_05.xml"))
	require.NoError(t, err)
	assert.Equal(t, [][2]string{
		{"Subtotal 15 %", "10.00"}, {"Subtotal 0 %", "5.00"}, {"Subtotal sin impuestos", "15.00"},
		{"IVA 15 %", "1.50"}, {"VALOR TOTAL", "16.50"},
	}, debitNoteTotalsRows(p.Totals))
}

// The RIDE prints what the authorized XML says, not a recomputation.
func TestDebitNotePrintsThePrintedTotals(t *testing.T) {
	x := bytes.Replace(testdata(t, "authorized", "debit_note_05.xml"), []byte("<valorTotal>16.50</valorTotal>"), []byte("<valorTotal>777.77</valorTotal>"), 1)
	assert.Contains(t, render1(t, renderDebitNote, x), "777.77")
}

func TestDebitNoteIsRefusedWithoutEnvelopeOrDate(t *testing.T) {
	var out bytes.Buffer
	err := DebitNote(&out, testdata(t, "golden", "debit_note_05.golden.xml"), Options{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "autorizado")
	assert.Zero(t, out.Len())

	x := regexp.MustCompile(`<fechaAutorizacion>[^<]*</fechaAutorizacion>`).ReplaceAll(testdata(t, "authorized", "debit_note_05.xml"), nil)
	err = DebitNote(&out, x, Options{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "fecha de autorización")
	assert.Zero(t, out.Len())
}

func TestDebitNoteWrongDocumentAndLogo(t *testing.T) {
	var out bytes.Buffer
	assert.Error(t, DebitNote(&out, testdata(t, "authorized", "credit_note_04.xml"), Options{}))
	assert.Error(t, CreditNote(&out, testdata(t, "authorized", "debit_note_05.xml"), Options{}))
	err := DebitNote(&out, testdata(t, "authorized", "debit_note_05.xml"), Options{Logo: []byte("esto no es una imagen")})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "logo")
	assert.Zero(t, out.Len())
}

// A long reason wraps onto its own lines and still prints whole.
func TestDebitNoteLongReasonRenders(t *testing.T) {
	long := "Intereses de mora acumulados por el atraso en el pago de la factura, calculados a la tasa máxima convencional vigente del período"
	x := bytes.Replace(testdata(t, "authorized", "debit_note_05.xml"), []byte("Intereses por mora"), []byte(long), 1)
	texts := render1(t, renderDebitNote, x)
	joined := ""
	for _, s := range texts {
		joined += s + " "
	}
	assert.Contains(t, joined, "Intereses de mora acumulados")
	assert.Contains(t, joined, "tasa máxima convencional")
}

func debitIndexOf(texts []string, s string) int {
	for i, t := range texts {
		if t == s {
			return i
		}
	}
	return -1
}

package ride

import (
	"bytes"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	sri "github.com/nelsonmarro/go_ec_sri"
)

// maxAdditional builds the legal maximum of additional fields: 15 fields
// whose values are 300 characters of distinct wide words (the widest letters
// make the most lines).
func maxAdditional() [][2]string {
	var out [][2]string
	for i := 1; i <= 15; i++ {
		var b strings.Builder
		for j := 0; b.Len() < 296; j++ {
			fmt.Fprintf(&b, "WMW%c%c%c ", 'A'+rune(i), 'A'+rune(j/26), 'A'+rune(j%26))
		}
		out = append(out, [2]string{fmt.Sprintf("Campo%02d", i), strings.TrimSpace(b.String())})
	}
	return out
}

var textAt = regexp.MustCompile(`BT ([\d.]+) (-?[\d.]+) Td \(`)

// assertInsidePage fails when some text is drawn below the bottom margin (or
// off the page): maroto cannot split a row, so one taller than a page draws
// its lower part out of the sheet and the text is lost.
func assertInsidePage(t *testing.T, pdf []byte) {
	t.Helper()
	const bottomMargin = 28.0 // pt: 10 mm
	matches := textAt.FindAllSubmatch(pdf, -1)
	require.NotEmpty(t, matches, "no text position found: the check would pass without looking at anything")
	for _, m := range matches {
		y, err := strconv.ParseFloat(string(m[2]), 64)
		require.NoError(t, err)
		require.GreaterOrEqual(t, y, bottomMargin, "text drawn out of the page")
	}
}

// assertEveryFieldInOrder checks that each «name: value» is printed whole and
// that the fields appear in the order of the XML.
func assertEveryFieldInOrder(t *testing.T, texts []string, fields [][2]string) {
	t.Helper()
	all := strings.Join(strings.Fields(strings.Join(texts, " ")), " ")
	cursor := 0
	for _, f := range fields {
		want := f[0] + ": " + f[1]
		i := strings.Index(all[cursor:], want)
		require.GreaterOrEqual(t, i, 0, "field %s is not printed whole and in order", f[0])
		cursor += i + len(want)
	}
}

// totalsSegment returns the labels of the totals block, from the first
// «Subtotal» to «VALOR TOTAL», followed by their amounts.
func totalsSegment(t *testing.T, texts []string) []string {
	t.Helper()
	i := slices.IndexFunc(texts, func(s string) bool { return strings.HasPrefix(s, "Subtotal") })
	j := slices.Index(texts, "VALOR TOTAL")
	require.GreaterOrEqual(t, i, 0)
	require.Greater(t, j, i)
	n := j - i + 1
	require.LessOrEqual(t, j+1+n, len(texts))
	return texts[i : j+1+n]
}

func TestMaximumAdditionalFieldsAreNeverLost(t *testing.T) {
	fields := maxAdditional()
	for i, d := range additionalDocs {
		t.Run(d.name, func(t *testing.T) {
			var out bytes.Buffer
			require.NoError(t, d.render(&out, withAdditional(t, d.golden, d.key, d.root, fields...), Options{}))
			assertInsidePage(t, out.Bytes())
			texts := pdfTexts(t, out.Bytes())
			assertEveryFieldInOrder(t, texts, fields)
			assert.Equal(t, 1, strings.Count(strings.Join(texts, "|"), additionalTitle))
			if i <= 3 { // the documents with a totals block keep it together
				plain := render1(t, d.render, testdata(t, "authorized", []string{"invoice_01.xml", "credit_note_04.xml", "debit_note_05.xml", "purchase_settlement_03.xml"}[i]))
				assert.Equal(t, totalsSegment(t, plain), totalsSegment(t, texts))
			}
		})
	}
}

func TestShortAdditionalKeepsTheSideBySideLayout(t *testing.T) {
	m := newMetrics()
	short := []sri.AdditionalField{{Name: "Email", Value: "cliente@ejemplo.com"}, {Name: "Teléfono", Value: "022000000"}}
	totals := make([][2]string, 8)
	assert.Len(t, bottomBlock(m, short, nil, totals), 1, "a short left side sits beside the totals in one row")
	var long []sri.AdditionalField
	for _, f := range maxAdditional() {
		long = append(long, sri.AdditionalField{Name: f[0], Value: f[1]})
	}
	assert.Greater(t, len(bottomBlock(m, long, nil, totals)), 1, "a long left side is printed below the totals")
}

func TestManyPaymentsAreNeverLost(t *testing.T) {
	var pagos strings.Builder
	for i := 0; i < 30; i++ {
		pagos.WriteString("<pago><formaPago>01</formaPago><total>0.10</total></pago>")
	}
	g := string(testdata(t, "golden", "invoice_01.golden.xml"))
	g = strings.Replace(g, "<pagos><pago><formaPago>20</formaPago><total>133.00</total><plazo>30</plazo><unidadTiempo>dias</unidadTiempo></pago></pagos>", "<pagos>"+pagos.String()+"</pagos>", 1)
	require.Contains(t, g, "<formaPago>01</formaPago>")
	var out bytes.Buffer
	require.NoError(t, Invoice(&out, authorizedBytes(t, additionalDocs[0].key, []byte(g)), Options{}))
	assertInsidePage(t, out.Bytes())
	texts := pdfTexts(t, out.Bytes())
	n := 0
	for _, s := range texts {
		if s == "01 - SIN UTILIZACION DEL SISTEMA FINANCIERO" {
			n++
		}
	}
	assert.Equal(t, 30, n)
	amounts := 0
	for _, s := range texts {
		if s == "0.10" {
			amounts++
		}
	}
	assert.Equal(t, 30, amounts, "30 amounts")
	assert.Equal(t, totalsSegment(t, render1(t, renderers["invoice"].render, testdata(t, "authorized", "invoice_01.xml")))[:6], totalsSegment(t, texts)[:6])
	assert.Equal(t, 1, strings.Count(strings.Join(texts, "|"), "Forma de pago"))
}

// A debit note has no lines, so the product subtotal of each rate would be a
// guess when it has ICE and several rates: the RIDE then prints the VAT bases
// as the XML has them, under their accurate label.
func TestDebitNoteWithICEAndTwoRatesPrintsTheBases(t *testing.T) {
	g := string(testdata(t, "golden", "debit_note_05_two_rates.golden.xml"))
	oldTaxes := g[strings.Index(g, "<impuestos>") : strings.Index(g, "</impuestos>")+len("</impuestos>")]
	g = strings.Replace(g, oldTaxes, "<impuestos>"+
		"<impuesto><codigo>3</codigo><codigoPorcentaje>3054</codigoPorcentaje><tarifa>10</tarifa><baseImponible>150.00</baseImponible><valor>10.00</valor></impuesto>"+
		"<impuesto><codigo>2</codigo><codigoPorcentaje>4</codigoPorcentaje><tarifa>15</tarifa><baseImponible>110.00</baseImponible><valor>16.50</valor></impuesto>"+
		"<impuesto><codigo>2</codigo><codigoPorcentaje>0</codigoPorcentaje><tarifa>0</tarifa><baseImponible>50.00</baseImponible><valor>0.00</valor></impuesto>"+
		"</impuestos>", 1)
	g = strings.Replace(g, "<totalSinImpuestos>70.00</totalSinImpuestos>", "<totalSinImpuestos>150.00</totalSinImpuestos>", 1)
	g = strings.Replace(g, "<valorTotal>77.50</valorTotal>", "<valorTotal>176.50</valorTotal>", 1)
	g = strings.Replace(g, "<total>77.50</total>", "<total>176.50</total>", 1)
	g = strings.Replace(g, "<valor>50.00</valor></motivo><motivo><razon>Gastos de cobranza</razon><valor>20.00</valor>", "<valor>100.00</valor></motivo><motivo><razon>Gastos de cobranza</razon><valor>50.00</valor>", 1)
	texts := render1(t, renderDebitNote, authorizedBytes(t, "2011202605179000000200110010010000000091234567811", []byte(g)))
	i := slices.IndexFunc(texts, func(s string) bool {
		return strings.HasPrefix(s, "Base imponible IVA") || strings.HasPrefix(s, "Subtotal")
	})
	require.GreaterOrEqual(t, i, 0)
	want := []string{"Base imponible IVA 15 %", "Base imponible IVA 0 %", "Subtotal sin impuestos", "ICE", "IVA 15 %", "VALOR TOTAL",
		"110.00", "50.00", "150.00", "10.00", "16.50", "176.50"}
	assert.Equal(t, want, texts[i:i+len(want)])
	assert.NotContains(t, texts, "Subtotal 15 %")
	assert.NotContains(t, texts, "Subtotal 0 %")
}

// The «Comercio exterior» box is sized from its content: the last line keeps
// a clear gap above the bottom border (the next line would start at 26 mm
// and the box leaves 3 mm more).
func TestExportBoxLeavesRoomBelowItsLastLine(t *testing.T) {
	p, err := sri.ParseInvoice(authorizedGolden(t, "invoice_01_export.golden.xml", keyExport))
	require.NoError(t, err)
	rows := exportBlock(newMetrics(), p.Invoice.Export)
	require.Len(t, rows, 1)
	assert.InDelta(t, 29.0, rows[0].GetHeight(nil, nil), 0.001)
}

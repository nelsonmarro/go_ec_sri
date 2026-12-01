package ride

import (
	"slices"
	"strings"
	"testing"

	"github.com/johnfercher/maroto/v2/pkg/consts/fontstyle"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	sri "github.com/nelsonmarro/go_ec_sri"
)

// itemsRuns returns the text runs of the detail table: the column titles and
// the cells, in drawing order, cut at the first run of the block below it.
func itemsRuns(t *testing.T, texts []string) (head, body []string) {
	t.Helper()
	start := slices.IndexFunc(texts, func(s string) bool { return strings.HasPrefix(s, "Cód.") })
	require.GreaterOrEqual(t, start, 0, "table not found")
	first := -1
	for i := start; i < len(texts); i++ {
		if strings.HasPrefix(texts[i], "P-") || strings.HasPrefix(texts[i], "C-") {
			first = i
			break
		}
	}
	require.Greater(t, first, start)
	end := len(texts)
	for _, stop := range []string{"Información adicional", "Forma de pago", "Subtotal 15 %", "Subtotal 0 %"} {
		if i := slices.Index(texts[first:], stop); i >= 0 {
			end = min(end, first+i)
		}
	}
	return texts[start:first], texts[first:end]
}

func TestInvoiceDetailTableWithAuxiliaryAndDetails(t *testing.T) {
	x := authorizedGolden(t, "invoice_01_details.golden.xml", "1811202601179000000200110010010000000071234567818")
	head, body := itemsRuns(t, render1(t, renderers["invoice"].render, x))
	assert.Equal(t, "Cód. Principal Cód. Auxiliar Cantidad Descripción Detalle adicional Precio unitario Descuento Precio total", strings.Join(head, " "))
	assert.Equal(t, []string{
		"P-001", "AUX-01", "1.00 KG", "Servicio de consultoría", "Marca: Genérica", "Lote: L-2026-11", "100.00", "0.00", "100.00",
		"P-002", "", "2.00", "Libro", "", "10.00", "2.00", "18.00",
	}, body)
}

func TestInvoiceDetailTableWithoutOptionalColumns(t *testing.T) {
	head, body := itemsRuns(t, render1(t, renderers["invoice"].render, testdata(t, "authorized", "invoice_01.xml")))
	assert.Equal(t, "Cód. Principal Cantidad Descripción Precio unitario Descuento Precio total", strings.Join(head, " "))
	assert.NotContains(t, head, "Auxiliar")
	assert.Equal(t, []string{
		"P-001", "1.00", "Servicio de consultoría", "100.00", "0.00", "100.00",
		"P-002", "2.00", "Libro", "10.00", "2.00", "18.00",
	}, body)
}

// Only one of the two optional columns appears when only one has data.
func TestInvoiceDetailTableOnlyDetails(t *testing.T) {
	x := authorizedGolden(t, "invoice_01_details.golden.xml", "1811202601179000000200110010010000000071234567818")
	x = []byte(strings.Replace(string(x), "<codigoAuxiliar>AUX-01</codigoAuxiliar>", "", 1))
	head, _ := itemsRuns(t, render1(t, renderers["invoice"].render, x))
	assert.Equal(t, "Cód. Principal Cantidad Descripción Detalle adicional Precio unitario Descuento Precio total", strings.Join(head, " "))

	x = authorizedGolden(t, "invoice_01_details.golden.xml", "1811202601179000000200110010010000000071234567818")
	s := strings.Replace(string(x), `<detAdicional nombre="Marca" valor="Genérica"></detAdicional><detAdicional nombre="Lote" valor="L-2026-11"></detAdicional>`, "", 1)
	s = strings.Replace(s, "<detallesAdicionales></detallesAdicionales>", "", 1)
	head, _ = itemsRuns(t, render1(t, renderers["invoice"].render, []byte(s)))
	assert.Equal(t, "Cód. Principal Cód. Auxiliar Cantidad Descripción Precio unitario Descuento Precio total", strings.Join(head, " "))
}

func TestDetailColumnSpans(t *testing.T) {
	sum := func(cols []tableCol) (n int) {
		for _, c := range cols {
			n += c.span
		}
		return n
	}
	spans := func(cols []tableCol) []int {
		var out []int
		for _, c := range cols {
			out = append(out, c.span)
		}
		return out
	}
	for _, c := range []struct {
		aux, details bool
		want         []int
	}{
		{false, false, []int{2, 1, 4, 2, 1, 2}},
		{true, false, []int{2, 2, 1, 3, 1, 1, 2}},
		{false, true, []int{2, 1, 3, 2, 1, 1, 2}},
		{true, true, []int{1, 1, 1, 3, 2, 1, 1, 2}},
	} {
		cols, titles := detailColumns(c.aux, c.details)
		assert.Equal(t, c.want, spans(cols))
		assert.Equal(t, 12, sum(cols))
		assert.Len(t, titles, len(cols))
	}
}

// Every table title and every long cell is cut to its column: a 300-character
// detail and a 20-digit auxiliary code never leave their cells.
func TestDetailCellsFitTheirColumns(t *testing.T) {
	x := authorizedGolden(t, "invoice_01_details.golden.xml", "1811202601179000000200110010010000000071234567818")
	w := strings.Repeat("W", 300)
	s := strings.Replace(string(x), "<codigoAuxiliar>AUX-01</codigoAuxiliar>", "<codigoAuxiliar>12345678901234567890</codigoAuxiliar>", 1)
	s = strings.Replace(s, `valor="Genérica"`, `valor="`+w+`"`, 1)
	_, body := itemsRuns(t, render1(t, renderers["invoice"].render, []byte(s)))
	cols, _ := detailColumns(true, true)
	m := newMetrics()
	require.Contains(t, strings.ReplaceAll(strings.Join(body, ""), " ", ""), "12345678901234567890")
	require.Contains(t, strings.Join(body, ""), strings.Repeat("W", 300)[:10])
	widest := 0.0
	for _, c := range cols {
		widest = max(widest, colWidth(c.span, tableMargin, tableMargin))
	}
	for _, r := range body {
		assert.LessOrEqual(t, m.width(r, fontstyle.Normal, 7), widest+0.0001, r)
	}
	assert.Equal(t, 300, strings.Count(strings.Join(body, ""), "W"), "every W of the detail is printed")
}

func TestTotalsRowsOrderWithICE(t *testing.T) {
	p, err := sri.ParseInvoice(testdata(t, "authorized", "invoice_01_ice.xml"))
	require.NoError(t, err)
	got := labels(totalsRows(p.Totals, productSubtotals(p.Invoice.Lines, p.Totals)))
	// The «Subtotal 15 %» row adds the products only: the ICE (2.00) is its own row.
	assert.Equal(t, []string{"Subtotal 15 %=30.00", "Subtotal sin impuestos=30.00", "Total descuento=0.00", "ICE=2.00",
		"IVA 15 %=4.80", "IRBPNR=0.20", "VALOR TOTAL=37.00"}, got)
}

func TestProductSubtotalsLeaveTheICEOut(t *testing.T) {
	d := decimal.RequireFromString
	lines := []sri.Line{{VAT: sri.VAT15}, {VAT: sri.VAT0}, {VAT: sri.VAT15}}
	totals := sri.Totals{
		VAT: []sri.VATTotal{{Code: sri.VAT0, Base: d("5.00")}, {Code: sri.VAT15, Base: d("32.00"), Amount: d("4.80")}},
		Lines: []sri.LineTotals{
			{Subtotal: d("20.00"), VATBase: d("22.00")}, {Subtotal: d("5.00"), VATBase: d("5.00")}, {Subtotal: d("10.00"), VATBase: d("10.00")}},
	}
	got := productSubtotals(lines, totals)
	assert.Equal(t, "30.00", got[sri.VAT15].StringFixed(2))
	assert.Equal(t, "5.00", got[sri.VAT0].StringFixed(2))
	// A line without printed totals contributes nothing and does not panic.
	assert.NotPanics(t, func() { productSubtotals(lines, sri.Totals{}) })
}

func TestDebitNoteTotalsLeaveTheICEOutOfTheRate(t *testing.T) {
	p, err := sri.ParseDebitNote(authorizedGolden(t, "debit_note_05_ice.golden.xml", "2011202605179000000200110010010000000101234567818"))
	require.NoError(t, err)
	got := labels(debitNoteTotalsRows(p.Totals))
	assert.Equal(t, []string{"Subtotal 15 %=100.00", "Subtotal sin impuestos=100.00", "ICE=10.00", "IVA 15 %=16.50", "VALOR TOTAL=126.50"}, got)
}

func TestTotalsLabelsFitTheirColumn(t *testing.T) {
	m := newMetrics()
	all := []string{"Subtotal no objeto de IVA", "Subtotal exento de IVA", "Subtotal tarifa especial", "Subtotal sin impuestos", "Total descuento", "IVA tarifa especial", "VALOR TOTAL",
		"Flete internacional", "Seguro internacional", "Gastos aduaneros", "Otros gastos de transporte"}
	for _, l := range all {
		assert.LessOrEqual(t, m.width(l, fontstyle.Bold, 7), colWidth(totalsLabelSpan, 2, 2), l)
	}
}

// The bottom block puts «Información adicional» and «Forma de pago» on the
// left, before the totals on the right.
func TestBottomBlockOrderInvoice(t *testing.T) {
	x := withAdditional(t, "invoice_01.golden.xml", additionalDocs[0].key, "factura", [2]string{"Email", "cliente@ejemplo.com"}, [2]string{"Teléfono", "022000000"})
	texts := render1(t, renderers["invoice"].render, x)
	i := slices.Index(texts, "Información adicional")
	require.GreaterOrEqual(t, i, 0)
	assert.Equal(t, []string{"Información adicional", "Email: cliente@ejemplo.com", "Teléfono: 022000000", "Forma de pago", "Valor", "133.00"}, texts[i:i+6])
	pay, total := slices.Index(texts, "Forma de pago"), slices.Index(texts, "VALOR TOTAL")
	assert.Less(t, i, pay)
	assert.Less(t, pay, total)
	assert.Equal(t, 1, strings.Count(strings.Join(texts, "|"), "Información adicional"))
}

func TestBottomBlockOrderOtherDocuments(t *testing.T) {
	fields := [][2]string{{"Email", "cliente@ejemplo.com"}, {"Teléfono", "022000000"}}
	for _, d := range []struct {
		name         string
		doc          int
		hasPayments  bool
		totalsMarker string
	}{{"credit note", 1, false, "VALOR TOTAL"}, {"debit note", 2, true, "VALOR TOTAL"}, {"purchase settlement", 3, true, "VALOR TOTAL"}} {
		t.Run(d.name, func(t *testing.T) {
			dd := additionalDocs[d.doc]
			texts := render1(t, dd.render, withAdditional(t, dd.golden, dd.key, dd.root, fields...))
			i := slices.Index(texts, "Información adicional")
			require.GreaterOrEqual(t, i, 0)
			assert.Equal(t, []string{"Información adicional", "Email: cliente@ejemplo.com", "Teléfono: 022000000"}, texts[i:i+3])
			total := slices.Index(texts, d.totalsMarker)
			require.GreaterOrEqual(t, total, 0)
			assert.Less(t, i, total, "the additional information comes before the totals")
			pay := slices.Index(texts, "Forma de pago")
			if d.hasPayments {
				require.GreaterOrEqual(t, pay, 0)
				assert.Less(t, i, pay)
				assert.Less(t, pay, total)
			} else {
				assert.Equal(t, -1, pay, "a credit note has no payments")
			}
		})
	}
}

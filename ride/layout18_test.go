package ride

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	sri "github.com/nelsonmarro/go_ec_sri"
)

const (
	keyExport = "1811202601179000000200110010010000000251234567816"
)

func goldenKey(t *testing.T, golden string) string {
	t.Helper()
	m := regexp.MustCompile(`<claveAcceso>(\d{49})</claveAcceso>`).FindSubmatch(testdata(t, "golden", golden))
	require.NotNil(t, m)
	return string(m[1])
}

func TestRimpeLegends(t *testing.T) {
	assert.Equal(t, "CONTRIBUYENTE RÉGIMEN RIMPE", rimpeLegend(sri.RimpeEntrepreneur))
	assert.Equal(t, "CONTRIBUYENTE NEGOCIO POPULAR - RÉGIMEN RIMPE", rimpeLegend(sri.RimpePopularBusiness))
	assert.Equal(t, 45, len([]rune(rimpeLegend(sri.RimpePopularBusiness))))
	assert.Equal(t, "", rimpeLegend(sri.RimpeNone))

	g := "invoice_01_rimpe_popular.golden.xml"
	texts := render1(t, renderers["invoice"].render, authorizedGolden(t, g, goldenKey(t, g)))
	i := slices.Index(texts, "OBLIGADO A LLEVAR CONTABILIDAD: SI")
	require.GreaterOrEqual(t, i, 0)
	assert.Equal(t, "CONTRIBUYENTE NEGOCIO POPULAR - RÉGIMEN RIMPE", texts[i+1])
	assert.NotContains(t, render1(t, renderers["invoice"].render, testdata(t, "authorized", "invoice_01.xml")), "CONTRIBUYENTE RÉGIMEN RIMPE")
}

func TestInvoicePrintsTheDeliveryGuide(t *testing.T) {
	x := authorizedGolden(t, "invoice_01.golden.xml", "1811202601179000000200110010010000000071234567818")
	s := strings.Replace(string(x), "<razonSocialComprador>", "<guiaRemision>001-001-000000009</guiaRemision><razonSocialComprador>", 1)
	texts := render1(t, renderers["invoice"].render, []byte(s))
	i := slices.IndexFunc(texts, func(s string) bool { return strings.HasPrefix(s, "Razón Social / Nombres y Apellidos:") })
	require.GreaterOrEqual(t, i, 0)
	assert.Equal(t, []string{"Razón Social / Nombres y Apellidos: CLIENTE & HIJOS S.A.", "Identificación: 1790000000001", "Fecha Emisión: 18/11/2026", "Guía Remisión: 001-001-000000009"}, texts[i:i+4])
	assert.NotContains(t, strings.Join(render1(t, renderers["invoice"].render, testdata(t, "authorized", "invoice_01.xml")), "|"), "Guía Remisión")
}

func TestExportInvoiceBoxAndCharges(t *testing.T) {
	g := "invoice_01_export.golden.xml"
	x := authorizedGolden(t, g, keyExport)
	texts := render1(t, renderers["invoice"].render, x)
	i := slices.Index(texts, "Comercio exterior")
	require.GreaterOrEqual(t, i, 0)
	assert.Equal(t, []string{
		"Comercio exterior", "Incoterm: FOB", "Incoterm total sin impuestos: FOB", "Lugar del Incoterm: GUAYAQUIL",
		"Puerto de embarque: GUAYAQUIL", "Puerto de destino: MIAMI",
		"País de origen: 593 - ECUADOR", "País de destino: 110 - ESTADOS UNIDOS", "País de adquisición: 110 - ESTADOS UNIDOS",
	}, texts[i:i+9])
	buyer := slices.IndexFunc(texts, func(s string) bool { return strings.HasPrefix(s, "Fecha Emisión:") })
	assert.Less(t, buyer, i, "the box sits under the buyer")
	assert.Less(t, i, slices.IndexFunc(texts, func(s string) bool { return strings.HasPrefix(s, "Cód.") }), "and above the detail")

	// totals: the four charges come right before the grand total
	j := slices.Index(texts, "Subtotal 0 %")
	require.GreaterOrEqual(t, j, 0)
	want := []string{"Subtotal 0 %", "Subtotal sin impuestos", "Total descuento", "Flete internacional", "Seguro internacional", "Gastos aduaneros", "Otros gastos de transporte", "VALOR TOTAL",
		"1250.00", "1250.00", "0.00", "100.00", "20.00", "0.00", "5.00", "1375.00"}
	assert.Equal(t, want, texts[j:j+len(want)])
}

func TestExportTotalsRowsEndWithTheCharges(t *testing.T) {
	p, err := sri.ParseInvoice(authorizedGolden(t, "invoice_01_export.golden.xml", keyExport))
	require.NoError(t, err)
	got := labels(invoiceTotalsRows(p.Invoice, p.Totals))
	assert.Equal(t, []string{"Flete internacional=100.00", "Seguro internacional=20.00", "Gastos aduaneros=0.00", "Otros gastos de transporte=5.00", "VALOR TOTAL=1375.00"}, got[len(got)-5:])
}

func TestLocalInvoicePrintsNoNewBlocks(t *testing.T) {
	texts := strings.Join(render1(t, renderers["invoice"].render, testdata(t, "authorized", "invoice_01.xml")), "|")
	for _, s := range []string{"Comercio exterior", "Flete internacional", "Seguro internacional", "Gastos aduaneros", "Otros gastos de transporte", "Comprobantes de reembolso", "Guía Remisión"} {
		assert.NotContains(t, texts, s)
	}
}

func TestReimbursementVouchersTable(t *testing.T) {
	for name, c := range map[string]struct {
		golden string
		render renderFunc
		key    string
	}{
		"invoice":             {"invoice_01_reimbursement.golden.xml", renderers["invoice"].render, ""},
		"purchase settlement": {"purchase_settlement_03_reimbursement.golden.xml", renderSettlement, ""},
	} {
		t.Run(name, func(t *testing.T) {
			texts := render1(t, c.render, authorizedGolden(t, c.golden, goldenKey(t, c.golden)))
			i := slices.Index(texts, "Comprobantes de reembolso")
			require.GreaterOrEqual(t, i, 0)
			end := slices.Index(texts[i:], "1790000000001")
			require.Greater(t, end, 0)
			assert.Equal(t, "Identificación Documento Fecha Base imponible Impuesto Total", strings.Join(texts[i+1:i+end], " "))
			assert.Equal(t, []string{"1790000000001", "FACTURA 001-002-000000045", "10/11/2026", "100.00", "15.00", "115.00"}, texts[i+end:i+end+6])
			items := slices.IndexFunc(texts, func(s string) bool { return strings.HasPrefix(s, "Cód.") })
			assert.Less(t, items, i, "the vouchers come under the detail")
			assert.Less(t, i, slices.Index(texts, "Forma de pago"))
		})
	}
}

func TestReimbursementRowSumsEveryTax(t *testing.T) {
	r := sri.Reimbursement{SupplierID: "1790000000001", DocType: sri.DocInvoice, Number: "001-002-000000045",
		Taxes: []sri.Tax{{Kind: sri.TaxVAT, Code: "4", Base: decimal.RequireFromString("100.00"), Amount: decimal.RequireFromString("15.00")}, {Kind: sri.TaxVAT, Code: "0", Base: decimal.RequireFromString("20.00"), Amount: decimal.RequireFromString("0.00")}}}
	assert.Equal(t, []string{"1790000000001", "FACTURA 001-002-000000045", "", "120.00", "15.00", "135.00"}, reimbursementCells(r))
}

func TestWithholdingPrintsISD(t *testing.T) {
	b := testdata(t, "read", "retencion_200_isd.xml")
	key := regexp.MustCompile(`<claveAcceso>(\d{49})</claveAcceso>`).FindSubmatch(b)
	require.NotNil(t, key)
	rows, total := withholdingRows(t, render1(t, renderers["withholding"].render, authorizedBytes(t, string(key[1]), b)))
	require.Len(t, rows, 1)
	assert.Equal(t, "ISD", rows[0][5])
	assert.Equal(t, "4580", rows[0][6])
	assert.Equal(t, "50.00", total)
	assert.Equal(t, "RENTA", taxName(sri.WithholdingRenta))
	assert.Equal(t, "IVA", taxName(sri.WithholdingIVA))
	assert.Equal(t, "ISD", taxName(sri.WithholdingISD))
}

// The support's tip is not printed anywhere in the withholding RIDE: the
// retained values are the only rows.
func TestWithholdingSupportTipIsNotARow(t *testing.T) {
	g := "withholding_07_tip.golden.xml"
	texts := render1(t, renderers["withholding"].render, authorizedGolden(t, g, goldenKey(t, g)))
	rows, total := withholdingRows(t, texts)
	require.Len(t, rows, 1)
	assert.Equal(t, "RENTA", rows[0][5])
	assert.Equal(t, "2.00", total)
	assert.NotContains(t, strings.Join(texts, "|"), "Propina")
}

func TestDebitNoteWithICEAndIRBPNR(t *testing.T) {
	g := string(testdata(t, "golden", "debit_note_05_ice.golden.xml"))
	g = strings.Replace(g, "</impuestos>", "<impuesto><codigo>5</codigo><codigoPorcentaje>5001</codigoPorcentaje><tarifa>0.02</tarifa><baseImponible>10.00</baseImponible><valor>0.20</valor></impuesto></impuestos>", 1)
	g = strings.ReplaceAll(g, "126.50", "126.70")
	texts := render1(t, renderDebitNote, authorizedBytes(t, "2011202605179000000200110010010000000091234567811", []byte(g)))
	i := slices.Index(texts, "Subtotal 15 %")
	require.GreaterOrEqual(t, i, 0)
	want := []string{"Subtotal 15 %", "Subtotal sin impuestos", "ICE", "IVA 15 %", "IRBPNR", "VALOR TOTAL",
		"100.00", "100.00", "10.00", "16.50", "0.20", "126.70"}
	assert.Equal(t, want, texts[i:i+len(want)])
}

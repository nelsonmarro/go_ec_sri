package sri

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// unmodeledOf parses data with the reader of the document type named by the
// file name prefix and returns its Unmodeled.
func unmodeledOf(t *testing.T, kind string, data []byte) []string {
	t.Helper()
	switch {
	case strings.HasPrefix(kind, "invoice"), strings.HasPrefix(kind, "factura"):
		p, err := ParseInvoice(data)
		require.NoError(t, err, kind)
		return p.Unmodeled
	case strings.HasPrefix(kind, "credit_note"):
		p, err := ParseCreditNote(data)
		require.NoError(t, err, kind)
		return p.Unmodeled
	case strings.HasPrefix(kind, "debit_note"):
		p, err := ParseDebitNote(data)
		require.NoError(t, err, kind)
		return p.Unmodeled
	case strings.HasPrefix(kind, "purchase_settlement"):
		p, err := ParsePurchaseSettlement(data)
		require.NoError(t, err, kind)
		return p.Unmodeled
	case strings.HasPrefix(kind, "delivery_guide"):
		p, err := ParseDeliveryGuide(data)
		require.NoError(t, err, kind)
		return p.Unmodeled
	case strings.HasPrefix(kind, "withholding"):
		p, err := ParseWithholding(data)
		require.NoError(t, err, kind)
		return p.Unmodeled
	}
	t.Fatalf("no reader for %s", kind)
	return nil
}

// Regression guard: everything the library emits reads back with nothing
// unmodeled. It keeps the set of known elements in step with the writers.
func TestUnmodeledEmptyOnEveryGoldenAndSample(t *testing.T) {
	var files []string
	for _, pattern := range []string{"golden/*.xml", "authorized/*.xml"} {
		m, err := filepath.Glob(filepath.Join("testdata", pattern))
		require.NoError(t, err)
		files = append(files, m...)
	}
	require.GreaterOrEqual(t, len(files), 31, "the glob must find every golden and sample")
	for _, f := range files {
		data, err := os.ReadFile(f)
		require.NoError(t, err)
		assert.Empty(t, unmodeledOf(t, filepath.Base(f), data), f)
		assert.True(t, reproducibleOf(t, filepath.Base(f), data), f)
	}
}

// reproducibleOf parses data like unmodeledOf and returns Reproducible().
func reproducibleOf(t *testing.T, kind string, data []byte) bool {
	t.Helper()
	switch {
	case strings.HasPrefix(kind, "invoice"), strings.HasPrefix(kind, "factura"):
		p, err := ParseInvoice(data)
		require.NoError(t, err, kind)
		return p.Reproducible()
	case strings.HasPrefix(kind, "credit_note"):
		p, err := ParseCreditNote(data)
		require.NoError(t, err, kind)
		return p.Reproducible()
	case strings.HasPrefix(kind, "debit_note"):
		p, err := ParseDebitNote(data)
		require.NoError(t, err, kind)
		return p.Reproducible()
	case strings.HasPrefix(kind, "purchase_settlement"):
		p, err := ParsePurchaseSettlement(data)
		require.NoError(t, err, kind)
		return p.Reproducible()
	case strings.HasPrefix(kind, "delivery_guide"):
		p, err := ParseDeliveryGuide(data)
		require.NoError(t, err, kind)
		return p.Reproducible()
	case strings.HasPrefix(kind, "withholding"):
		p, err := ParseWithholding(data)
		require.NoError(t, err, kind)
		return p.Reproducible()
	}
	t.Fatalf("no reader for %s", kind)
	return false
}

func TestUnmodeledSubsidyFixture(t *testing.T) {
	got := unmodeledOf(t, "factura", readFile(t, "read", "factura_subsidio.xml"))
	assert.Equal(t, []string{"infoFactura/totalSubsidio", "detalles/detalle/precioSinSubsidio"}, got)
}

func TestUnmodeledWithholdingDividendsNotTheirChildren(t *testing.T) {
	g := string(readGolden(t, "withholding_07.golden.xml"))
	x := strings.Replace(g, "</retencion>", "<dividendos><fechaPagoDiv>01/11/2026</fechaPagoDiv><imRentaSoc>1.00</imRentaSoc></dividendos></retencion>", 1)
	require.NotEqual(t, g, x)
	assert.Equal(t, []string{"docsSustento/docSustento/retenciones/retencion/dividendos"}, unmodeledOf(t, "withholding", []byte(x)))
}

func TestUnmodeledSkipsSignature(t *testing.T) {
	g := string(readGolden(t, "invoice_01.golden.xml"))
	sig := `<ds:Signature xmlns:ds="http://www.w3.org/2000/09/xmldsig#" Id="Signature1"><ds:SignedInfo><ds:Reference URI="#comprobante"/></ds:SignedInfo><ds:SignatureValue>AAAA</ds:SignatureValue><ds:KeyInfo><ds:X509Data/></ds:KeyInfo></ds:Signature>`
	x := strings.Replace(g, "</factura>", sig+"</factura>", 1)
	require.NotEqual(t, g, x)
	assert.Empty(t, unmodeledOf(t, "invoice", []byte(x)))
	// ... also inside the envelope, as the SRI returns it.
	env := `<autorizacion><estado>AUTORIZADO</estado><numeroAutorizacion>1</numeroAutorizacion><comprobante><![CDATA[` + x + `]]></comprobante></autorizacion>`
	assert.Empty(t, unmodeledOf(t, "invoice", []byte(env)))
}

func TestUnmodeledNameRepeatedInSeveralLinesAppearsOnce(t *testing.T) {
	g := string(readGolden(t, "invoice_01_rates.golden.xml"))
	x := strings.ReplaceAll(g, "</precioUnitario>", "</precioUnitario><precioSinSubsidio>1.000000</precioSinSubsidio>")
	require.GreaterOrEqual(t, strings.Count(x, "<precioSinSubsidio>"), 3)
	assert.Equal(t, []string{"detalles/detalle/precioSinSubsidio"}, unmodeledOf(t, "invoice", []byte(x)))
}

// Elements the XSDs define and the library does not model, one per type.
func TestUnmodeledEveryDocumentType(t *testing.T) {
	cases := []struct{ golden, anchor, add, want string }{
		{"invoice_01.golden.xml", "</obligadoContabilidad>", "<contribuyenteRimpeX>1</contribuyenteRimpeX>", "infoFactura/contribuyenteRimpeX"},
		{"invoice_01.golden.xml", "</moneda>", "<compensaciones><compensacion><codigo>1</codigo><tarifa>1</tarifa><valor>1.00</valor></compensacion></compensaciones><maquinaFiscal><marca>M</marca></maquinaFiscal>", "infoFactura/compensaciones"},
		{"credit_note_04.golden.xml", "</moneda>", "<rise>x</rise>", "infoNotaCredito/rise"},
		{"debit_note_05.golden.xml", "</obligadoContabilidad>", "<rise>x</rise>", "infoNotaDebito/rise"},
		{"purchase_settlement_03.golden.xml", "</moneda>", "<maquinaFiscal><marca>M</marca></maquinaFiscal>", "infoLiquidacionCompra/maquinaFiscal"},
		{"delivery_guide_06.golden.xml", "</placa>", "<rise>x</rise>", "infoGuiaRemision/rise"},
		{"withholding_07.golden.xml", "</periodoFiscal>", "<rise>x</rise>", "infoCompRetencion/rise"},
	}
	for _, c := range cases {
		g := string(readGolden(t, c.golden))
		require.Contains(t, g, c.anchor, c.golden)
		x := strings.Replace(g, c.anchor, c.anchor+c.add, 1)
		got := unmodeledOf(t, c.golden, []byte(x))
		require.NotEmpty(t, got, c.golden)
		assert.Equal(t, c.want, got[0], c.golden)
	}
}

func TestUnmodeledInvoiceSiblingBlocks(t *testing.T) {
	g := string(readGolden(t, "invoice_01.golden.xml"))
	x := strings.Replace(g, "</detalles>", "</detalles><retenciones><retencion><codigo>4</codigo></retencion></retenciones>", 1)
	x = strings.Replace(x, "</moneda>", "</moneda><tipoNegociable><correo>a@b.c</correo></tipoNegociable><otrosRubrosTerceros><rubro><concepto>x</concepto></rubro></otrosRubrosTerceros>", 1)
	assert.Equal(t, []string{"infoFactura/tipoNegociable", "infoFactura/otrosRubrosTerceros", "retenciones"}, unmodeledOf(t, "invoice", []byte(x)))
}

// Mapped elements that are dropped need their own check: the generic walk
// does not see them.
func TestUnmodeledExportElementsWithoutComercioExterior(t *testing.T) {
	g := string(readGolden(t, "invoice_01.golden.xml"))
	for _, el := range []string{"incoTermFactura", "lugarIncoTerm", "paisOrigen", "puertoEmbarque", "puertoDestino", "paisDestino", "paisAdquisicion",
		"incoTermTotalSinImpuestos", "fleteInternacional", "seguroInternacional", "gastosAduaneros", "gastosTransporteOtros"} {
		x := strings.Replace(g, "</moneda>", "</moneda><"+el+">1</"+el+">", 1)
		assert.Equal(t, []string{UnmodeledNoteExportWithoutComercioExterior}, unmodeledOf(t, "invoice", []byte(x)), el)
	}
	// With the comercioExterior they are modelled.
	assert.Empty(t, unmodeledOf(t, "invoice", readGolden(t, "invoice_01_export.golden.xml")))
}

func TestUnmodeledReimbursements(t *testing.T) {
	g := string(readGolden(t, "invoice_01_reimbursement.golden.xml"))
	t.Run("compensations are listed, not an error", func(t *testing.T) {
		x := strings.Replace(g, "</detalleImpuestos></reembolsoDetalle>", "</detalleImpuestos><compensacionesReembolso><compensacionReembolso><codigo>1</codigo></compensacionReembolso></compensacionesReembolso></reembolsoDetalle>", 1)
		require.NotEqual(t, g, x)
		p, err := ParseInvoice([]byte(x))
		require.NoError(t, err)
		assert.Equal(t, []string{"reembolsos/reembolsoDetalle/compensacionesReembolso"}, p.Unmodeled)
		require.Len(t, p.Invoice.Reimbursements, 1)
	})
	t.Run("an empty reembolsos block is listed", func(t *testing.T) {
		inv := string(readGolden(t, "invoice_01.golden.xml"))
		x := strings.Replace(inv, "</factura>", "<reembolsos></reembolsos></factura>", 1)
		assert.Equal(t, []string{"reembolsos"}, unmodeledOf(t, "invoice", []byte(x)))
		x = strings.Replace(inv, "</factura>", "<reembolsos/></factura>", 1)
		assert.Equal(t, []string{"reembolsos"}, unmodeledOf(t, "invoice", []byte(x)))
	})
}

func TestUnmodeledDebitNoteUnknownTaxIsAnError(t *testing.T) {
	g := string(readGolden(t, "debit_note_05.golden.xml"))
	x := strings.Replace(g, "<codigoPorcentaje>4</codigoPorcentaje>", "<codigoPorcentaje>99</codigoPorcentaje>", 1)
	require.NotEqual(t, g, x)
	p, err := ParseDebitNote([]byte(x))
	assert.Nil(t, p)
	require.EqualError(t, err, `no se pudo leer la nota de débito: el comprobante tiene un impuesto que esta versión no lee: "2/99"`)
}

func TestUnmodeledDebitNotePrintedVATACentAway(t *testing.T) {
	g := string(readGolden(t, "debit_note_05.golden.xml"))
	x := strings.Replace(g, "<valor>1.50</valor>", "<valor>1.51</valor>", -1)
	x = strings.Replace(x, "<valorTotal>16.50", "<valorTotal>16.51", 1)
	require.NotEqual(t, g, x)
	assert.Equal(t, []string{UnmodeledNoteDebitNoteVATDiffers}, unmodeledOf(t, "debit_note", []byte(x)))
}

func TestUnmodeledCreditNoteVATNotKept(t *testing.T) {
	g := string(readGolden(t, "credit_note_04.golden.xml"))
	t.Run("two cents off is not kept", func(t *testing.T) {
		x := strings.Replace(g, "<baseImponible>100.00</baseImponible><valor>15.00</valor></totalImpuesto>", "<baseImponible>100.00</baseImponible><valor>15.02</valor></totalImpuesto>", 1)
		require.NotEqual(t, g, x)
		assert.Contains(t, unmodeledOf(t, "credit_note", []byte(x)), UnmodeledNoteCreditNoteVATNotKept)
	})
	t.Run("a base that differs is not kept", func(t *testing.T) {
		x := strings.Replace(g, "<baseImponible>100.00</baseImponible><valor>15.00</valor></totalImpuesto>", "<baseImponible>100.50</baseImponible><valor>15.00</valor></totalImpuesto>", 1)
		require.NotEqual(t, g, x)
		assert.Contains(t, unmodeledOf(t, "credit_note", []byte(x)), UnmodeledNoteCreditNoteVATNotKept)
	})
	t.Run("one cent is kept in ExactVAT and is not flagged", func(t *testing.T) {
		b, err := CreditNoteXML(adjustedNote([]Line{line("1", "33.33", "0", VAT15)}, VATAmount{Code: VAT15, Amount: dec("5.01")}))
		require.NoError(t, err)
		assert.Empty(t, unmodeledOf(t, "credit_note", b.XML))
	})
}

func TestUnmodeledCreditNoteLineSpreadDiffers(t *testing.T) {
	two := []Line{line("1", "10.00", "0", VAT15), line("1", "10.00", "0", VAT15)}
	b, err := CreditNoteXML(adjustedNote(two, VATAmount{Code: VAT15, Amount: dec("3.01")}))
	require.NoError(t, err)
	assert.Empty(t, unmodeledOf(t, "credit_note", b.XML), "the library's own spread")
	// Another system puts the cent on the other line.
	doc := strings.NewReplacer("<valor>1.51</valor>", "<valor>@@</valor>", "<valor>1.50</valor>", "<valor>1.51</valor>").Replace(string(b.XML))
	doc = strings.Replace(doc, "<valor>@@</valor>", "<valor>1.50</valor>", 1)
	require.NotEqual(t, string(b.XML), doc)
	assert.Equal(t, []string{UnmodeledNoteCreditNoteLineVATSpread}, unmodeledOf(t, "credit_note", []byte(doc)))
}

func TestUnmodeledWithholdingSupportSubtotalDiffers(t *testing.T) {
	g := string(readGolden(t, "withholding_07.golden.xml"))
	x := strings.Replace(g, "<totalSinImpuestos>120.00<", "<totalSinImpuestos>118.00<", 1)
	require.NotEqual(t, g, x)
	assert.Equal(t, []string{UnmodeledNoteWithholdingSupportSubtotal}, unmodeledOf(t, "withholding", []byte(x)))
	// A value that is not a number is flagged too, not an error.
	x = strings.Replace(g, "<totalSinImpuestos>120.00<", "<totalSinImpuestos>abc<", 1)
	assert.Equal(t, []string{UnmodeledNoteWithholdingSupportSubtotal}, unmodeledOf(t, "withholding", []byte(x)))
	// The ICE golden prints the VAT bases minus the ICE, as the library does.
	assert.Empty(t, unmodeledOf(t, "withholding", readGolden(t, "withholding_07_ice.golden.xml")))
}

func TestUnmodeledPathFormat(t *testing.T) {
	g := string(readGolden(t, "invoice_01.golden.xml"))
	t.Run("nil when there is nothing to report", func(t *testing.T) {
		assert.Nil(t, unmodeledOf(t, "invoice", []byte(g)))
	})
	t.Run("namespace prefix dropped, no leading slash, root omitted", func(t *testing.T) {
		x := strings.Replace(g, "</moneda>", `</moneda><x:rise xmlns:x="urn:other">1</x:rise>`, 1)
		require.NotEqual(t, g, x)
		assert.Equal(t, []string{"infoFactura/rise"}, unmodeledOf(t, "invoice", []byte(x)))
	})
	t.Run("document order of first occurrence", func(t *testing.T) {
		x := strings.Replace(g, "</moneda>", "</moneda><zeta>1</zeta><alfa>1</alfa><zeta>2</zeta>", 1)
		assert.Equal(t, []string{"infoFactura/zeta", "infoFactura/alfa"}, unmodeledOf(t, "invoice", []byte(x)))
	})
	t.Run("an unknown element nested in an unknown one is not listed", func(t *testing.T) {
		x := strings.Replace(g, "</moneda>", "</moneda><outer><inner><deep/></inner></outer>", 1)
		assert.Equal(t, []string{"infoFactura/outer"}, unmodeledOf(t, "invoice", []byte(x)))
	})
	t.Run("notes come after paths", func(t *testing.T) {
		x := strings.Replace(g, "</moneda>", "</moneda><paisOrigen>1</paisOrigen><rise>1</rise>", 1)
		assert.Equal(t, []string{"infoFactura/rise", UnmodeledNoteExportWithoutComercioExterior}, unmodeledOf(t, "invoice", []byte(x)))
	})
	t.Run("a name with a colon in it is not a document, so no path has one", func(t *testing.T) {
		x := strings.Replace(g, "</moneda>", "</moneda><note:x:y>1</note:x:y>", 1)
		_, err := ParseInvoice([]byte(x))
		assert.Error(t, err)
	})
}

func TestUnmodeledSignatureOnlyInXMLDSigNamespace(t *testing.T) {
	g := string(readGolden(t, "invoice_01.golden.xml"))
	for name, sig := range map[string]string{
		"other namespace": `<Signature xmlns="urn:other"><a/></Signature>`,
		"no namespace":    `<Signature><a/></Signature>`,
		"prefix other":    `<ds:Signature xmlns:ds="urn:other"><a/></ds:Signature>`,
	} {
		x := strings.Replace(g, "</factura>", sig+"</factura>", 1)
		require.NotEqual(t, g, x)
		assert.Equal(t, []string{"Signature"}, unmodeledOf(t, "invoice", []byte(x)), name)
	}
	sig := `<Signature xmlns="http://www.w3.org/2000/09/xmldsig#"><a/></Signature>`
	assert.Empty(t, unmodeledOf(t, "invoice", []byte(strings.Replace(g, "</factura>", sig+"</factura>", 1))))
}

func TestReproducible(t *testing.T) {
	g := string(readGolden(t, "invoice_01_reimbursement.golden.xml"))
	x := strings.Replace(g, "</detalleImpuestos></reembolsoDetalle>", "</detalleImpuestos><compensacionesReembolso><compensacionReembolso><codigo>1</codigo></compensacionReembolso></compensacionesReembolso></reembolsoDetalle>", 1)
	p, err := ParseInvoice([]byte(x))
	require.NoError(t, err)
	assert.False(t, p.Reproducible())

	cg := string(readGolden(t, "credit_note_04.golden.xml"))
	cx := strings.Replace(cg, "<baseImponible>100.00</baseImponible><valor>15.00</valor></totalImpuesto>", "<baseImponible>100.00</baseImponible><valor>15.02</valor></totalImpuesto>", 1)
	require.NotEqual(t, cg, cx)
	cn, err := ParseCreditNote([]byte(cx))
	require.NoError(t, err)
	assert.False(t, cn.Reproducible())

	assert.False(t, (&ParsedDebitNote{Unmodeled: []string{"x"}}).Reproducible())
	assert.False(t, (&ParsedPurchaseSettlement{Unmodeled: []string{"x"}}).Reproducible())
	assert.False(t, (&ParsedDeliveryGuide{Unmodeled: []string{"x"}}).Reproducible())
	assert.False(t, (&ParsedWithholding{Unmodeled: []string{"x"}}).Reproducible())
	assert.False(t, ParsedWithholding{}.Reproducible(), "a zero value does not validate")
}

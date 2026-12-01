package sri

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mutate replaces old by new once in the golden and requires the change.
func mutate(t *testing.T, golden, old, new string) []byte {
	t.Helper()
	g := string(readGolden(t, golden))
	require.Contains(t, g, old, golden)
	return []byte(strings.Replace(g, old, new, 1))
}

// Every counter-example of the final review: the value reads, Reproducible is
// false and Unmodeled names the reason.
func TestReproducibleCounterExamples(t *testing.T) {
	const (
		inv   = "invoice_01.golden.xml"
		rates = "invoice_01_rates.golden.xml"
		cn    = "credit_note_04.golden.xml"
		dn    = "debit_note_05.golden.xml"
		ps    = "purchase_settlement_03.golden.xml"
		wh    = "withholding_07.golden.xml"
	)
	rimpe := "<contribuyenteRimpe>REGIMEN CUALQUIERA</contribuyenteRimpe>"
	cases := []struct {
		name, kind string
		xml        []byte
		want       string
	}{
		{"invoice total discount", inv, mutate(t, inv, "<totalDescuento>2.00</totalDescuento>", "<totalDescuento>3.00</totalDescuento>"), UnmodeledNoteTotalsDiffer},
		{"invoice subtotal", inv, mutate(t, inv, "<totalSinImpuestos>118.00</totalSinImpuestos>", "<totalSinImpuestos>119.00</totalSinImpuestos>"), UnmodeledNoteTotalsDiffer},
		{"invoice total", inv, mutate(t, inv, "<importeTotal>133.00</importeTotal>", "<importeTotal>134.00</importeTotal>"), UnmodeledNoteTotalsDiffer},
		{"invoice line VAT spread", rates, mutate(t, rates, "<valor>15.00</valor></impuesto>", "<valor>15.01</valor></impuesto>"), UnmodeledNoteTotalsDiffer},
		{"invoice VAT entries merged", rates, mutate(t, rates, "<baseImponible>100.00</baseImponible><tarifa>15</tarifa><valor>15.00</valor></totalImpuesto>",
			"<baseImponible>60.00</baseImponible><tarifa>15</tarifa><valor>9.00</valor></totalImpuesto><totalImpuesto><codigo>2</codigo><codigoPorcentaje>4</codigoPorcentaje><baseImponible>40.00</baseImponible><tarifa>15</tarifa><valor>6.00</valor></totalImpuesto>"), UnmodeledNoteTotalsDiffer},
		{"invoice currency", inv, mutate(t, inv, "<moneda>DOLAR</moneda>", "<moneda>EURO</moneda>"), UnmodeledNoteValueNotKept},
		{"invoice rimpe legend", inv, mutate(t, inv, "</dirMatriz>", "</dirMatriz>"+rimpe), UnmodeledNoteValueNotKept},
		{"invoice term in months", inv, mutate(t, inv, "<unidadTiempo>dias</unidadTiempo>", "<unidadTiempo>meses</unidadTiempo>"), UnmodeledNoteValueNotKept},
		{"invoice text whitespace", inv, mutate(t, inv, "CLIENTE &amp; HIJOS S.A.", "CLIENTE  &amp; HIJOS S.A."), UnmodeledNoteValueNotKept},
		{"invoice emission type", inv, mutate(t, inv, "<tipoEmision>1</tipoEmision>", "<tipoEmision>2</tipoEmision>"), UnmodeledNoteValueNotKept},
		{"invoice accounting flag", inv, mutate(t, inv, "<obligadoContabilidad>SI</obligadoContabilidad>", "<obligadoContabilidad>si</obligadoContabilidad>"), UnmodeledNoteValueNotKept},
		{"credit note subtotal", cn, mutate(t, cn, "<totalSinImpuestos>118.00</totalSinImpuestos>", "<totalSinImpuestos>119.00</totalSinImpuestos>"), UnmodeledNoteTotalsDiffer},
		{"credit note total", cn, mutate(t, cn, "<valorModificacion>133.00</valorModificacion>", "<valorModificacion>134.00</valorModificacion>"), UnmodeledNoteTotalsDiffer},
		{"credit note currency", cn, mutate(t, cn, "<moneda>DOLAR</moneda>", "<moneda>EURO</moneda>"), UnmodeledNoteValueNotKept},
		{"debit note total", dn, mutate(t, dn, "<valorTotal>16.50</valorTotal>", "<valorTotal>17.50</valorTotal>"), UnmodeledNoteTotalsDiffer},
		{"debit note subtotal", dn, mutate(t, dn, "<totalSinImpuestos>15.00</totalSinImpuestos>", "<totalSinImpuestos>14.00</totalSinImpuestos>"), UnmodeledNoteTotalsDiffer},
		{"settlement discount", ps, mutate(t, ps, "<totalDescuento>0.00</totalDescuento>", "<totalDescuento>2.00</totalDescuento>"), UnmodeledNoteTotalsDiffer},
		{"settlement currency", ps, mutate(t, ps, "<moneda>DOLAR</moneda>", "<moneda>EURO</moneda>"), UnmodeledNoteValueNotKept},
		{"withholding impuestos beside docsSustento", wh, mutate(t, wh, "</docsSustento>",
			"</docsSustento><impuestos><impuesto><codigo>1</codigo><codigoRetencion>312</codigoRetencion><baseImponible>1.00</baseImponible><porcentajeRetener>2</porcentajeRetener><valorRetenido>0.02</valorRetenido><codDocSustento>01</codDocSustento><numDocSustento>001001000000123</numDocSustento></impuesto></impuestos>"), UnmodeledNoteWithholdingImpuestosBesideDocsSustento},
		{"withholding foreign fields under 01", wh, mutate(t, wh, "<pagoLocExt>01</pagoLocExt>", "<pagoLocExt>01</pagoLocExt><tipoRegi>01</tipoRegi><paisEfecPago>110</paisEfecPago>"), UnmodeledNoteValueNotKept},
		{"withholding payment location unknown", wh, mutate(t, wh, "<pagoLocExt>01</pagoLocExt>", "<pagoLocExt>03</pagoLocExt>"), UnmodeledNoteValueNotKept},
		{"withholding parteRel flag", wh, mutate(t, wh, "<parteRel>NO</parteRel>", "<parteRel>no</parteRel>"), UnmodeledNoteValueNotKept},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assert.Contains(t, unmodeledOf(t, c.kind, c.xml), c.want)
			assert.False(t, reproducibleOf(t, c.kind, c.xml))
		})
	}
}

// A cause that a specific note already reports is not reported a second time.
func TestReproducibleNoDoubleReport(t *testing.T) {
	cn := mutate(t, "credit_note_04.golden.xml", "<baseImponible>100.00</baseImponible><valor>15.00</valor></totalImpuesto>", "<baseImponible>100.00</baseImponible><valor>15.02</valor></totalImpuesto>")
	cn = []byte(strings.Replace(string(cn), "<valorModificacion>133.00", "<valorModificacion>133.02", 1))
	assert.Equal(t, []string{UnmodeledNoteCreditNoteVATNotKept}, unmodeledOf(t, "credit_note", cn))
	dn := strings.Replace(string(readGolden(t, "debit_note_05.golden.xml")), "<valor>1.50</valor>", "<valor>1.51</valor>", -1)
	dn = strings.Replace(dn, "<valorTotal>16.50", "<valorTotal>16.51", 1)
	assert.Equal(t, []string{UnmodeledNoteDebitNoteVATDiffers}, unmodeledOf(t, "debit_note", []byte(dn)))
}

// Reproducible also needs a document that validates: the fixtures that the
// writers refuse (ISD, version 1.0.0) are not reproducible, and a zero value
// is not either.
func TestReproducibleNeedsValidate(t *testing.T) {
	for _, f := range []string{"retencion_200_isd.xml", "retencion_100_dos_sustentos.xml", "retencion_100_latin1.xml"} {
		p, err := ParseWithholding(readFile(t, "read", f))
		require.NoError(t, err, f)
		assert.False(t, p.Reproducible(), f)
	}
	assert.False(t, ParsedInvoice{}.Reproducible())
	assert.False(t, ParsedCreditNote{}.Reproducible())
	assert.False(t, ParsedDebitNote{}.Reproducible())
	assert.False(t, ParsedPurchaseSettlement{}.Reproducible())
	assert.False(t, ParsedDeliveryGuide{}.Reproducible())
	assert.False(t, ParsedWithholding{}.Reproducible())
}

// The 1.0.0 withholding supports are grouped in linear time (the grouping
// alone, not the XML decoding, which is linear too but dominates).
func TestReadSupportsV100ManyTaxesIsFast(t *testing.T) {
	taxes := make([]readTaxV100, 20000)
	for i := range taxes {
		taxes[i] = readTaxV100{
			xmlRetencion:   xmlRetencion{Codigo: "1", CodigoRetencion: "312", BaseImponible: "1.00", PorcentajeRetener: "2", ValorRetenido: "0.02"},
			CodDocSustento: "01", NumDocSustento: fmt.Sprintf("%015d", i),
		}
	}
	t0 := time.Now()
	out, err := readSupportsV100(taxes)
	require.NoError(t, err)
	assert.Less(t, time.Since(t0), time.Second)
	require.Len(t, out, 20000)
	assert.Equal(t, "000-000-000000000", out[0].Number)
	assert.Equal(t, "000-000-000019999", out[19999].Number)
	// Taxes of one document are grouped, in order of first appearance.
	taxes = append(taxes, taxes[0], taxes[1])
	out, err = readSupportsV100(taxes)
	require.NoError(t, err)
	require.Len(t, out, 20000)
	assert.Len(t, out[0].Lines, 2)
	assert.Len(t, out[1].Lines, 2)
}

func TestParsePaymentTermBounds(t *testing.T) {
	const inv = "invoice_01.golden.xml"
	for _, c := range []struct{ plazo, unit string }{
		{"99999999999999999999", "dias"},
		{"9223372036854775807", "meses"},
		{"4000000000000", "meses"}, // × 30 is above the schema limit
		{"100000000000000", "dias"},
	} {
		x := mutate(t, inv, "<plazo>30</plazo><unidadTiempo>dias</unidadTiempo>", "<plazo>"+c.plazo+"</plazo><unidadTiempo>"+c.unit+"</unidadTiempo>")
		_, err := ParseInvoice(x)
		require.Error(t, err, c.plazo)
		assert.Contains(t, err.Error(), "el plazo no es válido", c.plazo)
	}
}

// The printed VAT tarifa is compared wherever it is printed.
func TestReproducibleVATTarifaPrinted(t *testing.T) {
	const (
		inv = "invoice_01.golden.xml"
		ps  = "purchase_settlement_03.golden.xml"
		dn  = "debit_note_05.golden.xml"
	)
	tot4 := "<codigoPorcentaje>4</codigoPorcentaje><baseImponible>100.00</baseImponible><tarifa>15</tarifa>"
	line4 := "<codigoPorcentaje>4</codigoPorcentaje><tarifa>15</tarifa><baseImponible>100.00</baseImponible><valor>15.00</valor>"
	tot8 := "<codigoPorcentaje>8</codigoPorcentaje><baseImponible>100.00</baseImponible><tarifa>%s</tarifa><valor>15.00</valor>"
	line8 := "<codigoPorcentaje>8</codigoPorcentaje><tarifa>%s</tarifa><baseImponible>100.00</baseImponible><valor>15.00</valor>"
	code8 := func(tarifa string) []byte {
		d := strings.Replace(string(mutate(t, inv, line4, fmt.Sprintf(line8, tarifa))), tot4+"<valor>15.00</valor>", fmt.Sprintf(tot8, tarifa), 1)
		return []byte(d)
	}
	cases := []struct {
		name, kind string
		xml        []byte
	}{
		{"invoice totals", inv, mutate(t, inv, tot4, "<codigoPorcentaje>4</codigoPorcentaje><baseImponible>100.00</baseImponible><tarifa>0</tarifa>")},
		{"settlement totals", ps, mutate(t, ps, "<codigoPorcentaje>0</codigoPorcentaje><baseImponible>125.00</baseImponible><tarifa>0</tarifa>", "<codigoPorcentaje>0</codigoPorcentaje><baseImponible>125.00</baseImponible><tarifa>5</tarifa>")},
		{"debit note impuestos", dn, mutate(t, dn, "<codigoPorcentaje>0</codigoPorcentaje><tarifa>0</tarifa><baseImponible>5.00", "<codigoPorcentaje>0</codigoPorcentaje><tarifa>5</tarifa><baseImponible>5.00")},
		{"code 8 with another tarifa", inv, code8("10")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assert.Contains(t, unmodeledOf(t, c.kind, c.xml), UnmodeledNoteValueNotKept)
			assert.False(t, reproducibleOf(t, c.kind, c.xml))
		})
	}
	// Code 8 with its catalog tarifa is not a difference of tarifa.
	assert.NotContains(t, unmodeledOf(t, inv, code8("8")), UnmodeledNoteValueNotKept)
	// A line with a tarifa that is not its code's is refused when read.
	_, err := ParseInvoice(mutate(t, inv, line4, "<codigoPorcentaje>4</codigoPorcentaje><tarifa>0</tarifa><baseImponible>100.00</baseImponible><valor>15.00</valor>"))
	assert.Error(t, err)
}

// A delivery guide recipient with a part of the support keeps it and is not
// reproducible (re-issuing prints the type 01 that was not there).
func TestReproducibleGuideSupportWithoutType(t *testing.T) {
	const g = "delivery_guide_06.golden.xml"
	for _, drop := range []string{"<codDocSustento>01</codDocSustento>"} {
		x := mutate(t, g, drop, "")
		p, err := ParseDeliveryGuide(x)
		require.NoError(t, err)
		require.NotNil(t, p.DeliveryGuide.Recipients[0].Support)
		assert.Equal(t, "001-001-000000007", p.DeliveryGuide.Recipients[0].Support.Number)
		assert.False(t, p.Reproducible())
	}
	// Only the date: the value keeps what there is and Validate refuses it.
	x := mutate(t, g, "<numDocSustento>001-001-000000007</numDocSustento>", "")
	x = []byte(strings.Replace(string(x), "<codDocSustento>01</codDocSustento>", "", 1))
	x = []byte(strings.Replace(string(x), "<numAutDocSustento>1811202601179000000200110010010000000071234567818</numAutDocSustento>", "", 1))
	p, err := ParseDeliveryGuide(x)
	require.NoError(t, err)
	assert.NotNil(t, p.DeliveryGuide.Recipients[0].Support)
	assert.False(t, p.Reproducible())
}

// An empty item code is re-issued as GEN: not reproducible; a literal GEN is.
func TestReproducibleEmptyItemCode(t *testing.T) {
	cases := []struct{ name, kind, tag, code string }{
		{"invoice", "invoice_01.golden.xml", "codigoPrincipal", "P-001"},
		{"settlement", "purchase_settlement_03.golden.xml", "codigoPrincipal", "C-001"},
		{"credit note", "credit_note_04.golden.xml", "codigoInterno", "P-001"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			open, end := "<"+c.tag+">", "</"+c.tag+">"
			for _, empty := range []string{open + end, ""} {
				x := mutate(t, c.kind, open+c.code+end, empty)
				assert.Contains(t, unmodeledOf(t, c.kind, x), UnmodeledNoteValueNotKept, empty)
				assert.False(t, reproducibleOf(t, c.kind, x), empty)
			}
			gen := mutate(t, c.kind, open+c.code+end, open+"GEN"+end)
			assert.NotContains(t, unmodeledOf(t, c.kind, gen), UnmodeledNoteValueNotKept)
		})
	}
}

// A VAT amount that changes while the printed total stays is one cause.
func TestReproducibleOneNotePerCause(t *testing.T) {
	cn := mutate(t, "credit_note_04.golden.xml", "<baseImponible>100.00</baseImponible><valor>15.00</valor></totalImpuesto>", "<baseImponible>100.00</baseImponible><valor>15.02</valor></totalImpuesto>")
	assert.Equal(t, []string{UnmodeledNoteCreditNoteVATNotKept}, unmodeledOf(t, "credit_note", cn))
	dn := mutate(t, "debit_note_05.golden.xml", "<valor>1.50</valor>", "<valor>1.51</valor>")
	assert.Equal(t, []string{UnmodeledNoteDebitNoteVATDiffers}, unmodeledOf(t, "debit_note", []byte(strings.Replace(string(dn), "<valor>1.50</valor>", "<valor>1.51</valor>", -1))))
}

// A single-value element repeated under one parent with another value loses
// the first one; the same value twice, or a list, does not.
func TestReproducibleRepeatedScalar(t *testing.T) {
	const inv = "invoice_01.golden.xml"
	x := mutate(t, inv, "<secuencial>", "<secuencial>000000099</secuencial><secuencial>")
	assert.Contains(t, unmodeledOf(t, inv, x), UnmodeledNoteValueNotKept)
	assert.False(t, reproducibleOf(t, inv, x))
}

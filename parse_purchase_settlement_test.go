package sri

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// authorizedSettlement is the envelope of the settlement golden, authorized at
// 15:00 UTC (10:00 in Ecuador). Run with -update to rewrite the sample.
func authorizedSettlement(t *testing.T) Authorization {
	t.Helper()
	return Authorization{Status: StatusAuthorized, AccessKey: settlementKey, Number: settlementKey,
		Date: time.Date(2026, 11, 20, 15, 0, 0, 0, time.UTC), Environment: EnvironmentTest,
		XML: readGolden(t, "purchase_settlement_03.golden.xml")}
}

func TestAuthorizedSettlementSample(t *testing.T) {
	got, err := AuthorizedXML(authorizedSettlement(t))
	require.NoError(t, err)
	path := filepath.Join("testdata", "authorized", "purchase_settlement_03.xml")
	if *update {
		require.NoError(t, os.WriteFile(path, got, 0o644))
	}
	want, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, string(want), string(got))
}

// assertSettlementIsGolden compares the read settlement with the golden input
// field by field. What the XML cannot carry: the issue date comes back at
// midnight in Ecuador's time and amounts keep the printed scale.
func assertSettlementIsGolden(t *testing.T, p *ParsedPurchaseSettlement) {
	t.Helper()
	in := goldenSettlement()
	got := p.PurchaseSettlement
	assert.Equal(t, in.Header.Environment, got.Header.Environment)
	assert.Equal(t, "001", got.Header.Establishment)
	assert.Equal(t, "001", got.Header.EmissionPoint)
	assert.Equal(t, "000000003", got.Header.Sequential)
	assert.Equal(t, settlementKey, got.Header.AccessKey)
	assert.True(t, ecDate(2026, 11, 20).Equal(got.Header.IssueDate), got.Header.IssueDate.String())
	assert.Equal(t, in.Issuer, got.Issuer)
	assert.Equal(t, in.Supplier, got.Supplier)
	require.Len(t, got.Lines, 2)
	for i, want := range in.Lines {
		l := got.Lines[i]
		assert.Equal(t, want.Code, l.Code)
		assert.Equal(t, want.AuxCode, l.AuxCode)
		assert.Equal(t, want.Description, l.Description)
		assert.True(t, want.Quantity.Equal(l.Quantity), "quantity %d: %s", i, l.Quantity)
		assert.True(t, want.UnitPrice.Equal(l.UnitPrice), "price %d: %s", i, l.UnitPrice)
		assert.True(t, want.Discount.Equal(l.Discount), "discount %d: %s", i, l.Discount)
		assert.Equal(t, want.VAT, l.VAT)
		assert.Empty(t, l.OtherTaxes)
	}
	require.Len(t, got.Payments, 1)
	assert.Equal(t, "01", got.Payments[0].Method)
	assertDec(t, "148.00", got.Payments[0].Amount)
	assert.Equal(t, 0, got.Payments[0].TermDays)
	assert.Empty(t, got.Additional)

	tot := p.Totals
	assertDec(t, "145.00", tot.Subtotal, "subtotal")
	assertDec(t, "0.00", tot.Discount, "discount")
	assertDec(t, "3.00", tot.IVA, "iva")
	assertDec(t, "148.00", tot.Total, "total")
	require.Len(t, tot.VAT, 2)
	assert.Equal(t, VAT0, tot.VAT[0].Code)
	assertDec(t, "125.00", tot.VAT[0].Base)
	assertDec(t, "0.00", tot.VAT[0].Amount)
	assert.Equal(t, VAT15, tot.VAT[1].Code)
	assertDec(t, "20.00", tot.VAT[1].Base)
	assertDec(t, "3.00", tot.VAT[1].Amount)
	require.Len(t, tot.Lines, 2)
	assertDec(t, "125.00", tot.Lines[0].Subtotal)
	assertDec(t, "0.00", tot.Lines[0].IVA)
	assertDec(t, "20.00", tot.Lines[1].Subtotal)
	assertDec(t, "3.00", tot.Lines[1].IVA)
	assert.Empty(t, tot.OtherTaxes)
	assert.True(t, tot.Tip.IsZero())
}

func TestParsePurchaseSettlementRoundTrip(t *testing.T) {
	t.Run("envelope", func(t *testing.T) {
		p, err := ParsePurchaseSettlement(readFile(t, "authorized", "purchase_settlement_03.xml"))
		require.NoError(t, err)
		assertSettlementIsGolden(t, p)
		assertInfo(t, p.Authorization, settlementKey, authorizedSettlement(t).Date, EnvironmentTest)
	})
	t.Run("bare receipt, built now from the input", func(t *testing.T) {
		built, err := PurchaseSettlementXML(goldenSettlement())
		require.NoError(t, err)
		p, err := ParsePurchaseSettlement(built.XML)
		require.NoError(t, err)
		assertSettlementIsGolden(t, p)
		assert.Nil(t, p.Authorization)
	})
	t.Run("what is read validates", func(t *testing.T) {
		p, err := ParsePurchaseSettlement(readGolden(t, "purchase_settlement_03.golden.xml"))
		require.NoError(t, err)
		assert.NoError(t, p.PurchaseSettlement.Validate())
	})
	t.Run("payment term, address, accounting and additional fields", func(t *testing.T) {
		in := goldenSettlement()
		in.Issuer.SpecialTaxpayerNumber, in.Issuer.KeepsAccounting = "123", false
		in.Supplier.Address = ""
		in.Payments = []Payment{{Method: "01", Amount: dec("48.00")}, {Method: "19", Amount: dec("100.00"), TermDays: 60}}
		in.Additional = []AdditionalField{{Name: "Correo", Value: "proveedor@ejemplo.com"}}
		built, err := PurchaseSettlementXML(in)
		require.NoError(t, err)
		p, err := ParsePurchaseSettlement(built.XML)
		require.NoError(t, err)
		got := p.PurchaseSettlement
		assert.Equal(t, "123", got.Issuer.SpecialTaxpayerNumber)
		assert.False(t, got.Issuer.KeepsAccounting)
		assert.Equal(t, "", got.Supplier.Address)
		require.Len(t, got.Payments, 2)
		assert.Equal(t, "01", got.Payments[0].Method)
		assert.Equal(t, 0, got.Payments[0].TermDays)
		assert.Equal(t, "19", got.Payments[1].Method)
		assertDec(t, "100.00", got.Payments[1].Amount)
		assert.Equal(t, 60, got.Payments[1].TermDays)
		assert.Equal(t, []AdditionalField{{Name: "Correo", Value: "proveedor@ejemplo.com"}}, got.Additional)
	})
}

// A version 1.0.0 receipt has quantities and prices with 2 decimals.
func TestParsePurchaseSettlementVersion100(t *testing.T) {
	x := string(readGolden(t, "purchase_settlement_03.golden.xml"))
	x = strings.Replace(x, `version="1.1.0"`, `version="1.0.0"`, 1)
	for _, r := range [][2]string{{"10.000000", "10.00"}, {"12.500000", "12.50"}, {"<cantidad>1.000000", "<cantidad>1.00"}, {"20.000000", "20.00"}} {
		x = strings.Replace(x, r[0], r[1], 1)
	}
	require.NotContains(t, x, ".000000")
	p, err := ParsePurchaseSettlement([]byte(x))
	require.NoError(t, err)
	assertSettlementIsGolden(t, p)
}

func TestParsePurchaseSettlementRefuses(t *testing.T) {
	golden := string(readGolden(t, "purchase_settlement_03.golden.xml"))
	const prefix = "no se pudo leer la liquidación de compra: "
	line15 := "<codigo>2</codigo><codigoPorcentaje>4</codigoPorcentaje><tarifa>15</tarifa>"
	total0 := "<codigo>2</codigo><codigoPorcentaje>0</codigoPorcentaje><baseImponible>125.00</baseImponible>"
	cases := map[string]struct{ xml, want string }{
		"an ICE on a line": {strings.Replace(golden, line15, "<codigo>3</codigo><codigoPorcentaje>3051</codigoPorcentaje><tarifa>15</tarifa>", 1),
			`la liquidación de compra tiene un impuesto que su esquema no admite: "3/3051"`},
		"an IRBPNR on a line": {strings.Replace(golden, line15, "<codigo>5</codigo><codigoPorcentaje>5001</codigoPorcentaje><tarifa>15</tarifa>", 1),
			`la liquidación de compra tiene un impuesto que su esquema no admite: "5/5001"`},
		"an ICE in the totals": {strings.Replace(golden, total0, "<codigo>3</codigo><codigoPorcentaje>3051</codigoPorcentaje><baseImponible>125.00</baseImponible>", 1),
			`la liquidación de compra tiene un impuesto que su esquema no admite: "3/3051"`},
		"reimbursement totals without vouchers": {withoutVouchers(string(readGolden(t, "purchase_settlement_03_reimbursement.golden.xml"))),
			"el documento imprime totales de reembolso pero no trae comprobantes"},
		"reimbursement total that is not the sum": {strings.Replace(string(readGolden(t, "purchase_settlement_03_reimbursement.golden.xml")), "<totalImpuestoReembolso>15.00<", "<totalImpuestoReembolso>15.01<", 1),
			"totalImpuestoReembolso impreso 15.01 no es la suma de los comprobantes (15.00)"},
		"an invoice":    {string(readGolden(t, "invoice_01.golden.xml")), "el XML no es una liquidación de compra (03)"},
		"wrong codDoc":  {strings.Replace(golden, "<codDoc>03</codDoc>", "<codDoc>01</codDoc>", 1), "el XML no es una liquidación de compra (03)"},
		"no info block": {strings.Replace(strings.Replace(golden, "<infoLiquidacionCompra>", "<otra>", 1), "</infoLiquidacionCompra>", "</otra>", 1), "falta infoLiquidacionCompra"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			require.NotEqual(t, golden, c.xml)
			p, err := ParsePurchaseSettlement([]byte(c.xml))
			assert.Nil(t, p)
			require.EqualError(t, err, prefix+c.want)
		})
	}
}

// The settlement with a voucher reads back field by field and re-issues the
// same bytes; with two vouchers, a country and an ICE too.
func TestParsePurchaseSettlementReimbursementRoundTrip(t *testing.T) {
	in := goldenSettlementReimbursement()
	p, err := ParsePurchaseSettlement(readGolden(t, "purchase_settlement_03_reimbursement.golden.xml"))
	require.NoError(t, err)
	require.Len(t, p.PurchaseSettlement.Reimbursements, 1)
	assert.Equal(t, "001-002-000000045", p.PurchaseSettlement.Reimbursements[0].Number)
	assertSameReimbursements(t, in.Reimbursements, p.PurchaseSettlement.Reimbursements)
	assertDec(t, "148.00", p.Totals.Total, "total")
	assert.NoError(t, p.PurchaseSettlement.Validate())
	again, err := PurchaseSettlementXML(p.PurchaseSettlement)
	require.NoError(t, err)
	assert.Equal(t, string(readGolden(t, "purchase_settlement_03_reimbursement.golden.xml")), string(again.XML), "re-issuing gives the same bytes")

	in.Reimbursements = []Reimbursement{validReimbursement(), secondReimbursement()}
	in.Reimbursements[1].Country = "593"
	built, err := PurchaseSettlementXML(in)
	require.NoError(t, err)
	p, err = ParsePurchaseSettlement(built.XML)
	require.NoError(t, err)
	assertSameReimbursements(t, in.Reimbursements, p.PurchaseSettlement.Reimbursements)
	again, err = PurchaseSettlementXML(p.PurchaseSettlement)
	require.NoError(t, err)
	assert.Equal(t, string(built.XML), string(again.XML))
}

// withoutVouchers cuts the reembolsos block out of a document.
func withoutVouchers(x string) string {
	return x[:strings.Index(x, "<reembolsos>")] + x[strings.Index(x, "</reembolsos>")+len("</reembolsos>"):]
}

// The compensations of a voucher are listed, not refused (see Unmodeled).
func TestParsePurchaseSettlementReimbursementCompensationsAreUnmodeled(t *testing.T) {
	g := string(readGolden(t, "purchase_settlement_03_reimbursement.golden.xml"))
	x := strings.Replace(g, "</detalleImpuestos></reembolsoDetalle>", "</detalleImpuestos><compensacionesReembolso></compensacionesReembolso></reembolsoDetalle>", 1)
	require.NotEqual(t, g, x)
	p, err := ParsePurchaseSettlement([]byte(x))
	require.NoError(t, err)
	assert.Equal(t, []string{"reembolsos/reembolsoDetalle/compensacionesReembolso"}, p.Unmodeled)
}

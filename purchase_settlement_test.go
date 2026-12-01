package sri

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// settlementKey is the hand-built access key of goldenSettlement: date
// 20112026, type 03, RUC 1790000002001, environment 1, series 001001,
// sequential 000000003, numeric code 12345678, emission 1 and its check digit.
const settlementKey = "2011202603179000000200110010010000000031234567816"

// goldenSettlement buys 125.00 of cocoa at 0 % and 20.00 of transport at
// 15 % from a natural person: total 148.00.
func goldenSettlement() PurchaseSettlement {
	return PurchaseSettlement{
		Header: Header{Environment: EnvironmentTest, Establishment: "001", EmissionPoint: "001", Sequential: "000000003",
			IssueDate: time.Date(2026, 11, 20, 8, 0, 0, 0, ecuadorTime), AccessKey: settlementKey},
		Issuer:   goldenIssuer(),
		Supplier: Party{IDType: IDCedula, ID: "1700000001", Name: "JUAN PÉREZ", Address: "Recinto El Carmen"},
		Lines: []Line{
			{Code: "C-001", Description: "Cacao en grano", Quantity: dec("10"), UnitPrice: dec("12.50"), Discount: dec("0"), VAT: VAT0},
			{Code: "T-001", Description: "Transporte", Quantity: dec("1"), UnitPrice: dec("20.00"), Discount: dec("0"), VAT: VAT15},
		},
		Payments: []Payment{{Method: "01", Amount: dec("148.00")}},
	}
}

func TestPurchaseSettlementTotals(t *testing.T) {
	tot := goldenSettlement().Totals()
	assertDec(t, "145.00", tot.Subtotal, "subtotal")
	assertDec(t, "0.00", tot.Discount, "discount")
	assertDec(t, "148.00", tot.Total, "total")
	assertDec(t, "125.00", tot.VAT[0].Base, "base 0")
	assertDec(t, "20.00", tot.VAT[1].Base, "base 15")
	assertDec(t, "3.00", tot.VAT[1].Amount, "vat 15")
}

func TestPurchaseSettlementValidate(t *testing.T) {
	assert.NoError(t, goldenSettlement().Validate())
	cases := map[string]struct {
		mutate func(*PurchaseSettlement)
		want   []string
	}{
		"final consumer supplier": {func(p *PurchaseSettlement) {
			p.Supplier = Party{IDType: IDFinalConsumer, ID: FinalConsumerID, Name: "CONSUMIDOR FINAL"}
		}, []string{"supplier.id_type settlement_final_consumer"}},
		"no lines":          {func(p *PurchaseSettlement) { p.Lines = nil }, []string{"lines lines_required", "payments payments_total_mismatch"}},
		"no payments":       {func(p *PurchaseSettlement) { p.Payments = nil }, []string{"payments payments_required"}},
		"payments mismatch": {func(p *PurchaseSettlement) { p.Payments[0].Amount = dec("147.99") }, []string{"payments payments_total_mismatch"}},
		"an IRBPNR is not accepted either": {func(p *PurchaseSettlement) {
			p.Lines[0].OtherTaxes = []Tax{{Kind: TaxIRBPNR, Code: "5001", Base: dec("1.00"), Rate: dec("0.02"), Amount: dec("0.02")}}
		}, []string{"lines[0].other_taxes line_other_tax_unsupported"}},
		"an invalid entry is the unsupported one, not other_tax_invalid": {func(p *PurchaseSettlement) {
			p.Lines[0].OtherTaxes = []Tax{{Kind: TaxVAT, Code: ""}}
		}, []string{"lines[0].other_taxes line_other_tax_unsupported"}},
		"other taxes": {func(p *PurchaseSettlement) {
			p.Lines[0].OtherTaxes = []Tax{{Kind: TaxICE, Code: "3011", Base: dec("125.00"), Rate: dec("10"), Amount: dec("12.50")}}
		}, []string{"lines[0].other_taxes line_other_tax_unsupported"}},
		"key of another series":                    {func(p *PurchaseSettlement) { p.Header.Establishment = "002" }, []string{"header.access_key access_key_mismatch"}},
		"invalid supplier RUC":                     {func(p *PurchaseSettlement) { p.Supplier = Party{IDType: IDRUC, ID: "123", Name: "X"} }, []string{"supplier.id party_ruc_invalid"}},
		"a sales-note key is not a settlement key": {func(p *PurchaseSettlement) { p.Header.AccessKey = "1811202601179000000200110010010000000071234567818" }, []string{"header.access_key access_key_mismatch"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			p := goldenSettlement()
			c.mutate(&p)
			assert.Equal(t, c.want, problems(t, p.Validate()))
		})
	}
}

func TestPurchaseSettlementLineLimits(t *testing.T) {
	p := goldenSettlement()
	p.Lines[0].VAT = VATCode("9")
	assert.Equal(t, []string{"lines[0].vat line_tax_rate_unsupported"}, problems(t, p.Validate()))

	p = goldenSettlement()
	p.Lines[0].Description = strings.Repeat("d", 301)
	assert.Equal(t, []string{"lines[0].description text_too_long"}, problems(t, p.Validate()))
}

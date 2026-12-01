package sri

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// sampleDebitNote totals 11.50: 10.00 at 15 % plus 1.50 of VAT.
func sampleDebitNote() DebitNote {
	return DebitNote{
		Header:         testHeader(),
		Issuer:         testIssuer(),
		Buyer:          testBuyer(),
		ModifiedNumber: "001-001-000000123",
		ModifiedDate:   time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC),
		Reasons:        []DebitReason{{Reason: "Intereses por mora", Amount: dec("10.00")}},
		VAT:            []VATBase{{Code: VAT15, Base: dec("10.00")}},
		Payments:       []Payment{{Method: "20", Amount: dec("11.50")}},
		Additional:     []AdditionalField{{Name: "Correo", Value: "cliente@ejemplo.com"}},
	}
}

func TestDebitNoteValidateSample(t *testing.T) {
	n := sampleDebitNote()
	assert.Nil(t, n.Validate())
	n.Header.AccessKey = keyFor(t, DocDebitNote, n.Header, n.Issuer.RUC)
	require.NoError(t, n.Validate())
}

func TestDebitNoteValidate(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*DebitNote)
		want   []string
	}{
		{"final consumer buyer", func(n *DebitNote) {
			n.Buyer = Party{IDType: IDFinalConsumer, ID: "9999999999999", Name: "CONSUMIDOR FINAL"}
		}, []string{"buyer.id_type debit_note_final_consumer"}},
		{"cédula buyer", func(n *DebitNote) { n.Buyer.IDType, n.Buyer.ID = IDCedula, "1700000001" }, nil},
		{"modified number without hyphens", func(n *DebitNote) { n.ModifiedNumber = "001001000000123" }, []string{"modified_number debit_note_modified_invalid"}},
		{"modified number with a short sequential", func(n *DebitNote) { n.ModifiedNumber = "001-001-123" }, []string{"modified_number debit_note_modified_invalid"}},
		{"empty modified number", func(n *DebitNote) { n.ModifiedNumber = "" }, []string{"modified_number debit_note_modified_invalid"}},
		{"no modified date", func(n *DebitNote) { n.ModifiedDate = time.Time{} }, []string{"modified_date debit_note_modified_invalid"}},
		{"no reasons", func(n *DebitNote) { n.Reasons = nil }, []string{"reasons debit_note_reasons_required"}},
		{"blank reason text", func(n *DebitNote) { n.Reasons[0].Reason = " \n" }, []string{"reasons[0].reason debit_note_reason_invalid"}},
		{"reason text of 301 characters", func(n *DebitNote) { n.Reasons[0].Reason = strings.Repeat("m", 301) }, []string{"reasons[0].reason text_too_long"}},
		{"reason text of 300 characters", func(n *DebitNote) { n.Reasons[0].Reason = strings.Repeat("m", 300) }, nil},
		{"zero amount", func(n *DebitNote) { n.Reasons[0].Amount = dec("0") }, []string{"reasons[0].amount debit_note_reason_invalid"}},
		{"negative amount", func(n *DebitNote) { n.Reasons[0].Amount = dec("-1.00") }, []string{"reasons[0].amount debit_note_reason_invalid"}},
		{"amount with 3 decimals", func(n *DebitNote) { n.Reasons[0].Amount = dec("10.001") }, []string{"reasons[0].amount amount_too_many_decimals"}},
		{"no VAT breakdown", func(n *DebitNote) { n.VAT = nil }, []string{"vat debit_note_vat_invalid"}},
		{"VAT code outside table 17", func(n *DebitNote) { n.VAT[0].Code = VATCode("9") }, []string{"vat[0] debit_note_vat_invalid"}},
		{"VAT code missing", func(n *DebitNote) { n.VAT[0].Code = "" }, []string{"vat[0] debit_note_vat_invalid"}},
		{"VAT code repeated", func(n *DebitNote) {
			n.Reasons[0].Amount = dec("10.00")
			n.VAT = []VATBase{{Code: VAT15, Base: dec("6.00")}, {Code: VAT15, Base: dec("4.00")}}
		}, []string{"vat[1] debit_note_vat_invalid"}},
		{"VAT base zero", func(n *DebitNote) { n.VAT[0].Base = dec("0") }, []string{"vat[0] debit_note_vat_invalid"}},
		{"VAT base negative", func(n *DebitNote) { n.VAT[0].Base = dec("-10.00") }, []string{"vat[0] debit_note_vat_invalid"}},
		{"VAT base with 3 decimals", func(n *DebitNote) { n.VAT[0].Base = dec("50.001") }, []string{"vat[0] debit_note_vat_invalid"}},
		{"VAT base with 13 integer digits", func(n *DebitNote) { n.VAT[0].Base = dec("1000000000000.00") }, []string{"vat[0] debit_note_vat_invalid"}},
		{"VAT bases above the reasons", func(n *DebitNote) { n.VAT[0].Base = dec("10.01") }, []string{"vat debit_note_vat_mismatch"}},
		{"VAT bases below the reasons", func(n *DebitNote) {
			n.Reasons[0].Amount = dec("70.00")
			n.VAT[0].Base = dec("60.00")
		}, []string{"vat debit_note_vat_mismatch"}},
		{"VAT bad and reasons bad are reported once each", func(n *DebitNote) {
			n.Reasons[0].Amount = dec("0")
			n.VAT[0].Code = VATCode("9")
		}, []string{"reasons[0].amount debit_note_reason_invalid", "vat[0] debit_note_vat_invalid"}},
		{"second reason is the bad one", func(n *DebitNote) {
			n.Reasons = append(n.Reasons, DebitReason{Reason: "", Amount: dec("2.00")})
			n.VAT = append(n.VAT, VATBase{Code: VAT0, Base: dec("2.00")})
			n.Payments[0].Amount = dec("13.50")
		}, []string{"reasons[1].reason debit_note_reason_invalid"}},
		{"no payments", func(n *DebitNote) { n.Payments = nil }, []string{"payments payments_required"}},
		{"payments do not add up", func(n *DebitNote) { n.Payments[0].Amount = dec("11.49") }, []string{"payments payments_total_mismatch"}},
		{"payment with an invalid method", func(n *DebitNote) { n.Payments[0].Method = "99" }, []string{"payments[0].method payment_method_invalid"}},
		{"16 additional fields", func(n *DebitNote) { n.Additional = append(fifteenFields(), AdditionalField{Name: "X", Value: "y"}) }, []string{"additional additional_fields_limit"}},
		{"access key of an invoice", func(n *DebitNote) {
			n.Header.AccessKey = keyFor(t, DocInvoice, n.Header, n.Issuer.RUC)
		}, []string{"header.access_key access_key_mismatch"}},
		{"issuer and header are checked", func(n *DebitNote) {
			n.Issuer.MainAddress = ""
			n.Header.EmissionPoint = ""
		}, []string{"issuer.main_address issuer_address_required", "header.emission_point header_emission_point_invalid"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n := sampleDebitNote()
			tt.mutate(&n)
			assert.Equal(t, tt.want, problems(t, n.Validate()))
		})
	}
}

func TestDebitNoteTotals(t *testing.T) {
	n := sampleDebitNote()
	n.Reasons = []DebitReason{
		{Reason: "Intereses por mora", Amount: dec("10.00")},
		{Reason: "Gastos de cobranza", Amount: dec("5.00")},
	}
	n.VAT = []VATBase{{Code: VAT15, Base: dec("10.00")}, {Code: VAT0, Base: dec("5.00")}}
	tot := n.Totals()
	assertDec(t, "15.00", tot.Subtotal)
	assertDec(t, "1.50", tot.IVA)
	assertDec(t, "16.50", tot.Total)
	assertDec(t, "0", tot.Discount)
	assert.Empty(t, tot.Lines)
	require.Len(t, tot.VAT, 2)
	assert.Equal(t, VAT0, tot.VAT[0].Code)
	assertDec(t, "5.00", tot.VAT[0].Base)
	assertDec(t, "0.00", tot.VAT[0].Amount)
	assert.Equal(t, VAT15, tot.VAT[1].Code)
	assertDec(t, "10.00", tot.VAT[1].Base)
	assertDec(t, "1.50", tot.VAT[1].Amount)
}

// One rate: 50.00 at 15 % is 7.50 of VAT, 57.50 in total.
func TestDebitNoteTotalsOneRate(t *testing.T) {
	n := sampleDebitNote()
	n.Reasons = []DebitReason{{Reason: "Interés por mora", Amount: dec("50.00")}}
	n.VAT = []VATBase{{Code: VAT15, Base: dec("50.00")}}
	n.Payments = []Payment{{Method: "20", Amount: dec("57.50")}}
	tot := n.Totals()
	assertDec(t, "50.00", tot.Subtotal)
	assertDec(t, "7.50", tot.IVA)
	assertDec(t, "57.50", tot.Total)
	require.Len(t, tot.VAT, 1)
	assert.NoError(t, n.Validate())
}

// The VAT entries come out in the order of table 17 whatever the order given.
func TestDebitNoteTotalsTableOrder(t *testing.T) {
	n := goldenDebitNoteTwoRates()
	n.VAT = []VATBase{{Code: VAT15, Base: dec("50.00")}, {Code: VAT0, Base: dec("20.00")}}
	tot := n.Totals()
	require.Len(t, tot.VAT, 2)
	assert.Equal(t, VAT0, tot.VAT[0].Code)
	assertDec(t, "20.00", tot.VAT[0].Base)
	assertDec(t, "0.00", tot.VAT[0].Amount)
	assert.Equal(t, VAT15, tot.VAT[1].Code)
	assertDec(t, "50.00", tot.VAT[1].Base)
	assertDec(t, "7.50", tot.VAT[1].Amount)
	assertDec(t, "70.00", tot.Subtotal)
	assertDec(t, "7.50", tot.IVA)
	assertDec(t, "77.50", tot.Total)
	assert.Nil(t, tot.Lines)
}

// The payments are not compared with the total while the reasons or the
// breakdown are unusable or do not add up.
func TestDebitNoteVATMismatchSaysNothingOfPayments(t *testing.T) {
	n := sampleDebitNote()
	n.Reasons[0].Amount = dec("70.00")
	n.VAT[0].Base = dec("60.00")
	n.Payments[0].Amount = dec("1.00")
	assert.Equal(t, []string{"vat debit_note_vat_mismatch"}, problems(t, n.Validate()))
}

// ICE 10.00 on a base of 100.00: VAT base 110.00, VAT 16.50, total 126.50.
func TestDebitNoteICETotalsAndValidation(t *testing.T) {
	n := goldenDebitNoteICE()
	tot := n.Totals()
	assertDec(t, "100.00", tot.Subtotal)
	assertDec(t, "16.50", tot.IVA)
	assertDec(t, "126.50", tot.Total)
	require.Len(t, tot.OtherTaxes, 1)
	assert.Equal(t, TaxICE, tot.OtherTaxes[0].Kind)
	assert.Equal(t, "3054", tot.OtherTaxes[0].Code)
	assertDec(t, "100.00", tot.OtherTaxes[0].Base)
	assertDec(t, "10.00", tot.OtherTaxes[0].Amount)
	require.Len(t, tot.VAT, 1)
	assertDec(t, "110.00", tot.VAT[0].Base)
	assert.Nil(t, n.Validate())
}

// The IRBPNR is in the total but not in the VAT bases.
func TestDebitNoteIRBPNRTotal(t *testing.T) {
	n := goldenDebitNoteICEIRBPNR()
	tot := n.Totals()
	assertDec(t, "126.70", tot.Total)
	assertDec(t, "16.50", tot.IVA)
	require.Len(t, tot.OtherTaxes, 2)
	assert.Equal(t, TaxICE, tot.OtherTaxes[0].Kind)
	assert.Equal(t, TaxIRBPNR, tot.OtherTaxes[1].Kind)
	assert.Nil(t, n.Validate())
	n.VAT[0].Base = dec("110.20") // the IRBPNR must not count in the bases
	n.Payments[0].Amount = dec("126.73")
	assert.Equal(t, []string{"vat debit_note_vat_mismatch"}, problems(t, n.Validate()))
}

func TestDebitNoteOtherTaxesErrors(t *testing.T) {
	n := goldenDebitNoteICE()
	n.VAT[0].Base = dec("100.00") // the ICE is missing from the bases
	n.Payments[0].Amount = dec("115.00")
	assert.Equal(t, []string{"vat debit_note_vat_mismatch"}, problems(t, n.Validate()))

	n = goldenDebitNoteICE()
	n.OtherTaxes[0].Kind = TaxVAT
	assert.Equal(t, []string{"other_taxes[0] other_tax_invalid"}, problems(t, n.Validate()))

	n = goldenDebitNoteICEIRBPNR()
	n.OtherTaxes = append(n.OtherTaxes, n.OtherTaxes[0])
	assert.Equal(t, []string{"other_taxes[2] other_tax_invalid"}, problems(t, n.Validate()))

	n = goldenDebitNoteICE()
	n.OtherTaxes[0].Rate = dec("10.001")
	assert.Equal(t, []string{"other_taxes[0] other_tax_invalid"}, problems(t, n.Validate()))
}

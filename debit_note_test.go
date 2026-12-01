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
		Reasons:        []DebitReason{{Reason: "Intereses por mora", Amount: dec("10.00"), VAT: VAT15}},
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
		{"VAT code outside table 17", func(n *DebitNote) { n.Reasons[0].VAT = VATCode("99") }, []string{"reasons[0].vat line_tax_rate_unsupported"}},
		{"VAT code missing", func(n *DebitNote) { n.Reasons[0].VAT = "" }, []string{"reasons[0].vat line_tax_rate_unsupported"}},
		{"second reason is the bad one", func(n *DebitNote) {
			n.Reasons = append(n.Reasons, DebitReason{Reason: "", Amount: dec("2.00"), VAT: VAT0})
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
		{Reason: "Intereses por mora", Amount: dec("10.00"), VAT: VAT15},
		{Reason: "Gastos de cobranza", Amount: dec("5.00"), VAT: VAT0},
	}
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

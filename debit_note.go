package sri

import (
	"fmt"
	"time"

	"github.com/shopspring/decimal"
)

// DebitNote is a debit note (05): an extra charge on an invoice already
// issued (interest, costs). It has reasons instead of items and carries
// payments like an invoice.
type DebitNote struct {
	Header Header
	Issuer Issuer
	Buyer  Party
	// ModifiedNumber is the modified invoice number (001-001-000000123) and
	// ModifiedDate its issue date.
	ModifiedNumber string
	ModifiedDate   time.Time
	Reasons        []DebitReason
	Payments       []Payment
	Additional     []AdditionalField
}

// DebitReason is one charge of a debit note: a text, its amount before VAT
// and the VAT rate code (table 17). When a note is read the code is only known
// if the receipt has a single VAT code (see ParseDebitNote).
type DebitReason struct {
	Reason string
	Amount decimal.Decimal
	VAT    VATCode
}

// Totals computes the debit note totals with each reason as a line of
// quantity 1 and price Amount (see computeTotals). Lines is empty and
// Discount is zero.
func (n DebitNote) Totals() Totals {
	t := computeTotals(n.asLines(), nil)
	t.Lines = nil
	return t
}

// asLines turns every reason into a line of quantity one.
func (n DebitNote) asLines() []Line {
	lines := make([]Line, len(n.Reasons))
	for i, r := range n.Reasons {
		lines[i] = Line{Quantity: decimal.NewFromInt(1), UnitPrice: r.Amount, VAT: r.VAT}
	}
	return lines
}

// Validate checks the debit note and returns nil or ValidationErrors with
// every problem found. The buyer cannot be a final consumer: the SRI does not
// accept a debit note on an invoice issued to one.
func (n DebitNote) Validate() error {
	var v validation
	n.Issuer.validate(&v)
	n.Header.validate(&v, DocDebitNote, n.Issuer.RUC)
	n.Buyer.validate(&v, "buyer", CodeDebitNoteFinalConsumer)
	if !documentNumber.MatchString(n.ModifiedNumber) {
		v.add("modified_number", CodeDebitNoteModifiedInvalid)
	}
	if !validCalendarDate(n.ModifiedDate) {
		v.add("modified_date", CodeDebitNoteModifiedInvalid)
	}
	reasonsOK := n.validateReasons(&v)
	total := n.Totals().Total
	if !reasonsOK {
		// The total of a broken reason is meaningless: the payments are
		// checked on their own, so one cause is reported once.
		total = decimal.Zero
		for _, p := range n.Payments {
			total = total.Add(p.Amount)
		}
	}
	validatePayments(&v, "payments", n.Payments, total)
	validateAdditional(&v, n.Additional)
	return v.result()
}

// validateReasons checks the reasons and reports whether all of them are
// usable for the total.
func (n DebitNote) validateReasons(v *validation) bool {
	if len(n.Reasons) == 0 {
		v.add("reasons", CodeDebitNoteReasonsRequired)
		return false
	}
	ok := true
	for i, r := range n.Reasons {
		p := fmt.Sprintf("reasons[%d]", i)
		if normalizeText(r.Reason) == "" {
			v.add(p+".reason", CodeDebitNoteReasonInvalid)
		} else if textTooLong(r.Reason, MaxTextLen) {
			v.add(p+".reason", CodeTextTooLong)
		}
		if !r.Amount.IsPositive() {
			v.add(p+".amount", CodeDebitNoteReasonInvalid)
			ok = false
		} else if tooManyDecimals(r.Amount, moneyPlaces) {
			v.add(p+".amount", CodeAmountTooManyDecimals)
			ok = false
		}
		if _, known := r.VAT.Rate(); !known {
			v.add(p+".vat", CodeLineTaxRateUnsupported)
			ok = false
		}
	}
	return ok
}

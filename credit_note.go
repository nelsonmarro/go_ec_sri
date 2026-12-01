package sri

import (
	"fmt"
	"regexp"
)

// documentNumber is the printed number of a document: 001-001-000000123.
var documentNumber = regexp.MustCompile(`^\d{3}-\d{3}-\d{9}$`)

// Validate checks the credit note and returns nil or ValidationErrors with
// every problem found. The buyer cannot be a final consumer: the SRI does not
// accept a credit note on an invoice issued to one. A credit note carries no
// payments.
func (c CreditNote) Validate() error {
	var v validation
	c.Issuer.validate(&v)
	c.Header.validate(&v, DocCreditNote, c.Issuer.RUC)
	c.Buyer.validate(&v, "buyer", CodeCreditNoteFinalConsumer)
	if !documentNumber.MatchString(c.ModifiedNumber) {
		v.add("modified_number", CodeCreditNoteModifiedInvalid)
	}
	if !validCalendarDate(c.ModifiedDate) {
		v.add("modified_date", CodeCreditNoteModifiedInvalid)
	}
	if normalizeText(c.Reason) == "" {
		v.add("reason", CodeCreditNoteReasonRequired)
	} else if textTooLong(c.Reason, MaxTextLen) {
		v.add("reason", CodeTextTooLong)
	}
	totals := c.Totals()
	validateLines(&v, c.Lines, totals, true)
	c.validateExactVAT(&v, totals)
	validateAdditional(&v, c.Additional)
	return v.result()
}

// validateExactVAT checks each ExactVAT entry: one per rate present in the
// note, positive rate, not negative, 2 decimals at most and within one cent of
// round2(base × rate).
func (c CreditNote) validateExactVAT(v *validation, totals Totals) {
	seen := map[VATCode]bool{}
	for i, e := range c.ExactVAT {
		field := fmt.Sprintf("exact_vat[%d]", i)
		rate, known := e.Code.Rate()
		if seen[e.Code] || !known || !rate.IsPositive() || !totals.VATBase(e.Code).IsPositive() ||
			e.Amount.IsNegative() || tooManyDecimals(e.Amount, 2) {
			v.add(field, CodeCreditNoteVATInvalid)
			seen[e.Code] = true
			continue
		}
		seen[e.Code] = true
		computed := totals.VATBase(e.Code).Mul(rate).Shift(-2).Round(2)
		if e.Amount.Sub(computed).Abs().GreaterThan(oneCent) {
			v.add(field+".amount", CodeCreditNoteVATOutOfRange)
		}
	}
}

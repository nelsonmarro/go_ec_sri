package sri

import (
	"fmt"
	"sort"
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
	// VAT is the VAT breakdown of the note: one entry per VAT code with the
	// base it applies to. The bases add up to the reasons plus the ICE.
	VAT []VATBase
	// OtherTaxes are the ICE and IRBPNR of the note, if any.
	OtherTaxes []Tax
	Payments   []Payment
	Additional []AdditionalField
}

// DebitReason is one charge of a debit note: a text and its amount before
// taxes.
type DebitReason struct {
	Reason string
	Amount decimal.Decimal
}

// Totals computes the debit note totals: Subtotal is the sum of the reasons,
// each VAT entry of n.VAT gives one VATTotal (in the order of table 17) with
// Amount = base × rate ÷ 100 rounded to 2 decimals, IVA is their sum,
// OtherTaxes groups the ICE and IRBPNR by kind and code (ICE first, codes
// ascending) and Total is Subtotal plus ICE, IRBPNR and IVA. Lines is nil and
// Discount is zero.
func (n DebitNote) Totals() Totals {
	var t Totals
	for _, r := range n.Reasons {
		t.Subtotal = t.Subtotal.Add(r.Amount)
	}
	for _, e := range n.VAT {
		rate, _ := e.Code.Rate() // unknown: zero
		amount := e.Base.Mul(rate).Shift(-2).Round(2)
		t.VAT = append(t.VAT, VATTotal{Code: e.Code, Base: e.Base, Amount: amount})
		t.IVA = t.IVA.Add(amount)
	}
	sort.SliceStable(t.VAT, func(a, b int) bool { return vatOrder(t.VAT[a].Code, t.VAT[b].Code) })
	other := map[[2]string]*TaxTotal{}
	for _, o := range n.OtherTaxes {
		if o.Kind != TaxICE && o.Kind != TaxIRBPNR {
			continue
		}
		key := [2]string{string(o.Kind), o.Code}
		if other[key] == nil {
			other[key] = &TaxTotal{Kind: o.Kind, Code: o.Code}
		}
		other[key].Base = other[key].Base.Add(o.Base)
		other[key].Amount = other[key].Amount.Add(o.Amount)
	}
	for _, o := range other {
		t.OtherTaxes = append(t.OtherTaxes, *o)
	}
	sort.Slice(t.OtherTaxes, func(a, b int) bool { return taxTotalOrder(t.OtherTaxes[a], t.OtherTaxes[b]) })
	t.Total = t.Subtotal.Add(t.OtherTax(TaxICE)).Add(t.OtherTax(TaxIRBPNR)).Add(t.IVA)
	return t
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
	vatOK := n.validateVAT(&v)
	otherOK := validOtherTaxes(&v, "other_taxes", n.OtherTaxes)
	if reasonsOK && vatOK && otherOK && !n.vatMatchesReasons() {
		v.add("vat", CodeDebitNoteVATMismatch)
		vatOK = false
	}
	vatOK = vatOK && otherOK
	totals := n.Totals()
	// Each reason may fit the schema and their sum not.
	if reasonsOK && vatOK && (tooManyDigits(totals.Subtotal) || tooManyDigits(totals.IVA) ||
		tooManyDigits(totals.Total) || otherTaxBaseTooLarge(totals)) {
		v.add("reasons", CodeAmountTooManyDecimals)
		reasonsOK = false
	}
	total := totals.Total
	if !reasonsOK || !vatOK {
		// The total of a broken reason or breakdown is meaningless: the
		// payments are checked on their own, so one cause is reported once.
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
	}
	return ok
}

// VATBase is the base of one VAT code of a debit note (DebitNote.VAT). It is
// not Totals.VATBase(code), the method that returns the base of a code in the
// computed or printed totals, nor LineTotals.VATBase, the VAT base field of one
// line.
type VATBase struct {
	Code VATCode
	Base decimal.Decimal
}

// validateVAT checks the VAT breakdown (at least one entry; each with a code of
// table 17 not seen before and a base above zero with 2 decimals and 12 integer
// digits at most) and reports whether all of it is usable for the total.
func (n DebitNote) validateVAT(v *validation) bool {
	if len(n.VAT) == 0 {
		v.add("vat", CodeDebitNoteVATInvalid)
		return false
	}
	ok := true
	seen := map[VATCode]bool{}
	for i, e := range n.VAT {
		_, known := e.Code.Rate()
		if !known || seen[e.Code] || !e.Base.IsPositive() || tooManyDecimals(e.Base, moneyPlaces) {
			v.add(fmt.Sprintf("vat[%d]", i), CodeDebitNoteVATInvalid)
			ok = false
		}
		seen[e.Code] = true
	}
	return ok
}

// vatMatchesReasons reports whether the VAT bases add up to the reasons plus
// the ICE (the IRBPNR is outside the VAT base).
func (n DebitNote) vatMatchesReasons() bool {
	t := n.Totals()
	var bases decimal.Decimal
	for _, e := range t.VAT {
		bases = bases.Add(e.Base)
	}
	return bases.Equal(t.Subtotal.Add(t.OtherTax(TaxICE)))
}

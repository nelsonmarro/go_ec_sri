package sri

import (
	"sort"
	"strconv"

	"github.com/shopspring/decimal"
)

// LineTotals are the computed amounts of one line.
type LineTotals struct {
	// Subtotal is the precioTotalSinImpuesto.
	Subtotal decimal.Decimal
	// VATBase is the baseImponible of the VAT: the Subtotal plus the line's ICE
	// when computed, the printed value when read.
	VATBase decimal.Decimal
	IVA     decimal.Decimal
}

// VATTotal is the base and the VAT of one IVA code.
type VATTotal struct {
	Code         VATCode
	Base, Amount decimal.Decimal
}

// TaxTotal is the base and the amount of an ICE or IRBPNR code, summed over
// the lines when computed, as printed when read.
type TaxTotal struct {
	Kind         TaxKind
	Code         string
	Base, Amount decimal.Decimal
}

// Totals are the amounts the library computes from the lines. Discount is the
// sum of the line discounts rounded to 2 decimals.
type Totals struct {
	// Subtotal is the totalSinImpuestos: the sum of the line subtotals (the ICE
	// is not in it) when computed, the printed value when read.
	Subtotal decimal.Decimal
	Discount decimal.Decimal
	// VAT has one entry per code, ordered by numeric code. A computed Totals
	// lists only codes with a positive base; a parsed receipt lists every
	// totalImpuesto it prints, even one with a zero base (the printed totals
	// are kept as they are).
	VAT []VATTotal
	// IVA is the sum of VAT[i].Amount.
	IVA decimal.Decimal
	// OtherTaxes has one entry per ICE or IRBPNR code: the ICE first, then the
	// IRBPNR, each by ascending numeric code.
	OtherTaxes []TaxTotal
	// Tip is the propina (invoices only).
	Tip decimal.Decimal
	// ExportCharges is the sum of the four export charges (freight,
	// insurance, customs and other transport); invoices only.
	ExportCharges decimal.Decimal
	Total         decimal.Decimal
	Lines         []LineTotals
}

// VATBase returns the base of the code, zero when the code is absent.
func (t Totals) VATBase(code VATCode) decimal.Decimal {
	for _, v := range t.VAT {
		if v.Code == code {
			return v.Base
		}
	}
	return decimal.Zero
}

// VATOf returns the VAT of the code, zero when the code is absent.
func (t Totals) VATOf(code VATCode) decimal.Decimal {
	for _, v := range t.VAT {
		if v.Code == code {
			return v.Amount
		}
	}
	return decimal.Zero
}

// OtherTax returns the sum of the amounts of the kind (TaxICE or TaxIRBPNR).
func (t Totals) OtherTax(kind TaxKind) decimal.Decimal {
	var sum decimal.Decimal
	for _, o := range t.OtherTaxes {
		if o.Kind == kind {
			sum = sum.Add(o.Amount)
		}
	}
	return sum
}

// Totals computes the invoice totals from its lines (see computeTotals); the
// tip and the export charges are added to the total.
func (i Invoice) Totals() Totals {
	t := computeTotals(i.Lines, nil)
	t.Tip = i.Tip
	if e := i.Export; e != nil {
		t.ExportCharges = e.Freight.Add(e.Insurance).Add(e.Customs).Add(e.OtherTransport)
	}
	t.Total = t.Total.Add(i.Tip).Add(t.ExportCharges)
	return t
}

// Totals computes the credit note totals from its lines (see computeTotals).
// For a code with an ExactVAT entry the VAT of the code is that amount and the
// gap with the line VATs is spread over the lines like any other gap. ExactVAT
// is applied as given: the totals are only meaningful once Validate accepts
// the note (CreditNoteXML validates before it computes them).
func (c CreditNote) Totals() Totals { return computeTotals(c.Lines, c.ExactVAT) }

// SettleCreditVAT returns the VAT a credit note must carry for a rate so that
// the notes of an invoice add up to the cent:
//
//	round2(rate × (creditedBase + noteBase)) − creditedVAT
//
// ok is false when the code has no positive rate, the note has no positive
// base of that rate, or the result is negative or
// more than one cent away from round2(rate × noteBase); the caller then leaves
// ExactVAT unset.
func SettleCreditVAT(code VATCode, creditedBase, creditedVAT, noteBase decimal.Decimal) (vat decimal.Decimal, ok bool) {
	rate, known := code.Rate()
	if !known || !rate.IsPositive() || !noteBase.IsPositive() {
		return decimal.Zero, false
	}
	vat = creditedBase.Add(noteBase).Mul(rate).Shift(-2).Round(2).Sub(creditedVAT)
	own := noteBase.Mul(rate).Shift(-2).Round(2)
	if vat.IsNegative() || vat.Sub(own).Abs().GreaterThan(oneCent) {
		return decimal.Zero, false
	}
	return vat, true
}

var oneCent = decimal.New(1, -2)

// vatOrder sorts VAT codes: the known ones in table order (0, 2, 3, 4, 5, 6,
// 7, 8, 10), then any unknown code by its text.
func vatOrder(a, b VATCode) bool {
	ia, ib := vatIndex(a), vatIndex(b)
	if ia != ib {
		return ia < ib
	}
	return a < b
}

func vatIndex(c VATCode) int {
	for i, r := range VATRates() {
		if r.Code == c {
			return i
		}
	}
	return len(VATRates())
}

// computeTotals applies the SRI rounding rule:
//   - line subtotal = quantity × unit price − discount, rounded to 2 decimals;
//   - line VAT base = its subtotal plus the amounts of its ICE entries (the
//     IRBPNR is not part of the VAT base);
//   - per VAT code: base = sum of its line VAT bases, VAT = base × rate ÷ 100
//     rounded to 2 decimals;
//   - line VAT = its VAT base × its rate, rounded to 2 decimals; when the lines
//     of a code do not add up to the VAT of the code, the gap is spread one
//     cent at a time over the lines of that code with a positive base, from the
//     last to the first, never leaving a line negative (the SRI checks the
//     lines against the totals); an exact VAT replaces the computed VAT of
//     its code (the first entry of the code wins);
//   - subtotal = sum of the line subtotals (no ICE); OtherTaxes = one entry
//     per (kind, code) with the sums of bases and amounts;
//   - total = subtotal + ICE + IRBPNR + VAT; the tip is added by the invoice.
//
// An unknown code is calculated at 0 % under its own code, after the known
// ones; Validate reports it. Entries of OtherTaxes of another kind are not
// summed; Validate reports them.
func computeTotals(lines []Line, exact []VATAmount) Totals {
	t := Totals{Lines: make([]LineTotals, len(lines))}
	byCode := map[VATCode][]int{}
	other := map[[2]string]*TaxTotal{}
	for i, l := range lines {
		sub := l.Quantity.Mul(l.UnitPrice).Sub(l.Discount).Round(2)
		t.Lines[i].Subtotal = sub
		t.Lines[i].VATBase = sub
		t.Subtotal = t.Subtotal.Add(sub)
		t.Discount = t.Discount.Add(l.Discount)
		byCode[l.VAT] = append(byCode[l.VAT], i)
		for _, o := range l.OtherTaxes {
			if o.Kind != TaxICE && o.Kind != TaxIRBPNR {
				continue
			}
			if o.Kind == TaxICE {
				t.Lines[i].VATBase = t.Lines[i].VATBase.Add(o.Amount)
			}
			key := [2]string{string(o.Kind), o.Code}
			if other[key] == nil {
				other[key] = &TaxTotal{Kind: o.Kind, Code: o.Code}
			}
			other[key].Base = other[key].Base.Add(o.Base)
			other[key].Amount = other[key].Amount.Add(o.Amount)
		}
	}
	t.Discount = t.Discount.Round(2)
	codes := make([]VATCode, 0, len(byCode))
	for c := range byCode {
		codes = append(codes, c)
	}
	sort.Slice(codes, func(a, b int) bool { return vatOrder(codes[a], codes[b]) })
	for _, code := range codes {
		rate, _ := code.Rate() // unknown: zero
		var base, lineIVA decimal.Decimal
		for _, i := range byCode[code] {
			base = base.Add(t.Lines[i].VATBase)
			t.Lines[i].IVA = t.Lines[i].VATBase.Mul(rate).Shift(-2).Round(2)
			lineIVA = lineIVA.Add(t.Lines[i].IVA)
		}
		amount := base.Mul(rate).Shift(-2).Round(2)
		for _, e := range exact {
			if e.Code == code {
				amount = e.Amount
				break
			}
		}
		spreadGap(byCode[code], t.Lines, amount.Sub(lineIVA))
		t.IVA = t.IVA.Add(amount)
		if base.IsPositive() {
			t.VAT = append(t.VAT, VATTotal{Code: code, Base: base, Amount: amount})
		}
	}
	for _, o := range other {
		t.OtherTaxes = append(t.OtherTaxes, *o)
	}
	sort.Slice(t.OtherTaxes, func(a, b int) bool { return taxTotalOrder(t.OtherTaxes[a], t.OtherTaxes[b]) })
	t.Total = t.Subtotal.Add(t.OtherTax(TaxICE)).Add(t.OtherTax(TaxIRBPNR)).Add(t.IVA).Add(t.Tip)
	return t
}

// taxTotalOrder sorts the ICE before the IRBPNR and each kind by code as a
// number; a code that is not a number (Validate reports it) goes after the
// numeric ones, by its text.
func taxTotalOrder(a, b TaxTotal) bool {
	if a.Kind != b.Kind {
		return a.Kind < b.Kind
	}
	na, ea := strconv.Atoi(a.Code)
	nb, eb := strconv.Atoi(b.Code)
	switch {
	case ea == nil && eb == nil && na != nb:
		return na < nb
	case (ea == nil) != (eb == nil):
		return ea == nil
	}
	return a.Code < b.Code
}

// spreadGap moves gap onto the VATs of the lines at idx (all of one code) one
// cent at a time, last to first, over the lines with a positive base, skipping
// a line that would go negative. With the code VAT computed from the bases,
// the gap never exceeds what one pass can absorb.
func spreadGap(idx []int, totals []LineTotals, gap decimal.Decimal) {
	step := oneCent
	if gap.IsNegative() {
		step = oneCent.Neg()
	}
	for k := len(idx) - 1; k >= 0 && !gap.IsZero(); k-- {
		i := idx[k]
		if !totals[i].VATBase.IsPositive() {
			continue
		}
		moved := totals[i].IVA.Add(step)
		if moved.IsNegative() {
			continue
		}
		totals[i].IVA = moved
		gap = gap.Sub(step)
	}
}

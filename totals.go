package sri

import (
	"sort"

	"github.com/shopspring/decimal"
)

// LineTotals are the computed amounts of one line.
type LineTotals struct {
	// Subtotal is the precioTotalSinImpuesto.
	Subtotal decimal.Decimal
	// VATBase is the baseImponible of the VAT: the Subtotal when computed, the
	// printed value when read.
	VATBase decimal.Decimal
	IVA     decimal.Decimal
}

// VATTotal is the base and the VAT of one IVA code.
type VATTotal struct {
	Code         VATCode
	Base, Amount decimal.Decimal
}

// TaxTotal is the base and the amount of an ICE or IRBPNR code, read from a
// receipt of another system.
type TaxTotal struct {
	Kind         TaxKind
	Code         string
	Base, Amount decimal.Decimal
}

// Totals are the amounts the library computes from the lines. Discount is the
// sum of the line discounts rounded to 2 decimals.
type Totals struct {
	// Subtotal is the totalSinImpuestos: the sum of the line subtotals when
	// computed, the printed value when read.
	Subtotal decimal.Decimal
	Discount decimal.Decimal
	// VAT has one entry per code, ordered by numeric code. A computed Totals
	// lists only codes with a positive base; a parsed receipt lists every
	// totalImpuesto it prints, even one with a zero base (the printed totals
	// are kept as they are).
	VAT []VATTotal
	// IVA is the sum of VAT[i].Amount.
	IVA decimal.Decimal
	// OtherTaxes are the ICE and IRBPNR of a parsed receipt; never computed.
	OtherTaxes []TaxTotal
	// Tip is the propina (invoices only).
	Tip   decimal.Decimal
	Total decimal.Decimal
	Lines []LineTotals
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

// Totals computes the invoice totals from its lines (see computeTotals); the
// tip is added to the total.
func (i Invoice) Totals() Totals {
	t := computeTotals(i.Lines, nil)
	t.Tip = i.Tip
	t.Total = t.Total.Add(i.Tip)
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
//   - per VAT code: base = sum of its line subtotals, VAT = base × rate ÷ 100
//     rounded to 2 decimals;
//   - line VAT = its subtotal × its rate, rounded to 2 decimals; when the lines
//     of a code do not add up to the VAT of the code, the gap is spread one
//     cent at a time over the lines of that code with a positive base, from the
//     last to the first, never leaving a line negative (the SRI checks the
//     lines against the totals); an exact VAT replaces the computed VAT of
//     its code (the first entry of the code wins);
//   - subtotal = sum of the bases, VAT = sum of the code VATs,
//     total = subtotal + VAT + tip.
//
// An unknown code is calculated at 0 % under its own code, after the known
// ones; Validate reports it.
func computeTotals(lines []Line, exact []VATAmount) Totals {
	t := Totals{Lines: make([]LineTotals, len(lines))}
	byCode := map[VATCode][]int{}
	for i, l := range lines {
		sub := l.Quantity.Mul(l.UnitPrice).Sub(l.Discount).Round(2)
		t.Lines[i].Subtotal = sub
		t.Lines[i].VATBase = sub
		t.Discount = t.Discount.Add(l.Discount)
		byCode[l.VAT] = append(byCode[l.VAT], i)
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
			base = base.Add(t.Lines[i].Subtotal)
			t.Lines[i].IVA = t.Lines[i].Subtotal.Mul(rate).Shift(-2).Round(2)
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
		t.Subtotal = t.Subtotal.Add(base)
		t.IVA = t.IVA.Add(amount)
		if base.IsPositive() {
			t.VAT = append(t.VAT, VATTotal{Code: code, Base: base, Amount: amount})
		}
	}
	t.Total = t.Subtotal.Add(t.IVA).Add(t.Tip)
	return t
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
		if !totals[i].Subtotal.IsPositive() {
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

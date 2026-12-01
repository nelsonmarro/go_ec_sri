package sri

import (
	"fmt"
	"testing"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func dec(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func assertDec(t *testing.T, want string, got decimal.Decimal, label ...any) {
	t.Helper()
	assert.True(t, dec(want).Equal(got), "%s: want %s, got %s", fmt.Sprint(label...), want, got.String())
}

func line(qty, price, discount string, vat VATCode) Line {
	return Line{Code: "P-001", Description: "Artículo", Quantity: dec(qty), UnitPrice: dec(price), Discount: dec(discount), VAT: vat}
}

func TestTotals(t *testing.T) {
	tests := []struct {
		name                              string
		lines                             []Line
		sub0, sub15, discount, iva, total string
		lineSubtotals, lineIVAs           []string
	}{
		{
			name:  "only 0 %",
			lines: []Line{line("2", "10", "0", VAT0), line("1", "5.565", "0", VAT0)}, // half away from zero, not to even
			sub0:  "25.57", sub15: "0", discount: "0", iva: "0", total: "25.57",
			lineSubtotals: []string{"20", "5.57"}, lineIVAs: []string{"0", "0"},
		},
		{
			name:  "only 15 %",
			lines: []Line{line("1", "100", "0", VAT15)},
			sub0:  "0", sub15: "100", discount: "0", iva: "15", total: "115",
			lineSubtotals: []string{"100"}, lineIVAs: []string{"15"},
		},
		{
			name:  "mixed 0 and 15 with a discount",
			lines: []Line{line("2", "10", "0", VAT0), line("1", "100", "10", VAT15)},
			sub0:  "20", sub15: "90", discount: "10", iva: "13.50", total: "123.50",
			lineSubtotals: []string{"20", "90"}, lineIVAs: []string{"0", "13.50"},
		},
		{
			name:  "a discount that leaves a fraction is rounded on the line",
			lines: []Line{line("3", "0.333333", "0.01", VAT15)},
			sub0:  "0", sub15: "0.99", discount: "0.01", iva: "0.15", total: "1.14",
			lineSubtotals: []string{"0.99"}, lineIVAs: []string{"0.15"},
		},
		{
			// Validate rejects a discount with 3 decimals; Totals still rounds the sum.
			name:  "the discount sum is rounded to 2 decimals",
			lines: []Line{line("1", "10", "0.333", VAT0), line("1", "10", "0.333", VAT0)},
			sub0:  "19.34", sub15: "0", discount: "0.67", iva: "0", total: "19.34",
			lineSubtotals: []string{"9.67", "9.67"}, lineIVAs: []string{"0", "0"},
		},
		{
			name:  "six decimal quantity and price",
			lines: []Line{line("0.333333", "3.141593", "0", VAT15)}, // 1.047197... -> 1.05
			sub0:  "0", sub15: "1.05", discount: "0", iva: "0.16", total: "1.21",
			lineSubtotals: []string{"1.05"}, lineIVAs: []string{"0.16"},
		},
		{
			name:  "rounding half away from zero, no gap",
			lines: []Line{line("1", "0.33", "0", VAT15), line("1", "0.33", "0", VAT15), line("1", "0.33", "0", VAT15)},
			sub0:  "0", sub15: "0.99", discount: "0", iva: "0.15", total: "1.14",
			lineSubtotals: []string{"0.33", "0.33", "0.33"}, lineIVAs: []string{"0.05", "0.05", "0.05"},
		},
		{
			name:  "three lines, gap of minus one cent on the last line",
			lines: []Line{line("1", "0.10", "0", VAT15), line("1", "0.10", "0", VAT15), line("1", "0.10", "0", VAT15)},
			sub0:  "0", sub15: "0.30", discount: "0", iva: "0.05", total: "0.35",
			lineSubtotals: []string{"0.10", "0.10", "0.10"}, lineIVAs: []string{"0.02", "0.02", "0.01"},
		},
		{
			name:  "three lines, minus one cent skips a line that would go negative",
			lines: []Line{line("1", "0.10", "0", VAT15), line("1", "0.10", "0", VAT15), line("1", "0.03", "0", VAT15)},
			sub0:  "0", sub15: "0.23", discount: "0", iva: "0.03", total: "0.26",
			lineSubtotals: []string{"0.10", "0.10", "0.03"}, lineIVAs: []string{"0.02", "0.01", "0.00"},
		},
		{
			name:  "three lines, gap of plus one cent on the last line",
			lines: []Line{line("1", "0.03", "0", VAT15), line("1", "0.23", "0", VAT15), line("1", "0.43", "0", VAT15)},
			sub0:  "0", sub15: "0.69", discount: "0", iva: "0.10", total: "0.79",
			lineSubtotals: []string{"0.03", "0.23", "0.43"}, lineIVAs: []string{"0.00", "0.03", "0.07"},
		},
		{
			// With two-decimal bases three lines can only be one cent apart; a
			// two-cent gap needs four lines.
			name:  "four lines, gap of plus two cents on the last two",
			lines: []Line{line("1", "0.03", "0", VAT15), line("1", "0.03", "0", VAT15), line("1", "0.03", "0", VAT15), line("1", "0.03", "0", VAT15)},
			sub0:  "0", sub15: "0.12", discount: "0", iva: "0.02", total: "0.14",
			lineSubtotals: []string{"0.03", "0.03", "0.03", "0.03"}, lineIVAs: []string{"0", "0", "0.01", "0.01"},
		},
		{
			name:  "four lines, gap of minus two cents on the last two",
			lines: []Line{line("1", "0.10", "0", VAT15), line("1", "0.10", "0", VAT15), line("1", "0.10", "0", VAT15), line("1", "0.10", "0", VAT15)},
			sub0:  "0", sub15: "0.40", discount: "0", iva: "0.06", total: "0.46",
			lineSubtotals: []string{"0.10", "0.10", "0.10", "0.10"}, lineIVAs: []string{"0.02", "0.02", "0.01", "0.01"},
		},
		{
			name: "plus one cent skips a free line and a 0 % line",
			lines: []Line{
				line("1", "0.03", "0", VAT15), line("1", "0.23", "0", VAT15), line("1", "0.43", "0", VAT15),
				line("1", "0", "0", VAT15), line("1", "5", "0", VAT0),
			},
			sub0: "5", sub15: "0.69", discount: "0", iva: "0.10", total: "5.79",
			lineSubtotals: []string{"0.03", "0.23", "0.43", "0", "5"}, lineIVAs: []string{"0.00", "0.03", "0.07", "0", "0"},
		},
		{
			name: "minus one cent skips a free line and a 0 % line",
			lines: []Line{
				line("1", "0.10", "0", VAT15), line("1", "0.10", "0", VAT15), line("1", "0.10", "0", VAT15),
				line("1", "0", "0", VAT15), line("1", "5", "0", VAT0),
			},
			sub0: "5", sub15: "0.30", discount: "0", iva: "0.05", total: "5.35",
			lineSubtotals: []string{"0.10", "0.10", "0.10", "0", "5"}, lineIVAs: []string{"0.02", "0.02", "0.01", "0", "0"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Invoice{Lines: tt.lines}.Totals()
			assertDec(t, tt.sub0, got.VATBase(VAT0), "subtotal 0")
			assertDec(t, tt.sub15, got.VATBase(VAT15), "subtotal 15")
			assertDec(t, tt.discount, got.Discount, "discount")
			assertDec(t, tt.iva, got.IVA, "iva")
			assertDec(t, tt.total, got.Total, "total")
			require.Len(t, got.Lines, len(tt.lines))
			for i := range tt.lines {
				assertDec(t, tt.lineSubtotals[i], got.Lines[i].Subtotal, fmt.Sprintf("line %d subtotal", i))
				assertDec(t, tt.lineIVAs[i], got.Lines[i].IVA, fmt.Sprintf("line %d iva", i))
			}
		})
	}
}

func TestCreditNoteTotalsFollowTheSameRule(t *testing.T) {
	lines := []Line{line("1", "0.10", "0", VAT15), line("1", "0.10", "0", VAT15), line("1", "0.10", "0", VAT15)}
	got := CreditNote{Lines: lines}.Totals()
	assert.Equal(t, Invoice{Lines: lines}.Totals(), got)
	assertDec(t, "0.05", got.IVA)
}

func TestTotalsWithoutLines(t *testing.T) {
	got := Invoice{}.Totals()
	assertDec(t, "0", got.Total)
	assert.Empty(t, got.Lines)
}

func vatOf(t *testing.T, got Totals) []string {
	t.Helper()
	var out []string
	for _, v := range got.VAT {
		out = append(out, fmt.Sprintf("%s %s %s", v.Code, v.Base.StringFixed(2), v.Amount.StringFixed(2)))
	}
	return out
}

func TestTotalsByVATCode(t *testing.T) {
	l := func(price string, vat VATCode) Line { return line("1", price, "0", vat) }

	t.Run("5 % rounds up", func(t *testing.T) {
		got := Invoice{Lines: []Line{l("10.10", VAT5)}}.Totals()
		assertDec(t, "10.10", got.VATBase(VAT5))
		assertDec(t, "0.51", got.VATOf(VAT5))
		assertDec(t, "10.61", got.Total)
	})

	t.Run("the cent is spread inside the code", func(t *testing.T) {
		got := Invoice{Lines: []Line{l("0.10", VAT15), l("10.10", VAT5), l("0.10", VAT15), l("0.10", VAT15)}}.Totals()
		for i, want := range []string{"0.02", "0.51", "0.02", "0.01"} {
			assertDec(t, want, got.Lines[i].IVA, fmt.Sprintf("line %d", i))
		}
		assertDec(t, "0.05", got.VATOf(VAT15))
		assertDec(t, "0.51", got.VATOf(VAT5))
		assertDec(t, "0.56", got.IVA)
	})

	t.Run("a mix of codes", func(t *testing.T) {
		got := Invoice{Lines: []Line{l("20.00", VAT0), l("100.00", VAT15), l("10.10", VAT5), l("7.00", VATNotSubject), l("3.00", VATExempt)}}.Totals()
		assert.Equal(t, []string{"0 20.00 0.00", "4 100.00 15.00", "5 10.10 0.51", "6 7.00 0.00", "7 3.00 0.00"}, vatOf(t, got))
		assertDec(t, "140.10", got.Subtotal)
		assertDec(t, "15.51", got.IVA)
		assertDec(t, "155.61", got.Total)
	})

	t.Run("the nine rates, ordered by numeric code", func(t *testing.T) {
		got := Invoice{Lines: []Line{
			l("20.00", VAT0), l("10.00", VAT12), l("10.00", VAT14), l("100.00", VAT15), l("10.10", VAT5),
			l("7.00", VATNotSubject), l("3.00", VATExempt), l("50.00", VATDifferentiated), l("100.00", VAT13),
		}}.Totals()
		assert.Equal(t, []string{
			"0 20.00 0.00", "2 10.00 1.20", "3 10.00 1.40", "4 100.00 15.00", "5 10.10 0.51",
			"6 7.00 0.00", "7 3.00 0.00", "8 50.00 4.00", "10 100.00 13.00",
		}, vatOf(t, got))
		assertDec(t, "310.10", got.Subtotal)
		assertDec(t, "35.11", got.IVA)
		assertDec(t, "345.21", got.Total)
	})

	t.Run("the tip joins the total, not the IVA", func(t *testing.T) {
		got := Invoice{Lines: []Line{line("1", "10.00", "0", VAT15)}, Tip: dec("1.00")}.Totals()
		assertDec(t, "10.00", got.Subtotal)
		assertDec(t, "1.50", got.IVA)
		assertDec(t, "1.00", got.Tip)
		assertDec(t, "12.50", got.Total)
		assertDec(t, "0", Invoice{Lines: []Line{line("1", "10.00", "0", VAT15)}}.Totals().Tip)
		assertDec(t, "0", CreditNote{Lines: []Line{line("1", "10.00", "0", VAT15)}}.Totals().Tip)
	})

	t.Run("an absent code is zero", func(t *testing.T) {
		got := Invoice{Lines: []Line{l("1.00", VAT0)}}.Totals()
		assertDec(t, "0", got.VATBase(VAT13))
		assertDec(t, "0", got.VATOf(VAT13))
	})

	t.Run("a zero base is not listed", func(t *testing.T) {
		got := Invoice{Lines: []Line{line("0", "5.00", "0", VAT15), l("1.00", VAT0)}}.Totals()
		assert.Equal(t, []string{"0 1.00 0.00"}, vatOf(t, got))
	})

	t.Run("an unknown code is calculated at 0 % after the known ones, without panic", func(t *testing.T) {
		got := Invoice{Lines: []Line{l("1.00", VATCode("9")), l("2.00", VAT15), l("3.00", VAT13)}}.Totals()
		assert.Equal(t, []string{"4 2.00 0.30", "10 3.00 0.39", "9 1.00 0.00"}, vatOf(t, got))
		assertDec(t, "0", got.VATOf(VATCode("9")))
		assertDec(t, "0.69", got.IVA)
	})
}

func TestSettleCreditVAT(t *testing.T) {
	tests := []struct {
		name                          string
		code                          VATCode
		creditedBase, creditedVAT, nb string
		want                          string
		ok                            bool
	}{
		{"first note", VAT15, "0", "0", "33.33", "5.00", true},
		{"same base again", VAT15, "33.33", "5.00", "33.33", "5.00", true},
		{"third part", VAT15, "66.66", "10.00", "33.34", "5.00", true},
		{"tiny base rounds to zero", VAT15, "0", "0", "0.03", "0.00", true},
		{"the second tiny note takes the cent", VAT15, "0.03", "0.00", "0.03", "0.01", true},
		{"third tiny note", VAT15, "0.06", "0.01", "0.04", "0.01", true},
		{"negative result", VAT15, "100.00", "15.50", "1.00", "", false},
		{"a note without base of that rate has nothing to settle", VAT15, "0.06", "0.00", "0", "", false},
		{"a negative base is refused", VAT15, "10.00", "1.50", "-1.00", "", false},
		{"more than one cent away", VAT15, "100.00", "14.90", "1.00", "", false},
		{"rate zero", VAT0, "0", "0", "10.00", "", false},
		{"unknown code", VATCode("9"), "0", "0", "10.00", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := SettleCreditVAT(tt.code, dec(tt.creditedBase), dec(tt.creditedVAT), dec(tt.nb))
			assert.Equal(t, tt.ok, ok)
			if tt.ok {
				assertDec(t, tt.want, got)
			}
		})
	}
}

func TestCreditNoteExactVATAddsUp(t *testing.T) {
	// An invoice of 0.10 at 15 % carries VAT 0.02; it is returned in three notes.
	bases := []string{"0.03", "0.03", "0.04"}
	plain := []string{"0.00", "0.00", "0.01"}
	settled := []string{"0.00", "0.01", "0.01"}
	creditedBase, creditedVAT := decimal.Zero, decimal.Zero
	for i, b := range bases {
		cn := CreditNote{Lines: []Line{line("1", b, "0", VAT15)}}
		assertDec(t, plain[i], cn.Totals().IVA, "plain note ", i)
		vat, ok := SettleCreditVAT(VAT15, creditedBase, creditedVAT, dec(b))
		require.True(t, ok)
		assertDec(t, settled[i], vat, "settled value ", i)
		cn.ExactVAT = []VATAmount{{Code: VAT15, Amount: vat}}
		assertDec(t, settled[i], cn.Totals().IVA, "settled note ", i)
		creditedBase, creditedVAT = creditedBase.Add(dec(b)), creditedVAT.Add(vat)
	}
	assertDec(t, "0.02", creditedVAT)
}

func TestCreditNoteExactVATTotals(t *testing.T) {
	t.Run("one line takes the cent", func(t *testing.T) {
		cn := CreditNote{Lines: []Line{line("1", "0.03", "0", VAT15)}, ExactVAT: []VATAmount{{VAT15, dec("0.01")}}}
		tot := cn.Totals()
		assertDec(t, "0.01", tot.Lines[0].IVA)
		assertDec(t, "0.01", tot.IVA)
		assertDec(t, "0.04", tot.Total)
		assertDec(t, "0.01", tot.VATOf(VAT15))
	})
	t.Run("the gap is taken from the last line", func(t *testing.T) {
		cn := CreditNote{Lines: []Line{line("1", "50.00", "0", VAT15), line("1", "50.00", "0", VAT15)}, ExactVAT: []VATAmount{{VAT15, dec("14.99")}}}
		tot := cn.Totals()
		assertDec(t, "7.50", tot.Lines[0].IVA)
		assertDec(t, "7.49", tot.Lines[1].IVA)
		assertDec(t, "14.99", tot.IVA)
		assertDec(t, "114.99", tot.Total)
	})
	t.Run("a code without an exact value stays computed", func(t *testing.T) {
		cn := CreditNote{Lines: []Line{line("1", "100.00", "0", VAT15), line("1", "10.00", "0", VAT5)}, ExactVAT: []VATAmount{{VAT15, dec("15.01")}}}
		tot := cn.Totals()
		assertDec(t, "15.01", tot.VATOf(VAT15))
		assertDec(t, "0.50", tot.VATOf(VAT5))
		assertDec(t, "125.51", tot.Total)
	})
}

// otherTaxesLines is the reference case of the spec: line A carries an ICE and
// an IRBPNR, line B carries nothing.
func otherTaxesLines() []Line {
	a := line("10", "2.00", "0", VAT15)
	a.OtherTaxes = []Tax{
		{Kind: TaxICE, Code: "3054", Rate: dec("10"), Base: dec("20.00"), Amount: dec("2.00")},
		{Kind: TaxIRBPNR, Code: "5001", Rate: dec("0.02"), Base: dec("10.00"), Amount: dec("0.20")},
	}
	return []Line{a, line("1", "10.00", "0", VAT15)}
}

func TestTotalsWithICEAndIRBPNR(t *testing.T) {
	got := Invoice{Lines: otherTaxesLines()}.Totals()
	assertDec(t, "30.00", got.Subtotal, "subtotal has no ICE")
	assertDec(t, "32.00", got.VATBase(VAT15), "VAT base adds the ICE")
	assertDec(t, "4.80", got.VATOf(VAT15))
	assertDec(t, "4.80", got.IVA)
	assertDec(t, "2.00", got.OtherTax(TaxICE))
	assertDec(t, "0.20", got.OtherTax(TaxIRBPNR))
	assertDec(t, "0", got.OtherTax(TaxVAT))
	assertDec(t, "37.00", got.Total)
	assertDec(t, "20.00", got.Lines[0].Subtotal)
	assertDec(t, "22.00", got.Lines[0].VATBase)
	assertDec(t, "3.30", got.Lines[0].IVA)
	assertDec(t, "10.00", got.Lines[1].VATBase)
	assertDec(t, "1.50", got.Lines[1].IVA)
	require.Len(t, got.OtherTaxes, 2)
	want := []TaxTotal{
		{Kind: TaxICE, Code: "3054", Base: dec("20.00"), Amount: dec("2.00")},
		{Kind: TaxIRBPNR, Code: "5001", Base: dec("10.00"), Amount: dec("0.20")},
	}
	for i, w := range want {
		assert.Equal(t, w.Kind, got.OtherTaxes[i].Kind)
		assert.Equal(t, w.Code, got.OtherTaxes[i].Code)
		assertDec(t, w.Base.String(), got.OtherTaxes[i].Base, "base ", i)
		assertDec(t, w.Amount.String(), got.OtherTaxes[i].Amount, "amount ", i)
	}
}

func TestTotalsICERounding(t *testing.T) {
	l := line("3", "0.33", "0", VAT15)
	l.OtherTaxes = []Tax{{Kind: TaxICE, Code: "3054", Rate: dec("10"), Base: dec("0.99"), Amount: dec("0.10")}}
	got := Invoice{Lines: []Line{l}}.Totals()
	assertDec(t, "0.99", got.Subtotal)
	assertDec(t, "1.09", got.VATBase(VAT15))
	assertDec(t, "0.16", got.IVA)
	assertDec(t, "0.16", got.Lines[0].IVA)
	assertDec(t, "1.25", got.Total)
}

func TestTotalsIRBPNRStaysOutOfTheVATBase(t *testing.T) {
	l := line("1", "100.00", "0", VAT15)
	l.OtherTaxes = []Tax{{Kind: TaxIRBPNR, Code: "5001", Rate: dec("0.02"), Base: dec("10"), Amount: dec("0.20")}}
	got := Invoice{Lines: []Line{l}}.Totals()
	assertDec(t, "100.00", got.VATBase(VAT15))
	assertDec(t, "15.00", got.IVA)
	assertDec(t, "115.20", got.Total)
}

func TestTotalsOtherTaxesGroupAndOrder(t *testing.T) {
	ice := func(code, amount string) Line {
		l := line("1", "10.00", "0", VAT0)
		l.OtherTaxes = []Tax{{Kind: TaxICE, Code: code, Rate: dec("10"), Base: dec("10.00"), Amount: dec(amount)}}
		return l
	}
	irb := line("1", "10.00", "0", VAT0)
	irb.OtherTaxes = []Tax{{Kind: TaxIRBPNR, Code: "5001", Rate: dec("0.02"), Base: dec("10"), Amount: dec("0.20")}}
	got := Invoice{Lines: []Line{irb, ice("3054", "2.00"), ice("3054", "3.00"), ice("3011", "1.00"), ice("999", "0.50")}}.Totals()
	var seen []string
	for _, o := range got.OtherTaxes {
		seen = append(seen, string(o.Kind)+" "+o.Code+" "+o.Base.String()+" "+o.Amount.String())
	}
	// ICE first, codes ascending as numbers (999 before 3011), then IRBPNR.
	assert.Equal(t, []string{"3 999 10 0.5", "3 3011 10 1", "3 3054 20 5", "5 5001 10 0.2"}, seen)
}

func TestCreditNoteTotalsWithICE(t *testing.T) {
	got := CreditNote{Lines: otherTaxesLines()}.Totals()
	assertDec(t, "37.00", got.Total)
	got = CreditNote{Lines: otherTaxesLines(), ExactVAT: []VATAmount{{VAT15, dec("4.81")}}}.Totals()
	assertDec(t, "4.81", got.IVA)
	assertDec(t, "37.01", got.Total)
}

// The charges of an export invoice are part of the total: the golden is
// 1250.00 + 125.00 = 1375.00; with VAT and tip, 100.00 + 15.00 + 5.00 + 14.00.
func TestInvoiceTotalsExportCharges(t *testing.T) {
	g := goldenInvoiceExport().Totals()
	assertDec(t, "1250.00", g.Subtotal, "subtotal")
	assertDec(t, "125.00", g.ExportCharges, "charges")
	assertDec(t, "1375.00", g.Total, "total")

	inv := Invoice{
		Lines: []Line{line("1", "100.00", "0", VAT15)}, Tip: dec("5.00"),
		Export: &Export{Freight: dec("10.00"), Insurance: dec("2.50"), Customs: dec("1.25"), OtherTransport: dec("0.25")},
	}
	got := inv.Totals()
	assertDec(t, "100.00", got.Subtotal, "subtotal")
	assertDec(t, "15.00", got.IVA, "iva")
	assertDec(t, "14.00", got.ExportCharges, "charges")
	assertDec(t, "134.00", got.Total, "total")

	inv.Export = nil
	got = inv.Totals()
	assertDec(t, "0", got.ExportCharges, "no export, no charges")
	assertDec(t, "120.00", got.Total, "total without export")
}

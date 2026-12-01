package sri

import (
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mismatch is the code of a withheld amount that does not follow the percentage.
const mismatch = "withholding_amount_mismatch"

func TestWithholdingAmountSignAndZeroPercentage(t *testing.T) {
	cases := []struct {
		name  string
		lines []WithholdingLine
		want  []string
	}{
		{"renta at 0 % withholding 0.01", []WithholdingLine{{Tax: WithholdingRenta, Code: "332", Base: dec("100"), Percentage: dec("0"), Amount: dec("0.01")}},
			[]string{"supports[0].lines[0].amount " + mismatch}},
		{"renta at 0 % withholding 0.00", []WithholdingLine{{Tax: WithholdingRenta, Code: "332", Base: dec("100"), Percentage: dec("0"), Amount: dec("0.00")}}, nil},
		{"informative IVA line code 7 withholding 0.01", []WithholdingLine{{Tax: WithholdingIVA, Code: "7", Base: dec("15"), Percentage: dec("0"), Amount: dec("0.01")}},
			[]string{"supports[0].lines[0].amount " + mismatch}},
		{"informative IVA line code 7 withholding 0.00", []WithholdingLine{{Tax: WithholdingIVA, Code: "7", Base: dec("15"), Percentage: dec("0"), Amount: dec("0.00")}}, nil},
		{"negative amount within a cent of the computed 0.00", []WithholdingLine{{Tax: WithholdingRenta, Code: "312", Base: dec("0.10"), Percentage: dec("1"), Amount: dec("-0.01")}},
			[]string{"supports[0].lines[0].amount " + mismatch}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := sampleWithholding()
			w.Supports[0].Lines = c.lines
			assert.Equal(t, c.want, problems(t, w.Validate()))
		})
	}
}

// outsideYears are the years just outside what the schemas print.
func outsideYears() []int { return []int{1999, 2100} }

func TestCalendarDatesOutside2000To2099(t *testing.T) {
	at := func(y int) time.Time { return time.Date(y, 6, 15, 0, 0, 0, 0, ecuadorTime) }
	for _, y := range outsideYears() {
		ys := strconv.Itoa(y)
		t.Run("invoice "+ys, func(t *testing.T) {
			i := sampleInvoice()
			i.Header.IssueDate = at(y)
			assert.Equal(t, []string{"header.issue_date header_issue_date_required"}, problems(t, i.Validate()))
		})
		t.Run("settlement "+ys, func(t *testing.T) {
			s := goldenSettlement()
			s.Header.AccessKey, s.Header.IssueDate = "", at(y)
			assert.Equal(t, []string{"header.issue_date header_issue_date_required"}, problems(t, s.Validate()))
		})
		t.Run("credit note "+ys, func(t *testing.T) {
			c := sampleCreditNote()
			c.Header.IssueDate = at(y)
			assert.Equal(t, []string{"header.issue_date header_issue_date_required"}, problems(t, c.Validate()))
			c = sampleCreditNote()
			c.ModifiedDate = at(y)
			assert.Equal(t, []string{"modified_date credit_note_modified_invalid"}, problems(t, c.Validate()))
		})
		t.Run("debit note "+ys, func(t *testing.T) {
			n := sampleDebitNote()
			n.Header.IssueDate = at(y)
			assert.Equal(t, []string{"header.issue_date header_issue_date_required"}, problems(t, n.Validate()))
			n = sampleDebitNote()
			n.ModifiedDate = at(y)
			assert.Equal(t, []string{"modified_date debit_note_modified_invalid"}, problems(t, n.Validate()))
		})
		t.Run("withholding "+ys, func(t *testing.T) {
			w := sampleWithholding()
			w.Header.IssueDate = at(y)
			assert.Equal(t, []string{"header.issue_date header_issue_date_required"}, problems(t, w.Validate()))
			w = sampleWithholding()
			w.FiscalPeriod = at(y)
			assert.Equal(t, []string{"fiscal_period withholding_period_required"}, problems(t, w.Validate()))
			w = sampleWithholding()
			w.Supports[0].IssueDate = at(y)
			assert.Equal(t, []string{"supports[0].issue_date support_document_invalid"}, problems(t, w.Validate()))
		})
		t.Run("guide "+ys, func(t *testing.T) {
			g := goldenDeliveryGuide()
			g.Header.AccessKey, g.Header.IssueDate = "", at(y)
			assert.Contains(t, problems(t, g.Validate()), "header.issue_date header_issue_date_required")
			g = goldenDeliveryGuide()
			g.TransportStart = at(y)
			assert.Contains(t, problems(t, g.Validate()), "transport_start guide_transport_dates_invalid")
			g = goldenDeliveryGuide()
			g.TransportEnd = at(y)
			assert.Contains(t, problems(t, g.Validate()), "transport_end guide_transport_dates_invalid")
			g = goldenDeliveryGuide()
			g.Recipients[0].Support.IssueDate = at(y)
			assert.Equal(t, []string{"recipients[0].support guide_support_invalid"}, problems(t, g.Validate()))
		})
	}
}

func TestCalendarDatesAtTheEdgesOfTheSchemaAreXSDValid(t *testing.T) {
	for _, y := range []int{2000, 2099} {
		t.Run(strconv.Itoa(y), func(t *testing.T) {
			inv := sampleInvoice()
			inv.Header.IssueDate = time.Date(y, 12, 31, 0, 0, 0, 0, ecuadorTime)
			built, err := InvoiceXML(inv)
			require.NoError(t, err)
			validateXSD(t, invoiceXSD, built.XML)

			w := sampleWithholding()
			w.FiscalPeriod = time.Date(y, 1, 1, 0, 0, 0, 0, ecuadorTime)
			w.Supports[0].IssueDate = time.Date(y, 1, 1, 0, 0, 0, 0, ecuadorTime)
			wb, err := WithholdingXML(w)
			require.NoError(t, err)
			validateXSD(t, withholdingXSD, wb.XML)
		})
	}
}

const (
	maxMoney = "999999999999.99"
	maxScale = "999999999999.999999" // 18 digits, 6 decimals
	overOne  = "1000000000000"
)

func TestAmountsAtTheSchemaDigitLimit(t *testing.T) {
	big := func(i *Invoice, lines ...Line) { i.Lines = lines; payTotal(i) }
	t.Run("invoice unit price at the limit is accepted", func(t *testing.T) {
		i := sampleInvoice()
		big(&i, line("1", maxMoney, "0", VAT0))
		assert.NoError(t, i.Validate())
	})
	t.Run("invoice quantity at the limit is accepted", func(t *testing.T) {
		i := sampleInvoice()
		big(&i, line(maxScale, "0", "0", VAT0), line("1", "10", "0", VAT0))
		assert.NoError(t, i.Validate())
	})
	t.Run("invoice unit price above the limit", func(t *testing.T) {
		i := sampleInvoice()
		big(&i, line("1", overOne, "0", VAT0))
		assert.Contains(t, problems(t, i.Validate()), "lines[0].unit_price amount_too_many_decimals")
	})
	t.Run("invoice quantity above the limit", func(t *testing.T) {
		i := sampleInvoice()
		big(&i, line(overOne, "0", "0", VAT0), line("1", "10", "0", VAT0))
		assert.Contains(t, problems(t, i.Validate()), "lines[0].quantity amount_too_many_decimals")
	})
	t.Run("invoice discount above the limit", func(t *testing.T) {
		i := sampleInvoice()
		big(&i, line("1", "2000000000000", overOne, VAT0), line("1", "10", "0", VAT0))
		assert.Contains(t, problems(t, i.Validate()), "lines[0].discount amount_too_many_decimals")
	})
	t.Run("invoice lines adding up above the limit", func(t *testing.T) {
		i := sampleInvoice()
		big(&i, line("1", "600000000000", "0", VAT0), line("1", "600000000000", "0", VAT0))
		assert.Contains(t, problems(t, i.Validate()), "lines amount_too_many_decimals")
	})
	t.Run("invoice tip above the limit", func(t *testing.T) {
		i := sampleInvoice()
		i.Tip = dec(overOne)
		assert.Contains(t, problems(t, i.Validate()), "tip tip_invalid")
	})
	t.Run("payment above the limit and term days", func(t *testing.T) {
		i := sampleInvoice()
		i.Payments = []Payment{{Method: "01", Amount: dec(overOne)}}
		assert.Contains(t, problems(t, i.Validate()), "payments[0].amount amount_too_many_decimals")
		i = sampleInvoice()
		if strconv.IntSize < 64 {
			t.Skip("the term limit does not fit an int on 32 bits")
		}
		i.Payments[0].TermDays = int(termLimit)
		assert.NoError(t, i.Validate())
		i.Payments[0].TermDays = int(termLimit + 1)
		assert.Equal(t, []string{"payments[0].term_days payment_amount_invalid"}, problems(t, i.Validate()))
	})
	t.Run("credit note total above the limit through its VAT", func(t *testing.T) {
		c := sampleCreditNote()
		c.Lines = []Line{line("1", maxMoney, "0", VAT0)}
		assert.NoError(t, c.Validate())
		c.Lines = []Line{line("1", maxMoney, "0", VAT15)}
		assert.Equal(t, []string{"lines amount_too_many_decimals"}, problems(t, c.Validate()))
	})
	t.Run("credit note exact VAT above the limit", func(t *testing.T) {
		c := sampleCreditNote()
		c.Lines = []Line{line("1", "100", "0", VAT15)}
		c.ExactVAT = []VATAmount{{Code: VAT15, Amount: dec(overOne)}}
		assert.Contains(t, problems(t, c.Validate()), "exact_vat[0] credit_note_vat_invalid")
	})
	t.Run("debit note reason amount", func(t *testing.T) {
		n := sampleDebitNote()
		n.Reasons = []DebitReason{{Reason: "Intereses", Amount: dec(maxMoney)}}
		n.VAT = []VATBase{{Code: VAT0, Base: dec(maxMoney)}}
		n.Payments = []Payment{{Method: "20", Amount: dec(maxMoney)}}
		assert.NoError(t, n.Validate())
		n.Reasons[0].Amount = dec(overOne)
		assert.Contains(t, problems(t, n.Validate()), "reasons[0].amount amount_too_many_decimals")
	})
	t.Run("settlement unit price", func(t *testing.T) {
		s := goldenSettlement()
		s.Lines = []Line{line("1", overOne, "0", VAT0)}
		s.Payments = []Payment{{Method: "01", Amount: dec("1")}}
		assert.Contains(t, problems(t, s.Validate()), "lines[0].unit_price amount_too_many_decimals")
	})
	t.Run("guide item quantity", func(t *testing.T) {
		g := goldenDeliveryGuide()
		g.Recipients[0].Items[0].Quantity = dec(maxScale)
		assert.NoError(t, g.Validate())
		g.Recipients[0].Items[0].Quantity = dec(overOne)
		assert.Equal(t, []string{"recipients[0].items[0].quantity amount_too_many_decimals"}, problems(t, g.Validate()))
	})
	t.Run("withholding base, amount, tax and total", func(t *testing.T) {
		w := sampleWithholding()
		s := &w.Supports[0]
		s.Taxes, s.Total = []Tax{{Kind: TaxVAT, Code: "0", Base: dec(maxMoney), Amount: dec("0")}}, dec(maxMoney)
		s.Payments = []Payment{{Method: "20", Amount: dec(maxMoney)}}
		s.Lines = []WithholdingLine{{Tax: WithholdingRenta, Code: "312", Base: dec(maxMoney), Percentage: dec("1"), Amount: dec("10000000000.00")}}
		assert.NoError(t, w.Validate())
		s.Lines[0].Base = dec(overOne)
		s.Lines[0].Amount = dec("10000000000.00")
		assert.Contains(t, problems(t, w.Validate()), "supports[0].lines[0].base amount_too_many_decimals")
		s.Lines[0].Base = dec("100")
		s.Lines[0].Amount = dec(overOne)
		assert.Contains(t, problems(t, w.Validate()), "supports[0].lines[0].amount amount_too_many_decimals")
		s.Lines[0].Amount = dec("1")
		s.Taxes[0].Base = dec(overOne)
		assert.Contains(t, problems(t, w.Validate()), "supports[0].taxes[0] support_tax_invalid")
		s.Taxes[0].Base = dec(maxMoney)
		s.Total = dec(overOne)
		assert.Contains(t, problems(t, w.Validate()), "supports[0].total amount_too_many_decimals")
	})
}

func TestAmountsAtTheSchemaDigitLimitAreXSDValid(t *testing.T) {
	i := sampleInvoice()
	i.Lines = []Line{line(maxScale, "0", "0", VAT0), line("1", maxMoney, "0", VAT0)}
	payTotal(&i)
	if strconv.IntSize < 64 {
		i.Payments[0].TermDays = math.MaxInt
	} else {
		i.Payments[0].TermDays = int(termLimit)
	}
	built, err := InvoiceXML(i)
	require.NoError(t, err)
	validateXSD(t, invoiceXSD, built.XML)
}

func TestCreditNoteReasonLength(t *testing.T) {
	c := sampleCreditNote()
	c.Reason = " "
	assert.Equal(t, []string{"reason credit_note_reason_required"}, problems(t, c.Validate()))
	c.Reason = strings.Repeat("ñ", 300)
	assert.NoError(t, c.Validate())
	c.Reason = strings.Repeat("ñ", 301)
	assert.Equal(t, []string{"reason text_too_long"}, problems(t, c.Validate()))
}

func TestSummedOtherTaxBaseMustFitTheSchema(t *testing.T) {
	bottles := func(base string) []Tax {
		return []Tax{{Kind: TaxIRBPNR, Code: IRBPNRCode, Rate: dec("0.02"), Base: dec(base), Amount: dec("0.02")}}
	}
	i := sampleInvoice()
	a, b := line("1", "10.00", "0", VAT0), line("1", "10.00", "0", VAT0)
	a.OtherTaxes, b.OtherTaxes = bottles("600000000000.00"), bottles("600000000000.00")
	i.Lines = []Line{a, b}
	payTotal(&i)
	assert.Equal(t, []string{"lines amount_too_many_decimals"}, problems(t, i.Validate()))

	b.OtherTaxes = bottles("399999999999.99")
	i.Lines = []Line{a, b}
	payTotal(&i)
	assert.NoError(t, i.Validate())
}

func TestDebitNoteSummedTotalsMustFitTheSchema(t *testing.T) {
	n := sampleDebitNote()
	n.Reasons = []DebitReason{{Reason: "Cargo uno", Amount: dec("999999999999.99")}, {Reason: "Cargo dos", Amount: dec("999999999999.99")}}
	n.VAT = []VATBase{{Code: VAT0, Base: dec("999999999999.99")}, {Code: VATExempt, Base: dec("999999999999.99")}}
	n.Payments = []Payment{{Method: "20", Amount: dec("999999999999.99")}, {Method: "20", Amount: dec("999999999999.99")}}
	assert.Equal(t, []string{"reasons amount_too_many_decimals"}, problems(t, n.Validate()))
}

// termLimit is the most days of a payment term the schemas take; a variable so
// that converting it to an int compiles on 32-bit platforms too.
var termLimit = int64(99999999999999)

package sri

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// validReimbursement is the voucher of the ficha técnica example: IVA 15 % on
// a base of 100.00 is 15.00.
func validReimbursement() Reimbursement {
	return Reimbursement{
		SupplierIDType: IDRUC, SupplierID: "1790000000001", SupplierKind: SupplierCompany,
		Country: "593", DocType: DocInvoice, Number: "001-002-000000045",
		IssueDate:     time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC),
		Authorization: "1111111111",
		Taxes:         []Tax{{Kind: TaxVAT, Code: "4", Base: dec("100.00"), Amount: dec("15.00")}},
	}
}

// secondReimbursement has VAT 0 on 20.00 and an ICE of 5.15 over a zero base.
func secondReimbursement() Reimbursement {
	r := validReimbursement()
	r.SupplierIDType, r.SupplierID, r.SupplierKind = IDCedula, "1700000001", SupplierPerson
	r.Number = "002-003-000000007"
	r.Taxes = []Tax{
		{Kind: TaxVAT, Code: "0", Base: dec("20.00"), Amount: dec("0.00")},
		{Kind: TaxICE, Code: "3011", Rate: dec("0"), Base: dec("0.00"), Amount: dec("5.15")},
	}
	return r
}

// reimbursementInvoice is one line of 1 x 115.00 not subject to VAT, paid in
// full, with the example voucher.
func reimbursementInvoice() Invoice {
	i := sampleInvoice()
	i.Lines = []Line{line("1", "115.00", "0", VATNotSubject)}
	i.Payments = []Payment{{Method: "01", Amount: dec("115.00")}}
	i.Reimbursements = []Reimbursement{validReimbursement()}
	return i
}

func TestReimbursementTotals(t *testing.T) {
	base, tax := ReimbursementTotals(nil)
	assertDec(t, "0", base, "empty base")
	assertDec(t, "0", tax, "empty tax")

	base, tax = ReimbursementTotals([]Reimbursement{validReimbursement()})
	assertDec(t, "100.00", base, "one base")
	assertDec(t, "15.00", tax, "one tax")

	// 100.00 + 20.00 + 0.00 and 15.00 + 0.00 + 5.15: every tax of every
	// voucher counts, the ICE too.
	base, tax = ReimbursementTotals([]Reimbursement{validReimbursement(), secondReimbursement()})
	assertDec(t, "120.00", base, "two bases")
	assertDec(t, "20.15", tax, "two taxes")
}

func TestInvoiceReimbursementValid(t *testing.T) {
	i := reimbursementInvoice()
	require.NoError(t, i.Validate())
	i.Reimbursements = []Reimbursement{validReimbursement(), secondReimbursement()}
	require.NoError(t, i.Validate(), "the voucher total is not compared with the document total")
}

func TestReimbursementValidate(t *testing.T) {
	const (
		bad  = "reimbursement_invalid"
		taxE = "reimbursement_tax_invalid"
	)
	cases := []struct {
		name   string
		mutate func(*Reimbursement)
		want   []string
	}{
		{"id type 07 is refused and the id is not checked", func(r *Reimbursement) { r.SupplierIDType = IDFinalConsumer; r.SupplierID = "9999999999999" }, []string{"reimbursements[0].supplier_id_type " + bad}},
		{"empty id type", func(r *Reimbursement) { r.SupplierIDType = "" }, []string{"reimbursements[0].supplier_id_type " + bad}},
		{"RUC 123", func(r *Reimbursement) { r.SupplierID = "123" }, []string{"reimbursements[0].supplier_id " + bad}},
		{"cédula checked", func(r *Reimbursement) { r.SupplierIDType, r.SupplierID = IDCedula, "1700000002" }, []string{"reimbursements[0].supplier_id " + bad}},
		{"passport accepted", func(r *Reimbursement) { r.SupplierIDType, r.SupplierID = IDPassport, "AB-12345" }, nil},
		{"foreign id accepted", func(r *Reimbursement) { r.SupplierIDType, r.SupplierID = IDForeign, "XY1234567" }, nil},
		{"foreign id too short", func(r *Reimbursement) { r.SupplierIDType, r.SupplierID = IDForeign, "X1" }, []string{"reimbursements[0].supplier_id " + bad}},
		{"empty supplier kind", func(r *Reimbursement) { r.SupplierKind = SupplierNone }, []string{"reimbursements[0].supplier_kind " + bad}},
		{"supplier kind 03", func(r *Reimbursement) { r.SupplierKind = "03" }, []string{"reimbursements[0].supplier_kind " + bad}},
		{"country 999", func(r *Reimbursement) { r.Country = "999" }, []string{"reimbursements[0].country " + bad}},
		{"country 110", func(r *Reimbursement) { r.Country = "110" }, nil},
		{"country is required", func(r *Reimbursement) { r.Country = "" }, []string{"reimbursements[0].country " + bad}},
		{"doc type 1", func(r *Reimbursement) { r.DocType = "1" }, []string{"reimbursements[0].doc_type " + bad}},
		{"doc type 2 digits accepted", func(r *Reimbursement) { r.DocType = "04" }, nil},
		{"doc type 3 digits accepted", func(r *Reimbursement) { r.DocType = "041" }, nil},
		{"doc type 4 digits", func(r *Reimbursement) { r.DocType = "0411" }, []string{"reimbursements[0].doc_type " + bad}},
		{"number 1-1-45", func(r *Reimbursement) { r.Number = "1-1-45" }, []string{"reimbursements[0].number " + bad}},
		{"zero date", func(r *Reimbursement) { r.IssueDate = time.Time{} }, []string{"reimbursements[0].issue_date " + bad}},
		{"year 1999", func(r *Reimbursement) { r.IssueDate = time.Date(1999, 12, 31, 0, 0, 0, 0, time.UTC) }, []string{"reimbursements[0].issue_date " + bad}},
		{"year 2100", func(r *Reimbursement) { r.IssueDate = time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC) }, []string{"reimbursements[0].issue_date " + bad}},
		{"empty authorization", func(r *Reimbursement) { r.Authorization = "" }, []string{"reimbursements[0].authorization " + bad}},
		{"authorization of 11 digits", func(r *Reimbursement) { r.Authorization = "11111111111" }, []string{"reimbursements[0].authorization " + bad}},
		{"authorization with a letter", func(r *Reimbursement) { r.Authorization = "111111111a" }, []string{"reimbursements[0].authorization " + bad}},
		{"authorization of 37 digits", func(r *Reimbursement) { r.Authorization = "1234567890123456789012345678901234567" }, nil},
		{"authorization of 49 digits", func(r *Reimbursement) { r.Authorization = "1234567890123456789012345678901234567890123456789" }, nil},
		{"every subfield wrong is one error each", func(r *Reimbursement) {
			r.SupplierIDType, r.SupplierKind, r.Country, r.DocType, r.Number, r.IssueDate, r.Authorization = "07", "", "999", "1", "x", time.Time{}, ""
		}, []string{
			"reimbursements[0].supplier_id_type " + bad, "reimbursements[0].supplier_kind " + bad, "reimbursements[0].country " + bad,
			"reimbursements[0].doc_type " + bad, "reimbursements[0].number " + bad, "reimbursements[0].issue_date " + bad,
			"reimbursements[0].authorization " + bad,
		}},

		{"no taxes", func(r *Reimbursement) { r.Taxes = nil }, []string{"reimbursements[0].taxes " + taxE}},
		{"unknown kind", func(r *Reimbursement) { r.Taxes[0].Kind = "9" }, []string{"reimbursements[0].taxes[0] " + taxE}},
		{"VAT code 9", func(r *Reimbursement) { r.Taxes[0].Code = "9" }, []string{"reimbursements[0].taxes[0] " + taxE}},
		{"VAT with a rate", func(r *Reimbursement) { r.Taxes[0].Rate = dec("15") }, []string{"reimbursements[0].taxes[0] " + taxE}},
		{"ICE rate 10.5 accepted", func(r *Reimbursement) {
			r.Taxes = []Tax{{Kind: TaxICE, Code: "3011", Rate: dec("10.5"), Base: dec("100.00"), Amount: dec("10.50")}}
		}, nil},
		{"ICE rate 99.99 accepted", func(r *Reimbursement) {
			r.Taxes = []Tax{{Kind: TaxICE, Code: "3011", Rate: dec("99.99"), Base: dec("100.00"), Amount: dec("99.99")}}
		}, nil},
		{"ICE rate 10.505 has 3 decimals", func(r *Reimbursement) {
			r.Taxes = []Tax{{Kind: TaxICE, Code: "3011", Rate: dec("10.505"), Base: dec("100.00"), Amount: dec("10.50")}}
		}, []string{"reimbursements[0].taxes[0] " + taxE}},
		{"ICE rate 100.01 has 5 digits", func(r *Reimbursement) {
			r.Taxes = []Tax{{Kind: TaxICE, Code: "3011", Rate: dec("100.01"), Base: dec("100.00"), Amount: dec("100.01")}}
		}, []string{"reimbursements[0].taxes[0] " + taxE}},
		{"IRBPNR rate 0.02 accepted", func(r *Reimbursement) {
			r.Taxes = []Tax{{Kind: TaxIRBPNR, Code: "5001", Rate: dec("0.02"), Base: dec("3.00"), Amount: dec("0.06")}}
		}, nil},
		{"ICE integer rate accepted", func(r *Reimbursement) {
			r.Taxes = []Tax{{Kind: TaxICE, Code: "3011", Rate: dec("10"), Base: dec("100.00"), Amount: dec("10.00")}}
		}, nil},
		{"ICE rate 10.00 is the integer 10", func(r *Reimbursement) {
			r.Taxes = []Tax{{Kind: TaxICE, Code: "3011", Rate: dec("10.00"), Base: dec("100.00"), Amount: dec("10.00")}}
		}, nil},
		{"ICE rate of 4 digits accepted", func(r *Reimbursement) {
			r.Taxes = []Tax{{Kind: TaxICE, Code: "3011", Rate: dec("9999"), Base: dec("1.00"), Amount: dec("1.00")}}
		}, nil},
		{"ICE rate of 5 digits", func(r *Reimbursement) {
			r.Taxes = []Tax{{Kind: TaxICE, Code: "3011", Rate: dec("10000"), Base: dec("1.00"), Amount: dec("1.00")}}
		}, []string{"reimbursements[0].taxes[0] " + taxE}},
		{"ICE negative rate", func(r *Reimbursement) {
			r.Taxes = []Tax{{Kind: TaxICE, Code: "3011", Rate: dec("-1"), Base: dec("1.00"), Amount: dec("1.00")}}
		}, []string{"reimbursements[0].taxes[0] " + taxE}},
		{"ICE code of 5 digits", func(r *Reimbursement) {
			r.Taxes = []Tax{{Kind: TaxICE, Code: "30110", Base: dec("1.00"), Amount: dec("1.00")}}
		}, []string{"reimbursements[0].taxes[0] " + taxE}},
		{"IRBPNR code letters", func(r *Reimbursement) {
			r.Taxes = []Tax{{Kind: TaxIRBPNR, Code: "50a1", Base: dec("1.00"), Amount: dec("1.00")}}
		}, []string{"reimbursements[0].taxes[0] " + taxE}},
		{"IRBPNR accepted", func(r *Reimbursement) {
			r.Taxes = []Tax{{Kind: TaxIRBPNR, Code: "5001", Rate: dec("0"), Base: dec("3.00"), Amount: dec("0.06")}}
		}, nil},
		{"repeated tax is flagged on the second", func(r *Reimbursement) {
			r.Taxes = append(r.Taxes, Tax{Kind: TaxVAT, Code: "4", Base: dec("100.00"), Amount: dec("15.00")})
		}, []string{"reimbursements[0].taxes[1] " + taxE}},
		{"same code of another kind is not a repeat", func(r *Reimbursement) {
			r.Taxes = append(r.Taxes, Tax{Kind: TaxICE, Code: "4", Base: dec("1.00"), Amount: dec("1.00")})
		}, nil},
		{"negative base", func(r *Reimbursement) { r.Taxes[0].Base = dec("-1") }, []string{"reimbursements[0].taxes[0] " + taxE}},
		{"negative value", func(r *Reimbursement) { r.Taxes[0].Amount = dec("-15.00") }, []string{"reimbursements[0].taxes[0] " + taxE}},
		{"base with 3 decimals", func(r *Reimbursement) { r.Taxes[0].Base = dec("100.001") }, []string{"reimbursements[0].taxes[0] " + taxE}},
		{"value with 3 decimals", func(r *Reimbursement) { r.Taxes[0].Amount = dec("15.001") }, []string{"reimbursements[0].taxes[0] " + taxE}},
		{"base of 13 integer digits", func(r *Reimbursement) {
			r.Taxes = []Tax{{Kind: TaxICE, Code: "3011", Base: dec("1000000000000.00"), Amount: dec("0.00")}}
		}, []string{"reimbursements[0].taxes[0] " + taxE}},
		{"base of 12 integer digits", func(r *Reimbursement) {
			r.Taxes = []Tax{{Kind: TaxICE, Code: "3011", Base: dec("999999999999.99"), Amount: dec("0.00")}}
		}, nil},
		{"VAT 15.02 on 100.00 is two cents off, on the amount only", func(r *Reimbursement) { r.Taxes[0].Amount = dec("15.02") }, []string{"reimbursements[0].taxes[0].amount " + taxE}},
		{"VAT 15.01 is within a cent", func(r *Reimbursement) { r.Taxes[0].Amount = dec("15.01") }, nil},
		{"VAT 14.99 is within a cent", func(r *Reimbursement) { r.Taxes[0].Amount = dec("14.99") }, nil},
		{"VAT 14.98 is two cents off", func(r *Reimbursement) { r.Taxes[0].Amount = dec("14.98") }, []string{"reimbursements[0].taxes[0].amount " + taxE}},
		{"zero rate with a value", func(r *Reimbursement) {
			r.Taxes = []Tax{{Kind: TaxVAT, Code: "0", Base: dec("20.00"), Amount: dec("0.01")}}
		}, []string{"reimbursements[0].taxes[0].amount " + taxE}},
		{"exempt with a value", func(r *Reimbursement) {
			r.Taxes = []Tax{{Kind: TaxVAT, Code: "7", Base: dec("20.00"), Amount: dec("0.01")}}
		}, []string{"reimbursements[0].taxes[0].amount " + taxE}},
		{"an invalid entry gets one error, not an amount one too", func(r *Reimbursement) {
			r.Taxes = []Tax{{Kind: TaxVAT, Code: "9", Base: dec("100.00"), Amount: dec("99.00")}}
		}, []string{"reimbursements[0].taxes[0] " + taxE}},
		{"a bad voucher field and a bad tax are both reported", func(r *Reimbursement) {
			r.Number = "x"
			r.Taxes[0].Amount = dec("16.00")
		}, []string{"reimbursements[0].number " + bad, "reimbursements[0].taxes[0].amount " + taxE}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			i := reimbursementInvoice()
			c.mutate(&i.Reimbursements[0])
			assert.Equal(t, c.want, problems(t, i.Validate()))
		})
	}
}

func TestReimbursementValidateIndexesTheVoucher(t *testing.T) {
	i := reimbursementInvoice()
	bad := secondReimbursement()
	bad.Authorization = ""
	bad.Taxes = nil
	i.Reimbursements = []Reimbursement{validReimbursement(), bad}
	assert.Equal(t, []string{
		"reimbursements[1].authorization reimbursement_invalid",
		"reimbursements[1].taxes reimbursement_tax_invalid",
	}, problems(t, i.Validate()))
}

// The schemas take 14 digits with 2 decimals, so each sum printed (bases,
// taxes and their total) has at most 12 integer digits even if every value
// fits on its own.
func TestReimbursementSumsFitTheSchema(t *testing.T) {
	const sum = "reimbursements amount_too_many_decimals"
	ice := func(base, amount string) Reimbursement {
		r := validReimbursement()
		r.Taxes = []Tax{{Kind: TaxICE, Code: "3011", Base: dec(base), Amount: dec(amount)}}
		return r
	}
	cases := []struct {
		name string
		rs   []Reimbursement
		want []string
	}{
		{"bases add up to 13 digits", []Reimbursement{ice("600000000000.00", "0.00"), ice("600000000000.00", "0.00")}, []string{sum}},
		{"taxes add up to 13 digits", []Reimbursement{ice("1.00", "600000000000.00"), ice("1.00", "600000000000.00")}, []string{sum}},
		{"only the total of both sums reaches 13 digits", []Reimbursement{ice("999999999999.00", "0.00"), ice("0.00", "1.00")}, []string{sum}},
		{"the total still fits at 999999999999.99", []Reimbursement{ice("999999999998.99", "0.00"), ice("0.00", "1.00")}, nil},
		{"one error even if both sums overflow", []Reimbursement{ice("999999999999.00", "999999999999.00"), ice("1.00", "1.00")}, []string{sum}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			i := reimbursementInvoice()
			i.Reimbursements = c.rs
			assert.Equal(t, c.want, problems(t, i.Validate()))
		})
	}
	// An invalid tax is the cause already reported: the sum is not judged.
	i := reimbursementInvoice()
	bad := ice("600000000000.00", "0.00")
	bad.Taxes = append(bad.Taxes, Tax{Kind: "9", Code: "1"})
	i.Reimbursements = []Reimbursement{bad, ice("600000000000.00", "0.00")}
	assert.Equal(t, []string{"reimbursements[0].taxes[1] reimbursement_tax_invalid"}, problems(t, i.Validate()))
}

// A voucher with an IRBPNR at 0.02 and a document type of 3 digits is valid,
// builds against the XSD and reads back as it was.
func TestReimbursementFractionalRateAndLongDocType(t *testing.T) {
	r := validReimbursement()
	r.DocType = "041"
	r.Taxes = []Tax{{Kind: TaxIRBPNR, Code: "5001", Rate: dec("0.02"), Base: dec("3.00"), Amount: dec("0.06")}}
	i := reimbursementInvoice()
	i.Reimbursements = []Reimbursement{r}
	require.NoError(t, i.Validate())
	b, err := InvoiceXML(i)
	require.NoError(t, err)
	assert.Contains(t, string(b.XML), "<codDocReembolso>041</codDocReembolso>")
	assert.Contains(t, string(b.XML), "<codigo>5</codigo><codigoPorcentaje>5001</codigoPorcentaje><tarifa>0.02</tarifa>")
	validateXSD(t, invoiceXSD, b.XML)
	p, err := ParseInvoice(b.XML)
	require.NoError(t, err)
	assertSameReimbursements(t, i.Reimbursements, p.Invoice.Reimbursements)
	assertDec(t, "0.02", p.Invoice.Reimbursements[0].Taxes[0].Rate, "rate")
	assert.Equal(t, DocType("041"), p.Invoice.Reimbursements[0].DocType)
	again, err := InvoiceXML(p.Invoice)
	require.NoError(t, err)
	assert.Equal(t, string(b.XML), string(again.XML))
}

// Reading is permissive: a voucher printed without country parses and
// Validate then reports the country.
func TestParseReimbursementWithoutCountry(t *testing.T) {
	raw := strings.Replace(string(readGolden(t, "invoice_01_reimbursement.golden.xml")),
		"<codPaisPagoProveedorReembolso>593</codPaisPagoProveedorReembolso>", "", 1)
	require.NotContains(t, raw, "codPaisPagoProveedorReembolso")
	p, err := ParseInvoice([]byte(raw))
	require.NoError(t, err)
	assert.Equal(t, "", p.Invoice.Reimbursements[0].Country)
	assert.Equal(t, []string{"reimbursements[0].country reimbursement_invalid"}, problems(t, p.Invoice.Validate()))
}

func TestPurchaseSettlementReimbursements(t *testing.T) {
	p := goldenSettlement()
	p.Reimbursements = []Reimbursement{validReimbursement(), secondReimbursement()}
	require.NoError(t, p.Validate())

	p.Reimbursements[1].Taxes[0].Amount = dec("0.01")
	p.Reimbursements[0].Authorization = "123"
	assert.Equal(t, []string{
		"reimbursements[0].authorization reimbursement_invalid",
		"reimbursements[1].taxes[0].amount reimbursement_tax_invalid",
	}, problems(t, p.Validate()))
}

// Without vouchers nothing about reimbursements is judged.
func TestNoReimbursementsNoProblems(t *testing.T) {
	i := sampleInvoice()
	require.Empty(t, i.Reimbursements)
	require.NoError(t, i.Validate())
}

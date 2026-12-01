package sri

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// sampleWithholding withholds 1.75 % of income tax on 100 and 30 % of the 15
// of VAT of a supplier's invoice that totals 115.
func sampleWithholding() Withholding {
	return Withholding{
		Header:       testHeader(),
		Issuer:       testIssuer(),
		Supplier:     Party{IDType: IDRUC, ID: "1790000000001", Name: "PROVEEDOR & HIJOS S.A.", Email: "proveedor@ejemplo.com"},
		FiscalPeriod: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC),
		Supports: []SupportDocument{{
			DocType: DocInvoice, Number: "001-001-000000123",
			IssueDate:     time.Date(2026, 11, 14, 0, 0, 0, 0, time.UTC),
			Authorization: "1411202601179000000000110010010000001231234567811",
			SustentoCode:  "01",
			Taxes:         []Tax{{Kind: TaxVAT, Code: "4", Base: dec("100"), Amount: dec("15")}}, Total: dec("115"),
			Payments: []Payment{{Method: "20", Amount: dec("115")}},
			Lines: []WithholdingLine{
				{Tax: WithholdingRenta, Code: "312", Base: dec("100"), Percentage: dec("1.75"), Amount: dec("1.75")},
				{Tax: WithholdingIVA, Code: "1", Base: dec("15"), Percentage: dec("30"), Amount: dec("4.50")},
			},
		}},
		Additional: []AdditionalField{{Name: "Correo", Value: "proveedor@ejemplo.com"}},
	}
}

func TestWithholdingValidateSample(t *testing.T) {
	w := sampleWithholding()
	assert.Nil(t, w.Validate())
	w.Header.AccessKey = keyFor(t, DocWithholding, w.Header, w.Issuer.RUC)
	require.NoError(t, w.Validate())
}

func TestWithholdingValidate(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Withholding)
		want   []string
	}{
		// Header, issuer and supplier.
		{"access key of an invoice", func(w *Withholding) {
			w.Header.AccessKey = keyFor(t, DocInvoice, w.Header, w.Issuer.RUC)
		}, []string{"header.access_key access_key_mismatch"}},
		{"supplier name of 301", func(w *Withholding) { w.Supplier.Name = strings.Repeat("ñ", 301) }, []string{"supplier.name text_too_long"}},
		{"issuer is checked", func(w *Withholding) { w.Issuer.RUC = "1790000002002" }, []string{"issuer.ruc issuer_ruc_invalid"}},
		{"final consumer supplier", func(w *Withholding) {
			w.Supplier = Party{IDType: IDFinalConsumer, ID: "9999999999999", Name: "CONSUMIDOR FINAL"}
		}, []string{"supplier.id_type party_id_type_invalid"}},
		{"foreign supplier (08) without a kind", func(w *Withholding) {
			w.Supplier = Party{IDType: IDForeign, ID: "X-99887766", Name: "FOREIGN SUPPLIER LTD"}
		}, []string{"supplier_kind withholding_supplier_kind_invalid"}},
		{"foreign supplier (08) company", func(w *Withholding) {
			w.Supplier = Party{IDType: IDForeign, ID: "X-99887766", Name: "FOREIGN SUPPLIER LTD"}
			w.SupplierKind = SupplierCompany
		}, nil},
		{"foreign supplier (08) person", func(w *Withholding) {
			w.Supplier = Party{IDType: IDForeign, ID: "X-99887766", Name: "FOREIGN SUPPLIER LTD"}
			w.SupplierKind = SupplierPerson
		}, nil},
		{"supplier kind 03 with a RUC", func(w *Withholding) { w.SupplierKind = "03" }, []string{"supplier_kind withholding_supplier_kind_invalid"}},
		{"supplier kind 02 with a RUC", func(w *Withholding) { w.SupplierKind = SupplierCompany }, nil},
		{"supplier kind 01 with a RUC", func(w *Withholding) { w.SupplierKind = SupplierPerson }, nil},
		{"passport supplier (06)", func(w *Withholding) {
			w.Supplier = Party{IDType: IDPassport, ID: "AB123456", Name: "JOHN SMITH"}
		}, nil},
		{"special taxpayer of 6 characters", func(w *Withholding) { w.Issuer.SpecialTaxpayerNumber = "123456" }, []string{"issuer.special_taxpayer_number issuer_special_taxpayer_invalid"}},
		{"special taxpayer of 13 characters", func(w *Withholding) { w.Issuer.SpecialTaxpayerNumber = "ABCDEFG123456" }, []string{"issuer.special_taxpayer_number issuer_special_taxpayer_invalid"}},
		{"special taxpayer of 5 characters", func(w *Withholding) { w.Issuer.SpecialTaxpayerNumber = "12345" }, nil},
		{"special taxpayer of 2 characters", func(w *Withholding) { w.Issuer.SpecialTaxpayerNumber = "12" }, []string{"issuer.special_taxpayer_number issuer_special_taxpayer_invalid"}},
		{"supplier with a bad cédula", func(w *Withholding) { w.Supplier.IDType, w.Supplier.ID = IDCedula, "1700000002" }, []string{"supplier.id party_cedula_invalid"}},
		{"supplier without name", func(w *Withholding) { w.Supplier.Name = "" }, []string{"supplier.name party_name_required"}},
		{"no fiscal period", func(w *Withholding) { w.FiscalPeriod = time.Time{} }, []string{"fiscal_period withholding_period_required"}},

		// Several support documents.
		{"no supports", func(w *Withholding) { w.Supports = nil }, []string{"supports supports_required"}},
		{"two documents with the same invalid number report the number once each", func(w *Withholding) {
			w.Supports = append(w.Supports, w.Supports[0])
			w.Supports[0].Number, w.Supports[1].Number = "", ""
		}, []string{"supports[0].number support_document_invalid", "supports[1].number support_document_invalid"}},
		{"the same document twice", func(w *Withholding) { w.Supports = append(w.Supports, w.Supports[0]) }, []string{"supports[1].number support_document_duplicated"}},
		{"the same number with another type", func(w *Withholding) {
			s := w.Supports[0]
			s.DocType, s.SustentoCode = DocSalesNote, "02"
			w.Supports = append(w.Supports, s)
		}, nil},
		{"second support without lines", func(w *Withholding) {
			s := secondSupport()
			s.Lines = nil
			w.Supports = append(w.Supports, s)
		}, []string{"supports[1].lines withholding_lines_required"}},
		{"second support with a bad tax", func(w *Withholding) {
			s := secondSupport()
			s.Taxes[0].Code = "9"
			w.Supports = append(w.Supports, s)
		}, []string{"supports[1].taxes[0] support_tax_invalid"}},
		{"second support with a bad line", func(w *Withholding) {
			s := secondSupport()
			s.Lines[0].Amount = dec("0.90")
			w.Supports = append(w.Supports, s)
		}, []string{"supports[1].lines[0].amount withholding_amount_mismatch"}},
		{"valid second support", func(w *Withholding) { w.Supports = append(w.Supports, secondSupport()) }, nil},

		// Support document.
		{"support of type 04", func(w *Withholding) { w.Supports[0].DocType = DocCreditNote }, []string{"supports[0].doc_type support_document_invalid"}},
		{"support number without hyphens", func(w *Withholding) { w.Supports[0].Number = "001001000000123" }, []string{"supports[0].number support_document_invalid"}},
		{"support without issue date", func(w *Withholding) { w.Supports[0].IssueDate = time.Time{} }, []string{"supports[0].issue_date support_document_invalid"}},
		{"authorization of 3 digits", func(w *Withholding) { w.Supports[0].Authorization = "123" }, []string{"supports[0].authorization support_document_invalid"}},
		{"authorization of 11 digits", func(w *Withholding) { w.Supports[0].Authorization = "12345678901" }, []string{"supports[0].authorization support_document_invalid"}},
		{"preprinted authorization of 10 digits", func(w *Withholding) { w.Supports[0].Authorization = "1234567890" }, nil},
		{"authorization of 37 digits", func(w *Withholding) { w.Supports[0].Authorization = strings.Repeat("1", 37) }, nil},
		{"no authorization", func(w *Withholding) { w.Supports[0].Authorization = "" }, nil},
		{"sustento 06 is fine for an invoice", func(w *Withholding) { w.Supports[0].SustentoCode = "06" }, nil},
		{"sustento 06 on a sales note", func(w *Withholding) {
			w.Supports[0].DocType = DocSalesNote
			w.Supports[0].SustentoCode = "06"
		}, []string{"supports[0].sustento_code support_sustento_invalid"}},
		{"sustento 02 on a sales note", func(w *Withholding) {
			w.Supports[0].DocType = DocSalesNote
			w.Supports[0].SustentoCode = "02"
		}, nil},
		{"sustento 10 on an invoice", func(w *Withholding) { w.Supports[0].SustentoCode = "10" }, []string{"supports[0].sustento_code support_sustento_invalid"}},
		{"empty sustento", func(w *Withholding) { w.Supports[0].SustentoCode = "" }, []string{"supports[0].sustento_code support_sustento_invalid"}},
		{"support total one cent off", func(w *Withholding) {
			w.Supports[0].Total = dec("115.01")
			w.Supports[0].Payments[0].Amount = dec("115.01")
		}, []string{"supports[0].total support_totals_mismatch"}},
		{"support with a negative base", func(w *Withholding) {
			w.Supports[0].Taxes = []Tax{{Kind: TaxVAT, Code: "0", Base: dec("-1"), Amount: dec("0")}, {Kind: TaxVAT, Code: "4", Base: dec("100"), Amount: dec("15")}}
			w.Supports[0].Total = dec("114")
			w.Supports[0].Payments[0].Amount = dec("114")
		}, []string{"supports[0].taxes[0] support_tax_invalid"}},
		{"support with VAT but no base", func(w *Withholding) {
			w.Supports[0].Taxes, w.Supports[0].Total = []Tax{{Kind: TaxVAT, Code: "4", Base: dec("0"), Amount: dec("15")}}, dec("15")
			w.Supports[0].Payments[0].Amount = dec("15")
		}, []string{"supports[0].taxes[0].amount support_totals_mismatch", "supports[0].total support_totals_mismatch"}},
		{"support worth zero", func(w *Withholding) {
			w.Supports[0].Taxes, w.Supports[0].Total = []Tax{{Kind: TaxVAT, Code: "0", Base: dec("0"), Amount: dec("0")}}, dec("0")
			w.Supports[0].Payments = nil
		}, []string{"supports[0].total support_totals_mismatch", "supports[0].payments payments_required"}},
		{"support without taxes", func(w *Withholding) { w.Supports[0].Taxes = nil }, []string{"supports[0].taxes support_tax_invalid"}},
		{"support with VAT on a 0 % base only", func(w *Withholding) {
			w.Supports[0].Taxes, w.Supports[0].Total = []Tax{{Kind: TaxVAT, Code: "0", Base: dec("100"), Amount: dec("15")}}, dec("115")
		}, []string{"supports[0].taxes[0].amount support_totals_mismatch"}},
		{"support with a 15 % base and no VAT", func(w *Withholding) {
			w.Supports[0].Taxes, w.Supports[0].Total = []Tax{{Kind: TaxVAT, Code: "4", Base: dec("100"), Amount: dec("0")}}, dec("100")
			w.Supports[0].Payments[0].Amount = dec("100")
		}, []string{"supports[0].taxes[0].amount support_totals_mismatch"}},
		{"support with 0 % and 15 % bases", func(w *Withholding) {
			w.Supports[0].Taxes = []Tax{{Kind: TaxVAT, Code: "0", Base: dec("20"), Amount: dec("0")}, {Kind: TaxVAT, Code: "4", Base: dec("100"), Amount: dec("15")}}
			w.Supports[0].Total = dec("135")
			w.Supports[0].Payments[0].Amount = dec("135")
		}, nil},
		{"support bought at 12 %", func(w *Withholding) {
			w.Supports[0].Taxes, w.Supports[0].Total = []Tax{{Kind: TaxVAT, Code: "2", Base: dec("100.00"), Amount: dec("12.00")}}, dec("112.00")
			w.Supports[0].Payments[0].Amount = dec("112.00")
		}, nil},
		{"support VAT one cent over the rate", func(w *Withholding) {
			w.Supports[0].Taxes, w.Supports[0].Total = []Tax{{Kind: TaxVAT, Code: "4", Base: dec("100.00"), Amount: dec("15.01")}}, dec("115.01")
			w.Supports[0].Payments[0].Amount = dec("115.01")
		}, nil},
		{"support VAT two cents over the rate", func(w *Withholding) {
			w.Supports[0].Taxes, w.Supports[0].Total = []Tax{{Kind: TaxVAT, Code: "4", Base: dec("100.00"), Amount: dec("15.02")}}, dec("115.02")
			w.Supports[0].Payments[0].Amount = dec("115.02")
		}, []string{"supports[0].taxes[0].amount support_totals_mismatch"}},
		{"support 5 % rounds half away from zero", func(w *Withholding) {
			w.Supports[0].Taxes, w.Supports[0].Total = []Tax{{Kind: TaxVAT, Code: "5", Base: dec("10.10"), Amount: dec("0.51")}}, dec("10.61")
			w.Supports[0].Payments[0].Amount = dec("10.61")
		}, nil},
		{"support 0 % with a value", func(w *Withholding) {
			w.Supports[0].Taxes = []Tax{{Kind: TaxVAT, Code: "0", Base: dec("20.00"), Amount: dec("0.01")}, {Kind: TaxVAT, Code: "4", Base: dec("100"), Amount: dec("15")}}
			w.Supports[0].Total = dec("135.01")
			w.Supports[0].Payments[0].Amount = dec("135.01")
		}, []string{"supports[0].taxes[0].amount support_totals_mismatch"}},
		{"support tax with an unknown code", func(w *Withholding) { w.Supports[0].Taxes[0].Code = "9" }, []string{"supports[0].taxes[0] support_tax_invalid"}},
		{"support tax without a kind", func(w *Withholding) { w.Supports[0].Taxes[0].Kind = "" }, []string{"supports[0].taxes[0] support_tax_invalid"}},
		{"support tax of an unknown kind", func(w *Withholding) { w.Supports[0].Taxes[0].Kind = "9" }, []string{"supports[0].taxes[0] support_tax_invalid"}},
		{"support VAT with a rate", func(w *Withholding) { w.Supports[0].Taxes[0].Rate = dec("15") }, []string{"supports[0].taxes[0] support_tax_invalid"}},
		{"support with a repeated code", func(w *Withholding) {
			w.Supports[0].Taxes = []Tax{{Kind: TaxVAT, Code: "4", Base: dec("50"), Amount: dec("7.50")}, {Kind: TaxVAT, Code: "4", Base: dec("50"), Amount: dec("7.50")}}
		}, []string{"supports[0].taxes[1] support_tax_invalid"}},
		{"support with a negative value", func(w *Withholding) {
			w.Supports[0].Taxes = []Tax{{Kind: TaxVAT, Code: "4", Base: dec("100"), Amount: dec("-15")}}
			w.Supports[0].Total = dec("85")
			w.Supports[0].Payments[0].Amount = dec("85")
		}, []string{"supports[0].taxes[0] support_tax_invalid"}},
		{"support negative total", func(w *Withholding) {
			w.Supports[0].Total = dec("-115")
			w.Supports[0].Payments[0].Amount = dec("-115")
		}, []string{"supports[0].total support_totals_mismatch", "supports[0].payments[0].amount payment_amount_invalid"}},

		// ICE and IRBPNR in a support document.
		{"support with ICE and IRBPNR", func(w *Withholding) { *w = goldenWithholdingICE() }, nil},
		{"support without IRBPNR in the total", func(w *Withholding) {
			*w = goldenWithholdingICE()
			w.Supports[0].Total = dec("36.80")
			w.Supports[0].Payments[0].Amount = dec("36.80")
		}, []string{"supports[0].total support_totals_mismatch"}},
		{"support ICE added to the total", func(w *Withholding) {
			*w = goldenWithholdingICE()
			w.Supports[0].Total = dec("39.00")
			w.Supports[0].Payments[0].Amount = dec("39.00")
		}, []string{"supports[0].total support_totals_mismatch"}},
		{"support ICE rate of 4 digits", func(w *Withholding) {
			*w = goldenWithholdingICE()
			w.Supports[0].Taxes[1].Rate = dec("10.36")
		}, []string{"supports[0].taxes[1] support_tax_invalid"}},
		{"support ICE rate of 3 decimals", func(w *Withholding) {
			*w = goldenWithholdingICE()
			w.Supports[0].Taxes[1].Rate = dec("0.025")
		}, []string{"supports[0].taxes[1] support_tax_invalid"}},
		{"support ICE negative rate", func(w *Withholding) {
			*w = goldenWithholdingICE()
			w.Supports[0].Taxes[1].Rate = dec("-1")
		}, []string{"supports[0].taxes[1] support_tax_invalid"}},
		{"support ICE rate of 3 digits", func(w *Withholding) {
			*w = goldenWithholdingICE()
			w.Supports[0].Taxes[1].Rate = dec("10.3")
		}, nil},
		{"support ICE code of 5 digits", func(w *Withholding) {
			*w = goldenWithholdingICE()
			w.Supports[0].Taxes[1].Code = "30541"
		}, []string{"supports[0].taxes[1] support_tax_invalid"}},
		{"support ICE code that is not a number", func(w *Withholding) {
			*w = goldenWithholdingICE()
			w.Supports[0].Taxes[1].Code = "30A4"
		}, []string{"supports[0].taxes[1] support_tax_invalid"}},
		{"support ICE repeated", func(w *Withholding) {
			*w = goldenWithholdingICE()
			w.Supports[0].Taxes = append(w.Supports[0].Taxes, w.Supports[0].Taxes[1])
		}, []string{"supports[0].taxes[3] support_tax_invalid"}},
		{"support ICE and IRBPNR with the same code", func(w *Withholding) {
			*w = goldenWithholdingICE()
			w.Supports[0].Taxes[2].Code = "3054"
		}, nil},
		{"support ICE with a negative base", func(w *Withholding) {
			*w = goldenWithholdingICE()
			w.Supports[0].Taxes[1].Base = dec("-20.00")
		}, []string{"supports[0].taxes[1] support_tax_invalid"}},
		{"support ICE value of 3 decimals", func(w *Withholding) {
			*w = goldenWithholdingICE()
			w.Supports[0].Taxes[1].Amount = dec("2.005")
		}, []string{"supports[0].taxes[1] support_tax_invalid"}},
		{"support ICE above the VAT bases", func(w *Withholding) {
			*w = goldenWithholdingICE()
			// The total still adds up (32.00 + 4.80 + 0.20): only the rule that
			// the ICE cannot exceed the VAT bases refuses it.
			w.Supports[0].Taxes[1].Amount = dec("40.00")
		}, []string{"supports[0].total support_totals_mismatch"}},
		{"support with ICE and no VAT", func(w *Withholding) {
			*w = goldenWithholdingICE()
			w.Supports[0].Taxes = w.Supports[0].Taxes[1:]
			w.Supports[0].Total = dec("0.20")
			w.Supports[0].Payments[0].Amount = dec("0.20")
		}, []string{"supports[0].total support_totals_mismatch"}},

		// Tip of the supplier's invoice (subtotal 100.00, limit 10.00).
		{"support with a tip at the limit", func(w *Withholding) { *w = goldenWithholdingTip() }, nil},
		{"support with a tip above the limit", func(w *Withholding) {
			*w = goldenWithholdingTip()
			w.Supports[0].Tip, w.Supports[0].Total = dec("10.01"), dec("125.01")
			w.Supports[0].Payments[0].Amount = dec("125.01")
		}, []string{"supports[0].tip support_tip_invalid"}},
		{"support with a negative tip", func(w *Withholding) {
			*w = goldenWithholdingTip()
			w.Supports[0].Tip, w.Supports[0].Total = dec("-1"), dec("114.00")
			w.Supports[0].Payments[0].Amount = dec("114.00")
		}, []string{"supports[0].tip support_tip_invalid"}},
		{"support with a tip of 3 decimals", func(w *Withholding) {
			*w = goldenWithholdingTip()
			w.Supports[0].Tip, w.Supports[0].Total = dec("1.001"), dec("116.00")
			w.Supports[0].Payments[0].Amount = dec("116.00")
		}, []string{"supports[0].tip support_tip_invalid"}},
		{"support with a tip on a settlement", func(w *Withholding) {
			*w = goldenWithholdingTip()
			w.Supports[0].DocType, w.Supports[0].SustentoCode = DocPurchaseSettlement, "03"
			w.Supports[0].Tip, w.Supports[0].Total = dec("5.00"), dec("120.00")
			w.Supports[0].Payments[0].Amount = dec("120.00")
		}, []string{"supports[0].tip support_tip_invalid"}},
		{"support with a tip and a total off by a cent", func(w *Withholding) {
			*w = goldenWithholdingTip()
			w.Supports[0].Total = dec("125.01")
			w.Supports[0].Payments[0].Amount = dec("125.01")
		}, []string{"supports[0].total support_totals_mismatch"}},
		{"support without a tip and a total with the tip", func(w *Withholding) {
			*w = goldenWithholdingTip()
			w.Supports[0].Tip = dec("0")
		}, []string{"supports[0].total support_totals_mismatch"}},

		// Support payments.
		{"support without payments", func(w *Withholding) { w.Supports[0].Payments = nil }, []string{"supports[0].payments payments_required"}},
		{"support payment with an unknown method", func(w *Withholding) { w.Supports[0].Payments[0].Method = "00" }, []string{"supports[0].payments[0].method payment_method_invalid"}},
		{"support tax amounts with 3 decimals", func(w *Withholding) {
			w.Supports[0].Taxes = []Tax{{Kind: TaxVAT, Code: "4", Base: dec("100.005"), Amount: dec("14.995")}}
		}, []string{"supports[0].taxes[0] support_tax_invalid"}},
		{"support total with 3 decimals", func(w *Withholding) {
			w.Supports[0].Total = dec("115.001")
			w.Supports[0].Payments = []Payment{{Method: "20", Amount: dec("115"), TermDays: 0}, {Method: "01", Amount: dec("0.001")}}
		}, []string{
			"supports[0].total amount_too_many_decimals",
			"supports[0].payments[1].amount amount_too_many_decimals",
		}},
		{"support payment with a negative term", func(w *Withholding) { w.Supports[0].Payments[0].TermDays = -1 }, []string{"supports[0].payments[0].term_days payment_amount_invalid"}},
		{"support payments short of the total", func(w *Withholding) { w.Supports[0].Payments[0].Amount = dec("114.99") }, []string{"supports[0].payments payments_total_mismatch"}},

		// Lines.
		{"no lines", func(w *Withholding) { w.Supports[0].Lines = nil }, []string{"supports[0].lines withholding_lines_required"}},
		{"base with 3 decimals", func(w *Withholding) { w.Supports[0].Lines[0].Base = dec("100.005") }, []string{"supports[0].lines[0].base amount_too_many_decimals"}},
		{"amount with 3 decimals", func(w *Withholding) { w.Supports[0].Lines[1].Amount = dec("4.505") }, []string{"supports[0].lines[1].amount amount_too_many_decimals"}},
		{"unknown tax", func(w *Withholding) { w.Supports[0].Lines[0].Tax = "ice" }, []string{"supports[0].lines[0].tax withholding_line_invalid"}},
		{"ISD line is read-only", func(w *Withholding) {
			w.Supports[0].Lines[0] = WithholdingLine{Tax: WithholdingISD, Code: "4580", Base: dec("1000.00"), Percentage: dec("5"), Amount: dec("50.00")}
		}, []string{"supports[0].lines[0].tax withholding_isd_unsupported"}},
		{"ISD line is not checked any further", func(w *Withholding) {
			w.Supports[0].Lines[0] = WithholdingLine{Tax: WithholdingISD, Code: " ", Base: dec("0"), Percentage: dec("-1"), Amount: dec("7.123")}
		}, []string{"supports[0].lines[0].tax withholding_isd_unsupported"}},
		{"empty code", func(w *Withholding) { w.Supports[0].Lines[0].Code = " " }, []string{"supports[0].lines[0].code withholding_line_invalid"}},
		{"code of 6 characters", func(w *Withholding) { w.Supports[0].Lines[0].Code = "312345" }, []string{"supports[0].lines[0].code withholding_line_invalid"}},
		{"code of 5 characters", func(w *Withholding) { w.Supports[0].Lines[0].Code = "3440A" }, nil},
		{"zero base", func(w *Withholding) { w.Supports[0].Lines[0].Base = dec("0") }, []string{"supports[0].lines[0].base withholding_line_invalid"}},
		{"negative percentage", func(w *Withholding) { w.Supports[0].Lines[0].Percentage = dec("-1") }, []string{"supports[0].lines[0].percentage withholding_line_invalid"}},
		{"percentage above 100", func(w *Withholding) { w.Supports[0].Lines[0].Percentage = dec("100.01") }, []string{"supports[0].lines[0].percentage withholding_line_invalid"}},
		{"percentage with 3 decimals", func(w *Withholding) { w.Supports[0].Lines[0].Percentage = dec("1.755") }, []string{"supports[0].lines[0].percentage withholding_line_invalid"}},
		{"informative income tax line at 0 %", func(w *Withholding) {
			w.Supports[0].Lines = []WithholdingLine{{Tax: WithholdingRenta, Code: "332", Base: dec("100"), Percentage: dec("0"), Amount: dec("0")}}
		}, nil},
		{"VAT at 25 %", func(w *Withholding) {
			w.Supports[0].Lines[1].Percentage = dec("25")
			w.Supports[0].Lines[1].Amount = dec("3.75")
		}, []string{"supports[0].lines[1].percentage withholding_iva_percentage"}},
		{"VAT at 0 % with the code of 30 %", func(w *Withholding) {
			w.Supports[0].Lines[1].Percentage = dec("0")
			w.Supports[0].Lines[1].Amount = dec("0")
		}, []string{"supports[0].lines[1].code withholding_line_invalid"}},
		{"VAT at 0 % with code 3", func(w *Withholding) {
			w.Supports[0].Lines[1].Code, w.Supports[0].Lines[1].Percentage, w.Supports[0].Lines[1].Amount = "3", dec("0"), dec("0.00")
		}, []string{"supports[0].lines[1].code withholding_line_invalid"}},
		{"VAT at 0 % with code 7", func(w *Withholding) {
			w.Supports[0].Lines[1].Code, w.Supports[0].Lines[1].Percentage, w.Supports[0].Lines[1].Amount = "7", dec("0"), dec("0.00")
		}, nil},
		{"VAT at 0 % with code 8", func(w *Withholding) {
			w.Supports[0].Lines[1].Code, w.Supports[0].Lines[1].Percentage, w.Supports[0].Lines[1].Amount = "8", dec("0"), dec("0.00")
		}, nil},
		{"VAT at 30 % with code 7", func(w *Withholding) { w.Supports[0].Lines[1].Code = "7" }, []string{"supports[0].lines[1].code withholding_line_invalid"}},
		// Support documents of type 03 and 15, and the payment abroad.
		{"settlement support with sustento 09", func(w *Withholding) {
			w.Supports[0].DocType, w.Supports[0].SustentoCode = DocPurchaseSettlement, "09"
		}, []string{"supports[0].sustento_code support_sustento_invalid"}},
		{"settlement support with sustento 01", func(w *Withholding) {
			w.Supports[0].DocType, w.Supports[0].SustentoCode = DocPurchaseSettlement, "01"
		}, nil},
		{"foreign voucher with sustento 01", func(w *Withholding) {
			w.Supports[0].DocType, w.Supports[0].SustentoCode = DocForeignVoucher, "01"
		}, []string{"supports[0].sustento_code support_sustento_invalid"}},
		{"foreign voucher with sustento 15", func(w *Withholding) {
			w.Supports[0].DocType, w.Supports[0].SustentoCode = DocForeignVoucher, "15"
		}, nil},
		{"debit note as support", func(w *Withholding) { w.Supports[0].DocType = DocDebitNote }, []string{"supports[0].doc_type support_document_invalid"}},
		{"payment abroad, general regime", func(w *Withholding) { w.Supports[0].ForeignPayment = foreignPayment() }, nil},
		{"payment abroad, regime 04", func(w *Withholding) {
			w.Supports[0].ForeignPayment = foreignPayment()
			w.Supports[0].ForeignPayment.Regime = "04"
		}, []string{"supports[0].foreign_payment support_foreign_payment_invalid"}},
		{"payment abroad, country of 2 digits", func(w *Withholding) {
			w.Supports[0].ForeignPayment = foreignPayment()
			w.Supports[0].ForeignPayment.Country = "59"
		}, []string{"supports[0].foreign_payment support_foreign_payment_invalid"}},
		{"payment abroad, country of 5 digits", func(w *Withholding) {
			w.Supports[0].ForeignPayment = foreignPayment()
			w.Supports[0].ForeignPayment.Country = "59300"
		}, []string{"supports[0].foreign_payment support_foreign_payment_invalid"}},
		{"payment abroad, tax haven, country of 4 digits", func(w *Withholding) {
			w.Supports[0].ForeignPayment = &ForeignPayment{Regime: RegimeTaxHaven, Country: "1100", SubjectToWithholding: true}
		}, nil},
		{"payment abroad, general regime, country of 4 digits", func(w *Withholding) {
			w.Supports[0].ForeignPayment = foreignPayment()
			w.Supports[0].ForeignPayment.Country = "1100"
		}, []string{"supports[0].foreign_payment support_foreign_payment_invalid"}},
		{"payment abroad, general regime, country outside the catalog", func(w *Withholding) {
			w.Supports[0].ForeignPayment = foreignPayment()
			w.Supports[0].ForeignPayment.Country = "999"
		}, []string{"supports[0].foreign_payment support_foreign_payment_invalid"}},
		{"payment abroad, preferential regime, country of 4 digits", func(w *Withholding) {
			w.Supports[0].ForeignPayment = &ForeignPayment{Regime: RegimePreferential, Country: "1100"}
		}, nil},
		{"payment abroad, tax haven, country outside the catalog (form only)", func(w *Withholding) {
			w.Supports[0].ForeignPayment = &ForeignPayment{Regime: RegimeTaxHaven, Country: "999"}
		}, nil},
		{"payment abroad, tax haven in Ecuador (form only)", func(w *Withholding) {
			w.Supports[0].ForeignPayment = &ForeignPayment{Regime: RegimeTaxHaven, Country: "593"}
		}, nil},
		{"payment abroad, country with letters", func(w *Withholding) {
			w.Supports[0].ForeignPayment = foreignPayment()
			w.Supports[0].ForeignPayment.Country = "11A"
		}, []string{"supports[0].foreign_payment support_foreign_payment_invalid"}},
		{"payment abroad, preferential regime in Ecuador", func(w *Withholding) {
			w.Supports[0].ForeignPayment = &ForeignPayment{Regime: RegimePreferential, Country: "593"}
		}, []string{"supports[0].foreign_payment support_foreign_payment_invalid"}},
		{"payment abroad, preferential regime elsewhere", func(w *Withholding) {
			w.Supports[0].ForeignPayment = &ForeignPayment{Regime: RegimePreferential, Country: "110"}
		}, nil},
		{"payment abroad, general regime in Ecuador", func(w *Withholding) {
			w.Supports[0].ForeignPayment = &ForeignPayment{Regime: RegimeGeneral, Country: "593"}
		}, nil},
		{"payment abroad, treaty and withholding together", func(w *Withholding) {
			w.Supports[0].ForeignPayment = &ForeignPayment{Regime: RegimeGeneral, Country: "110", DoubleTaxTreaty: true, SubjectToWithholding: true}
		}, []string{"supports[0].foreign_payment support_foreign_payment_invalid"}},
		{"payment abroad, treaty alone", func(w *Withholding) {
			w.Supports[0].ForeignPayment = &ForeignPayment{Regime: RegimeTaxHaven, Country: "110", DoubleTaxTreaty: true}
		}, nil},
		{"VAT at 100 %", func(w *Withholding) {
			w.Supports[0].Lines[1].Code, w.Supports[0].Lines[1].Percentage, w.Supports[0].Lines[1].Amount = "3", dec("100"), dec("15")
		}, nil},
		{"VAT at 70 % with the code of 30 %", func(w *Withholding) {
			w.Supports[0].Lines[1].Percentage, w.Supports[0].Lines[1].Amount = dec("70"), dec("10.50")
		}, []string{"supports[0].lines[1].code withholding_line_invalid"}},
		{"amount one cent above", func(w *Withholding) { w.Supports[0].Lines[1].Amount = dec("4.51") }, nil},
		{"amount one cent below", func(w *Withholding) { w.Supports[0].Lines[1].Amount = dec("4.49") }, nil},
		{"amount two cents above", func(w *Withholding) { w.Supports[0].Lines[1].Amount = dec("4.52") }, []string{"supports[0].lines[1].amount withholding_amount_mismatch"}},
		{"amount two cents below", func(w *Withholding) { w.Supports[0].Lines[1].Amount = dec("4.48") }, []string{"supports[0].lines[1].amount withholding_amount_mismatch"}},
		{"a fraction of a cent rounds to one cent", func(w *Withholding) {
			// 0.30 × 1.75 % = 0.00525 -> 0.01
			w.Supports[0].Lines[0].Base, w.Supports[0].Lines[0].Amount = dec("0.30"), dec("0.01")
		}, nil},
		{"amount not checked on an invalid line", func(w *Withholding) {
			w.Supports[0].Lines[0].Base = dec("-100")
		}, []string{"supports[0].lines[0].base withholding_line_invalid"}},

		// Additional fields.
		{"additional fields are checked", func(w *Withholding) { w.Additional[0].Name = "" }, []string{"additional[0] additional_field_invalid"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := sampleWithholding()
			tt.mutate(&w)
			assert.Equal(t, tt.want, problems(t, w.Validate()))
		})
	}
}

func TestWithholdingAmountTolerance(t *testing.T) {
	// 33.33 × 30 % = 9.999 -> 10.00; 9.99 and 10.01 are within the cent.
	for amount, ok := range map[string]bool{"10.00": true, "9.99": true, "10.01": true, "9.98": false, "10.02": false} {
		w := sampleWithholding()
		w.Supports[0].Lines[1].Base, w.Supports[0].Lines[1].Amount = dec("33.33"), dec(amount)
		if ok {
			assert.NoError(t, w.Validate(), amount)
		} else {
			assert.Equal(t, []string{"supports[0].lines[1].amount withholding_amount_mismatch"}, problems(t, w.Validate()), amount)
		}
	}
}

func TestWithholdingSpecialTaxpayerOfFiveFitsTheXSD(t *testing.T) {
	w := goldenWithholding()
	w.Issuer.SpecialTaxpayerNumber = "12345"
	got, err := WithholdingXML(w)
	require.NoError(t, err)
	validateXSD(t, withholdingXSD, got.XML)
}

func TestSupportSubtotalSumsOnlyVATBases(t *testing.T) {
	assertDec(t, "120.00", goldenWithholding().Supports[0].Subtotal())
	s := SupportDocument{Taxes: []Tax{{Kind: TaxVAT, Code: "4", Base: dec("100.00"), Amount: dec("15.00")}, {Kind: TaxICE, Code: "3011", Base: dec("7.00"), Amount: dec("1.00")}}}
	assertDec(t, "99.00", s.Subtotal(), "the ICE value is taken off the VAT bases")
	assertDec(t, "30.00", goldenWithholdingICE().Supports[0].Subtotal())
	s.Taxes = append(s.Taxes, Tax{Kind: TaxIRBPNR, Code: "5001", Base: dec("9.00"), Amount: dec("0.18")})
	assertDec(t, "99.00", s.Subtotal(), "the IRBPNR is not taken off")
}

// The sums of a support document must fit the schema: 12 integer digits.
func TestSupportSumsFitTheSchema(t *testing.T) {
	w := goldenWithholdingICE()
	s := &w.Supports[0]
	s.Taxes = []Tax{
		{Kind: TaxVAT, Code: "0", Base: dec("600000000000.00"), Amount: dec("0.00")},
		{Kind: TaxVAT, Code: "6", Base: dec("600000000000.00"), Amount: dec("0.00")},
	}
	s.Total = dec("1200000000000.00")
	s.Payments[0].Amount = s.Total
	assert.Contains(t, problems(t, w.Validate()), "supports[0].total amount_too_many_decimals")
}

// secondSupport is a valid 12 % purchase invoice other than the sample's.
func secondSupport() SupportDocument {
	return SupportDocument{DocType: DocInvoice, Number: "001-001-000000124",
		IssueDate: time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC), SustentoCode: "01",
		Taxes: []Tax{{Kind: TaxVAT, Code: "2", Base: dec("50.00"), Amount: dec("6.00")}}, Total: dec("56.00"),
		Payments: []Payment{{Method: "20", Amount: dec("56.00")}},
		Lines:    []WithholdingLine{{Tax: WithholdingRenta, Code: "312", Base: dec("50.00"), Percentage: dec("1.75"), Amount: dec("0.88")}}}
}

// porcentajeRetener admits 3 significant digits (totalDigits 3).
func TestWithholdingPercentageSignificantDigits(t *testing.T) {
	// 100 and 0.5 are fine; 12.75 has 4 digits.
	for _, c := range []struct{ pct, amount string }{{"100", "100.00"}, {"1.75", "1.75"}, {"2.75", "2.75"}, {"10.5", "10.50"}, {"0.5", "0.50"}} {
		w := sampleWithholding()
		w.Supports[0].Lines = []WithholdingLine{{Tax: WithholdingRenta, Code: "312", Base: dec("100"), Percentage: dec(c.pct), Amount: dec(c.amount)}}
		assert.NoError(t, w.Validate(), c.pct)
	}
	w := sampleWithholding()
	w.Supports[0].Lines = []WithholdingLine{{Tax: WithholdingRenta, Code: "312", Base: dec("100"), Percentage: dec("12.75"), Amount: dec("12.75")}}
	assert.Equal(t, []string{"supports[0].lines[0].percentage withholding_line_invalid"}, problems(t, w.Validate()))
}

// foreignPayment is a payment to a non-resident under the general regime.
func foreignPayment() *ForeignPayment {
	return &ForeignPayment{Regime: RegimeGeneral, Country: "110", SubjectToWithholding: true}
}

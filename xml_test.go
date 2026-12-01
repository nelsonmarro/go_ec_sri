package sri

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The samples below are the inputs of Verith's builder tests, filled into the
// library types, with their access keys' check digits recomputed and every
// identification fictitious.

func goldenIssuer() Issuer {
	return Issuer{RUC: "1790000002001", BusinessName: "NEGOCIO DE PRUEBA S.A.", TradeName: "NEGOCIO",
		MainAddress: "Av. Amazonas N1-1", EstablishmentAddress: "Av. Amazonas N1-1", KeepsAccounting: true}
}

func goldenInvoice() Invoice {
	return Invoice{
		Header: Header{Environment: EnvironmentTest, Establishment: "001", EmissionPoint: "001", Sequential: "000000007",
			IssueDate: time.Date(2026, 11, 18, 10, 30, 0, 0, ecuadorTime),
			AccessKey: "1811202601179000000200110010010000000071234567818"},
		Issuer: goldenIssuer(),
		Buyer:  Party{IDType: IDRUC, ID: "1790000000001", Name: "CLIENTE & HIJOS S.A."},
		Lines: []Line{
			{Code: "P-001", Description: "Servicio de consultoría", Quantity: dec("1"), UnitPrice: dec("100"), Discount: dec("0"), VAT: VAT15},
			{Code: "P-002", Description: "Libro", Quantity: dec("2"), UnitPrice: dec("10.00"), Discount: dec("2.00"), VAT: VAT0},
		},
		Payments: []Payment{{Method: "20", Amount: dec("133.00"), TermDays: 30}},
	}
}

// goldenInvoiceRimpePopular is the invoice golden of a RIMPE negocio popular
// issuer (annex 22): the same document as goldenInvoice but for the legend.
func goldenInvoiceRimpePopular() Invoice {
	inv := goldenInvoice()
	inv.Issuer.Rimpe = RimpePopularBusiness
	return inv
}

// goldenInvoiceDetails is the invoice golden with an auxiliary code, a unit
// of measure and two additional details on the first line.
func goldenInvoiceDetails() Invoice {
	inv := goldenInvoice()
	inv.Lines[0].AuxCode, inv.Lines[0].Unit = "AUX-01", "KG"
	inv.Lines[0].Details = []AdditionalField{{Name: "Marca", Value: "Genérica"}, {Name: "Lote", Value: "L-2026-11"}}
	return inv
}

// ratesKey is the hand-built access key of goldenInvoiceRates: date, type 01,
// RUC, environment 1, series 001001, sequential 21, code 12345678, emission 1
// and its check digit.
const ratesKey = "1811202601179000000200110010010000000211234567814"

// goldenInvoiceRates is the invoice with the nine rates of table 17.
func goldenInvoiceRates() Invoice {
	inv := goldenInvoice()
	inv.Header.Sequential = "000000021"
	inv.Header.AccessKey = ratesKey
	inv.Lines = []Line{
		line("1", "20.00", "0", VAT0), line("1", "10.00", "0", VAT12), line("1", "10.00", "0", VAT14),
		line("1", "100.00", "0", VAT15), line("1", "10.10", "0", VAT5), line("1", "7.00", "0", VATNotSubject),
		line("1", "3.00", "0", VATExempt), line("1", "50.00", "0", VATDifferentiated), line("1", "100.00", "0", VAT13),
	}
	for i, d := range []string{"0 %", "12 %", "14 %", "15 %", "5 %", "No objeto", "Exento", "Diferenciado", "13 %"} {
		inv.Lines[i].Description = "Ítem " + d
	}
	inv.Payments = []Payment{{Method: "20", Amount: dec("345.21")}}
	return inv
}

// tipKey is the hand-built access key of goldenInvoiceTip: date, type 01,
// RUC, environment 1, series 001001, sequential 22, code 12345678, emission 1
// and its check digit.
const tipKey = "1811202601179000000200110010010000000221234567811"

// goldenInvoiceTip is the invoice golden with a tip of 5.00 (total 138.00).
func goldenInvoiceTip() Invoice {
	inv := goldenInvoice()
	inv.Header.Sequential = "000000022"
	inv.Header.AccessKey = tipKey
	inv.Tip = dec("5.00")
	inv.Payments = []Payment{{Method: "20", Amount: dec("138.00"), TermDays: 30}}
	return inv
}

// exportKey is the hand-built access key of goldenInvoiceExport: date, type
// 01, RUC, environment 1, series 001001, sequential 25, code 12345678,
// emission 1 and its check digit.
const exportKey = "1811202601179000000200110010010000000251234567816"

// goldenInvoiceExport is an export invoice: 100 KG of cocoa at 12.50 with VAT
// 0 % (subtotal 1250.00) plus freight 100.00, insurance 20.00, customs 0.00
// and other transport 5.00 (charges 125.00): total 1375.00.
func goldenInvoiceExport() Invoice {
	inv := goldenInvoice()
	inv.Header.Sequential = "000000025"
	inv.Header.AccessKey = exportKey
	inv.Buyer = Party{IDType: IDForeign, ID: "EXT12345", Name: "IMPORTADORA DE PRUEBA LLC"}
	inv.Lines = []Line{{Code: "P-001", Description: "Cacao en grano", Unit: "KG", Quantity: dec("100"), UnitPrice: dec("12.50"), Discount: dec("0"), VAT: VAT0}}
	inv.Export = &Export{
		Incoterm: "FOB", TotalIncoterm: "FOB", IncotermPlace: "GUAYAQUIL", LoadingPort: "GUAYAQUIL", DestinationPort: "MIAMI",
		OriginCountry: "593", DestinationCountry: "110", AcquisitionCountry: "110",
		Freight: dec("100.00"), Insurance: dec("20.00"), Customs: dec("0"), OtherTransport: dec("5.00"),
	}
	inv.Payments = []Payment{{Method: "20", Amount: dec("1375.00")}}
	return inv
}

// reimbursementKey is the hand-built access key of
// goldenInvoiceReimbursement: date 18112026, type 01, RUC 1790000002001,
// environment 1, series 001001, sequential 26, code 12345678, emission 1 and
// its check digit.
const reimbursementKey = "1811202601179000000200110010010000000261234567811"

// goldenInvoiceReimbursement is an invoice of one line of 1 x 115.00 not
// subject to VAT with the voucher of the ficha técnica example (VAT 15 % on
// 100.00 is 15.00): totals 100.00 + 15.00 = 115.00.
func goldenInvoiceReimbursement() Invoice {
	inv := goldenInvoice()
	inv.Header.Sequential = "000000026"
	inv.Header.AccessKey = reimbursementKey
	inv.Lines = []Line{{Code: "R-001", Description: "Reembolso de gastos", Quantity: dec("1"), UnitPrice: dec("115.00"), Discount: dec("0"), VAT: VATNotSubject}}
	inv.Payments = []Payment{{Method: "20", Amount: dec("115.00")}}
	inv.Reimbursements = []Reimbursement{validReimbursement()}
	return inv
}

// iceKey and iceCreditKey are the hand-built access keys of the ICE goldens:
// date, type, RUC, environment 1, series 001001, sequential 23 and 24, code
// 12345678, emission 1 and the check digit.
const (
	iceKey       = "1811202601179000000200110010010000000231234567815"
	iceCreditKey = "1911202604179000000200110010010000000241234567814"
)

// goldenInvoiceICE is the ICE and IRBPNR reference case paid in full: 37.00.
func goldenInvoiceICE() Invoice {
	inv := goldenInvoice()
	inv.Header.Sequential = "000000023"
	inv.Header.AccessKey = iceKey
	inv.Lines = otherTaxesLines()
	inv.Payments = []Payment{{Method: "20", Amount: dec("37.00")}}
	return inv
}

// goldenCreditNoteICE returns the same lines as goldenInvoiceICE.
func goldenCreditNoteICE() CreditNote {
	cn := goldenCreditNote()
	cn.Header.Sequential = "000000024"
	cn.Header.AccessKey = iceCreditKey
	cn.Reason = "Devolución"
	cn.Lines = otherTaxesLines()
	return cn
}

func goldenCreditNote() CreditNote {
	inv := goldenInvoice()
	return CreditNote{
		Header: Header{Environment: EnvironmentTest, Establishment: "001", EmissionPoint: "001", Sequential: "000000008",
			IssueDate: time.Date(2026, 11, 19, 9, 0, 0, 0, ecuadorTime),
			AccessKey: "1911202604179000000200110010010000000081234567817"},
		Issuer:         inv.Issuer,
		Buyer:          inv.Buyer,
		ModifiedNumber: "001-001-000000007",
		ModifiedDate:   time.Date(2026, 11, 18, 0, 0, 0, 0, ecuadorTime),
		Reason:         "Anulación de la venta",
		Lines:          inv.Lines,
	}
}

func goldenWithholding() Withholding {
	issuer := goldenIssuer()
	issuer.WithholdingAgentResolution = "1"
	return Withholding{
		Header: Header{Environment: EnvironmentTest, Establishment: "001", EmissionPoint: "002", Sequential: "000000015",
			IssueDate: time.Date(2026, 11, 16, 0, 0, 0, 0, ecuadorTime),
			AccessKey: "1611202607179000000200110010020000000151234567819"},
		Issuer:       issuer,
		Supplier:     Party{IDType: IDRUC, ID: "1790000000001", Name: "PROVEEDOR & HIJOS S.A."},
		FiscalPeriod: time.Date(2026, 11, 1, 0, 0, 0, 0, ecuadorTime),
		Supports: []SupportDocument{{DocType: DocInvoice, Number: "001-001-000000123",
			IssueDate: time.Date(2026, 11, 14, 0, 0, 0, 0, time.UTC), SustentoCode: "01",
			Taxes: []Tax{{Kind: TaxVAT, Code: "0", Base: dec("20.00"), Amount: dec("0.00")}, {Kind: TaxVAT, Code: "4", Base: dec("100.00"), Amount: dec("15.00")}}, Total: dec("135.00"),
			Payments: []Payment{{Method: "20", Amount: dec("135.00")}},
			Lines: []WithholdingLine{
				{Tax: WithholdingRenta, Code: "312", Base: dec("120.00"), Percentage: dec("2.00"), Amount: dec("2.40")},
				{Tax: WithholdingIVA, Code: "1", Base: dec("15.00"), Percentage: dec("30.00"), Amount: dec("4.50")},
			}}},
	}
}

// withholdingICEKey is the hand-built access key of goldenWithholdingICE: date
// 16112026, type 07, RUC 1790000002001, environment 1, series 001002,
// sequential 000000017, numeric code 12345678, emission 1 and its check digit.
const withholdingICEKey = "1611202607179000000200110010020000000171234567811"

// goldenWithholdingICE withholds on an invoice with VAT, ICE and IRBPNR:
// subtotal 32.00 - 2.00 = 30.00 and total 32.00 + 4.80 + 0.20 = 37.00.
func goldenWithholdingICE() Withholding {
	w := goldenWithholding()
	w.Header.Sequential, w.Header.AccessKey = "000000017", withholdingICEKey
	w.Supports = []SupportDocument{{DocType: DocInvoice, Number: "001-001-000000045",
		IssueDate: time.Date(2026, 11, 14, 0, 0, 0, 0, time.UTC), SustentoCode: "01",
		Taxes: []Tax{
			{Kind: TaxVAT, Code: "4", Base: dec("32.00"), Amount: dec("4.80")},
			{Kind: TaxICE, Code: "3054", Rate: dec("10"), Base: dec("20.00"), Amount: dec("2.00")},
			{Kind: TaxIRBPNR, Code: "5001", Rate: dec("0.02"), Base: dec("10.00"), Amount: dec("0.20")},
		}, Total: dec("37.00"),
		Payments: []Payment{{Method: "20", Amount: dec("37.00")}},
		Lines: []WithholdingLine{
			{Tax: WithholdingRenta, Code: "312", Base: dec("30.00"), Percentage: dec("2.00"), Amount: dec("0.60")},
			{Tax: WithholdingIVA, Code: "1", Base: dec("4.80"), Percentage: dec("30.00"), Amount: dec("1.44")},
		}}}
	return w
}

// withholdingTipKey is the hand-built access key of goldenWithholdingTip: date
// 16112026, type 07, RUC 1790000002001, environment 1, series 001002,
// sequential 000000018, numeric code 12345678, emission 1 and its check digit.
const withholdingTipKey = "1611202607179000000200110010020000000181234567815"

// goldenWithholdingTip withholds on an invoice with a tip: subtotal 100.00,
// VAT 15.00, tip 10.00 (the limit, 10 % of 100.00), total 100.00 + 15.00 +
// 10.00 = 125.00; the income-tax withholding is 100.00 x 2 % = 2.00.
func goldenWithholdingTip() Withholding {
	w := goldenWithholding()
	w.Header.Sequential, w.Header.AccessKey = "000000018", withholdingTipKey
	w.Supports = []SupportDocument{{DocType: DocInvoice, Number: "001-001-000000046",
		IssueDate: time.Date(2026, 11, 14, 0, 0, 0, 0, time.UTC), SustentoCode: "01",
		Taxes: []Tax{{Kind: TaxVAT, Code: "4", Base: dec("100.00"), Amount: dec("15.00")}},
		Tip:   dec("10.00"), Total: dec("125.00"),
		Payments: []Payment{{Method: "20", Amount: dec("125.00")}},
		Lines:    []WithholdingLine{{Tax: WithholdingRenta, Code: "312", Base: dec("100.00"), Percentage: dec("2.00"), Amount: dec("2.00")}}}}
	return w
}

// goldenInformativeWithholding is the informative 07 at 0 %: a RIMPE negocio
// popular's pre-printed sales note (10-digit authorization), no VAT.
func goldenInformativeWithholding() Withholding {
	w := goldenWithholding()
	w.Supplier = Party{IDType: IDRUC, ID: "1700000001001", Name: "TIENDA DOÑA ROSA"}
	w.Supports = []SupportDocument{{DocType: DocSalesNote, Number: "001-001-000000456", Authorization: "1234567890",
		IssueDate: time.Date(2026, 11, 14, 0, 0, 0, 0, time.UTC), SustentoCode: "02",
		Taxes: []Tax{{Kind: TaxVAT, Code: "0", Base: dec("120.50"), Amount: dec("0.00")}}, Total: dec("120.50"),
		Payments: []Payment{{Method: "20", Amount: dec("120.50")}},
		Lines:    []WithholdingLine{{Tax: WithholdingRenta, Code: "332", Base: dec("120.50"), Percentage: dec("0.00"), Amount: dec("0.00")}}}}
	return w
}

// twoSupportsKey is the hand-built access key of goldenTwoSupports: date
// 16112026, type 07, RUC 1790000002001, environment 1, series 001002,
// sequential 000000016, numeric code 12345678, emission 1 and its check digit.
const twoSupportsKey = "1611202607179000000200110010020000000161234567814"

// goldenTwoSupports is the withholding golden plus a second invoice of the
// same supplier, with a 12 % purchase and one income-tax withholding (312 at
// the same 2 % as in the first invoice).
func goldenTwoSupports() Withholding {
	w := goldenWithholding()
	w.Header.Sequential, w.Header.AccessKey = "000000016", twoSupportsKey
	w.Supports = append(w.Supports, SupportDocument{DocType: DocInvoice, Number: "001-001-000000124",
		IssueDate: time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC), SustentoCode: "01",
		Taxes: []Tax{{Kind: TaxVAT, Code: "2", Base: dec("50.00"), Amount: dec("6.00")}}, Total: dec("56.00"),
		Payments: []Payment{{Method: "20", Amount: dec("56.00")}},
		Lines:    []WithholdingLine{{Tax: WithholdingRenta, Code: "312", Base: dec("50.00"), Percentage: dec("2.00"), Amount: dec("1.00")}}})
	return w
}

// foreignKey is the hand-built access key of goldenForeign: date 16112026,
// type 07, RUC 1790000002001, environment 1, series 001002, sequential
// 000000017, numeric code 12345678, emission 1 and its check digit.
const foreignKey = "1611202607179000000200110010020000000171234567811"

// goldenForeign withholds 25 % of income tax on a service bought from a
// foreign company: foreign voucher, general regime, no treaty.
func goldenForeign() Withholding {
	w := goldenWithholding()
	w.Header.Sequential, w.Header.AccessKey = "000000017", foreignKey
	w.Supplier = Party{IDType: IDForeign, ID: "X-99887766", Name: "PROVEEDOR DEL EXTERIOR LLC"}
	w.SupplierKind = SupplierCompany
	w.Supports = []SupportDocument{{DocType: DocForeignVoucher, Number: "001-001-000000001",
		IssueDate: time.Date(2026, 11, 14, 0, 0, 0, 0, time.UTC), SustentoCode: "02",
		Taxes: []Tax{{Kind: TaxVAT, Code: "0", Base: dec("1000.00"), Amount: dec("0.00")}}, Total: dec("1000.00"),
		Payments:       []Payment{{Method: "20", Amount: dec("1000.00")}},
		ForeignPayment: &ForeignPayment{Regime: RegimeGeneral, Country: "110", SubjectToWithholding: true},
		Lines:          []WithholdingLine{{Tax: WithholdingRenta, Code: "500", Base: dec("1000.00"), Percentage: dec("25"), Amount: dec("250.00")}}}}
	return w
}

// readGolden returns a golden file without its trailing newline.
func readGolden(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "golden", name))
	require.NoError(t, err)
	return bytes.TrimSuffix(b, []byte("\n"))
}

// The goldens are Verith's (same keys and IDs as the samples above): the
// library must produce them byte for byte from the same data.
func TestXMLGoldens(t *testing.T) {
	cases := []struct {
		golden string
		build  func() (Built, error)
		key    string
	}{
		{"invoice_01.golden.xml", func() (Built, error) { return InvoiceXML(goldenInvoice()) }, "1811202601179000000200110010010000000071234567818"},
		{"credit_note_04.golden.xml", func() (Built, error) { return CreditNoteXML(goldenCreditNote()) }, "1911202604179000000200110010010000000081234567817"},
		{"invoice_01_rimpe_popular.golden.xml", func() (Built, error) { return InvoiceXML(goldenInvoiceRimpePopular()) }, "1811202601179000000200110010010000000071234567818"},
		{"invoice_01_details.golden.xml", func() (Built, error) { return InvoiceXML(goldenInvoiceDetails()) }, "1811202601179000000200110010010000000071234567818"},
		{"invoice_01_rates.golden.xml", func() (Built, error) { return InvoiceXML(goldenInvoiceRates()) }, ratesKey},
		{"invoice_01_tip.golden.xml", func() (Built, error) { return InvoiceXML(goldenInvoiceTip()) }, tipKey},
		{"invoice_01_export.golden.xml", func() (Built, error) { return InvoiceXML(goldenInvoiceExport()) }, exportKey},
		{"invoice_01_reimbursement.golden.xml", func() (Built, error) { return InvoiceXML(goldenInvoiceReimbursement()) }, reimbursementKey},
		{"invoice_01_ice.golden.xml", func() (Built, error) { return InvoiceXML(goldenInvoiceICE()) }, iceKey},
		{"credit_note_04_ice.golden.xml", func() (Built, error) { return CreditNoteXML(goldenCreditNoteICE()) }, iceCreditKey},
		{"withholding_07.golden.xml", func() (Built, error) { return WithholdingXML(goldenWithholding()) }, "1611202607179000000200110010020000000151234567819"},
		{"withholding_07_informative.golden.xml", func() (Built, error) { return WithholdingXML(goldenInformativeWithholding()) }, "1611202607179000000200110010020000000151234567819"},
		{"withholding_07_two_supports.golden.xml", func() (Built, error) { return WithholdingXML(goldenTwoSupports()) }, twoSupportsKey},
		{"withholding_07_foreign.golden.xml", func() (Built, error) { return WithholdingXML(goldenForeign()) }, foreignKey},
		{"withholding_07_ice.golden.xml", func() (Built, error) { return WithholdingXML(goldenWithholdingICE()) }, withholdingICEKey},
		{"withholding_07_tip.golden.xml", func() (Built, error) { return WithholdingXML(goldenWithholdingTip()) }, withholdingTipKey},
	}
	for _, c := range cases {
		t.Run(c.golden, func(t *testing.T) {
			got, err := c.build()
			require.NoError(t, err)
			assert.Equal(t, string(readGolden(t, c.golden)), string(got.XML))
			assert.Equal(t, c.key, got.AccessKey)
		})
	}
}

// The ICE and IRBPNR are printed in the totals and in each line in the order
// ICE, VAT, IRBPNR; only the VAT has a tarifa in the totals.
func TestXMLWithICEAndIRBPNR(t *testing.T) {
	totalsOf := func(x string) string {
		return x[strings.Index(x, "<totalConImpuestos>"):strings.Index(x, "</totalConImpuestos>")]
	}
	ice := "<totalImpuesto><codigo>3</codigo><codigoPorcentaje>3054</codigoPorcentaje><baseImponible>20.00</baseImponible><valor>2.00</valor></totalImpuesto>"
	vat := "<totalImpuesto><codigo>2</codigo><codigoPorcentaje>4</codigoPorcentaje><baseImponible>32.00</baseImponible><tarifa>15</tarifa><valor>4.80</valor></totalImpuesto>"
	irbpnr := "<totalImpuesto><codigo>5</codigo><codigoPorcentaje>5001</codigoPorcentaje><baseImponible>10.00</baseImponible><valor>0.20</valor></totalImpuesto>"
	lineICE := "<impuesto><codigo>3</codigo><codigoPorcentaje>3054</codigoPorcentaje><tarifa>10</tarifa><baseImponible>20.00</baseImponible><valor>2.00</valor></impuesto>"
	lineVAT := "<impuesto><codigo>2</codigo><codigoPorcentaje>4</codigoPorcentaje><tarifa>15</tarifa><baseImponible>22.00</baseImponible><valor>3.30</valor></impuesto>"
	lineIRBPNR := "<impuesto><codigo>5</codigo><codigoPorcentaje>5001</codigoPorcentaje><tarifa>0.02</tarifa><baseImponible>10.00</baseImponible><valor>0.20</valor></impuesto>"
	compact := func(b Built, err error) string {
		t.Helper()
		require.NoError(t, err)
		return regexp.MustCompile(`>\s+<`).ReplaceAllString(string(b.XML), "><")
	}
	inv := compact(InvoiceXML(goldenInvoiceICE()))
	assert.Equal(t, ice+vat+irbpnr, totalsOf(inv)[len("<totalConImpuestos>"):])
	assert.Contains(t, inv, "<totalSinImpuestos>30.00</totalSinImpuestos>")
	assert.Contains(t, inv, "<importeTotal>37.00</importeTotal>")
	assert.Contains(t, inv, "<impuestos>"+lineICE+lineVAT+lineIRBPNR+"</impuestos>")
	cn := compact(CreditNoteXML(goldenCreditNoteICE()))
	noRate := func(s string) string { return strings.Replace(s, "<tarifa>15</tarifa>", "", 1) }
	assert.Equal(t, ice+noRate(vat)+irbpnr, totalsOf(cn)[len("<totalConImpuestos>"):])
	assert.Contains(t, cn, "<valorModificacion>37.00</valorModificacion>")
	assert.Contains(t, cn, "<impuestos>"+lineICE+lineVAT+lineIRBPNR+"</impuestos>")

	// The order inside a line does not depend on the order given.
	in := goldenInvoiceICE()
	in.Lines[0].OtherTaxes[0], in.Lines[0].OtherTaxes[1] = in.Lines[0].OtherTaxes[1], in.Lines[0].OtherTaxes[0]
	assert.Contains(t, compact(InvoiceXML(in)), "<impuestos>"+lineICE+lineVAT+lineIRBPNR+"</impuestos>")
}

func xmlOf(t *testing.T, b Built, err error) string {
	t.Helper()
	require.NoError(t, err)
	return string(b.XML)
}

func TestXMLInvalidInputReturnsValidationErrors(t *testing.T) {
	inv := goldenInvoice()
	inv.Lines = nil
	cn := goldenCreditNote()
	cn.Reason = " "
	w := goldenWithholding()
	w.Supplier.ID = "123"
	cases := map[string]struct {
		build    func() (Built, error)
		validate func() error
	}{
		"invoice":     {func() (Built, error) { return InvoiceXML(inv) }, inv.Validate},
		"credit note": {func() (Built, error) { return CreditNoteXML(cn) }, cn.Validate},
		"withholding": {func() (Built, error) { return WithholdingXML(w) }, w.Validate},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := c.build()
			var errs ValidationErrors
			require.True(t, errors.As(err, &errs), "want ValidationErrors, got %v", err)
			assert.Equal(t, c.validate(), err)
			assert.Nil(t, got.XML)
			assert.Empty(t, got.AccessKey)
		})
	}
}

// A support document with VAT but no base would print an empty
// impuestosDocSustento, which the schema rejects: Validate stops it first.
func TestWithholdingXMLRejectsVATWithoutBase(t *testing.T) {
	w := goldenWithholding()
	w.Supports[0].Taxes, w.Supports[0].Total = []Tax{{Kind: TaxVAT, Code: "4", Base: dec("0"), Amount: dec("15")}}, dec("15")
	w.Supports[0].Payments = []Payment{{Method: "20", Amount: dec("15")}}
	got, err := WithholdingXML(w)
	assert.Equal(t, []string{"supports[0].taxes[0].amount support_totals_mismatch", "supports[0].total support_totals_mismatch"}, problems(t, err))
	assert.Nil(t, got.XML)
}

func TestXMLGeneratesAccessKey(t *testing.T) {
	inv := goldenInvoice()
	inv.Header.AccessKey, inv.Header.Sequential = "", "7"
	cn := goldenCreditNote()
	cn.Header.AccessKey, cn.Header.Sequential = "", "8"
	w := goldenWithholding()
	w.Header.AccessKey, w.Header.Sequential = "", "15"
	cases := []struct {
		name   string
		doc    DocType
		header Header
		build  func() (Built, error)
	}{
		{"invoice", DocInvoice, inv.Header, func() (Built, error) { return InvoiceXML(inv) }},
		{"credit note", DocCreditNote, cn.Header, func() (Built, error) { return CreditNoteXML(cn) }},
		{"withholding", DocWithholding, w.Header, func() (Built, error) { return WithholdingXML(w) }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := c.build()
			require.NoError(t, err)
			require.True(t, ValidAccessKey(got.AccessKey), got.AccessKey)
			parts, err := ParseAccessKey(got.AccessKey)
			require.NoError(t, err)
			assert.Equal(t, c.header.IssueDate.Format("02012006"), parts.IssueDate.Format("02012006"))
			assert.Equal(t, c.doc, parts.Doc)
			assert.Equal(t, "1790000002001", parts.RUC)
			assert.Equal(t, EnvironmentTest, parts.Environment)
			assert.Equal(t, c.header.Establishment, parts.Establishment)
			assert.Equal(t, c.header.EmissionPoint, parts.EmissionPoint)
			assert.Equal(t, "00000000"[:9-len(c.header.Sequential)]+c.header.Sequential, parts.Sequential)
			assert.Equal(t, "1", parts.EmissionType)
			assert.Contains(t, string(got.XML), "<claveAcceso>"+got.AccessKey+"</claveAcceso>")
			assert.Contains(t, string(got.XML), "<secuencial>"+parts.Sequential+"</secuencial>")
		})
	}
}

func TestInvoiceXMLRules(t *testing.T) {
	build := func(t *testing.T, mutate func(*Invoice)) string {
		t.Helper()
		inv := goldenInvoice()
		mutate(&inv)
		got, err := InvoiceXML(inv)
		return xmlOf(t, got, err)
	}
	t.Run("each line prints its VAT from Totals, cent spread included", func(t *testing.T) {
		xml := build(t, func(i *Invoice) {
			i.Lines = []Line{line("1", "0.10", "0", VAT15), line("1", "0.10", "0", VAT15), line("1", "0.10", "0", VAT15)}
			payAll(i)
		})
		assert.Equal(t, 2, strings.Count(xml, "<baseImponible>0.10</baseImponible><valor>0.02</valor>"))
		assert.Equal(t, 1, strings.Count(xml, "<baseImponible>0.10</baseImponible><valor>0.01</valor>"))
		assert.Contains(t, xml, "<baseImponible>0.30</baseImponible><tarifa>15</tarifa><valor>0.05</valor></totalImpuesto>")
		assert.Contains(t, xml, "<importeTotal>0.35</importeTotal>")
	})
	t.Run("a description with line breaks prints collapsed and complete", func(t *testing.T) {
		long := strings.Repeat("ñ", 149)
		xml := build(t, func(i *Invoice) { i.Lines[0].Description = long + "\r\n\t" + long })
		assert.Contains(t, xml, "<descripcion>"+long+" "+long+"</descripcion>")
	})
	t.Run("a 5 % line prints its code, rate, base and rounded VAT", func(t *testing.T) {
		xml := build(t, func(i *Invoice) {
			i.Lines = []Line{line("1", "10.10", "0", VAT5)}
			payAll(i)
		})
		assert.Contains(t, xml, "<impuesto><codigo>2</codigo><codigoPorcentaje>5</codigoPorcentaje><tarifa>5</tarifa><baseImponible>10.10</baseImponible><valor>0.51</valor></impuesto>")
		assert.Contains(t, xml, "<totalImpuesto><codigo>2</codigo><codigoPorcentaje>5</codigoPorcentaje><baseImponible>10.10</baseImponible><tarifa>5</tarifa><valor>0.51</valor></totalImpuesto>")
	})
	t.Run("one tax total per rate with a base, 0 % first, and the discount", func(t *testing.T) {
		xml := build(t, func(*Invoice) {})
		zero := strings.Index(xml, "<totalImpuesto><codigo>2</codigo><codigoPorcentaje>0</codigoPorcentaje><baseImponible>18.00</baseImponible><tarifa>0</tarifa><valor>0.00</valor></totalImpuesto>")
		fifteen := strings.Index(xml, "<totalImpuesto><codigo>2</codigo><codigoPorcentaje>4</codigoPorcentaje><baseImponible>100.00</baseImponible><tarifa>15</tarifa><valor>15.00</valor></totalImpuesto>")
		assert.True(t, zero >= 0 && fifteen > zero, xml)
		assert.Contains(t, xml, "<totalSinImpuestos>118.00</totalSinImpuestos><totalDescuento>2.00</totalDescuento>")
		only15 := build(t, func(i *Invoice) { i.Lines = i.Lines[:1]; payAll(i) })
		assert.NotContains(t, only15, "<codigoPorcentaje>0</codigoPorcentaje>")
		only0 := build(t, func(i *Invoice) { i.Lines = i.Lines[1:]; payAll(i) })
		assert.NotContains(t, only0, "<codigoPorcentaje>4</codigoPorcentaje>")
	})
	t.Run("quantities and prices with 6 decimals, amounts with 2", func(t *testing.T) {
		xml := build(t, func(i *Invoice) {
			i.Lines[0].Quantity, i.Lines[0].UnitPrice = dec("0.333333"), dec("3.141593")
			payAll(i)
		})
		assert.Contains(t, xml, "<cantidad>0.333333</cantidad><precioUnitario>3.141593</precioUnitario><descuento>0.00</descuento><precioTotalSinImpuesto>1.05</precioTotalSinImpuesto>")
		assert.Contains(t, xml, "<baseImponible>1.05</baseImponible><valor>0.16</valor>")
		assert.Contains(t, xml, "<importeTotal>19.21</importeTotal>")
	})
	t.Run("an empty item code becomes GEN", func(t *testing.T) {
		xml := build(t, func(i *Invoice) { i.Lines[0].Code = ""; i.Lines[1].Code = "  " })
		assert.Equal(t, 2, strings.Count(xml, "<codigoPrincipal>GEN</codigoPrincipal>"))
	})
	t.Run("the aux code is printed only when given", func(t *testing.T) {
		assert.Contains(t, build(t, func(i *Invoice) { i.Lines[0].AuxCode = " AUX-1 " }), "<codigoPrincipal>P-001</codigoPrincipal><codigoAuxiliar>AUX-1</codigoAuxiliar><descripcion>")
		assert.NotContains(t, build(t, func(*Invoice) {}), "codigoAuxiliar")
	})
	t.Run("a final consumer is printed as CONSUMIDOR FINAL", func(t *testing.T) {
		xml := build(t, func(i *Invoice) {
			i.Buyer = Party{IDType: IDFinalConsumer, ID: FinalConsumerID, Name: "cliente de mostrador"}
			i.Lines = []Line{line("1", "10", "0", VAT15)}
			i.Payments = []Payment{{Method: "01", Amount: dec("11.50")}}
		})
		assert.Contains(t, xml, "<tipoIdentificacionComprador>07</tipoIdentificacionComprador><razonSocialComprador>CONSUMIDOR FINAL</razonSocialComprador><identificacionComprador>9999999999999</identificacionComprador>")
	})
	t.Run("special characters are escaped", func(t *testing.T) {
		xml := build(t, func(i *Invoice) { i.Buyer.Name = escapingName; i.Lines[0].Description = "Tornillo <5mm> & tuerca" })
		assert.Contains(t, xml, "<razonSocialComprador>A &amp; B &lt;C&gt; &#34;D&#34;</razonSocialComprador>")
		assert.Contains(t, xml, "<descripcion>Tornillo &lt;5mm&gt; &amp; tuerca</descripcion>")
	})
	t.Run("texts are trimmed, kept on one line, never cut", func(t *testing.T) {
		xml := build(t, func(i *Invoice) {
			i.Lines[0].Description = "  " + strings.Repeat("á", 300) + "  "
			i.Lines[1].Description = "Servicio\r\ncon salto"
			i.Buyer.Name = strings.Repeat("n", 300)
			i.Issuer.BusinessName = "  " + strings.Repeat("r", 300)
			i.Issuer.MainAddress = "Av.\nAmazonas"
			i.Issuer.TradeName = " NEGOCIO "
			i.Issuer.EstablishmentAddress = strings.Repeat("e", 300)
		})
		assert.Contains(t, xml, "<descripcion>"+strings.Repeat("á", 300)+"</descripcion>")
		assert.Contains(t, xml, "<descripcion>Servicio con salto</descripcion>")
		assert.Contains(t, xml, "<razonSocialComprador>"+strings.Repeat("n", 300)+"</razonSocialComprador>")
		assert.Contains(t, xml, "<razonSocial>"+strings.Repeat("r", 300)+"</razonSocial>")
		assert.Contains(t, xml, "<dirMatriz>Av. Amazonas</dirMatriz>")
		assert.Contains(t, xml, "<nombreComercial>NEGOCIO</nombreComercial>")
		assert.Contains(t, xml, "<dirEstablecimiento>"+strings.Repeat("e", 300)+"</dirEstablecimiento>")
	})
	t.Run("payments in order, the term only when positive", func(t *testing.T) {
		xml := build(t, func(i *Invoice) {
			i.Payments = []Payment{{Method: "01", Amount: dec("33.00")}, {Method: "19", Amount: dec("100"), TermDays: 60}}
		})
		assert.Contains(t, xml, "<pagos><pago><formaPago>01</formaPago><total>33.00</total></pago><pago><formaPago>19</formaPago><total>100.00</total><plazo>60</plazo><unidadTiempo>dias</unidadTiempo></pago></pagos>")
	})
	t.Run("RIMPE legend, withholding agent and special taxpayer", func(t *testing.T) {
		for regime, legend := range map[RimpeRegime]string{RimpeEntrepreneur: "CONTRIBUYENTE RÉGIMEN RIMPE", RimpePopularBusiness: "CONTRIBUYENTE NEGOCIO POPULAR - RÉGIMEN RIMPE"} {
			xml := build(t, func(i *Invoice) {
				i.Issuer.Rimpe, i.Issuer.WithholdingAgentResolution, i.Issuer.SpecialTaxpayerNumber = regime, "1", "123"
			})
			assert.Contains(t, xml, "<dirMatriz>Av. Amazonas N1-1</dirMatriz><agenteRetencion>1</agenteRetencion><contribuyenteRimpe>"+legend+"</contribuyenteRimpe></infoTributaria>")
			assert.Contains(t, xml, "<contribuyenteEspecial>123</contribuyenteEspecial><obligadoContabilidad>SI</obligadoContabilidad>")
		}
		plain := build(t, func(*Invoice) {})
		assert.NotContains(t, plain, "contribuyenteRimpe")
		assert.NotContains(t, plain, "agenteRetencion")
		assert.NotContains(t, plain, "contribuyenteEspecial")
	})
	t.Run("a business not obliged to keep accounting says NO", func(t *testing.T) {
		assert.Contains(t, build(t, func(i *Invoice) { i.Issuer.KeepsAccounting = false }), "<obligadoContabilidad>NO</obligadoContabilidad>")
	})
	t.Run("the buyer address is printed only when given; email and phone never", func(t *testing.T) {
		xml := build(t, func(i *Invoice) {
			i.Buyer.Address, i.Buyer.Email, i.Buyer.Phone = " Calle Sucre\n123 ", "cliente@ejemplo.com", "022000000"
		})
		assert.Contains(t, xml, "<identificacionComprador>1790000000001</identificacionComprador><direccionComprador>Calle Sucre 123</direccionComprador><totalSinImpuestos>")
		assert.NotContains(t, xml, "cliente@ejemplo.com")
		assert.NotContains(t, xml, "022000000")
		assert.NotContains(t, build(t, func(*Invoice) {}), "direccionComprador")
	})
	t.Run("additional fields only when present", func(t *testing.T) {
		assert.NotContains(t, build(t, func(*Invoice) {}), "infoAdicional")
		xml := build(t, func(i *Invoice) {
			i.Additional = []AdditionalField{{Name: "Correo", Value: "cliente@ejemplo.com"}, {Name: " Nota\n", Value: "A & B\n<C>"}}
		})
		assert.True(t, strings.HasSuffix(xml, `</detalles><infoAdicional><campoAdicional nombre="Correo">cliente@ejemplo.com</campoAdicional><campoAdicional nombre="Nota">A &amp; B &lt;C&gt;</campoAdicional></infoAdicional></factura>`), xml)
	})
	t.Run("the issue date is printed in its own location", func(t *testing.T) {
		xml := build(t, func(i *Invoice) {
			i.Header.IssueDate = time.Date(2026, 11, 18, 23, 30, 0, 0, ecuadorTime) // 19/11 in UTC
		})
		assert.Contains(t, xml, "<fechaEmision>18/11/2026</fechaEmision>")
	})
}

func TestCreditNoteXMLRules(t *testing.T) {
	build := func(t *testing.T, mutate func(*CreditNote)) string {
		t.Helper()
		cn := goldenCreditNote()
		mutate(&cn)
		got, err := CreditNoteXML(cn)
		return xmlOf(t, got, err)
	}
	t.Run("document type, version and modified invoice", func(t *testing.T) {
		xml := build(t, func(*CreditNote) {})
		assert.Contains(t, xml, `<notaCredito id="comprobante" version="1.1.0">`)
		assert.Contains(t, xml, "<codDoc>04</codDoc>")
		assert.Contains(t, xml, "<codDocModificado>01</codDocModificado><numDocModificado>001-001-000000007</numDocModificado><fechaEmisionDocSustento>18/11/2026</fechaEmisionDocSustento>")
	})
	t.Run("a 5 % line prints its VAT and the total has no tarifa", func(t *testing.T) {
		xml := build(t, func(c *CreditNote) { c.Lines = []Line{line("1", "10.10", "0", VAT5)} })
		assert.Contains(t, xml, "<impuesto><codigo>2</codigo><codigoPorcentaje>5</codigoPorcentaje><tarifa>5</tarifa><baseImponible>10.10</baseImponible><valor>0.51</valor></impuesto>")
		assert.Contains(t, xml, "<totalConImpuestos><totalImpuesto><codigo>2</codigo><codigoPorcentaje>5</codigoPorcentaje><baseImponible>10.10</baseImponible><valor>0.51</valor></totalImpuesto></totalConImpuestos>")
	})
	t.Run("the modified date is not shifted by its time zone", func(t *testing.T) {
		xml := build(t, func(c *CreditNote) {
			c.ModifiedDate = time.Date(2026, 11, 18, 0, 0, 0, 0, time.FixedZone("far east", 13*3600))
		})
		assert.Contains(t, xml, "<fechaEmisionDocSustento>18/11/2026</fechaEmisionDocSustento>")
	})
	t.Run("the value is the total with VAT, no payments and no tarifa in the totals", func(t *testing.T) {
		xml := build(t, func(*CreditNote) {})
		assert.Contains(t, xml, "<totalSinImpuestos>118.00</totalSinImpuestos><valorModificacion>133.00</valorModificacion><moneda>DOLAR</moneda>")
		assert.Contains(t, xml, "<totalImpuesto><codigo>2</codigo><codigoPorcentaje>4</codigoPorcentaje><baseImponible>100.00</baseImponible><valor>15.00</valor></totalImpuesto>")
		assert.NotContains(t, xml, "pagos")
		assert.NotContains(t, xml, "formaPago")
	})
	t.Run("lines use the internal and additional codes, GEN when empty", func(t *testing.T) {
		xml := build(t, func(c *CreditNote) {
			c.Lines = []Line{c.Lines[0], c.Lines[1]}
			c.Lines[0].AuxCode = "AUX-1"
			c.Lines[1].Code = ""
		})
		assert.Contains(t, xml, "<codigoInterno>P-001</codigoInterno><codigoAdicional>AUX-1</codigoAdicional><descripcion>Servicio de consultoría</descripcion>")
		assert.Contains(t, xml, "<codigoInterno>GEN</codigoInterno><descripcion>Libro</descripcion>")
		assert.NotContains(t, xml, "codigoPrincipal")
	})
	t.Run("the reason is normalized; no buyer address in this schema", func(t *testing.T) {
		xml := build(t, func(c *CreditNote) {
			c.Reason = "  Línea 1\nlínea 2 "
			c.Buyer.Address = "Calle Sucre 123"
		})
		assert.Contains(t, xml, "<motivo>Línea 1 línea 2</motivo>")
		assert.NotContains(t, xml, "direccionComprador")
	})
	t.Run("additional fields only when present", func(t *testing.T) {
		assert.NotContains(t, build(t, func(*CreditNote) {}), "infoAdicional")
		xml := build(t, func(c *CreditNote) { c.Additional = []AdditionalField{{Name: "Correo", Value: "cliente@ejemplo.com"}} })
		assert.True(t, strings.HasSuffix(xml, `</detalles><infoAdicional><campoAdicional nombre="Correo">cliente@ejemplo.com</campoAdicional></infoAdicional></notaCredito>`), xml)
	})
	t.Run("a credit note whose items are all worth zero gets ValidationErrors and no XML", func(t *testing.T) {
		cn := goldenCreditNote()
		cn.Lines = []Line{line("1", "0", "0", VAT15)}
		got, err := CreditNoteXML(cn)
		var errs ValidationErrors
		require.True(t, errors.As(err, &errs), "want ValidationErrors, got %v", err)
		assert.Equal(t, []string{"lines total_zero"}, problems(t, err))
		assert.Nil(t, got.XML)
	})
}

func TestWithholdingXMLRules(t *testing.T) {
	build := func(t *testing.T, mutate func(*Withholding)) string {
		t.Helper()
		w := goldenWithholding()
		mutate(&w)
		got, err := WithholdingXML(w)
		return xmlOf(t, got, err)
	}
	t.Run("support document: number without hyphens, local payment, authorization only when given", func(t *testing.T) {
		xml := build(t, func(*Withholding) {})
		assert.Contains(t, xml, "<codSustento>01</codSustento><codDocSustento>01</codDocSustento><numDocSustento>001001000000123</numDocSustento><fechaEmisionDocSustento>14/11/2026</fechaEmisionDocSustento><pagoLocExt>01</pagoLocExt>")
		assert.NotContains(t, xml, "numAutDocSustento")
		assert.Contains(t, build(t, func(w *Withholding) { w.Supports[0].Authorization = "1234567890" }),
			"</fechaEmisionDocSustento><numAutDocSustento>1234567890</numAutDocSustento><pagoLocExt>")
	})
	t.Run("the fiscal period is the month of FiscalPeriod, not of the issue date", func(t *testing.T) {
		xml := build(t, func(w *Withholding) { w.FiscalPeriod = time.Date(2026, 10, 31, 0, 0, 0, 0, ecuadorTime) })
		assert.Contains(t, xml, "<periodoFiscal>10/2026</periodoFiscal>")
		assert.Contains(t, xml, "<fechaEmision>16/11/2026</fechaEmision>")
	})
	t.Run("withholding lines: codigo by tax, percentage without trailing zeros", func(t *testing.T) {
		xml := build(t, func(w *Withholding) {
			w.Supports[0].Lines[0].Percentage, w.Supports[0].Lines[0].Amount = dec("1.75"), dec("2.10")
			w.Supports[0].Lines[1].Percentage, w.Supports[0].Lines[1].Code, w.Supports[0].Lines[1].Amount = dec("100.00"), "3", dec("15.00")
		})
		assert.Contains(t, xml, "<retencion><codigo>1</codigo><codigoRetencion>312</codigoRetencion><baseImponible>120.00</baseImponible><porcentajeRetener>1.75</porcentajeRetener><valorRetenido>2.10</valorRetenido></retencion>")
		assert.Contains(t, xml, "<retencion><codigo>2</codigo><codigoRetencion>3</codigoRetencion><baseImponible>15.00</baseImponible><porcentajeRetener>100</porcentajeRetener><valorRetenido>15.00</valorRetenido></retencion>")
	})
	t.Run("support taxes only for positive subtotals", func(t *testing.T) {
		xml := build(t, onlyZeroBase)
		assert.Contains(t, xml, "<impuestosDocSustento><impuestoDocSustento><codImpuestoDocSustento>2</codImpuestoDocSustento><codigoPorcentaje>0</codigoPorcentaje><baseImponible>120.00</baseImponible><tarifa>0</tarifa><valorImpuesto>0.00</valorImpuesto></impuestoDocSustento></impuestosDocSustento>")
		only15 := build(t, func(w *Withholding) {
			w.Supports[0].Taxes, w.Supports[0].Total = []Tax{{Kind: TaxVAT, Code: "4", Base: dec("100.00"), Amount: dec("15.00")}}, dec("115.00")
			w.Supports[0].Payments = []Payment{{Method: "20", Amount: dec("115.00")}}
			w.Supports[0].Lines[0].Base, w.Supports[0].Lines[0].Amount = dec("100.00"), dec("2.00")
		})
		assert.NotContains(t, only15, "<codigoPorcentaje>0</codigoPorcentaje>")
	})
	t.Run("support taxes in the given order with their table rate", func(t *testing.T) {
		xml := build(t, func(w *Withholding) {
			w.Supports[0].Taxes = []Tax{{Kind: TaxVAT, Code: "5", Base: dec("10.10"), Amount: dec("0.51")}, {Kind: TaxVAT, Code: "2", Base: dec("100.00"), Amount: dec("12.00")}}
			w.Supports[0].Total = dec("122.61")
			w.Supports[0].Payments = []Payment{{Method: "20", Amount: dec("122.61")}}
		})
		assert.Contains(t, xml, "<totalSinImpuestos>110.10</totalSinImpuestos><importeTotal>122.61</importeTotal><impuestosDocSustento><impuestoDocSustento><codImpuestoDocSustento>2</codImpuestoDocSustento><codigoPorcentaje>5</codigoPorcentaje><baseImponible>10.10</baseImponible><tarifa>5</tarifa><valorImpuesto>0.51</valorImpuesto></impuestoDocSustento><impuestoDocSustento><codImpuestoDocSustento>2</codImpuestoDocSustento><codigoPorcentaje>2</codigoPorcentaje><baseImponible>100.00</baseImponible><tarifa>12</tarifa><valorImpuesto>12.00</valorImpuesto></impuestoDocSustento></impuestosDocSustento>")
	})
	t.Run("payments in order", func(t *testing.T) {
		xml := build(t, func(w *Withholding) {
			w.Supports[0].Payments = []Payment{{Method: "01", Amount: dec("35")}, {Method: "20", Amount: dec("100.00")}}
		})
		assert.Contains(t, xml, "<pagos><pago><formaPago>01</formaPago><total>35.00</total></pago><pago><formaPago>20</formaPago><total>100.00</total></pago></pagos></docSustento>")
	})
	t.Run("supplier texts are escaped and normalized; parteRel NO by default", func(t *testing.T) {
		xml := build(t, func(w *Withholding) { w.Supplier.Name = " A & B\n<C> " })
		assert.Contains(t, xml, "<parteRel>NO</parteRel><razonSocialSujetoRetenido>A &amp; B &lt;C&gt;</razonSocialSujetoRetenido>")
	})
	t.Run("a related-party supplier prints parteRel SI", func(t *testing.T) {
		xml := build(t, func(w *Withholding) { w.Supplier.RelatedParty = true })
		assert.Contains(t, xml, "<tipoIdentificacionSujetoRetenido>04</tipoIdentificacionSujetoRetenido><parteRel>SI</parteRel><razonSocialSujetoRetenido>")
	})
	t.Run("RIMPE legend and special taxpayer", func(t *testing.T) {
		xml := build(t, func(w *Withholding) { w.Issuer.Rimpe, w.Issuer.SpecialTaxpayerNumber = RimpeEntrepreneur, "123" })
		assert.Contains(t, xml, "<agenteRetencion>1</agenteRetencion><contribuyenteRimpe>CONTRIBUYENTE RÉGIMEN RIMPE</contribuyenteRimpe>")
		assert.Contains(t, xml, "<contribuyenteEspecial>123</contribuyenteEspecial><obligadoContabilidad>SI</obligadoContabilidad>")
		assert.Contains(t, build(t, func(w *Withholding) { w.Issuer.KeepsAccounting = false }), "<obligadoContabilidad>NO</obligadoContabilidad>")
	})
	t.Run("additional fields only when present", func(t *testing.T) {
		assert.NotContains(t, build(t, func(*Withholding) {}), "infoAdicional")
		xml := build(t, func(w *Withholding) {
			w.Additional = []AdditionalField{{Name: "Correo", Value: "proveedor@ejemplo.com"}}
		})
		assert.True(t, strings.HasSuffix(xml, `</docsSustento><infoAdicional><campoAdicional nombre="Correo">proveedor@ejemplo.com</campoAdicional></infoAdicional></comprobanteRetencion>`), xml)
	})
}

func TestCreditNoteXMLWithExactVAT(t *testing.T) {
	cn := goldenCreditNote()
	cn.Lines = []Line{line("1", "0.03", "0", VAT15)}
	cn.ExactVAT = []VATAmount{{Code: VAT15, Amount: dec("0.01")}}
	got, err := CreditNoteXML(cn)
	require.NoError(t, err)
	xml := string(got.XML)
	assert.Equal(t, 2, strings.Count(xml, "<valor>0.01</valor>"), "totalImpuesto and line")
	assert.Contains(t, xml, "<valorModificacion>0.04</valorModificacion>")
	validateXSD(t, creditNoteXSD, got.XML)
}

func TestWithholdingXMLForeignPayment(t *testing.T) {
	got, err := WithholdingXML(goldenForeign())
	require.NoError(t, err)
	assert.Contains(t, string(got.XML), "<tipoIdentificacionSujetoRetenido>08</tipoIdentificacionSujetoRetenido><tipoSujetoRetenido>02</tipoSujetoRetenido><parteRel>")
	assert.Contains(t, string(got.XML), "<pagoLocExt>02</pagoLocExt><tipoRegi>01</tipoRegi><paisEfecPago>110</paisEfecPago><aplicConvDobTrib>NO</aplicConvDobTrib><pagExtSujRetNorLeg>SI</pagExtSujRetNorLeg><pagoRegFis>NO</pagoRegFis>")
	// With a treaty pagExtSujRetNorLeg is not printed.
	w := goldenForeign()
	w.Supports[0].ForeignPayment = &ForeignPayment{Regime: RegimeTaxHaven, Country: "110", DoubleTaxTreaty: true, PreferentialRegime: true}
	got, err = WithholdingXML(w)
	require.NoError(t, err)
	assert.Contains(t, string(got.XML), "<pagoLocExt>02</pagoLocExt><tipoRegi>02</tipoRegi><paisEfecPago>110</paisEfecPago><aplicConvDobTrib>SI</aplicConvDobTrib><pagoRegFis>SI</pagoRegFis>")
	assert.NotContains(t, string(got.XML), "pagExtSujRetNorLeg")
	validateXSD(t, withholdingXSD, got.XML)
	// A local supplier prints no tipoSujetoRetenido and a local payment.
	got, err = WithholdingXML(goldenWithholding())
	require.NoError(t, err)
	assert.NotContains(t, string(got.XML), "tipoSujetoRetenido")
	assert.Contains(t, string(got.XML), "<pagoLocExt>01</pagoLocExt><totalSinImpuestos>")
}

// The support document prints totalSinImpuestos as the VAT bases less the ICE
// and each tax in the order given, with the rate of the code for the VAT and
// the rate given for the ICE and the IRBPNR.
func TestWithholdingICEXML(t *testing.T) {
	b, err := WithholdingXML(goldenWithholdingICE())
	require.NoError(t, err)
	x := regexp.MustCompile(`>\s+<`).ReplaceAllString(string(b.XML), "><")
	assert.Contains(t, x, "<totalSinImpuestos>30.00</totalSinImpuestos><importeTotal>37.00</importeTotal>")
	assert.Contains(t, x, "<impuestosDocSustento>"+
		"<impuestoDocSustento><codImpuestoDocSustento>2</codImpuestoDocSustento><codigoPorcentaje>4</codigoPorcentaje><baseImponible>32.00</baseImponible><tarifa>15</tarifa><valorImpuesto>4.80</valorImpuesto></impuestoDocSustento>"+
		"<impuestoDocSustento><codImpuestoDocSustento>3</codImpuestoDocSustento><codigoPorcentaje>3054</codigoPorcentaje><baseImponible>20.00</baseImponible><tarifa>10</tarifa><valorImpuesto>2.00</valorImpuesto></impuestoDocSustento>"+
		"<impuestoDocSustento><codImpuestoDocSustento>5</codImpuestoDocSustento><codigoPorcentaje>5001</codigoPorcentaje><baseImponible>10.00</baseImponible><tarifa>0.02</tarifa><valorImpuesto>0.20</valorImpuesto></impuestoDocSustento>"+
		"</impuestosDocSustento>")
}

// The tip is not printed: the schema has no element for it, so the total is
// above the subtotal and the taxes and no propina tag appears.
func TestWithholdingTipXML(t *testing.T) {
	b, err := WithholdingXML(goldenWithholdingTip())
	require.NoError(t, err)
	x := regexp.MustCompile(`>\s+<`).ReplaceAllString(string(b.XML), "><")
	assert.Contains(t, x, "<totalSinImpuestos>100.00</totalSinImpuestos><importeTotal>125.00</importeTotal>")
	assert.NotContains(t, x, "propina")
}

// Annex 22: negocio popular prints its own 45-character legend, the
// emprendedor one 27, and the two documents differ in nothing else.
func TestXMLRimpeLegends(t *testing.T) {
	const entrepreneur = "CONTRIBUYENTE RÉGIMEN RIMPE"
	const popular = "CONTRIBUYENTE NEGOCIO POPULAR - RÉGIMEN RIMPE"
	assert.Equal(t, 27, utf8.RuneCountInString(entrepreneur))
	assert.Equal(t, 45, utf8.RuneCountInString(popular))
	pop, err := InvoiceXML(goldenInvoiceRimpePopular())
	require.NoError(t, err)
	assert.Contains(t, string(pop.XML), "<contribuyenteRimpe>"+popular+"</contribuyenteRimpe>")
	inv := goldenInvoiceRimpePopular()
	inv.Issuer.Rimpe = RimpeEntrepreneur
	ent, err := InvoiceXML(inv)
	require.NoError(t, err)
	assert.Contains(t, string(ent.XML), "<contribuyenteRimpe>"+entrepreneur+"</contribuyenteRimpe>")
	assert.Equal(t, string(ent.XML), strings.Replace(string(pop.XML), popular, entrepreneur, 1))

	// infoTributaria is common: the other five documents print it too.
	builds := map[string]func(r RimpeRegime) (Built, error){
		"credit note": func(r RimpeRegime) (Built, error) {
			d := goldenCreditNote()
			d.Issuer.Rimpe = r
			return CreditNoteXML(d)
		},
		"debit note": func(r RimpeRegime) (Built, error) {
			d := goldenDebitNote()
			d.Issuer.Rimpe = r
			return DebitNoteXML(d)
		},
		"withholding": func(r RimpeRegime) (Built, error) {
			d := goldenWithholding()
			d.Issuer.Rimpe = r
			return WithholdingXML(d)
		},
		"purchase settlement": func(r RimpeRegime) (Built, error) {
			d := goldenSettlement()
			d.Issuer.Rimpe = r
			return PurchaseSettlementXML(d)
		},
		"delivery guide": func(r RimpeRegime) (Built, error) {
			d := goldenDeliveryGuide()
			d.Issuer.Rimpe = r
			return DeliveryGuideXML(d)
		},
	}
	for name, build := range builds {
		t.Run(name, func(t *testing.T) {
			p, err := build(RimpePopularBusiness)
			require.NoError(t, err)
			assert.Contains(t, string(p.XML), "<contribuyenteRimpe>"+popular+"</contribuyenteRimpe>")
			e, err := build(RimpeEntrepreneur)
			require.NoError(t, err)
			assert.Contains(t, string(e.XML), "<contribuyenteRimpe>"+entrepreneur+"</contribuyenteRimpe>")
		})
	}
}

// unidadMedida goes after descripcion and detallesAdicionales between
// precioTotalSinImpuesto and impuestos, as attributes; the credit note has no
// place for the unit.
func TestXMLLineUnitAndDetails(t *testing.T) {
	const details = `<detallesAdicionales><detAdicional nombre="Marca" valor="Genérica"></detAdicional><detAdicional nombre="Lote" valor="L-2026-11"></detAdicional></detallesAdicionales>`
	b, err := InvoiceXML(goldenInvoiceDetails())
	require.NoError(t, err)
	x := string(b.XML)
	assert.Contains(t, x, "<descripcion>Servicio de consultoría</descripcion><unidadMedida>KG</unidadMedida><cantidad>")
	assert.Contains(t, x, "<precioTotalSinImpuesto>100.00</precioTotalSinImpuesto>"+details+"<impuestos>")
	assert.Equal(t, 1, strings.Count(x, "<unidadMedida>"), "only the first line has a unit")
	assert.Equal(t, 1, strings.Count(x, "<detallesAdicionales>"))

	ps := goldenSettlement()
	ps.Lines[0].Unit, ps.Lines[0].Details = "KG", goldenInvoiceDetails().Lines[0].Details
	sb, err := PurchaseSettlementXML(ps)
	require.NoError(t, err)
	assert.Contains(t, string(sb.XML), "<descripcion>Cacao en grano</descripcion><unidadMedida>KG</unidadMedida><cantidad>")
	assert.Contains(t, string(sb.XML), "</precioTotalSinImpuesto>"+details+"<impuestos>")

	cn := goldenCreditNote()
	cn.Lines[0].Unit, cn.Lines[0].Details = "KG", goldenInvoiceDetails().Lines[0].Details
	cb, err := CreditNoteXML(cn)
	require.NoError(t, err)
	assert.NotContains(t, string(cb.XML), "unidadMedida", "the credit note schema has no unit")
	assert.Contains(t, string(cb.XML), "</precioTotalSinImpuesto>"+details+"<impuestos>")

	plain, err := InvoiceXML(goldenInvoice())
	require.NoError(t, err)
	assert.NotContains(t, string(plain.XML), "unidadMedida")
	assert.NotContains(t, string(plain.XML), "detallesAdicionales")
}

// The export elements print in the order of the schema, the four charges
// always together (0.00 included) and none without an Export.
func TestInvoiceXMLExportElements(t *testing.T) {
	b, err := InvoiceXML(goldenInvoiceExport())
	require.NoError(t, err)
	x := string(b.XML)
	inOrder := []string{
		"<obligadoContabilidad>", "<comercioExterior>EXPORTADOR</comercioExterior>", "<incoTermFactura>FOB</incoTermFactura>",
		"<lugarIncoTerm>GUAYAQUIL</lugarIncoTerm>", "<paisOrigen>593</paisOrigen>", "<puertoEmbarque>GUAYAQUIL</puertoEmbarque>",
		"<puertoDestino>MIAMI</puertoDestino>", "<paisDestino>110</paisDestino>", "<paisAdquisicion>110</paisAdquisicion>",
		"<tipoIdentificacionComprador>08</tipoIdentificacionComprador>", "<razonSocialComprador>IMPORTADORA DE PRUEBA LLC</razonSocialComprador>",
		"<totalSinImpuestos>1250.00</totalSinImpuestos>", "<incoTermTotalSinImpuestos>FOB</incoTermTotalSinImpuestos>", "<totalDescuento>0.00</totalDescuento>",
		"<propina>0.00</propina>", "<fleteInternacional>100.00</fleteInternacional>", "<seguroInternacional>20.00</seguroInternacional>",
		"<gastosAduaneros>0.00</gastosAduaneros>", "<gastosTransporteOtros>5.00</gastosTransporteOtros>", "<importeTotal>1375.00</importeTotal>",
		"<unidadMedida>KG</unidadMedida>",
	}
	last := -1
	for _, tag := range inOrder[:len(inOrder)-1] {
		at := strings.Index(x, tag)
		require.GreaterOrEqual(t, at, 0, tag)
		require.Greater(t, at, last, "%s is out of order", tag)
		last = at
	}
	assert.Contains(t, x, "<pago><formaPago>20</formaPago><total>1375.00</total>")

	// Without the optional countries the two elements are not printed.
	inv := goldenInvoiceExport()
	inv.Export.DestinationCountry, inv.Export.AcquisitionCountry = "", ""
	b, err = InvoiceXML(inv)
	require.NoError(t, err)
	assert.NotContains(t, string(b.XML), "paisDestino")
	assert.NotContains(t, string(b.XML), "paisAdquisicion")
	assert.Contains(t, string(b.XML), "<paisOrigen>593</paisOrigen>")
}

// A local invoice prints none of the export elements.
func TestInvoiceXMLWithoutExportPrintsNoExportElement(t *testing.T) {
	b, err := InvoiceXML(goldenInvoice())
	require.NoError(t, err)
	for _, tag := range []string{"comercioExterior", "incoTermFactura", "lugarIncoTerm", "paisOrigen", "puertoEmbarque", "puertoDestino", "paisDestino",
		"paisAdquisicion", "incoTermTotalSinImpuestos", "fleteInternacional", "seguroInternacional", "gastosAduaneros", "gastosTransporteOtros", "guiaRemision"} {
		assert.NotContains(t, string(b.XML), tag)
	}
}

// The delivery guide prints between the buyer's identification type and name.
func TestInvoiceXMLDeliveryGuide(t *testing.T) {
	inv := goldenInvoice()
	inv.DeliveryGuideNumber = "001-001-000000009"
	b, err := InvoiceXML(inv)
	require.NoError(t, err)
	assert.Contains(t, string(b.XML), "<tipoIdentificacionComprador>04</tipoIdentificacionComprador><guiaRemision>001-001-000000009</guiaRemision><razonSocialComprador>")
}

// The reimbursement blocks of the invoice: the four totals after
// totalDescuento and the vouchers after the lines, with the three pieces of
// the number apart; the country only when it is given.
func TestInvoiceXMLReimbursementElements(t *testing.T) {
	build := func(mutate func(*Invoice)) string {
		inv := goldenInvoiceReimbursement()
		mutate(&inv)
		b, err := InvoiceXML(inv)
		require.NoError(t, err)
		return string(b.XML)
	}
	x := build(func(*Invoice) {})
	assert.Contains(t, x, "<totalDescuento>0.00</totalDescuento><codDocReembolso>41</codDocReembolso><totalComprobantesReembolso>115.00</totalComprobantesReembolso><totalBaseImponibleReembolso>100.00</totalBaseImponibleReembolso><totalImpuestoReembolso>15.00</totalImpuestoReembolso><totalConImpuestos>")
	assert.Contains(t, x, "<estabDocReembolso>001</estabDocReembolso><ptoEmiDocReembolso>002</ptoEmiDocReembolso><secuencialDocReembolso>000000045</secuencialDocReembolso><fechaEmisionDocReembolso>10/11/2026</fechaEmisionDocReembolso><numeroautorizacionDocReemb>1111111111</numeroautorizacionDocReemb>")
	assert.Contains(t, x, "</detalles><reembolsos><reembolsoDetalle>")
	assert.Contains(t, x, "</reembolsoDetalle></reembolsos></factura>")
	assert.Contains(t, x, "<identificacionProveedorReembolso>1790000000001</identificacionProveedorReembolso><codPaisPagoProveedorReembolso>593</codPaisPagoProveedorReembolso><tipoProveedorReembolso>02</tipoProveedorReembolso>")

	// An ICE prints its own rate (whole), the VAT the rate of its code.
	ice := build(func(i *Invoice) { i.Reimbursements = []Reimbursement{secondReimbursement()} })
	assert.Contains(t, ice, "<detalleImpuesto><codigo>2</codigo><codigoPorcentaje>0</codigoPorcentaje><tarifa>0</tarifa><baseImponibleReembolso>20.00</baseImponibleReembolso><impuestoReembolso>0.00</impuestoReembolso></detalleImpuesto><detalleImpuesto><codigo>3</codigo><codigoPorcentaje>3011</codigoPorcentaje><tarifa>0</tarifa><baseImponibleReembolso>0.00</baseImponibleReembolso><impuestoReembolso>5.15</impuestoReembolso></detalleImpuesto>")
	assert.Contains(t, ice, "<totalComprobantesReembolso>25.15</totalComprobantesReembolso><totalBaseImponibleReembolso>20.00</totalBaseImponibleReembolso><totalImpuestoReembolso>5.15</totalImpuestoReembolso>")

	// Two vouchers add up: 100.00 + 20.00 + 0.00 and 15.00 + 0.00 + 5.15.
	two := build(func(i *Invoice) { i.Reimbursements = []Reimbursement{validReimbursement(), secondReimbursement()} })
	assert.Contains(t, two, "<totalComprobantesReembolso>140.15</totalComprobantesReembolso><totalBaseImponibleReembolso>120.00</totalBaseImponibleReembolso><totalImpuestoReembolso>20.15</totalImpuestoReembolso>")

	// Without vouchers nothing of it is printed.
	none := build(func(i *Invoice) { i.Reimbursements = nil })
	for _, tag := range []string{"codDocReembolso", "totalComprobantesReembolso", "totalBaseImponibleReembolso", "totalImpuestoReembolso", "reembolsos"} {
		assert.NotContains(t, none, tag)
	}
	assert.NotContains(t, none, "reembolsos")
}

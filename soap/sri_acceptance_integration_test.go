//go:build sriintegration

package soap

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/nelsonmarro/go_ec_sri"
	"github.com/nelsonmarro/go_ec_sri/sign"
)

// Acceptance test of every v0.2.0 document against the SRI TEST environment.
// It never runs by default:
//
//	go test -tags sriintegration -run TestSRIAcceptance ./soap/ -v
//
// Everything real comes from the environment (see README, «Prueba contra el
// SRI real»). The certificate password is never logged: only document
// numbers, access keys, SRI states and SRI messages are printed.

const (
	pollAttempts = 10
	pollWait     = 3 * time.Second
	// exploratoryEnv switches on the exploratory case (off by default).
	exploratoryEnv = "SRI_TEST_EXPLORE_FOREIGN_NO_PAYMENT"
	// rimpePopularEnv and rimpeEntrepreneurEnv switch on the RIMPE legend
	// cases (off by default; they never fail the suite).
	rimpePopularEnv      = "SRI_TEST_EXPLORE_RIMPE_POPULAR"
	rimpeEntrepreneurEnv = "SRI_TEST_EXPLORE_RIMPE_ENTREPRENEUR"
)

func dec(s string) decimal.Decimal { return decimal.RequireFromString(s) }

// accCfg is what the documents need from the environment.
type accCfg struct {
	issuer        sri.Issuer
	est, point    string
	counterparty  string
	counterpartyT sri.IDType
}

// seqNumber prints a document number: 001-001-000000123.
func (c accCfg) seqNumber(seq int) string { return fmt.Sprintf("%s-%s-%09d", c.est, c.point, seq) }

func (c accCfg) header(seq int) sri.Header {
	return sri.Header{
		Environment: sri.EnvironmentTest, Establishment: c.est, EmissionPoint: c.point,
		Sequential: strconv.Itoa(seq), IssueDate: sri.Today(),
	}
}

func (c accCfg) party() sri.Party {
	return sri.Party{IDType: c.counterpartyT, ID: c.counterparty, Name: "CONTRAPARTE DE PRUEBA", Address: "Calle de prueba 1"}
}

func newAccCfg(ruc, name, address, est, point string, keeps bool, counterparty string) accCfg {
	if counterparty == "" {
		counterparty = ruc
	}
	t := sri.IDRUC
	if len(counterparty) == 10 {
		t = sri.IDCedula
	}
	return accCfg{
		issuer: sri.Issuer{RUC: ruc, BusinessName: name, TradeName: name, MainAddress: address,
			EstablishmentAddress: address, KeepsAccounting: keeps},
		est: est, point: point, counterparty: counterparty, counterpartyT: t,
	}
}

func pay(amount string) []sri.Payment {
	return []sri.Payment{{Method: "20", Amount: dec(amount)}}
}

func line(code, desc, price string, vat sri.VATCode) sri.Line {
	return sri.Line{Code: code, Description: desc, Quantity: dec("1"), UnitPrice: dec(price), VAT: vat}
}

// Document builders: pure, so the dry-run test below can check them without
// network or certificate.

func (c accCfg) invoiceRatesAndTip(seq int) (sri.Built, error) {
	return sri.InvoiceXML(sri.Invoice{
		Header: c.header(seq), Issuer: c.issuer, Buyer: c.party(),
		Lines: []sri.Line{
			line("A15", "Producto al 15", "100.00", sri.VAT15),
			line("A05", "Producto al 5", "50.00", sri.VAT5),
			line("A00", "Producto al 0", "20.00", sri.VAT0),
			line("ANO", "Producto no objeto", "10.00", sri.VATNotSubject),
			line("AEX", "Producto exento", "10.00", sri.VATExempt),
		},
		// subtotal 190.00 + VAT 15.00 + 2.50 + tip 5.00 (under 10 %)
		Tip:      dec("5.00"),
		Payments: pay("212.50"),
	})
}

func (c accCfg) invoiceForCredit(seq int) (sri.Built, error) {
	return sri.InvoiceXML(sri.Invoice{
		Header: c.header(seq), Issuer: c.issuer, Buyer: c.party(),
		Lines:    []sri.Line{line("B15", "Producto base de notas", "100.00", sri.VAT15)},
		Payments: pay("115.00"),
	})
}

func (c accCfg) creditNote(seq int, modified int, exact string) (sri.Built, error) {
	return sri.CreditNoteXML(sri.CreditNote{
		Header: c.header(seq), Issuer: c.issuer, Buyer: c.party(),
		ModifiedNumber: c.seqNumber(modified), ModifiedDate: sri.Today(),
		Reason:   "Devolucion parcial de prueba",
		Lines:    []sri.Line{line("B15", "Producto base de notas", "33.33", sri.VAT15)},
		ExactVAT: []sri.VATAmount{{Code: sri.VAT15, Amount: dec(exact)}},
	})
}

func (c accCfg) debitNote(seq int, modified int) (sri.Built, error) {
	return sri.DebitNoteXML(sri.DebitNote{
		Header: c.header(seq), Issuer: c.issuer, Buyer: c.party(),
		ModifiedNumber: c.seqNumber(modified), ModifiedDate: sri.Today(),
		Reasons:  []sri.DebitReason{{Reason: "Intereses de mora", Amount: dec("10.00")}},
		VAT:      []sri.VATBase{{Code: sri.VAT15, Base: dec("10.00")}},
		Payments: pay("11.50"),
	})
}

func (c accCfg) purchaseSettlement(seq int) (sri.Built, error) {
	return sri.PurchaseSettlementXML(sri.PurchaseSettlement{
		Header: c.header(seq), Issuer: c.issuer, Supplier: c.party(),
		Lines:    []sri.Line{line("L01", "Servicio comprado", "40.00", sri.VAT15)},
		Payments: pay("46.00"),
	})
}

func (c accCfg) deliveryGuide(seq int) (sri.Built, error) {
	today := sri.Today()
	return sri.DeliveryGuideXML(sri.DeliveryGuide{
		Header: c.header(seq), Issuer: c.issuer, Origin: "Bodega de prueba",
		Carrier: sri.Party{IDType: c.counterpartyT, ID: c.counterparty, Name: "TRANSPORTISTA DE PRUEBA"},
		Plate:   "PBA1234", TransportStart: today, TransportEnd: today.AddDate(0, 0, 1),
		Recipients: []sri.GuideRecipient{{
			ID: c.counterparty, Name: "DESTINATARIO DE PRUEBA", Address: "Calle de destino 2",
			Reason: "Venta", Items: []sri.GuideItem{{Code: "G01", Description: "Caja de prueba", Quantity: dec("2")}},
		}},
	})
}

func (c accCfg) withholdingTwoSupports(seq int) (sri.Built, error) {
	today := sri.Today()
	return sri.WithholdingXML(sri.Withholding{
		Header: c.header(seq), Issuer: c.issuer, Supplier: c.party(), FiscalPeriod: today,
		Supports: []sri.SupportDocument{
			{
				DocType: sri.DocInvoice, Number: c.seqNumber(101), IssueDate: today, SustentoCode: "01",
				Taxes: []sri.Tax{{Kind: sri.TaxVAT, Code: string(sri.VAT15), Base: dec("100.00"), Amount: dec("15.00")}},
				Total: dec("115.00"), Payments: pay("115.00"),
				Lines: []sri.WithholdingLine{
					{Tax: sri.WithholdingRenta, Code: "312", Base: dec("100.00"), Percentage: dec("2"), Amount: dec("2.00")},
					{Tax: sri.WithholdingIVA, Code: "9", Base: dec("15.00"), Percentage: dec("10"), Amount: dec("1.50")},
				},
			},
			{
				DocType: sri.DocInvoice, Number: c.seqNumber(102), IssueDate: today, SustentoCode: "01",
				Taxes: []sri.Tax{{Kind: sri.TaxVAT, Code: string(sri.VAT0), Base: dec("200.00"), Amount: dec("0.00")}},
				Total: dec("200.00"), Payments: pay("200.00"),
				Lines: []sri.WithholdingLine{
					{Tax: sri.WithholdingRenta, Code: "312", Base: dec("200.00"), Percentage: dec("2"), Amount: dec("4.00")},
				},
			},
		},
	})
}

// foreignWithholding is a withholding to a foreign-id (08) supplier; payment
// nil is the exploratory variant (no ForeignPayment).
func (c accCfg) foreignWithholding(seq int, payment *sri.ForeignPayment) (sri.Built, error) {
	today := sri.Today()
	return sri.WithholdingXML(sri.Withholding{
		Header: c.header(seq), Issuer: c.issuer, FiscalPeriod: today,
		Supplier:     sri.Party{IDType: sri.IDForeign, ID: "EXT0000001", Name: "PROVEEDOR EXTERIOR DE PRUEBA", Address: "Calle exterior 3"},
		SupplierKind: sri.SupplierCompany,
		Supports: []sri.SupportDocument{{
			DocType: sri.DocForeignVoucher, Number: c.seqNumber(201), IssueDate: today, SustentoCode: "02",
			Taxes: []sri.Tax{{Kind: sri.TaxVAT, Code: string(sri.VAT0), Base: dec("500.00"), Amount: dec("0.00")}},
			Total: dec("500.00"), Payments: pay("500.00"),
			Lines: []sri.WithholdingLine{
				{Tax: sri.WithholdingRenta, Code: "500", Base: dec("500.00"), Percentage: dec("25"), Amount: dec("125.00")},
			},
			ForeignPayment: payment,
		}},
	})
}

func foreignPayment() *sri.ForeignPayment {
	return &sri.ForeignPayment{Regime: sri.RegimeGeneral, Country: "110", SubjectToWithholding: true}
}

// Second-part builders (ICE, IRBPNR, export, reimbursements, tip, details).

// iceLines is the ICE and IRBPNR base case: 10 units at 2.00 with ICE 3054
// (10 on 20.00 is 2.00) and IRBPNR 5001 (0.02 on 10.00 is 0.20), plus a plain
// line of 10.00. Subtotal 30.00, VAT base 32.00, VAT 4.80, total 37.00.
func iceLines() []sri.Line {
	a := sri.Line{Code: "ICE1", Description: "Producto con ICE e IRBPNR", Quantity: dec("10"), UnitPrice: dec("2.00"), VAT: sri.VAT15,
		OtherTaxes: []sri.Tax{
			{Kind: sri.TaxICE, Code: "3054", Rate: dec("10"), Base: dec("20.00"), Amount: dec("2.00")},
			{Kind: sri.TaxIRBPNR, Code: sri.IRBPNRCode, Rate: dec("0.02"), Base: dec("10.00"), Amount: dec("0.20")},
		}}
	return []sri.Line{a, line("ICE2", "Producto sin ICE", "10.00", sri.VAT15)}
}

func (c accCfg) invoiceICE(seq int) (sri.Built, error) {
	return sri.InvoiceXML(sri.Invoice{
		Header: c.header(seq), Issuer: c.issuer, Buyer: c.party(),
		Lines: iceLines(), Payments: pay("37.00"),
	})
}

func (c accCfg) creditNoteICE(seq, modified int) (sri.Built, error) {
	return sri.CreditNoteXML(sri.CreditNote{
		Header: c.header(seq), Issuer: c.issuer, Buyer: c.party(),
		ModifiedNumber: c.seqNumber(modified), ModifiedDate: sri.Today(),
		Reason: "Devolucion total de prueba con ICE", Lines: iceLines(),
	})
}

func (c accCfg) debitNoteTwoRates(seq, modified int) (sri.Built, error) {
	return sri.DebitNoteXML(sri.DebitNote{
		Header: c.header(seq), Issuer: c.issuer, Buyer: c.party(),
		ModifiedNumber: c.seqNumber(modified), ModifiedDate: sri.Today(),
		Reasons: []sri.DebitReason{
			{Reason: "Intereses de mora", Amount: dec("50.00")},
			{Reason: "Gastos de cobranza", Amount: dec("20.00")},
		},
		VAT:      []sri.VATBase{{Code: sri.VAT15, Base: dec("50.00")}, {Code: sri.VAT0, Base: dec("20.00")}},
		Payments: pay("77.50"),
	})
}

func (c accCfg) debitNoteICE(seq, modified int) (sri.Built, error) {
	return sri.DebitNoteXML(sri.DebitNote{
		Header: c.header(seq), Issuer: c.issuer, Buyer: c.party(),
		ModifiedNumber: c.seqNumber(modified), ModifiedDate: sri.Today(),
		Reasons:    []sri.DebitReason{{Reason: "Ajuste de precio", Amount: dec("100.00")}},
		OtherTaxes: []sri.Tax{{Kind: sri.TaxICE, Code: "3054", Rate: dec("10"), Base: dec("100.00"), Amount: dec("10.00")}},
		VAT:        []sri.VATBase{{Code: sri.VAT15, Base: dec("110.00")}},
		Payments:   pay("126.50"),
	})
}

func (c accCfg) invoiceDetailsUnitGuide(seq int) (sri.Built, error) {
	l := line("D01", "Producto con detalles", "100.00", sri.VAT15)
	l.AuxCode, l.Unit = "AUX-01", "KG"
	l.Details = []sri.AdditionalField{{Name: "Marca", Value: "Generica"}, {Name: "Lote", Value: "L-2026-11"}}
	return sri.InvoiceXML(sri.Invoice{
		Header: c.header(seq), Issuer: c.issuer, Buyer: c.party(),
		Lines: []sri.Line{l}, Payments: pay("115.00"), DeliveryGuideNumber: "001-001-000000001",
	})
}

func (c accCfg) invoiceExport(seq int) (sri.Built, error) {
	return sri.InvoiceXML(sri.Invoice{
		Header: c.header(seq), Issuer: c.issuer,
		Buyer: sri.Party{IDType: sri.IDForeign, ID: "EXT12345", Name: "IMPORTADORA DE PRUEBA LLC", Address: "Calle exterior 4"},
		Lines: []sri.Line{{Code: "X01", Description: "Cacao en grano", Unit: "KG", Quantity: dec("100"), UnitPrice: dec("12.50"), VAT: sri.VAT0}},
		Export: &sri.Export{
			Incoterm: "FOB", TotalIncoterm: "FOB", IncotermPlace: "GUAYAQUIL", LoadingPort: "GUAYAQUIL", DestinationPort: "MIAMI",
			OriginCountry: "593", DestinationCountry: "110", AcquisitionCountry: "110",
			Freight: dec("100.00"), Insurance: dec("20.00"), Customs: dec("0"), OtherTransport: dec("5.00"),
		},
		Payments: pay("1375.00"),
	})
}

// reimbursedVoucher is the voucher of the ficha tecnica example (VAT 15 % on
// 100.00): it carries the counterparty RUC (or cedula) and a 10-digit
// authorization.
func (c accCfg) reimbursedVoucher() sri.Reimbursement {
	kind := sri.SupplierCompany
	if c.counterpartyT == sri.IDCedula {
		kind = sri.SupplierPerson
	}
	return sri.Reimbursement{
		SupplierIDType: c.counterpartyT, SupplierID: c.counterparty, SupplierKind: kind,
		Country: "593", DocType: sri.DocInvoice, Number: "001-002-000000045", IssueDate: sri.Today(),
		Authorization: "1111111111",
		Taxes:         []sri.Tax{{Kind: sri.TaxVAT, Code: string(sri.VAT15), Base: dec("100.00"), Amount: dec("15.00")}},
	}
}

func (c accCfg) invoiceReimbursement(seq int) (sri.Built, error) {
	return sri.InvoiceXML(sri.Invoice{
		Header: c.header(seq), Issuer: c.issuer, Buyer: c.party(),
		Lines:          []sri.Line{line("R01", "Reembolso de gastos", "115.00", sri.VATNotSubject)},
		Payments:       pay("115.00"),
		Reimbursements: []sri.Reimbursement{c.reimbursedVoucher()},
	})
}

func (c accCfg) settlementReimbursement(seq int) (sri.Built, error) {
	return sri.PurchaseSettlementXML(sri.PurchaseSettlement{
		Header: c.header(seq), Issuer: c.issuer, Supplier: c.party(),
		Lines:          []sri.Line{line("L02", "Servicio comprado", "40.00", sri.VAT15)},
		Payments:       pay("46.00"),
		Reimbursements: []sri.Reimbursement{c.reimbursedVoucher()},
	})
}

func (c accCfg) withholdingSupportICE(seq int) (sri.Built, error) {
	today := sri.Today()
	return sri.WithholdingXML(sri.Withholding{
		Header: c.header(seq), Issuer: c.issuer, Supplier: c.party(), FiscalPeriod: today,
		Supports: []sri.SupportDocument{{
			DocType: sri.DocInvoice, Number: c.seqNumber(301), IssueDate: today, SustentoCode: "01",
			Taxes: []sri.Tax{
				{Kind: sri.TaxVAT, Code: string(sri.VAT15), Base: dec("32.00"), Amount: dec("4.80")},
				{Kind: sri.TaxICE, Code: "3054", Rate: dec("10"), Base: dec("20.00"), Amount: dec("2.00")},
				{Kind: sri.TaxIRBPNR, Code: sri.IRBPNRCode, Rate: dec("0.02"), Base: dec("10.00"), Amount: dec("0.20")},
			},
			Total: dec("37.00"), Payments: pay("37.00"),
			Lines: []sri.WithholdingLine{
				{Tax: sri.WithholdingRenta, Code: "312", Base: dec("30.00"), Percentage: dec("2"), Amount: dec("0.60")},
				{Tax: sri.WithholdingIVA, Code: "9", Base: dec("4.80"), Percentage: dec("10"), Amount: dec("0.48")},
			},
		}},
	})
}

func (c accCfg) withholdingSupportTip(seq int) (sri.Built, error) {
	today := sri.Today()
	return sri.WithholdingXML(sri.Withholding{
		Header: c.header(seq), Issuer: c.issuer, Supplier: c.party(), FiscalPeriod: today,
		Supports: []sri.SupportDocument{{
			DocType: sri.DocInvoice, Number: c.seqNumber(302), IssueDate: today, SustentoCode: "01",
			Taxes: []sri.Tax{{Kind: sri.TaxVAT, Code: string(sri.VAT15), Base: dec("100.00"), Amount: dec("15.00")}},
			Tip:   dec("10.00"), Total: dec("125.00"), Payments: pay("125.00"),
			Lines: []sri.WithholdingLine{
				{Tax: sri.WithholdingRenta, Code: "312", Base: dec("100.00"), Percentage: dec("2"), Amount: dec("2.00")},
			},
		}},
	})
}

// invoiceRimpe is a plain invoice of an issuer in the given RIMPE regime.
func (c accCfg) invoiceRimpe(seq int, regime sri.RimpeRegime) (sri.Built, error) {
	issuer := c.issuer
	issuer.Rimpe = regime
	return sri.InvoiceXML(sri.Invoice{
		Header: c.header(seq), Issuer: issuer, Buyer: c.party(),
		Lines:    []sri.Line{line("RM1", "Producto de prueba RIMPE", "100.00", sri.VAT15)},
		Payments: pay("115.00"),
	})
}

// checkXSD validates the XML against a published schema with xmllint; without
// xmllint it only logs (the dry-run test must not depend on it locally).
func checkXSD(t *testing.T, schema string, xml []byte) {
	t.Helper()
	xmllint, err := exec.LookPath("xmllint")
	if err != nil {
		t.Logf("xmllint not installed: XSD check of %s skipped", schema)
		return
	}
	file := filepath.Join(t.TempDir(), "doc.xml")
	if err := os.WriteFile(file, xml, 0o600); err != nil {
		t.Fatalf("writing the temporary document: %v", err)
	}
	out, err := exec.Command(xmllint, "--noout", "--nonet", "--schema", filepath.Join("..", "testdata", "xsd", schema), file).CombinedOutput()
	if err != nil {
		t.Errorf("%s: XSD %s refuses the document: %s", t.Name(), schema, out)
	}
}

// TestSRIAcceptanceDocumentsValidate builds every document with a fictitious
// issuer: no network, no certificate. It catches a broken fixture before the
// real run.
func TestSRIAcceptanceDocumentsValidate(t *testing.T) {
	c := newAccCfg("1790000002001", "EMISOR DE PRUEBA", "Calle de prueba 1", "001", "001", false, "")
	builds := map[string]func() (sri.Built, error){
		"invoice_rates_and_tip": func() (sri.Built, error) { return c.invoiceRatesAndTip(1) },
		"invoice_for_credit":    func() (sri.Built, error) { return c.invoiceForCredit(2) },
		"credit_note_plus":      func() (sri.Built, error) { return c.creditNote(1, 2, "5.01") },
		"credit_note_minus":     func() (sri.Built, error) { return c.creditNote(2, 2, "4.99") },
		"debit_note":            func() (sri.Built, error) { return c.debitNote(1, 2) },
		"purchase_settlement":   func() (sri.Built, error) { return c.purchaseSettlement(1) },
		"delivery_guide":        func() (sri.Built, error) { return c.deliveryGuide(1) },
		"withholding_two":       func() (sri.Built, error) { return c.withholdingTwoSupports(1) },
		"withholding_foreign":   func() (sri.Built, error) { return c.foreignWithholding(2, foreignPayment()) },
		"withholding_explore":   func() (sri.Built, error) { return c.foreignWithholding(3, nil) },
	}
	for name, build := range builds {
		b, err := build()
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if !sri.ValidAccessKey(b.AccessKey) {
			t.Errorf("%s: invalid access key", name)
		}
	}

	// Second part: each builder runs Validate inside the XML function and the
	// XML is checked against its published XSD (the negocio popular legend is
	// the exception: its XSD refuses it, see the exploratory subtest).
	const (
		invoiceXSD     = "factura_V1.1.0.xsd"
		creditNoteXSD  = "NotaCredito_V1.1.0.xsd"
		debitNoteXSD   = "NotaDebito_V1.0.0.xsd"
		settlementXSD  = "LiquidacionCompra_V1.1.0.xsd"
		withholdingXSD = "ComprobanteRetencion_V2.0.0.xsd"
	)
	second := []struct {
		name   string
		schema string // "" for no XSD check
		build  func() (sri.Built, error)
	}{
		{"invoice_ice_irbpnr", invoiceXSD, func() (sri.Built, error) { return c.invoiceICE(10) }},
		{"credit_note_ice", creditNoteXSD, func() (sri.Built, error) { return c.creditNoteICE(10, 10) }},
		{"debit_note_two_rates", debitNoteXSD, func() (sri.Built, error) { return c.debitNoteTwoRates(10, 2) }},
		{"debit_note_ice", debitNoteXSD, func() (sri.Built, error) { return c.debitNoteICE(11, 10) }},
		{"invoice_details_unit_guide", invoiceXSD, func() (sri.Built, error) { return c.invoiceDetailsUnitGuide(11) }},
		{"invoice_export", invoiceXSD, func() (sri.Built, error) { return c.invoiceExport(12) }},
		{"invoice_reimbursement", invoiceXSD, func() (sri.Built, error) { return c.invoiceReimbursement(13) }},
		{"settlement_reimbursement", settlementXSD, func() (sri.Built, error) { return c.settlementReimbursement(10) }},
		{"withholding_support_ice", withholdingXSD, func() (sri.Built, error) { return c.withholdingSupportICE(10) }},
		{"withholding_support_tip", withholdingXSD, func() (sri.Built, error) { return c.withholdingSupportTip(11) }},
		{"exploratory_rimpe_popular_legend", "", func() (sri.Built, error) { return c.invoiceRimpe(14, sri.RimpePopularBusiness) }},
		{"exploratory_rimpe_entrepreneur_legend", invoiceXSD, func() (sri.Built, error) { return c.invoiceRimpe(15, sri.RimpeEntrepreneur) }},
	}
	for _, tc := range second {
		t.Run(tc.name, func(t *testing.T) {
			b, err := tc.build()
			if err != nil {
				t.Fatalf("building: %v", err)
			}
			if !sri.ValidAccessKey(b.AccessKey) {
				t.Error("invalid access key")
			}
			if tc.schema != "" {
				checkXSD(t, tc.schema, b.XML)
			}
		})
	}
	// 33.33 at 15 % is 5.00 (4.9995): the +1 and -1 cent notes are one cent
	// away, and SettleCreditVAT settles the second note after the first.
	if v, ok := sri.SettleCreditVAT(sri.VAT15, dec("33.33"), dec("5.01"), dec("33.33")); !ok || !v.Equal(dec("4.99")) {
		t.Errorf("SettleCreditVAT = %s, %v; want 4.99, true", v, ok)
	}
}

// requireTestOnly refuses to run against anything but the SRI test
// environment: nothing is sent before it passes.
func requireTestOnly(t *testing.T, c *Client) {
	t.Helper()
	if e := strings.ToLower(strings.TrimSpace(os.Getenv("SRI_TEST_ENVIRONMENT"))); e != "" && e != "1" && e != "test" && e != "pruebas" {
		t.Fatal("refusing to run: SRI_TEST_ENVIRONMENT does not say the test environment")
	}
	for _, u := range []string{c.urls.ReceptionTest, c.urls.AuthorizationTest} {
		parsed, err := url.Parse(u)
		if err != nil || parsed.Hostname() != "celcer.sri.gob.ec" {
			t.Fatal("refusing to run: a client URL is not the SRI test environment")
		}
	}
}

func formatMessages(ms []sri.Message) string {
	var parts []string
	for _, m := range ms {
		s := fmt.Sprintf("[%s] %s", m.Identifier, m.Text)
		if m.AdditionalInfo != "" {
			s += " (" + m.AdditionalInfo + ")"
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, "; ")
}

// outcome is the result of one document sent to the SRI.
type outcome struct {
	accessKey  string
	status     string
	messages   string
	authorized bool
}

// submit signs, sends and polls one document. A network failure skips the
// subtest (soap.Retryable); any other error fails it. The result is returned, not
// asserted, so the caller decides (the exploratory case never fails).
func submit(t *testing.T, client *Client, p12 []byte, password string, doc sri.DocType, number string, b sri.Built) outcome {
	t.Helper()
	parts, err := sri.ParseAccessKey(b.AccessKey)
	if err != nil || parts.Environment != sri.EnvironmentTest {
		t.Fatalf("refusing to send: the access key is not of the test environment")
	}
	signed, err := sign.Sign(doc, b.XML, p12, password)
	if err != nil {
		t.Fatalf("signing failed: %v", err) // Spanish message, never echoes the key
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	t.Logf("sending doc %s number %s access key %s", doc, number, b.AccessKey)
	rec, err := client.Send(ctx, sri.EnvironmentTest, signed)
	if err != nil {
		if Retryable(err) {
			t.Skipf("SRI unavailable on reception (%v): %v", kindOf(err), err)
		}
		t.Fatalf("reception failed (%v): %v", kindOf(err), err)
	}
	t.Logf("reception: %s %s", rec.Status, formatMessages(rec.Messages))
	if rec.Status != sri.ReceptionReceived {
		return outcome{accessKey: b.AccessKey, status: string(rec.Status), messages: formatMessages(rec.Messages)}
	}
	var auth *sri.Authorization
	for i := 0; i < pollAttempts; i++ {
		time.Sleep(pollWait)
		auth, err = client.Authorize(ctx, sri.EnvironmentTest, b.AccessKey)
		if err != nil {
			if Retryable(err) {
				t.Skipf("SRI unavailable on authorization (%v): %v", kindOf(err), err)
			}
			t.Fatalf("authorization failed (%v): %v", kindOf(err), err)
		}
		if auth.Status == sri.StatusAuthorized || auth.Status == sri.StatusNotAuthorized {
			break
		}
	}
	out := outcome{accessKey: b.AccessKey, status: string(auth.Status), messages: formatMessages(auth.Messages),
		authorized: auth.Status == sri.StatusAuthorized}
	t.Logf("authorization: %q number %s %s", auth.Status, auth.Number, out.messages)
	return out
}

func kindOf(err error) string {
	if e, ok := err.(*Error); ok {
		return e.Kind.String()
	}
	return "unclassified"
}

// expectAuthorized fails the subtest with the SRI identifiers unless the
// document was authorized.
func (o outcome) expectAuthorized(t *testing.T) {
	t.Helper()
	t.Logf("RESULT %s: authorized=%v state %q access key %s messages: %s", t.Name(), o.authorized, o.status, o.accessKey, o.messages)
	if !o.authorized {
		t.Errorf("not authorized: access key %s state %q messages: %s", o.accessKey, o.status, o.messages)
	}
}

func TestSRIAcceptance(t *testing.T) {
	p12Path := os.Getenv("SRI_TEST_P12_PATH")
	if p12Path == "" {
		t.Skip("SRI_TEST_P12_PATH is not set")
	}
	password := os.Getenv("SRI_TEST_P12_PASSWORD")
	p12, err := os.ReadFile(p12Path)
	if err != nil {
		t.Fatal("cannot read the certificate file named by SRI_TEST_P12_PATH")
	}
	env := func(name, def string) string {
		if v := strings.TrimSpace(os.Getenv(name)); v != "" {
			return v
		}
		return def
	}
	ruc := env("SRI_TEST_RUC", "")
	if ruc == "" || os.Getenv("SRI_TEST_BUSINESS_NAME") == "" || os.Getenv("SRI_TEST_MAIN_ADDRESS") == "" {
		t.Fatal("SRI_TEST_RUC, SRI_TEST_BUSINESS_NAME and SRI_TEST_MAIN_ADDRESS are required")
	}
	c := newAccCfg(ruc, os.Getenv("SRI_TEST_BUSINESS_NAME"), os.Getenv("SRI_TEST_MAIN_ADDRESS"),
		env("SRI_TEST_ESTABLISHMENT", "001"), env("SRI_TEST_POINT", "001"),
		env("SRI_TEST_KEEPS_ACCOUNTING", "false") == "true", env("SRI_TEST_COUNTERPARTY_ID", ""))

	client := New()
	requireTestOnly(t, client)

	// next returns the next sequential of a document type, or skips the
	// subtest when SRI_TEST_LAST_<type> is missing (a made-up number would
	// collide with a registered one).
	used := map[sri.DocType]int{}
	next := func(t *testing.T, doc sri.DocType) int {
		t.Helper()
		name := "SRI_TEST_LAST_" + string(doc)
		last, err := strconv.Atoi(strings.TrimSpace(os.Getenv(name)))
		if err != nil || last < 0 {
			t.Skipf("%s is not set to a number", name)
		}
		used[doc]++
		seq := last + used[doc]
		t.Logf("sequential used: doc %s -> %d (%s)", doc, seq, c.seqNumber(seq))
		return seq
	}
	run := func(t *testing.T, doc sri.DocType, seq int, b sri.Built, err error) outcome {
		t.Helper()
		if err != nil {
			t.Fatalf("building the document: %v", err)
		}
		return submit(t, client, p12, password, doc, c.seqNumber(seq), b)
	}

	// The invoice of case 2 is the base of the notes; they skip if it is not
	// authorized (a rejection of the base would say nothing about them).
	baseInvoice := 0

	t.Run("invoice_rates_and_tip", func(t *testing.T) {
		seq := next(t, sri.DocInvoice)
		b, err := c.invoiceRatesAndTip(seq)
		run(t, sri.DocInvoice, seq, b, err).expectAuthorized(t)
	})
	t.Run("invoice_for_credit", func(t *testing.T) {
		seq := next(t, sri.DocInvoice)
		b, err := c.invoiceForCredit(seq)
		o := run(t, sri.DocInvoice, seq, b, err)
		o.expectAuthorized(t)
		if o.authorized {
			baseInvoice = seq
		}
	})
	needBase := func(t *testing.T) {
		t.Helper()
		if baseInvoice == 0 {
			t.Skip("the base invoice (invoice_for_credit) was not authorized")
		}
	}
	t.Run("credit_note_exact_vat_plus_one_cent", func(t *testing.T) {
		needBase(t)
		seq := next(t, sri.DocCreditNote)
		b, err := c.creditNote(seq, baseInvoice, "5.01")
		run(t, sri.DocCreditNote, seq, b, err).expectAuthorized(t) // SRI error 52 would show here
	})
	t.Run("credit_note_exact_vat_minus_one_cent", func(t *testing.T) {
		needBase(t)
		seq := next(t, sri.DocCreditNote)
		b, err := c.creditNote(seq, baseInvoice, "4.99")
		run(t, sri.DocCreditNote, seq, b, err).expectAuthorized(t)
	})
	t.Run("debit_note", func(t *testing.T) {
		needBase(t)
		seq := next(t, sri.DocDebitNote)
		b, err := c.debitNote(seq, baseInvoice)
		run(t, sri.DocDebitNote, seq, b, err).expectAuthorized(t)
	})
	t.Run("purchase_settlement", func(t *testing.T) {
		seq := next(t, sri.DocPurchaseSettlement)
		b, err := c.purchaseSettlement(seq)
		run(t, sri.DocPurchaseSettlement, seq, b, err).expectAuthorized(t)
	})
	t.Run("delivery_guide", func(t *testing.T) {
		seq := next(t, sri.DocDeliveryGuide)
		b, err := c.deliveryGuide(seq)
		run(t, sri.DocDeliveryGuide, seq, b, err).expectAuthorized(t)
	})
	t.Run("withholding_two_supports", func(t *testing.T) {
		seq := next(t, sri.DocWithholding)
		b, err := c.withholdingTwoSupports(seq)
		run(t, sri.DocWithholding, seq, b, err).expectAuthorized(t)
	})
	t.Run("withholding_foreign_payment", func(t *testing.T) {
		seq := next(t, sri.DocWithholding)
		b, err := c.foreignWithholding(seq, foreignPayment())
		run(t, sri.DocWithholding, seq, b, err).expectAuthorized(t)
	})
	t.Run("exploratory_withholding_foreign_without_payment", func(t *testing.T) {
		if os.Getenv(exploratoryEnv) != "true" {
			t.Skipf("exploratory case off: set %s=true", exploratoryEnv)
		}
		seq := next(t, sri.DocWithholding)
		b, err := c.foreignWithholding(seq, nil)
		o := run(t, sri.DocWithholding, seq, b, err)
		// Never fails: it only tells whether the SRI accepts an 08 supplier
		// without ForeignPayment (pagoLocExt 01).
		t.Logf("EXPLORATORY, not an acceptance criterion: 08 supplier WITHOUT ForeignPayment -> authorized=%v state %q access key %s messages: %s",
			o.authorized, o.status, o.accessKey, o.messages)
	})

	// Second part. Each subtest takes its own sequentials and reports its own
	// result, so one rejection hides none of the others. The ICE cases may be
	// refused by a business rule (the test issuer is not an ICE taxpayer): the
	// full SRI message is logged to tell that from an arithmetic rejection.
	baseICE := 0
	needICE := func(t *testing.T) {
		t.Helper()
		if baseICE == 0 {
			t.Skip("the base invoice (invoice_ice_irbpnr) was not authorized")
		}
	}
	t.Run("invoice_ice_irbpnr", func(t *testing.T) {
		seq := next(t, sri.DocInvoice)
		b, err := c.invoiceICE(seq)
		o := run(t, sri.DocInvoice, seq, b, err)
		o.expectAuthorized(t)
		if o.authorized {
			baseICE = seq
		}
	})
	t.Run("credit_note_ice", func(t *testing.T) {
		needICE(t)
		seq := next(t, sri.DocCreditNote)
		b, err := c.creditNoteICE(seq, baseICE)
		run(t, sri.DocCreditNote, seq, b, err).expectAuthorized(t)
	})
	t.Run("debit_note_two_rates", func(t *testing.T) {
		needBase(t)
		seq := next(t, sri.DocDebitNote)
		b, err := c.debitNoteTwoRates(seq, baseInvoice)
		run(t, sri.DocDebitNote, seq, b, err).expectAuthorized(t)
	})
	t.Run("debit_note_ice", func(t *testing.T) {
		needICE(t)
		seq := next(t, sri.DocDebitNote)
		b, err := c.debitNoteICE(seq, baseICE)
		run(t, sri.DocDebitNote, seq, b, err).expectAuthorized(t)
	})
	t.Run("invoice_details_unit_guide", func(t *testing.T) {
		seq := next(t, sri.DocInvoice)
		b, err := c.invoiceDetailsUnitGuide(seq)
		run(t, sri.DocInvoice, seq, b, err).expectAuthorized(t)
	})
	t.Run("invoice_export", func(t *testing.T) {
		seq := next(t, sri.DocInvoice)
		b, err := c.invoiceExport(seq)
		run(t, sri.DocInvoice, seq, b, err).expectAuthorized(t)
	})
	t.Run("invoice_reimbursement", func(t *testing.T) {
		seq := next(t, sri.DocInvoice)
		b, err := c.invoiceReimbursement(seq)
		run(t, sri.DocInvoice, seq, b, err).expectAuthorized(t)
	})
	t.Run("settlement_reimbursement", func(t *testing.T) {
		seq := next(t, sri.DocPurchaseSettlement)
		b, err := c.settlementReimbursement(seq)
		run(t, sri.DocPurchaseSettlement, seq, b, err).expectAuthorized(t)
	})
	t.Run("withholding_support_ice", func(t *testing.T) {
		seq := next(t, sri.DocWithholding)
		b, err := c.withholdingSupportICE(seq)
		run(t, sri.DocWithholding, seq, b, err).expectAuthorized(t)
	})
	t.Run("withholding_support_tip", func(t *testing.T) {
		seq := next(t, sri.DocWithholding)
		b, err := c.withholdingSupportTip(seq)
		run(t, sri.DocWithholding, seq, b, err).expectAuthorized(t)
	})
	// RIMPE legends: exploratory, off by default, never fail. The published
	// XSDs refuse the negocio popular legend, so a structural rejection is the
	// expected, informative answer. The issuer of the run is not necessarily a
	// RIMPE taxpayer either: read the full message before drawing conclusions.
	rimpeCase := func(name, envName string, regime sri.RimpeRegime) {
		t.Run(name, func(t *testing.T) {
			if os.Getenv(envName) != "true" {
				t.Skipf("exploratory case off: set %s=true", envName)
			}
			seq := next(t, sri.DocInvoice)
			b, err := c.invoiceRimpe(seq, regime)
			o := run(t, sri.DocInvoice, seq, b, err)
			t.Logf("EXPLORATORY, not an acceptance criterion: RIMPE %q -> authorized=%v state %q access key %s messages: %s",
				regime, o.authorized, o.status, o.accessKey, o.messages)
		})
	}
	rimpeCase("exploratory_rimpe_popular_legend", rimpePopularEnv, sri.RimpePopularBusiness)
	rimpeCase("exploratory_rimpe_entrepreneur_legend", rimpeEntrepreneurEnv, sri.RimpeEntrepreneur)
}

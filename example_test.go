package sri_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/nelsonmarro/go_ec_sri"
	"github.com/nelsonmarro/go_ec_sri/ride"
	"github.com/nelsonmarro/go_ec_sri/sign"
	"github.com/nelsonmarro/go_ec_sri/soap"
	"github.com/shopspring/decimal"
)

var exampleDate = time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC)

func exampleInvoice() sri.Invoice {
	return sri.Invoice{
		Header: sri.Header{
			Environment:   sri.EnvironmentTest,
			Establishment: "001",
			EmissionPoint: "001",
			Sequential:    "123",
			IssueDate:     exampleDate,
			// Fixed key so the example is deterministic; leave it empty to
			// have the library generate one.
			AccessKey: "2611202601179000000200110010010000001230000000112",
		},
		Issuer: sri.Issuer{
			RUC:             "1790000002001",
			BusinessName:    "EMPRESA DE PRUEBA S.A.",
			MainAddress:     "Av. Ficticia 123 y Calle Falsa",
			KeepsAccounting: true,
		},
		Buyer: sri.Party{
			IDType: sri.IDCedula,
			ID:     "1700000001",
			Name:   "JUAN PEREZ",
			Email:  "comprador@example.com",
			Phone:  "0999999999",
		},
		Lines: []sri.Line{{
			Code:        "SERV01",
			Description: "Servicio de consultoría",
			Quantity:    decimal.RequireFromString("2"),
			UnitPrice:   decimal.RequireFromString("10.00"),
			VAT:         sri.VAT15,
		}},
		Payments: []sri.Payment{{Method: "20", Amount: decimal.RequireFromString("23.00")}},
		// The buyer's email and phone are not printed automatically:
		// add them as additional fields.
		Additional: []sri.AdditionalField{
			{Name: "Email", Value: "comprador@example.com"},
			{Name: "Teléfono", Value: "0999999999"},
		},
	}
}

func ExampleGenerateAccessKey() {
	// The last argument is the source of the 8-digit numeric code:
	// crypto/rand.Reader in production, a fixed reader in tests.
	key, err := sri.GenerateAccessKey(exampleDate, sri.DocInvoice, "1790000002001",
		sri.EnvironmentTest, "001", "001", "000000123", bytes.NewReader([]byte{0, 0, 0, 1}))
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(key, sri.ValidAccessKey(key))
	// Output:
	// 2611202601179000000200110010010000001230000000112 true
}

func ExampleInvoiceXML() {
	built, err := sri.InvoiceXML(exampleInvoice())
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(built.AccessKey)
	fmt.Println(strings.Contains(string(built.XML), "<importeTotal>23.00</importeTotal>"))
	// Output:
	// 2611202601179000000200110010010000001230000000112
	// true
}

func ExampleInvoice_Validate() {
	inv := exampleInvoice()
	inv.Lines = nil

	err := inv.Validate()

	var verrs sri.ValidationErrors
	if errors.As(err, &verrs) {
		for _, e := range verrs {
			fmt.Printf("%s | %s | %s\n", e.Field, e.Code, e.Message)
		}
	}
	// Output:
	// lines | lines_required | El comprobante no tiene ítems.
	// payments | payments_total_mismatch | Los pagos no suman el total del comprobante.
}

func ExampleExplainFor() {
	e := sri.ExplainFor(sri.DocInvoice, sri.Message{
		Identifier: "45",
		Text:       "ERROR SECUENCIAL REGISTRADO",
		Type:       sri.MessageError,
	})
	fmt.Println(e.Code, e.FixIn)
	fmt.Println(e.Title)
	// Output:
	// 45 emission_point
	// Ese número de comprobante ya fue usado
}

func ExampleParseInvoice() {
	built, _ := sri.InvoiceXML(exampleInvoice())
	parsed, err := sri.ParseInvoice(built.XML)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(parsed.Invoice.Buyer.Name, parsed.Totals.Total, parsed.Authorization == nil)
	// Output:
	// JUAN PEREZ 23 true
}

func ExampleDebitNoteXML() {
	inv := exampleInvoice()
	note := sri.DebitNote{
		Header: sri.Header{
			Environment: sri.EnvironmentTest, Establishment: "001", EmissionPoint: "001",
			Sequential: "9", IssueDate: exampleDate,
		},
		Issuer:         inv.Issuer,
		Buyer:          inv.Buyer,
		ModifiedNumber: "001-001-000000123", // the invoice it charges
		ModifiedDate:   exampleDate,
		Reasons: []sri.DebitReason{
			{Reason: "Intereses por mora", Amount: decimal.RequireFromString("50.00")},
			{Reason: "Gastos de cobranza", Amount: decimal.RequireFromString("20.00")},
		},
		// The VAT breakdown belongs to the document, not to a reason: one entry
		// per rate, and the bases must add up to the reasons (plus any ICE).
		VAT: []sri.VATBase{
			{Code: sri.VAT15, Base: decimal.RequireFromString("50.00")},
			{Code: sri.VAT0, Base: decimal.RequireFromString("20.00")},
		},
		Payments: []sri.Payment{{Method: "20", Amount: decimal.RequireFromString("77.50")}},
	}
	built, err := sri.DebitNoteXML(note)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(note.Totals().Total.StringFixed(2), strings.Contains(string(built.XML), "<notaDebito"))
	// Output:
	// 77.50 true
}

// ICE and IRBPNR are given by the caller (kind, code, rate, base and value);
// the ICE joins the VAT base, the IRBPNR does not.
func ExampleInvoiceXML_ice() {
	inv := exampleInvoice()
	inv.Lines = []sri.Line{{
		Code: "BEB01", Description: "Bebida alcohólica",
		Quantity: decimal.RequireFromString("10"), UnitPrice: decimal.RequireFromString("2.00"),
		VAT: sri.VAT15,
		OtherTaxes: []sri.Tax{
			{Kind: sri.TaxICE, Code: "3054", Rate: decimal.RequireFromString("10"),
				Base: decimal.RequireFromString("20.00"), Amount: decimal.RequireFromString("2.00")},
			{Kind: sri.TaxIRBPNR, Code: sri.IRBPNRCode, Rate: decimal.RequireFromString("0.02"),
				Base: decimal.RequireFromString("10.00"), Amount: decimal.RequireFromString("0.20")},
		},
	}, {
		Code: "SERV01", Description: "Servicio de consultoría",
		Quantity: decimal.RequireFromString("1"), UnitPrice: decimal.RequireFromString("10.00"),
		VAT: sri.VAT15,
	}}
	inv.Payments = []sri.Payment{{Method: "20", Amount: decimal.RequireFromString("37.00")}}
	if _, err := sri.InvoiceXML(inv); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(inv.Totals().Total.StringFixed(2))
	// Output:
	// 37.00
}

// An export invoice: the buyer has a foreign identification and the charges
// (freight, insurance, customs, other) enter the total.
func ExampleInvoiceXML_export() {
	inv := exampleInvoice()
	inv.Buyer = sri.Party{IDType: sri.IDForeign, ID: "EXT12345", Name: "IMPORTADORA DE PRUEBA LLC"}
	inv.Lines = []sri.Line{{
		Code: "CACAO", Description: "Cacao en grano", Unit: "KG",
		Quantity: decimal.RequireFromString("100"), UnitPrice: decimal.RequireFromString("12.50"),
		VAT: sri.VAT0,
	}}
	inv.Export = &sri.Export{
		Incoterm: "FOB", TotalIncoterm: "FOB", IncotermPlace: "GUAYAQUIL",
		LoadingPort: "GUAYAQUIL", DestinationPort: "MIAMI",
		OriginCountry: "593", DestinationCountry: "110", AcquisitionCountry: "110",
		Freight: decimal.RequireFromString("100.00"), Insurance: decimal.RequireFromString("20.00"),
		OtherTransport: decimal.RequireFromString("5.00"),
	}
	inv.Payments = []sri.Payment{{Method: "20", Amount: decimal.RequireFromString("1375.00")}}
	if _, err := sri.InvoiceXML(inv); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(inv.Totals().Total.StringFixed(2))
	// Output:
	// 1375.00
}

// A reimbursement voucher (comprobante de reembolso) inside an invoice. The
// supplier's payment country is required; the document total is not tied to
// the vouchers.
func ExampleReimbursementTotals() {
	vouchers := []sri.Reimbursement{{
		SupplierIDType: sri.IDRUC, SupplierID: "1790000000001", SupplierKind: sri.SupplierCompany,
		Country: "593", DocType: sri.DocInvoice, Number: "001-002-000000045",
		IssueDate: exampleDate, Authorization: "1111111111",
		Taxes: []sri.Tax{{
			Kind: sri.TaxVAT, Code: string(sri.VAT15),
			Base: decimal.RequireFromString("100.00"), Amount: decimal.RequireFromString("15.00"),
		}},
	}}
	inv := exampleInvoice()
	inv.Lines = []sri.Line{{
		Code: "R-001", Description: "Reembolso de gastos",
		Quantity: decimal.RequireFromString("1"), UnitPrice: decimal.RequireFromString("115.00"),
		VAT: sri.VATNotSubject,
	}}
	inv.Payments = []sri.Payment{{Method: "20", Amount: decimal.RequireFromString("115.00")}}
	inv.Reimbursements = vouchers
	if _, err := sri.InvoiceXML(inv); err != nil {
		fmt.Println(err)
		return
	}
	base, tax := sri.ReimbursementTotals(vouchers)
	fmt.Println(base.StringFixed(2), tax.StringFixed(2))
	// Output:
	// 100.00 15.00
}

func ExampleCountries() {
	fmt.Println(sri.Countries()["593"], sri.ValidCountry("593"), sri.ValidCountry("000"))
	// Output:
	// ECUADOR true false
}

// A read document lists what the library does not model in Unmodeled. The
// rule for callers: if !Reproducible(), do not issue the parsed value again.
func ExampleParsedInvoice_Reproducible() {
	built, _ := sri.InvoiceXML(exampleInvoice())
	parsed, err := sri.ParseInvoice(built.XML)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(parsed.Reproducible(), parsed.Unmodeled)

	// An element of the schema the library does not model (here a subsidy).
	withSubsidy := strings.Replace(string(built.XML), "<totalDescuento>",
		"<totalSubsidio>1.00</totalSubsidio><totalDescuento>", 1)
	parsed, err = sri.ParseInvoice([]byte(withSubsidy))
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(parsed.Reproducible(), parsed.Unmodeled)
	// Output:
	// true []
	// false [infoFactura/totalSubsidio]
}

func ExamplePurchaseSettlementXML() {
	inv := exampleInvoice()
	settlement := sri.PurchaseSettlement{
		Header: sri.Header{
			Environment: sri.EnvironmentTest, Establishment: "001", EmissionPoint: "001",
			Sequential: "5", IssueDate: exampleDate,
		},
		Issuer:   inv.Issuer,
		Supplier: sri.Party{IDType: sri.IDCedula, ID: "1700000001", Name: "MARIA LOPEZ"},
		Lines: []sri.Line{{
			Code: "COMP01", Description: "Servicio de limpieza",
			Quantity: decimal.RequireFromString("1"), UnitPrice: decimal.RequireFromString("40.00"),
			VAT: sri.VAT0,
		}},
		Payments: []sri.Payment{{Method: "01", Amount: decimal.RequireFromString("40.00")}},
	}
	built, err := sri.PurchaseSettlementXML(settlement)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(settlement.Totals().Total, strings.Contains(string(built.XML), "<liquidacionCompra"))
	// Output:
	// 40 true
}

func ExampleDeliveryGuideXML() {
	inv := exampleInvoice()
	guide := sri.DeliveryGuide{
		// The guide has no issue date of its own: Header.IssueDate only goes
		// into the access key.
		Header: sri.Header{
			Environment: sri.EnvironmentTest, Establishment: "001", EmissionPoint: "001",
			Sequential: "3", IssueDate: exampleDate,
		},
		Issuer:         inv.Issuer,
		Origin:         "Av. Ficticia 123 y Calle Falsa",
		Carrier:        sri.Party{IDType: sri.IDCedula, ID: "1700000001", Name: "TRANSPORTES DE PRUEBA"},
		Plate:          "ABC1234",
		TransportStart: exampleDate,
		TransportEnd:   exampleDate.AddDate(0, 0, 1),
		Recipients: []sri.GuideRecipient{{
			ID: "1700000001", Name: "JUAN PEREZ", Address: "Calle Falsa 456",
			Reason: "Venta",
			Items: []sri.GuideItem{{
				Code: "SERV01", Description: "Caja de repuestos",
				Quantity: decimal.RequireFromString("2"),
			}},
		}},
	}
	built, err := sri.DeliveryGuideXML(guide)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(strings.Contains(string(built.XML), "<guiaRemision"), strings.Contains(string(built.XML), "<fechaEmision>"))
	// Output:
	// true false
}

func ExampleWithholdingXML() {
	inv := exampleInvoice()
	w := sri.Withholding{
		Header: sri.Header{
			Environment: sri.EnvironmentTest, Establishment: "001", EmissionPoint: "001",
			Sequential: "7", IssueDate: exampleDate,
		},
		Issuer:       inv.Issuer,
		Supplier:     sri.Party{IDType: sri.IDRUC, ID: "1790000000001", Name: "PROVEEDOR DE PRUEBA S.A."},
		FiscalPeriod: exampleDate,
		// One support document per supplier invoice withheld; each carries its
		// own taxes, payments and withholdings.
		Supports: []sri.SupportDocument{{
			DocType: sri.DocInvoice, Number: "001-001-000000050", IssueDate: exampleDate,
			SustentoCode: "01",
			Taxes: []sri.Tax{{
				Kind: sri.TaxVAT, Code: string(sri.VAT15),
				Base: decimal.RequireFromString("100.00"), Amount: decimal.RequireFromString("15.00"),
			}},
			Total:    decimal.RequireFromString("115.00"),
			Payments: []sri.Payment{{Method: "20", Amount: decimal.RequireFromString("115.00")}},
			Lines: []sri.WithholdingLine{{
				Tax: sri.WithholdingRenta, Code: "312",
				Base: decimal.RequireFromString("100.00"), Percentage: decimal.RequireFromString("1.75"),
				Amount: decimal.RequireFromString("1.75"),
			}},
		}},
	}
	built, err := sri.WithholdingXML(w)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(strings.Contains(string(built.XML), "<comprobanteRetencion"))
	// Output:
	// true
}

func ExampleSettleCreditVAT() {
	// The invoice's 15 % base is 100.00 with VAT 15.00. A first note credited
	// 33.33 (VAT 5.00); a second one credits another 33.33. Settling to the
	// cent makes the notes add up to the invoice's VAT.
	vat, ok := sri.SettleCreditVAT(sri.VAT15,
		decimal.RequireFromString("33.33"), decimal.RequireFromString("5.00"),
		decimal.RequireFromString("33.33"))
	// Pass it on the note: sri.CreditNote{ExactVAT: []sri.VATAmount{{Code: sri.VAT15, Amount: vat}}}
	fmt.Println(vat, ok)
	// Output:
	// 5 true
}

func ExampleRUCCheckDigit() {
	// The check digit is advisory: the SRI has issued valid RUCs that fail it,
	// so a false result warns and never rejects (ValidRUC is the gate).
	kind, ok := sri.RUCCheckDigit("1790000002001")
	fmt.Println(sri.ValidRUC("1790000002001"), kind, ok)
	// Output:
	// true private false
}

func ExampleTruncateText() {
	// The library never cuts a text: above the limit it is a text_too_long
	// error. Callers that prefer to cut do it explicitly.
	fmt.Println(sri.TruncateText("  Servicio   de consultoría ", 12))
	fmt.Println(sri.MaxTextLen)
	// Output:
	// Servicio de
	// 300
}

func ExampleVATRates() {
	for _, r := range sri.VATRates() {
		fmt.Printf("%s %s\n", r.Code, r.Name)
	}
	// Output:
	// 0 0 %
	// 2 12 %
	// 3 14 %
	// 4 15 %
	// 5 5 %
	// 6 No objeto de impuesto
	// 7 Exento de IVA
	// 8 IVA diferenciado
	// 10 13 %
}

func ExampleReissuePlan() {
	plan := sri.ReissuePlan([]sri.Message{{Identifier: "45", Type: sri.MessageError}})
	fmt.Println(plan.NewSequential, plan.NewKey)
	// Output:
	// true true
}

// Emit a document end to end: build, sign, send, authorize and draw the RIDE.
// It uses the network and a certificate, so it is compiled but not run.
func Example_emit() {
	var p12 []byte // you load the .p12 and its password; the library reads no files
	password := os.Getenv("SRI_P12_PASSWORD")
	ctx := context.Background()

	built, err := sri.InvoiceXML(exampleInvoice()) // validates and builds the unsigned XML
	if err != nil {
		fmt.Println(err) // sri.ValidationErrors
		return
	}
	signed, err := sign.Sign(sri.DocInvoice, built.XML, p12, password)
	if err != nil {
		fmt.Println(err)
		return
	}
	client := soap.New()
	rec, err := client.Send(ctx, sri.EnvironmentTest, signed)
	if err != nil {
		fmt.Println(soap.Retryable(err), err)
		return
	}
	if rec.Status != sri.ReceptionReceived {
		for _, m := range rec.Messages {
			fmt.Println(sri.ExplainFor(sri.DocInvoice, m).Title)
		}
		return
	}
	// Ask again later if the state is EN PROCESO or empty.
	auth, err := client.Authorize(ctx, sri.EnvironmentTest, built.AccessKey)
	if err != nil || auth.Status != sri.StatusAuthorized {
		return
	}
	envelope, err := sri.AuthorizedXML(*auth) // the authorized receipt you keep
	if err != nil {
		fmt.Println(err)
		return
	}
	var pdf bytes.Buffer
	if err := ride.Invoice(&pdf, envelope, ride.Options{}); err != nil {
		fmt.Println(err)
		return
	}
	_ = os.WriteFile("factura.pdf", pdf.Bytes(), 0o644)
}

// The v0.2.0 shapes a v0.1.0 caller has to move to (see the migration guide
// in the README).
func Example_migration() {
	// Line.TaxRate int became Line.VAT, a code of the SRI table 17.
	line := sri.Line{
		Code: "SERV01", Description: "Servicio",
		Quantity: decimal.RequireFromString("1"), UnitPrice: decimal.RequireFromString("10.00"),
		VAT: sri.VAT15,
	}
	// Totals.Subtotal0 and Subtotal15 became VATBase(code).
	inv := exampleInvoice()
	inv.Lines = []sri.Line{line}
	t := inv.Totals()
	fmt.Println(t.VATBase(sri.VAT15), t.VATBase(sri.VAT0), t.VATOf(sri.VAT15))

	// SupportDocument.Subtotal0, Subtotal15 and IVA became Taxes []sri.Tax (one
	// entry per VAT code); the debit note's VAT breakdown is DebitNote.VAT.
	support := sri.SupportDocument{Taxes: []sri.Tax{
		{Kind: sri.TaxVAT, Code: string(sri.VAT0), Base: decimal.RequireFromString("20.00")},
		{Kind: sri.TaxVAT, Code: string(sri.VAT15), Base: decimal.RequireFromString("80.00"), Amount: decimal.RequireFromString("12.00")},
	}}
	fmt.Println(support.Subtotal())

	// The payment names are the official ones of table 24.
	fmt.Println(sri.PaymentMethods()["01"])
	// Output:
	// 10 0 1.5
	// 100
	// SIN UTILIZACION DEL SISTEMA FINANCIERO
}

package sri

import (
	"time"

	"github.com/shopspring/decimal"
)

// IDType is the SRI identification type of a buyer or supplier (ficha
// técnica, tabla 6).
type IDType string

const (
	// IDRUC is the RUC (Registro Único de Contribuyentes), code 04.
	IDRUC IDType = "04"
	// IDCedula is the Ecuadorian national ID (cédula), code 05.
	IDCedula IDType = "05"
	// IDPassport is a passport, code 06.
	IDPassport IDType = "06"
	// IDFinalConsumer is the final consumer (consumidor final), code 07.
	IDFinalConsumer IDType = "07"
	// IDForeign is a foreign identification (identificación del exterior), code 08.
	IDForeign IDType = "08"
)

// FinalConsumerID is the only identification a final consumer may carry.
const FinalConsumerID = "9999999999999"

var finalConsumerLimit = decimal.RequireFromString("50.00")

// FinalConsumerLimit returns the highest invoice total (VAT included) the SRI
// accepts for a final consumer (USD 50).
func FinalConsumerLimit() decimal.Decimal { return finalConsumerLimit }

// RimpeRegime is the RIMPE regime of the issuer, if any.
type RimpeRegime string

const (
	// RimpeNone means the issuer is not in the RIMPE regime.
	RimpeNone RimpeRegime = ""
	// RimpeEntrepreneur is the RIMPE emprendedor regime.
	RimpeEntrepreneur RimpeRegime = "emprendedor"
	// RimpePopularBusiness is the RIMPE negocio popular regime.
	RimpePopularBusiness RimpeRegime = "negocio_popular"
)

// Issuer is the business that issues the document (emisor).
type Issuer struct {
	// RUC, BusinessName (razón social), TradeName (nombre comercial),
	// MainAddress (dirección matriz) and EstablishmentAddress (dirección del
	// establecimiento).
	RUC, BusinessName, TradeName, MainAddress, EstablishmentAddress string
	// KeepsAccounting is obligado a llevar contabilidad.
	KeepsAccounting bool
	// SpecialTaxpayerNumber is the contribuyente especial resolution number;
	// WithholdingAgentResolution is the agente de retención resolution number.
	SpecialTaxpayerNumber, WithholdingAgentResolution string
	// Rimpe is the RIMPE regime, RimpeNone when it does not apply.
	Rimpe RimpeRegime
}

// Party is the buyer of an invoice, credit note or debit note, the supplier of
// a purchase settlement or of a withholding (sujeto retenido), or the carrier
// of a delivery guide.
type Party struct {
	IDType                          IDType
	ID, Name, Address, Email, Phone string
	// RelatedParty marks a supplier that is a related party of the issuer
	// (parte relacionada); the withholding prints parteRel SI.
	RelatedParty bool
}

// Header holds the fields every document shares.
type Header struct {
	Environment Environment
	// Establishment and EmissionPoint have 3 digits; Sequential has 1 to 9
	// digits and is padded with zeros to 9.
	Establishment, EmissionPoint, Sequential string
	// IssueDate: the calendar date (year, month, day, as given and in the
	// value's own location) is what is printed in the XML and in the access
	// key. It must be the date in Ecuador: pass sri.Today() or a DATE value;
	// an instant from a server in UTC would print tomorrow's date after 19:00
	// in Ecuador.
	IssueDate time.Time
	// AccessKey is optional: when empty, the XML builder generates it.
	AccessKey string
}

// Line is one item of an invoice, credit note or purchase settlement.
type Line struct {
	Code, AuxCode, Description    string
	Quantity, UnitPrice, Discount decimal.Decimal
	// VAT is the SRI IVA rate code (table 17). The zero value is invalid on
	// purpose: a line without a rate is never taxed at 0 % by omission.
	VAT VATCode
	// OtherTaxes are the ICE and IRBPNR read from a receipt of another system.
	// Read-only: the parsers fill it and Validate rejects a line that has any.
	OtherTaxes []LineTax
}

// LineTax is a tax other than VAT read from a receipt of another system.
type LineTax struct {
	// Kind is TaxICE or TaxIRBPNR.
	Kind TaxKind
	// Code is the codigoPorcentaje as written.
	Code               string
	Rate, Base, Amount decimal.Decimal
}

// Payment is one payment of an invoice, debit note, purchase settlement or of
// a withholding's support document.
type Payment struct {
	// Method is a code of the SRI payment-method catalog (PaymentMethods).
	Method   string
	Amount   decimal.Decimal
	TermDays int
}

// AdditionalField is one campoAdicional (up to 15, 300 characters each).
type AdditionalField struct {
	Name, Value string
}

// Invoice is a factura (01).
type Invoice struct {
	Header   Header
	Issuer   Issuer
	Buyer    Party
	Lines    []Line
	Payments []Payment
	// Tip is the propina: 0 to 10 % of the subtotal without taxes, at most 2
	// decimals. It is part of the total the payments must add up to.
	Tip        decimal.Decimal
	Additional []AdditionalField
}

// CreditNote is a nota de crédito (04) that modifies an invoice.
type CreditNote struct {
	Header Header
	Issuer Issuer
	Buyer  Party
	// ModifiedNumber is the modified invoice number (001-001-000000123) and
	// ModifiedDate its issue date.
	ModifiedNumber string
	ModifiedDate   time.Time
	Reason         string
	Lines          []Line
	// ExactVAT replaces the computed VAT of a rate by an exact value, at most
	// one cent away from base × rate. Empty: every rate is computed.
	ExactVAT   []VATAmount
	Additional []AdditionalField
}

// VATAmount fixes the VAT of one rate of a credit note.
type VATAmount struct {
	Code   VATCode
	Amount decimal.Decimal
}

// WithholdingTax is the tax a withholding line withholds.
type WithholdingTax string

const (
	// WithholdingRenta is the income tax withholding (código 1).
	WithholdingRenta WithholdingTax = "renta"
	// WithholdingIVA is the VAT withholding (código 2).
	WithholdingIVA WithholdingTax = "iva"
)

// WithholdingLine is one withholding (retención) on the support document.
type WithholdingLine struct {
	Tax WithholdingTax
	// Code is the codigoRetencion: the ATS income-tax concept or the VAT
	// withholding code.
	Code                     string
	Base, Percentage, Amount decimal.Decimal
}

// SupportDocument is the supplier's document the withholding is made on
// (documento de sustento).
type SupportDocument struct {
	// DocType is DocInvoice (01), DocSalesNote (02), DocPurchaseSettlement (03)
	// or DocForeignVoucher (15).
	DocType DocType
	// Number is the document number, 001-001-000000123.
	Number string
	// IssueDate: its calendar date is printed as given; it must be the
	// document's date in Ecuador (see Header.IssueDate).
	IssueDate time.Time
	// Authorization is the supplier's authorization number (10, 37 or 49
	// digits), optional.
	Authorization string
	// SustentoCode is the ATS sustento code (tabla 5).
	SustentoCode string
	// Taxes are the VAT bases and values of the document, one entry per VAT
	// code, in the order they are printed. To issue, only TaxVAT is valid;
	// ICE and IRBPNR entries only appear when a document is read.
	Taxes    []SupportTax
	Total    decimal.Decimal
	Payments []Payment
	// Lines are the withholdings made on this document; at least one.
	Lines []WithholdingLine
	// ForeignPayment describes a payment to a non-resident (pagoLocExt 02);
	// nil is a local payment (pagoLocExt 01).
	ForeignPayment *ForeignPayment
}

// SupplierKind is tipoSujetoRetenido (catálogo ATS, tabla 14).
type SupplierKind string

const (
	// SupplierNone prints no tipoSujetoRetenido.
	SupplierNone SupplierKind = ""
	// SupplierPerson is a natural person (persona natural).
	SupplierPerson SupplierKind = "01"
	// SupplierCompany is a company (sociedad).
	SupplierCompany SupplierKind = "02"
)

// FiscalRegime is tipoRegi (catálogo ATS, tabla 19).
type FiscalRegime string

const (
	// RegimeGeneral is the general regime.
	RegimeGeneral FiscalRegime = "01"
	// RegimeTaxHaven is a tax haven or lower-taxation jurisdiction.
	RegimeTaxHaven FiscalRegime = "02"
	// RegimePreferential is a preferential tax regime.
	RegimePreferential FiscalRegime = "03"
)

// ForeignPayment describes a payment to a non-resident (pagoLocExt 02).
type ForeignPayment struct {
	Regime FiscalRegime
	// Country is paisEfecPago: 3 or 4 digits (ATS tabla 25).
	Country string
	// DoubleTaxTreaty is aplicConvDobTrib.
	DoubleTaxTreaty bool
	// SubjectToWithholding is pagExtSujRetNorLeg; only with DoubleTaxTreaty false.
	SubjectToWithholding bool
	// PreferentialRegime is pagoRegFis.
	PreferentialRegime bool
}

// SupportTax is one tax of a support document.
type SupportTax struct {
	Kind         TaxKind // TaxVAT to issue; ICE and IRBPNR only when read
	Code         string  // a VATCode when Kind is TaxVAT
	Base, Amount decimal.Decimal
}

// Subtotal is the sum of the VAT bases (Kind == TaxVAT); ICE and IRBPNR bases
// are the same goods and would count twice.
func (s SupportDocument) Subtotal() decimal.Decimal {
	var sum decimal.Decimal
	for _, t := range s.Taxes {
		if t.Kind == TaxVAT {
			sum = sum.Add(t.Base)
		}
	}
	return sum
}

// Withholding is a comprobante de retención (07), version 2.0.0, on one or
// more support documents.
type Withholding struct {
	Header   Header
	Issuer   Issuer
	Supplier Party
	// SupplierKind is tipoSujetoRetenido; required when Supplier.IDType is
	// IDForeign, optional (SupplierNone, 01 or 02) with any other.
	SupplierKind SupplierKind
	// FiscalPeriod is the fiscal period; only its year and month, as given in
	// the value's own location, are used.
	FiscalPeriod time.Time
	// Supports are the supplier's documents the withholding is made on, each
	// with its own withholdings; at least one.
	Supports   []SupportDocument
	Additional []AdditionalField
}

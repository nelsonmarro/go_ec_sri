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
	// RimpeEntrepreneur is the RIMPE emprendedor regime: it prints
	// CONTRIBUYENTE RÉGIMEN RIMPE (ficha técnica 2.34, annex 22).
	RimpeEntrepreneur RimpeRegime = "emprendedor"
	// RimpePopularBusiness is the RIMPE negocio popular regime: it prints
	// CONTRIBUYENTE NEGOCIO POPULAR - RÉGIMEN RIMPE (annex 22). The published
	// XSDs (February 2022) predate that legend and refuse it.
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
	// OtherTaxes are the ICE and IRBPNR of the line. The caller gives each
	// entry's code, printed rate, base and amount: the library neither holds
	// the ICE table nor checks Amount against Base × Rate. The ICE enters the
	// VAT base of the line; the IRBPNR does not. Invoices and credit notes
	// print them; a purchase settlement does not admit any (Validate rejects
	// it).
	OtherTaxes []Tax
	// Unit is unidadMedida, optional, up to 50 characters. The invoice and the
	// purchase settlement print it; the credit note schema has no place for
	// it.
	Unit string
	// Details are the detallesAdicionales of the line: up to 3 name/value
	// pairs of 1 to 300 characters each.
	Details []AdditionalField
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
	Tip decimal.Decimal
	// DeliveryGuideNumber is guiaRemision, the delivery guide of the sale
	// (001-001-000000123), optional.
	DeliveryGuideNumber string
	// Export holds the foreign-trade fields; nil for a local sale.
	Export *Export
	// Reimbursements are the vouchers of a reembolso de gastos; empty for
	// an ordinary invoice.
	Reimbursements []Reimbursement
	Additional     []AdditionalField
}

// Export are the foreign-trade fields of an export invoice (ficha técnica,
// annex 4). The invoice prints comercioExterior EXPORTADOR.
type Export struct {
	// Incoterm is incoTermFactura and TotalIncoterm incoTermTotalSinImpuestos:
	// 1 to 10 capital letters (FOB, CIF).
	Incoterm, TotalIncoterm string
	// IncotermPlace is lugarIncoTerm; LoadingPort and DestinationPort are
	// puertoEmbarque and puertoDestino: 1 to 300 characters each.
	IncotermPlace, LoadingPort, DestinationPort string
	// OriginCountry is paisOrigen (required); DestinationCountry and
	// AcquisitionCountry are optional. Codes of Countries().
	OriginCountry, DestinationCountry, AcquisitionCountry string
	// Freight, Insurance, Customs and OtherTransport are fleteInternacional,
	// seguroInternacional, gastosAduaneros and gastosTransporteOtros: not
	// negative, 2 decimals, 12 integer digits. They are part of the total.
	Freight, Insurance, Customs, OtherTransport decimal.Decimal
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
	// ParseCreditNote fills it with the printed VAT of a rate that is one cent
	// off the computed one.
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
	// WithholdingISD is the ISD withholding (código 6). Read-only: Validate
	// refuses it.
	WithholdingISD WithholdingTax = "isd"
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
	// Taxes are the taxes of the document as the supplier printed them, in
	// the order given: VAT (one entry per code; Rate zero), ICE and IRBPNR
	// (code of 1 to 4 digits and Rate up to 3 digits, 2 decimals; their value
	// is not recomputed). At least one VAT entry and a positive sum of VAT
	// bases are needed.
	Taxes []Tax
	// Tip is the propina of the supplier's invoice. It is not printed (the
	// schema has no element for it): it explains why Total is above the bases
	// plus the taxes. Only for DocInvoice, up to 10 % of Subtotal(). When a
	// withholding is read, the part of importeTotal above the bases and taxes
	// of an invoice, up to that limit, is read as Tip.
	Tip decimal.Decimal
	// Total is the VAT bases plus the VAT plus the IRBPNR plus Tip (the ICE
	// is part of the VAT bases).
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

// Tax is one tax entry of a line, a debit note, a support document or a
// reimbursed voucher, as it is printed.
type Tax struct {
	// Kind is the tax (table 16): TaxVAT, TaxICE or TaxIRBPNR.
	Kind TaxKind
	// Code is codigoPorcentaje: a VATCode for TaxVAT (table 17), the ICE code
	// of table 18 for TaxICE, IRBPNRCode for TaxIRBPNR.
	Code string
	// Rate is the tarifa printed for ICE and IRBPNR. Leave it at zero for
	// TaxVAT: the rate of the code is printed.
	Rate         decimal.Decimal
	Base, Amount decimal.Decimal
}

// IRBPNRCode is the codigoPorcentaje the ficha técnica uses for the IRBPNR.
const IRBPNRCode = "5001"

// Subtotal is the totalSinImpuestos of the support document: the sum of the
// VAT bases (Kind == TaxVAT) less the sum of the ICE values. The ICE and
// IRBPNR bases are the same goods and would count twice, and the VAT base
// includes the ICE.
func (s SupportDocument) Subtotal() decimal.Decimal {
	var sum decimal.Decimal
	for _, t := range s.Taxes {
		switch t.Kind {
		case TaxVAT:
			sum = sum.Add(t.Base)
		case TaxICE:
			sum = sum.Sub(t.Amount)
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

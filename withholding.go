package sri

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/shopspring/decimal"
)

var (
	// supportAuthorization is a supplier's authorization number: 10 digits
	// (pre-printed), 37 (old electronic) or 49 (access key).
	supportAuthorization = regexp.MustCompile(`^(\d{10}|\d{37}|\d{49})$`)
	maxPercentage        = decimal.NewFromInt(100)
	hundred              = decimal.NewFromInt(100)
)

// maxWithholdingCodeLen is the length of codigoRetencion in the 07 schema.
const maxWithholdingCodeLen = 5

// maxWithholdingSpecialTaxpayer is the XSD limit of contribuyenteEspecial in a withholding.
const maxWithholdingSpecialTaxpayer = 5

// Validate checks the withholding and returns nil or ValidationErrors with
// every problem found. The supplier cannot be a final consumer; a foreign
// identification (08) needs SupplierKind.
func (w Withholding) Validate() error {
	var v validation
	w.Issuer.validate(&v)
	// The withholding XSD limits contribuyenteEspecial to 5 characters (13 in
	// an invoice). Report once: validate already flagged a malformed number.
	if n := w.Issuer.SpecialTaxpayerNumber; len(n) > maxWithholdingSpecialTaxpayer && specialTaxpayerNumber.MatchString(n) {
		v.add("issuer.special_taxpayer_number", CodeIssuerSpecialTaxpayerInvalid)
	}
	w.Header.validate(&v, DocWithholding, w.Issuer.RUC)
	w.Supplier.validate(&v, "supplier", CodePartyIDTypeInvalid)
	// tipoSujetoRetenido is mandatory with a foreign identification; with the
	// others it is optional.
	switch w.SupplierKind {
	case SupplierPerson, SupplierCompany:
	case SupplierNone:
		if w.Supplier.IDType == IDForeign {
			v.add("supplier_kind", CodeWithholdingSupplierKindInvalid)
		}
	default:
		v.add("supplier_kind", CodeWithholdingSupplierKindInvalid)
	}
	if !validCalendarDate(w.FiscalPeriod) {
		v.add("fiscal_period", CodeWithholdingPeriodRequired)
	}
	if len(w.Supports) == 0 {
		v.add("supports", CodeSupportsRequired)
	}
	type docKey struct {
		docType DocType
		number  string
	}
	seen := map[docKey]bool{}
	for i, s := range w.Supports {
		p := fmt.Sprintf("supports[%d]", i)
		s.validate(&v, p)
		// A document is repeated when an earlier one has the same type and
		// number; an invalid number is already reported and is not compared.
		if documentNumber.MatchString(s.Number) {
			if k := (docKey{s.DocType, s.Number}); seen[k] {
				v.add(p+".number", CodeSupportDocumentDuplicated)
			} else {
				seen[k] = true
			}
		}
		validateWithholdingLines(&v, p+".lines", s.Lines)
	}
	validateAdditional(&v, w.Additional)
	return v.result()
}

// validate checks the support document (reported under the path p): type, number, date, authorization,
// sustento code for its type, taxes and totals (each VAT value follows its
// rate, the bases are positive and everything adds up to the total) and
// payments.
func (s SupportDocument) validate(v *validation, p string) {
	docOK := s.DocType == DocInvoice || s.DocType == DocSalesNote || s.DocType == DocPurchaseSettlement || s.DocType == DocForeignVoucher
	if !docOK {
		v.add(p+".doc_type", CodeSupportDocumentInvalid)
	}
	if !documentNumber.MatchString(s.Number) {
		v.add(p+".number", CodeSupportDocumentInvalid)
	}
	if !validCalendarDate(s.IssueDate) {
		v.add(p+".issue_date", CodeSupportDocumentInvalid)
	}
	if s.Authorization != "" && !supportAuthorization.MatchString(s.Authorization) {
		v.add(p+".authorization", CodeSupportDocumentInvalid)
	}
	if docOK && !sustentoAllowed(s.DocType, s.SustentoCode) {
		v.add(p+".sustento_code", CodeSupportSustentoInvalid)
	}
	if s.ForeignPayment != nil && !s.ForeignPayment.valid() {
		v.add(p+".foreign_payment", CodeSupportForeignPaymentInvalid)
	}
	s.validateTaxes(v, p)
	validatePayments(v, p+".payments", s.Payments, s.Total)
}

// foreignCountry is paisEfecPago: 3 or 4 digits.
var foreignCountry = regexp.MustCompile(`^\d{3,4}$`)

// ecuadorCountry is the paisEfecPago code of Ecuador.
const ecuadorCountry = "593"

// valid reports whether the payment abroad is well formed: a known regime, a
// country of 3 or 4 digits (in the country catalog under the general regime,
// not Ecuador under a preferential regime; the tables of the other two
// regimes are not shipped) and pagExtSujRetNorLeg only without a
// double-taxation treaty.
func (f ForeignPayment) valid() bool {
	switch f.Regime {
	case RegimeGeneral:
		if !ValidCountry(f.Country) {
			return false
		}
	case RegimeTaxHaven:
	case RegimePreferential:
		if f.Country == ecuadorCountry {
			return false
		}
	default:
		return false
	}
	return foreignCountry.MatchString(f.Country) && !(f.DoubleTaxTreaty && f.SubjectToWithholding)
}

// validateTaxes checks each tax of the support document and the total. A VAT
// entry is invalid when its code is unknown or repeated, it has a rate, or its
// base or value is negative or has more than 2 decimals; the value of a valid
// VAT entry is base × rate ÷ 100 rounded to the cent, within one cent. An ICE
// or IRBPNR entry is invalid when its code is not 1 to 4 digits or repeats
// (same kind and code), its rate is negative, has more than 2 decimals or more
// than 3 digits (totalDigits of tarifa), or its base or value is negative or
// has more than 2 decimals; its value is not recomputed. The total is the VAT
// bases plus the VAT plus the IRBPNR, and the subtotal (the VAT bases less the
// ICE) cannot be negative. The sums are only compared with the total when
// every tax is valid, since they would not mean anything otherwise; the total
// itself is held to 12 integer digits, which bounds every sum that makes it.
// The total also includes the tip, which is invalid when negative, with more
// than 2 decimals, not zero outside an invoice or above 10 % of the subtotal;
// with an invalid tip the total is not compared (the tip is the problem).
func (s SupportDocument) validateTaxes(v *validation, prefix string) {
	structural := len(s.Taxes) > 0
	if !structural {
		v.add(prefix+".taxes", CodeSupportTaxInvalid)
	}
	seen := map[[2]string]bool{}
	var bases, vat, ice, irbpnr decimal.Decimal
	for k, t := range s.Taxes {
		p := fmt.Sprintf("%s.taxes[%d]", prefix, k)
		key := [2]string{string(t.Kind), t.Code}
		valid := !seen[key] &&
			!t.Base.IsNegative() && !tooManyDecimals(t.Base, moneyPlaces) &&
			!t.Amount.IsNegative() && !tooManyDecimals(t.Amount, moneyPlaces)
		var rate decimal.Decimal
		switch t.Kind {
		case TaxVAT:
			var known bool
			rate, known = VATCode(t.Code).Rate()
			valid = valid && known && t.Rate.IsZero()
		case TaxICE, TaxIRBPNR:
			valid = valid && otherTaxCode.MatchString(t.Code) && !t.Rate.IsNegative() &&
				t.Rate.Equal(t.Rate.Round(2)) && significantDigits(t.Rate) <= maxSupportRateDigits
		default:
			valid = false
		}
		seen[key] = true
		if !valid {
			v.add(p, CodeSupportTaxInvalid)
			structural = false
			continue
		}
		switch t.Kind {
		case TaxVAT:
			bases, vat = bases.Add(t.Base), vat.Add(t.Amount)
			// A zero rate (0 %, not subject, exempt) allows no tolerance.
			if t.Amount.Sub(withholdingAmount(t.Base, rate)).Abs().GreaterThan(oneCent) || (rate.IsZero() && !t.Amount.IsZero()) {
				v.add(p+".amount", CodeSupportTotalsMismatch)
			}
		case TaxICE:
			ice = ice.Add(t.Amount)
		case TaxIRBPNR:
			irbpnr = irbpnr.Add(t.Amount)
		}
	}
	tipBad := s.Tip.IsNegative() || tooManyDecimals(s.Tip, moneyPlaces) ||
		(!s.Tip.IsZero() && s.DocType != DocInvoice) ||
		(s.Tip.IsPositive() && s.Tip.GreaterThan(s.Subtotal().Mul(maxTipRate)))
	if tipBad {
		v.add(prefix+".tip", CodeSupportTipInvalid)
	}
	decimals := tooManyDecimals(s.Total, moneyPlaces)
	if decimals {
		v.add(prefix+".total", CodeAmountTooManyDecimals)
	}
	if s.Total.IsNegative() || (structural && !decimals && !tipBad &&
		(!bases.IsPositive() || bases.Sub(ice).IsNegative() || !bases.Add(vat).Add(irbpnr).Add(s.Tip).Equal(s.Total))) {
		v.add(prefix+".total", CodeSupportTotalsMismatch)
	}
}

// maxSupportRateDigits is totalDigits of tarifa in the support document of the
// 07 schema.
const maxSupportRateDigits = 3

// validateWithholdingLines checks each line (an ISD line only gets its own
// error: it is read, never issued) and, when its tax, base and
// percentage are valid, that its amount is base × percentage rounded to the
// cent, within one cent.
func validateWithholdingLines(v *validation, prefix string, lines []WithholdingLine) {
	if len(lines) == 0 {
		v.add(prefix, CodeWithholdingLinesRequired)
		return
	}
	for i, l := range lines {
		p := fmt.Sprintf("%s[%d]", prefix, i)
		if l.Tax == WithholdingISD {
			// Read from other systems' receipts, never issued: the rest of the
			// line is not judged.
			v.add(p+".tax", CodeWithholdingISDUnsupported)
			continue
		}
		ok := true
		bad := func(field, code string) {
			v.add(p+"."+field, code)
			ok = false
		}
		if l.Tax != WithholdingRenta && l.Tax != WithholdingIVA {
			bad("tax", CodeWithholdingLineInvalid)
		}
		if code := normalizeText(l.Code); code == "" || textTooLong(code, maxWithholdingCodeLen) {
			bad("code", CodeWithholdingLineInvalid)
		}
		if !l.Base.IsPositive() {
			bad("base", CodeWithholdingLineInvalid)
		} else if tooManyDecimals(l.Base, moneyPlaces) {
			bad("base", CodeAmountTooManyDecimals)
		}
		if l.Percentage.IsNegative() || l.Percentage.GreaterThan(maxPercentage) || !l.Percentage.Equal(l.Percentage.Round(2)) || significantDigits(l.Percentage) > maxPercentageDigits {
			bad("percentage", CodeWithholdingLineInvalid)
		} else if l.Tax == WithholdingIVA && l.Percentage.IsZero() {
			// 0 % is told apart only by the code: 7 (zero withholding) or 8
			// (no withholding applies).
			if c := normalizeText(l.Code); c != ivaZeroCode && c != ivaNoWithholdingCode {
				bad("code", CodeWithholdingLineInvalid)
			}
		} else if l.Tax == WithholdingIVA {
			if code, known := ivaWithholdingCode(l.Percentage); !known {
				bad("percentage", CodeWithholdingIVAPercentage)
			} else if code != normalizeText(l.Code) {
				bad("code", CodeWithholdingLineInvalid)
			}
		}
		if tooManyDecimals(l.Amount, moneyPlaces) {
			v.add(p+".amount", CodeAmountTooManyDecimals)
		} else if l.Amount.IsNegative() || (ok && l.Percentage.IsZero() && !l.Amount.IsZero()) ||
			(ok && l.Amount.Sub(withholdingAmount(l.Base, l.Percentage)).Abs().GreaterThan(oneCent)) {
			// Nothing is withheld at 0 %, and an amount is never negative; any
			// other amount is held to within one cent of base × percentage.
			v.add(p+".amount", CodeWithholdingAmountMismatch)
		}
	}
}

// withholdingAmount is base × percentage ÷ 100, rounded to the cent.
func withholdingAmount(base, pct decimal.Decimal) decimal.Decimal {
	return base.Mul(pct).Div(hundred).Round(2)
}

// maxPercentageDigits is totalDigits of porcentajeRetener in the 07 schema.
const maxPercentageDigits = 3

// significantDigits counts the digits of d without its leading zeros nor the
// trailing zeros of its fraction: 1.75 has 3, 0.5 has 1, 100 has 3.
func significantDigits(d decimal.Decimal) int {
	digits := strings.TrimLeft(strings.ReplaceAll(strings.TrimPrefix(d.String(), "-"), ".", ""), "0")
	return len(digits)
}

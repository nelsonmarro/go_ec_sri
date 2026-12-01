package sri

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

var (
	sequentialDigits = regexp.MustCompile(`^\d{1,9}$`)
	// withholdingAgentResolution and specialTaxpayerNumber are the XSD
	// patterns of agenteRetencion and contribuyenteEspecial.
	withholdingAgentResolution = regexp.MustCompile(`^\d{1,8}$`)
	specialTaxpayerNumber      = regexp.MustCompile(`^[A-Za-z0-9]{3,13}$`)
)

// Decimal places the schemas accept: quantity and unit price take 6,
// every other amount 2.
const (
	quantityPlaces = 6
	moneyPlaces    = 2
)

// maxIntegerDigits is how many digits the integer part of an amount or a
// quantity may have: the schemas take 14 digits with 2 decimals (money) and 18
// with 6 (quantity and unit price), so 12 before the point in both cases.
const maxIntegerDigits = 12

// amountLimit is the first value that no longer fits: 10^12.
var amountLimit = decimal.New(1, maxIntegerDigits)

// tooManyDecimals reports whether d does not fit the schema field it is
// printed in: it has more significant decimals than places (trailing zeros do
// not count) or its integer part has more than 12 digits (totalDigits).
func tooManyDecimals(d decimal.Decimal, places int32) bool {
	return !d.Equal(d.Round(places)) || tooManyDigits(d)
}

// tooManyDigits reports whether the integer part of d has more than 12 digits.
func tooManyDigits(d decimal.Decimal) bool { return d.Abs().GreaterThanOrEqual(amountLimit) }

// Years the schemas accept in a date (pattern 20[0-9][0-9]).
const (
	minSchemaYear = 2000
	maxSchemaYear = 2099
)

// validCalendarDate reports whether t is set and its calendar year, in its own
// location, is one the schemas print (2000 to 2099).
func validCalendarDate(t time.Time) bool {
	if t.IsZero() {
		return false
	}
	y, _, _ := t.Date()
	return y >= minSchemaYear && y <= maxSchemaYear
}

// maxTermDays is the most days of a payment term the schemas take (plazo has
// 14 digits).
const maxTermDays int64 = 99999999999999

// paddedSequential completes a sequential of up to 9 digits with zeros.
func paddedSequential(s string) string {
	if len(s) >= 9 {
		return s
	}
	return strings.Repeat("0", 9-len(s)) + s
}

func (is Issuer) validate(v *validation) {
	if !ValidRUC(is.RUC) {
		v.add("issuer.ruc", CodeIssuerRUCInvalid)
	}
	if normalizeText(is.BusinessName) == "" {
		v.add("issuer.business_name", CodeIssuerNameRequired)
	}
	if normalizeText(is.MainAddress) == "" {
		v.add("issuer.main_address", CodeIssuerAddressRequired)
	}
	for _, f := range []struct{ field, value string }{
		{"business_name", is.BusinessName}, {"trade_name", is.TradeName},
		{"main_address", is.MainAddress}, {"establishment_address", is.EstablishmentAddress},
	} {
		if textTooLong(f.value, MaxTextLen) {
			v.add("issuer."+f.field, CodeTextTooLong)
		}
	}
	if is.WithholdingAgentResolution != "" && !withholdingAgentResolution.MatchString(is.WithholdingAgentResolution) {
		v.add("issuer.withholding_agent_resolution", CodeIssuerWithholdingAgentInvalid)
	}
	if is.SpecialTaxpayerNumber != "" && !specialTaxpayerNumber.MatchString(is.SpecialTaxpayerNumber) {
		v.add("issuer.special_taxpayer_number", CodeIssuerSpecialTaxpayerInvalid)
	}
	switch is.Rimpe {
	case RimpeNone, RimpeEntrepreneur, RimpePopularBusiness:
	default:
		v.add("issuer.rimpe", CodeIssuerRimpeInvalid)
	}
}

// validate checks the header of a document of type doc issued by ruc,
// including the access key when one is given: its fields must match the
// document, and its emission type must be 1 (normal), the one the XML prints.
func (h Header) validate(v *validation, doc DocType, ruc string) {
	if h.Environment != EnvironmentTest && h.Environment != EnvironmentProduction {
		v.add("header.environment", CodeHeaderEnvironmentInvalid)
	}
	if !threeDigits.MatchString(h.Establishment) {
		v.add("header.establishment", CodeHeaderEstablishmentInvalid)
	}
	if !threeDigits.MatchString(h.EmissionPoint) {
		v.add("header.emission_point", CodeHeaderEmissionPointInvalid)
	}
	if !sequentialDigits.MatchString(h.Sequential) || strings.Trim(h.Sequential, "0") == "" {
		v.add("header.sequential", CodeHeaderSequentialInvalid)
	}
	if !validCalendarDate(h.IssueDate) {
		v.add("header.issue_date", CodeHeaderIssueDateRequired)
	}
	if h.AccessKey == "" {
		return
	}
	k, err := ParseAccessKey(h.AccessKey)
	if err != nil {
		v.add("header.access_key", CodeAccessKeyInvalid)
		return
	}
	if k.IssueDate.Format(accessKeyDateForm) != h.IssueDate.Format(accessKeyDateForm) || k.Doc != doc || k.RUC != ruc ||
		k.Environment != h.Environment || k.Establishment != h.Establishment || k.EmissionPoint != h.EmissionPoint ||
		k.Sequential != paddedSequential(h.Sequential) || k.EmissionType != emissionTypeCode {
		v.add("header.access_key", CodeAccessKeyMismatch)
	}
}

// validate checks a buyer or supplier under the field prefix. A final
// consumer is accepted when refuseFinalConsumer is empty; otherwise it is
// reported on id_type with that code.
func (p Party) validate(v *validation, prefix, refuseFinalConsumer string) {
	switch p.IDType {
	case IDRUC:
		if !ValidRUC(p.ID) {
			v.add(prefix+".id", CodePartyRUCInvalid)
		}
	case IDCedula:
		if !ValidCedula(p.ID) {
			v.add(prefix+".id", CodePartyCedulaInvalid)
		}
	case IDPassport, IDForeign:
		if !validForeignID(p.ID) {
			v.add(prefix+".id", CodePartyPassportInvalid)
		}
	case IDFinalConsumer:
		if refuseFinalConsumer != "" {
			v.add(prefix+".id_type", refuseFinalConsumer)
		} else if p.ID != FinalConsumerID {
			v.add(prefix+".id", CodePartyFinalConsumerID)
		}
	default:
		v.add(prefix+".id_type", CodePartyIDTypeInvalid)
	}
	// A final consumer's name is never printed (the XML says CONSUMIDOR
	// FINAL), so it is neither required nor measured.
	if p.IDType != IDFinalConsumer {
		if normalizeText(p.Name) == "" {
			v.add(prefix+".name", CodePartyNameRequired)
		}
		if textTooLong(p.Name, MaxTextLen) {
			v.add(prefix+".name", CodeTextTooLong)
		}
	}
	if textTooLong(p.Address, MaxTextLen) {
		v.add(prefix+".address", CodeTextTooLong)
	}
	if e := strings.TrimSpace(p.Email); e != "" && !validEmail(e) {
		v.add(prefix+".email", CodePartyEmailInvalid)
	}
}

// validateLines checks the items of an invoice, credit note or purchase
// settlement, and that their computed base (the total of the subtotals) is
// above zero. allowOtherTaxes says whether the document prints ICE and IRBPNR
// (invoice and credit note); without it any entry is line_other_tax_unsupported.
// The total_zero check is skipped when an item already has an amount problem
// (negative, a discount above its value, or an invalid ICE or IRBPNR), so one
// cause is reported once.
func validateLines(v *validation, lines []Line, totals Totals, allowOtherTaxes bool) {
	if len(lines) == 0 {
		v.add("lines", CodeLinesRequired)
		return
	}
	amountsOK := true
	for i, l := range lines {
		p := fmt.Sprintf("lines[%d]", i)
		if normalizeText(l.Description) == "" {
			v.add(p+".description", CodeLineDescriptionRequired)
		}
		negative := false
		for _, f := range []struct {
			name   string
			value  decimal.Decimal
			places int32
		}{{"quantity", l.Quantity, quantityPlaces}, {"unit_price", l.UnitPrice, quantityPlaces}, {"discount", l.Discount, moneyPlaces}} {
			if f.value.IsNegative() {
				v.add(p+"."+f.name, CodeLineNegativeAmount)
				negative = true
			}
			if tooManyDecimals(f.value, f.places) {
				v.add(p+"."+f.name, CodeAmountTooManyDecimals)
			}
		}
		if negative {
			amountsOK = false
		} else if l.Discount.GreaterThan(l.Quantity.Mul(l.UnitPrice)) {
			v.add(p+".discount", CodeLineDiscountExceeds)
			amountsOK = false
		}
		if _, ok := l.VAT.Rate(); !ok {
			v.add(p+".vat", CodeLineTaxRateUnsupported)
		}
		if len(l.OtherTaxes) > 0 && !allowOtherTaxes {
			v.add(p+".other_taxes", CodeLineOtherTaxUnsupported)
		} else if !validOtherTaxes(v, p+".other_taxes", l.OtherTaxes) {
			amountsOK = false
		}
		if textTooLong(l.Description, MaxTextLen) {
			v.add(p+".description", CodeTextTooLong)
		}
		if textTooLong(l.Code, MaxCodeLen) {
			v.add(p+".code", CodeTextTooLong)
		}
		if textTooLong(l.AuxCode, MaxCodeLen) {
			v.add(p+".aux_code", CodeTextTooLong)
		}
		if textTooLong(l.Unit, MaxUnitLen) {
			v.add(p+".unit", CodeTextTooLong)
		}
		validateLineDetails(v, p, l.Details)
	}
	if amountsOK && !totals.Subtotal.IsPositive() {
		v.add("lines", CodeTotalZero)
	}
	// The sums must fit the schema too: a line alone may fit and the total not.
	if amountsOK && (tooManyDigits(totals.Subtotal) || tooManyDigits(totals.Discount) ||
		tooManyDigits(totals.IVA) || tooManyDigits(totals.Total) || otherTaxBaseTooLarge(totals)) {
		v.add("lines", CodeAmountTooManyDecimals)
	}
}

// maxLineDetails is how many detAdicional a line admits (maxOccurs in the
// schemas).
const maxLineDetails = 3

// validateLineDetails checks the detallesAdicionales of a line: up to 3, each
// name and value (normalized) of 1 to 300 characters.
func validateLineDetails(v *validation, p string, details []AdditionalField) {
	if len(details) > maxLineDetails {
		v.add(p+".details", CodeLineDetailInvalid)
	}
	for k, d := range details {
		name, value := normalizeText(d.Name), normalizeText(d.Value)
		if name == "" || value == "" || textTooLong(name, MaxTextLen) || textTooLong(value, MaxTextLen) {
			v.add(fmt.Sprintf("%s.details[%d]", p, k), CodeLineDetailInvalid)
		}
	}
}

// otherTaxBaseTooLarge reports a summed ICE or IRBPNR base that no longer fits
// the schema: the base is not part of the total, so the total does not bound it.
func otherTaxBaseTooLarge(t Totals) bool {
	for _, o := range t.OtherTaxes {
		if tooManyDigits(o.Base) {
			return true
		}
	}
	return false
}

// otherTaxCode is the codigoPorcentaje of an ICE or IRBPNR: 1 to 4 digits.
var otherTaxCode = regexp.MustCompile(`^\d{1,4}$`)

// maxRateDigits is how many digits the tarifa of an ICE or IRBPNR may have
// (totalDigits 4 in the schemas, 2 of them decimals at most).
const maxRateDigits = 4

// validOtherTaxes checks the ICE and IRBPNR entries under the field (an entry
// is reported as field[k]) and reports whether all are valid. The same rules
// serve the lines of an invoice or credit note and the debit note.
func validOtherTaxes(v *validation, field string, taxes []Tax) bool {
	ok := true
	seen := map[[2]string]bool{}
	for k, o := range taxes {
		key := [2]string{string(o.Kind), o.Code}
		bad := (o.Kind != TaxICE && o.Kind != TaxIRBPNR) || !otherTaxCode.MatchString(o.Code) ||
			seen[key] || !validTaxRate(o.Rate) ||
			o.Base.IsNegative() || tooManyDecimals(o.Base, moneyPlaces) ||
			o.Amount.IsNegative() || tooManyDecimals(o.Amount, moneyPlaces)
		seen[key] = true
		if bad {
			v.add(fmt.Sprintf("%s[%d]", field, k), CodeOtherTaxInvalid)
			ok = false
		}
	}
	return ok
}

// validTaxRate reports whether r is not negative, has at most 2 decimals and at
// most 4 significant digits (trailing zeros do not count).
func validTaxRate(r decimal.Decimal) bool {
	if r.IsNegative() || !r.Equal(r.Round(2)) {
		return false
	}
	digits := 0
	if whole := r.Truncate(0); !whole.IsZero() {
		digits = len(whole.String())
	}
	if frac := strings.SplitN(r.String(), ".", 2); len(frac) == 2 {
		digits += len(frac[1])
	}
	return digits <= maxRateDigits
}

// validatePayments checks the payments under the field prefix: at least one,
// each with a catalog method, a positive amount of up to 2 decimals and a
// term that is not negative, adding up to total.
func validatePayments(v *validation, prefix string, payments []Payment, total decimal.Decimal) {
	if len(payments) == 0 {
		v.add(prefix, CodePaymentsRequired)
		return
	}
	var sum decimal.Decimal
	for i, p := range payments {
		if !validPaymentMethod(p.Method) {
			v.add(fmt.Sprintf("%s[%d].method", prefix, i), CodePaymentMethodInvalid)
		}
		if !p.Amount.IsPositive() {
			v.add(fmt.Sprintf("%s[%d].amount", prefix, i), CodePaymentAmountInvalid)
		}
		if tooManyDecimals(p.Amount, moneyPlaces) {
			v.add(fmt.Sprintf("%s[%d].amount", prefix, i), CodeAmountTooManyDecimals)
		}
		if p.TermDays < 0 || int64(p.TermDays) > maxTermDays {
			v.add(fmt.Sprintf("%s[%d].term_days", prefix, i), CodePaymentAmountInvalid)
		}
		sum = sum.Add(p.Amount)
	}
	// A settlement with ICE or IRBPNR or an invalid entry has a total that is
	// not the one the document would print: the mismatch would only repeat
	// that cause.
	if !sum.Equal(total) && !v.has(CodeLineOtherTaxUnsupported) && !v.has(CodeOtherTaxInvalid) {
		v.add(prefix, CodePaymentsTotalMismatch)
	}
}

// maxAdditionalFields is the most campoAdicional elements the schemas accept.
const maxAdditionalFields = 15

func validateAdditional(v *validation, fields []AdditionalField) {
	if len(fields) > maxAdditionalFields {
		v.add("additional", CodeAdditionalFieldsLimit)
	}
	for i, f := range fields {
		name, value := normalizeText(f.Name), normalizeText(f.Value)
		if name == "" || value == "" || textTooLong(name, MaxTextLen) || textTooLong(value, MaxTextLen) {
			v.add(fmt.Sprintf("additional[%d]", i), CodeAdditionalFieldInvalid)
		}
	}
}

// has reports whether a problem with the code was already found.
func (v *validation) has(code string) bool {
	for _, e := range v.errs {
		if e.Code == code {
			return true
		}
	}
	return false
}

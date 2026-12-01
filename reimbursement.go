package sri

import (
	"fmt"
	"regexp"
	"time"

	"github.com/shopspring/decimal"
)

// Reimbursement is one voucher of a reembolso de gastos (ficha técnica,
// annex 5): a purchase the issuer paid on behalf of the buyer.
type Reimbursement struct {
	// SupplierIDType and SupplierID identify who issued the voucher.
	SupplierIDType IDType
	SupplierID     string
	// SupplierKind is tipoProveedorReembolso (table 26): 01 or 02. Required.
	SupplierKind SupplierKind
	// Country is codPaisPagoProveedorReembolso (Countries()). Required: the
	// ficha técnica marks it «Obligatorio» although the XSD leaves it optional.
	Country string
	// DocType is codDocReembolso (2 or 3 digits) and Number the voucher number,
	// 001-001-000000123.
	DocType   DocType
	Number    string
	IssueDate time.Time
	// Authorization has 10, 37 or 49 digits. Required.
	Authorization string
	// Taxes are the voucher's taxes; at least one.
	Taxes []Tax
}

// ReimbursementTotals returns the sum of the bases and of the taxes of the
// vouchers (totalBaseImponibleReembolso and totalImpuestoReembolso). Every
// tax of every voucher counts, whatever its kind: the ficha técnica sums all
// the baseImponibleReembolso and all the impuestoReembolso. The sum of the
// two is totalComprobantesReembolso.
func ReimbursementTotals(rs []Reimbursement) (base, tax decimal.Decimal) {
	for _, r := range rs {
		for _, t := range r.Taxes {
			base, tax = base.Add(t.Base), tax.Add(t.Amount)
		}
	}
	return base, tax
}

var (
	// reimbursementDocType is codDocReembolso: [0-9]{2,3} in the schema.
	reimbursementDocType = regexp.MustCompile(`^\d{2,3}$`)
)

// validateReimbursements checks each voucher (reported under
// reimbursements[i]) and, once every tax is valid, that the three sums the
// document prints (bases, taxes and their total) fit the schema.
func validateReimbursements(v *validation, rs []Reimbursement) {
	taxesOK := true
	for i, r := range rs {
		p := fmt.Sprintf("reimbursements[%d]", i)
		r.validate(v, p)
		if !r.validateTaxes(v, p) {
			taxesOK = false
		}
	}
	if !taxesOK {
		return
	}
	// Each value fits on its own, but the sums are printed too: 14 digits
	// with 2 decimals, so 12 integer digits.
	base, tax := ReimbursementTotals(rs)
	if tooManyDigits(base) || tooManyDigits(tax) || tooManyDigits(base.Add(tax)) {
		v.add("reimbursements", CodeAmountTooManyDecimals)
	}
}

// validate checks the voucher's identification, kind, country, document,
// date and authorization. The country is required here although reading it
// is permissive. An invalid identification type is reported alone:
// the identification cannot be judged without it.
func (r Reimbursement) validate(v *validation, p string) {
	switch r.SupplierIDType {
	case IDRUC:
		if !ValidRUC(r.SupplierID) {
			v.add(p+".supplier_id", CodeReimbursementInvalid)
		}
	case IDCedula:
		if !ValidCedula(r.SupplierID) {
			v.add(p+".supplier_id", CodeReimbursementInvalid)
		}
	case IDPassport, IDForeign:
		if !validForeignID(r.SupplierID) {
			v.add(p+".supplier_id", CodeReimbursementInvalid)
		}
	default:
		v.add(p+".supplier_id_type", CodeReimbursementInvalid)
	}
	if r.SupplierKind != SupplierPerson && r.SupplierKind != SupplierCompany {
		v.add(p+".supplier_kind", CodeReimbursementInvalid)
	}
	if !ValidCountry(r.Country) {
		v.add(p+".country", CodeReimbursementInvalid)
	}
	if !reimbursementDocType.MatchString(string(r.DocType)) {
		v.add(p+".doc_type", CodeReimbursementInvalid)
	}
	if !documentNumber.MatchString(r.Number) {
		v.add(p+".number", CodeReimbursementInvalid)
	}
	if !validCalendarDate(r.IssueDate) {
		v.add(p+".issue_date", CodeReimbursementInvalid)
	}
	if !supportAuthorization.MatchString(r.Authorization) {
		v.add(p+".authorization", CodeReimbursementInvalid)
	}
}

// validateTaxes checks the voucher's taxes and reports whether all are valid.
// An entry is invalid when its kind is unknown, its code repeats an earlier
// (kind, code), its base or value is negative or does not fit 2 decimals and
// 12 integer digits, a VAT code is not in table 17 or carries a rate, or an
// ICE or IRBPNR code is not 1 to 4 digits or its rate is not a tarifa of the
// schema (not negative, up to 2 decimals and 4 digits). A valid VAT entry must also have a value within a
// cent of base x rate / 100 (exactly zero at a zero rate); that is reported
// on .amount.
func (r Reimbursement) validateTaxes(v *validation, p string) bool {
	if len(r.Taxes) == 0 {
		v.add(p+".taxes", CodeReimbursementTaxInvalid)
		return false
	}
	ok := true
	seen := map[[2]string]bool{}
	for k, t := range r.Taxes {
		tp := fmt.Sprintf("%s.taxes[%d]", p, k)
		key := [2]string{string(t.Kind), t.Code}
		valid := !seen[key] &&
			!t.Base.IsNegative() && !tooManyDecimals(t.Base, moneyPlaces) &&
			!t.Amount.IsNegative() && !tooManyDecimals(t.Amount, moneyPlaces)
		seen[key] = true
		var rate decimal.Decimal
		switch t.Kind {
		case TaxVAT:
			var known bool
			rate, known = VATCode(t.Code).Rate()
			valid = valid && known && t.Rate.IsZero()
		case TaxICE, TaxIRBPNR:
			valid = valid && otherTaxCode.MatchString(t.Code) && validTaxRate(t.Rate)
		default:
			valid = false
		}
		if !valid {
			v.add(tp, CodeReimbursementTaxInvalid)
			ok = false
			continue
		}
		if t.Kind == TaxVAT {
			off := t.Amount.Sub(withholdingAmount(t.Base, rate)).Abs().GreaterThan(oneCent)
			if off || (rate.IsZero() && !t.Amount.IsZero()) {
				v.add(tp+".amount", CodeReimbursementTaxInvalid)
				ok = false
			}
		}
	}
	return ok
}

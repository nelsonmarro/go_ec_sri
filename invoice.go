package sri

import (
	"regexp"

	"github.com/shopspring/decimal"
)

// incotermPattern is incoTermFactura and incoTermTotalSinImpuestos: 1 to 10
// capital letters.
var incotermPattern = regexp.MustCompile(`^[A-Z]{1,10}$`)

// Validate checks the invoice and returns nil or ValidationErrors with every
// problem found.
func (i Invoice) Validate() error {
	var v validation
	i.Issuer.validate(&v)
	i.Header.validate(&v, DocInvoice, i.Issuer.RUC)
	i.Buyer.validate(&v, "buyer", "")
	if i.DeliveryGuideNumber != "" && !documentNumber.MatchString(i.DeliveryGuideNumber) {
		v.add("delivery_guide", CodeInvoiceDeliveryGuideInvalid)
	}
	if i.Export != nil {
		validateExport(&v, *i.Export)
	}
	totals := i.Totals()
	if i.Buyer.IDType == IDFinalConsumer && totals.Total.GreaterThan(finalConsumerLimit) {
		v.add("buyer", CodeBuyerFinalConsumerLimit)
	}
	validateLines(&v, i.Lines, totals, true)
	validateTip(&v, i.Tip, totals.Subtotal)
	validatePayments(&v, "payments", i.Payments, totals.Total)
	validateReimbursements(&v, i.Reimbursements)
	validateAdditional(&v, i.Additional)
	return v.result()
}

// maxTipRate is the share of the subtotal a tip may reach (10 %).
var maxTipRate = decimal.New(1, -1)

// validateTip checks the tip is not negative, has at most 2 decimals and does
// not exceed 10 % of the subtotal without taxes (exact comparison).
func validateTip(v *validation, tip, subtotal decimal.Decimal) {
	if tip.IsNegative() || tooManyDecimals(tip, moneyPlaces) {
		v.add("tip", CodeTipInvalid)
		return
	}
	if tip.IsPositive() && tip.GreaterThan(subtotal.Mul(maxTipRate)) {
		v.add("tip", CodeTipExceedsLimit)
	}
}

// validateExport checks the foreign-trade fields: the incoterms are 1 to 10
// capital letters, the place and the ports 1 to 300 characters once
// normalized, the origin country is in table 25 (the other two are optional)
// and the four charges are not negative with at most 2 decimals and 12
// integer digits. Each problem goes in its own field.
func validateExport(v *validation, e Export) {
	bad := func(field string) { v.add("export."+field, CodeExportInvalid) }
	if !incotermPattern.MatchString(e.Incoterm) {
		bad("incoterm")
	}
	if !incotermPattern.MatchString(e.TotalIncoterm) {
		bad("total_incoterm")
	}
	for _, f := range []struct{ field, value string }{
		{"incoterm_place", e.IncotermPlace}, {"loading_port", e.LoadingPort}, {"destination_port", e.DestinationPort},
	} {
		if normalizeText(f.value) == "" || textTooLong(f.value, MaxTextLen) {
			bad(f.field)
		}
	}
	if !ValidCountry(e.OriginCountry) {
		bad("origin_country")
	}
	if e.DestinationCountry != "" && !ValidCountry(e.DestinationCountry) {
		bad("destination_country")
	}
	if e.AcquisitionCountry != "" && !ValidCountry(e.AcquisitionCountry) {
		bad("acquisition_country")
	}
	for _, f := range []struct {
		field string
		value decimal.Decimal
	}{{"freight", e.Freight}, {"insurance", e.Insurance}, {"customs", e.Customs}, {"other_transport", e.OtherTransport}} {
		if f.value.IsNegative() || tooManyDecimals(f.value, moneyPlaces) {
			bad(f.field)
		}
	}
}

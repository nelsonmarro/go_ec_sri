package sri

import "github.com/shopspring/decimal"

// Validate checks the invoice and returns nil or ValidationErrors with every
// problem found.
func (i Invoice) Validate() error {
	var v validation
	i.Issuer.validate(&v)
	i.Header.validate(&v, DocInvoice, i.Issuer.RUC)
	i.Buyer.validate(&v, "buyer", "")
	totals := i.Totals()
	if i.Buyer.IDType == IDFinalConsumer && totals.Total.GreaterThan(finalConsumerLimit) {
		v.add("buyer", CodeBuyerFinalConsumerLimit)
	}
	validateLines(&v, i.Lines, totals)
	validateTip(&v, i.Tip, totals.Subtotal)
	validatePayments(&v, "payments", i.Payments, totals.Total)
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

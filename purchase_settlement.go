package sri

// PurchaseSettlement is a liquidación de compra de bienes y prestación de
// servicios (03): the buyer issues it to a supplier who cannot issue invoices.
type PurchaseSettlement struct {
	Header Header
	Issuer Issuer
	// Supplier is who sold; a final consumer is refused.
	Supplier Party
	Lines    []Line
	Payments []Payment
	// Reimbursements are the vouchers of a reembolso de gastos; empty for
	// an ordinary settlement.
	Reimbursements []Reimbursement
	Additional     []AdditionalField
}

// Totals computes the settlement totals from its lines (see computeTotals).
// There is no tip.
func (p PurchaseSettlement) Totals() Totals { return computeTotals(p.Lines, nil) }

// Validate checks the settlement and returns nil or ValidationErrors with
// every problem found.
func (p PurchaseSettlement) Validate() error {
	var v validation
	p.Issuer.validate(&v)
	p.Header.validate(&v, DocPurchaseSettlement, p.Issuer.RUC)
	p.Supplier.validate(&v, "supplier", CodeSettlementFinalConsumer)
	totals := p.Totals()
	validateLines(&v, p.Lines, totals, false)
	validatePayments(&v, "payments", p.Payments, totals.Total)
	validateReimbursements(&v, p.Reimbursements)
	validateAdditional(&v, p.Additional)
	return v.result()
}

package sri

import (
	"strconv"
)

// InvoiceXML validates the invoice and builds its unsigned XML (factura,
// schema 1.1.0). Invalid input returns the ValidationErrors of Validate and
// no XML. When Header.AccessKey is empty a key is generated with a random
// numeric code (crypto/rand).
//
// The totals come from Totals(): each line prints its own VAT, cent spread
// included. Texts are trimmed and their line breaks collapsed; one over the
// schema length is refused (text_too_long), never cut; an empty item code becomes GEN; a final consumer is printed
// as CONSUMIDOR FINAL. The buyer's address goes to direccionComprador; the
// email and phone are not printed (add them as additional fields).
func InvoiceXML(inv Invoice) (Built, error) {
	if err := inv.Validate(); err != nil {
		return Built{}, err
	}
	// Validate guarantees a positive base (total_zero), so at least one
	// subtotal is positive and totalConImpuestos is never empty.
	totals := inv.Totals()
	key, err := accessKey(inv.Header, DocInvoice, inv.Issuer.RUC)
	if err != nil {
		return Built{}, err
	}
	doc := xmlInvoice{
		ID: documentID, Version: "1.1.0",
		InfoTributaria: infoTributaria(inv.Issuer, inv.Header, DocInvoice, key),
		InfoFactura: xmlInvoiceInfo{
			FechaEmision:                inv.Header.IssueDate.Format(dateLayout),
			DirEstablecimiento:          normalizeText(inv.Issuer.EstablishmentAddress),
			ContribuyenteEspecial:       inv.Issuer.SpecialTaxpayerNumber,
			ObligadoContabilidad:        siNo(inv.Issuer.KeepsAccounting),
			TipoIdentificacionComprador: string(inv.Buyer.IDType),
			RazonSocialComprador:        buyerName(inv.Buyer),
			IdentificacionComprador:     inv.Buyer.ID,
			DireccionComprador:          normalizeText(inv.Buyer.Address),
			TotalSinImpuestos:           totals.Subtotal.StringFixed(2),
			TotalDescuento:              totals.Discount.StringFixed(2),
			Propina:                     inv.Tip.StringFixed(2),
			ImporteTotal:                totals.Total.StringFixed(2),
			Moneda:                      currency,
		},
	}
	for _, t := range taxTotals(totals) {
		doc.InfoFactura.TotalConImpuestos = append(doc.InfoFactura.TotalConImpuestos, xmlInvoiceTotalTax(t))
	}
	for _, p := range inv.Payments {
		pay := xmlInvoicePayment{FormaPago: p.Method, Total: p.Amount.StringFixed(2)}
		if p.TermDays > 0 {
			pay.Plazo, pay.UnidadTiempo = strconv.Itoa(p.TermDays), termUnitDays
		}
		doc.InfoFactura.Pagos = append(doc.InfoFactura.Pagos, pay)
	}
	for i, l := range inv.Lines {
		doc.Detalles = append(doc.Detalles, xmlInvoiceLine{
			CodigoPrincipal: lineCode(l.Code), CodigoAuxiliar: normalizeText(l.AuxCode),
			Descripcion: normalizeText(l.Description),
			Cantidad:    l.Quantity.StringFixed(6), PrecioUnitario: l.UnitPrice.StringFixed(6),
			Descuento: l.Discount.StringFixed(2), PrecioTotalSinImpuesto: totals.Lines[i].Subtotal.StringFixed(2),
			Impuestos: lineTax(l, totals.Lines[i]),
		})
	}
	doc.InfoAdicional = infoAdicional(inv.Additional)
	out, err := marshalDocument(doc)
	if err != nil {
		return Built{}, err
	}
	return Built{XML: out, AccessKey: key}, nil
}

// taxTotal is one VAT total of an invoice or credit note.
type taxTotal struct {
	Codigo, CodigoPorcentaje, BaseImponible, Tarifa, Valor string
}

// taxTotals returns one VAT total per code with a positive base, in code order.
func taxTotals(t Totals) []taxTotal {
	out := make([]taxTotal, 0, len(t.VAT))
	for _, v := range t.VAT {
		rate, _ := v.Code.Rate()
		out = append(out, taxTotal{vatTaxCode, string(v.Code), v.Base.StringFixed(2), rate.StringFixed(0), v.Amount.StringFixed(2)})
	}
	return out
}

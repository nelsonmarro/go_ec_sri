package sri

import (
	"encoding/xml"
	"strconv"
)

// xmlPurchaseSettlement is the purchase settlement (03), schema version 1.1.0.
type xmlPurchaseSettlement struct {
	XMLName               xml.Name           `xml:"liquidacionCompra"`
	ID                    string             `xml:"id,attr"`
	Version               string             `xml:"version,attr"`
	InfoTributaria        xmlInfoTributaria  `xml:"infoTributaria"`
	InfoLiquidacionCompra xmlSettlementInfo  `xml:"infoLiquidacionCompra"`
	Detalles              []xmlInvoiceLine   `xml:"detalles>detalle"`
	Reembolsos            *xmlReimbursements `xml:"reembolsos"`
	InfoAdicional         *xmlInfoAdicional  `xml:"infoAdicional,omitempty"`
}

type xmlSettlementInfo struct {
	FechaEmision                string               `xml:"fechaEmision"`
	DirEstablecimiento          string               `xml:"dirEstablecimiento,omitempty"`
	ContribuyenteEspecial       string               `xml:"contribuyenteEspecial,omitempty"`
	ObligadoContabilidad        string               `xml:"obligadoContabilidad"`
	TipoIdentificacionProveedor string               `xml:"tipoIdentificacionProveedor"`
	RazonSocialProveedor        string               `xml:"razonSocialProveedor"`
	IdentificacionProveedor     string               `xml:"identificacionProveedor"`
	DireccionProveedor          string               `xml:"direccionProveedor,omitempty"`
	TotalSinImpuestos           string               `xml:"totalSinImpuestos"`
	TotalDescuento              string               `xml:"totalDescuento"`
	CodDocReembolso             string               `xml:"codDocReembolso,omitempty"`
	TotalComprobantesReembolso  string               `xml:"totalComprobantesReembolso,omitempty"`
	TotalBaseImponibleReembolso string               `xml:"totalBaseImponibleReembolso,omitempty"`
	TotalImpuestoReembolso      string               `xml:"totalImpuestoReembolso,omitempty"`
	TotalConImpuestos           []xmlInvoiceTotalTax `xml:"totalConImpuestos>totalImpuesto"`
	ImporteTotal                string               `xml:"importeTotal"`
	Moneda                      string               `xml:"moneda"`
	Pagos                       []xmlInvoicePayment  `xml:"pagos>pago"`
}

// PurchaseSettlementXML validates the settlement and builds its unsigned XML
// (liquidacionCompra, schema 1.1.0). Invalid input returns the
// ValidationErrors of Validate and no XML. When Header.AccessKey is empty a
// key is generated. Lines, totals and texts follow the invoice rules; the
// supplier fills the elements the invoice gives to the buyer, and there is no
// tip.
func PurchaseSettlementXML(p PurchaseSettlement) (Built, error) {
	if err := p.Validate(); err != nil {
		return Built{}, err
	}
	totals := p.Totals()
	key, err := accessKey(p.Header, DocPurchaseSettlement, p.Issuer.RUC)
	if err != nil {
		return Built{}, err
	}
	doc := xmlPurchaseSettlement{
		ID: documentID, Version: "1.1.0",
		InfoTributaria: infoTributaria(p.Issuer, p.Header, DocPurchaseSettlement, key),
		InfoLiquidacionCompra: xmlSettlementInfo{
			FechaEmision:                p.Header.IssueDate.Format(dateLayout),
			DirEstablecimiento:          normalizeText(p.Issuer.EstablishmentAddress),
			ContribuyenteEspecial:       p.Issuer.SpecialTaxpayerNumber,
			ObligadoContabilidad:        siNo(p.Issuer.KeepsAccounting),
			TipoIdentificacionProveedor: string(p.Supplier.IDType),
			RazonSocialProveedor:        buyerName(p.Supplier),
			IdentificacionProveedor:     p.Supplier.ID,
			DireccionProveedor:          normalizeText(p.Supplier.Address),
			TotalSinImpuestos:           totals.Subtotal.StringFixed(2),
			TotalDescuento:              totals.Discount.StringFixed(2),
			ImporteTotal:                totals.Total.StringFixed(2),
			Moneda:                      currency,
		},
	}
	si := &doc.InfoLiquidacionCompra
	si.CodDocReembolso, si.TotalComprobantesReembolso, si.TotalBaseImponibleReembolso, si.TotalImpuestoReembolso = reimbursementTotals(p.Reimbursements)
	doc.Reembolsos = buildReimbursements(p.Reimbursements)
	for _, t := range taxTotals(totals) {
		doc.InfoLiquidacionCompra.TotalConImpuestos = append(doc.InfoLiquidacionCompra.TotalConImpuestos, xmlInvoiceTotalTax(t))
	}
	for _, pay := range p.Payments {
		x := xmlInvoicePayment{FormaPago: pay.Method, Total: pay.Amount.StringFixed(2)}
		if pay.TermDays > 0 {
			x.Plazo, x.UnidadTiempo = strconv.Itoa(pay.TermDays), termUnitDays
		}
		doc.InfoLiquidacionCompra.Pagos = append(doc.InfoLiquidacionCompra.Pagos, x)
	}
	for i, l := range p.Lines {
		doc.Detalles = append(doc.Detalles, xmlInvoiceLine{
			CodigoPrincipal: lineCode(l.Code), CodigoAuxiliar: normalizeText(l.AuxCode),
			Descripcion: normalizeText(l.Description), UnidadMedida: normalizeText(l.Unit),
			Cantidad: l.Quantity.StringFixed(6), PrecioUnitario: l.UnitPrice.StringFixed(6),
			Descuento: l.Discount.StringFixed(2), PrecioTotalSinImpuesto: totals.Lines[i].Subtotal.StringFixed(2),
			Detalles: lineDetails(l), Impuestos: lineTax(l, totals.Lines[i]),
		})
	}
	doc.InfoAdicional = infoAdicional(p.Additional)
	out, err := marshalDocument(doc)
	if err != nil {
		return Built{}, err
	}
	return Built{XML: out, AccessKey: key}, nil
}

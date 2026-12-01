package sri

import (
	"encoding/xml"
	"errors"
	"fmt"
)

// readPurchaseSettlement is what ParsePurchaseSettlement reads. Reembolsos
// only tells whether the block is there.
type readPurchaseSettlement struct {
	XMLName               xml.Name
	InfoTributaria        *xmlInfoTributaria `xml:"infoTributaria"`
	InfoLiquidacionCompra *xmlSettlementInfo `xml:"infoLiquidacionCompra"`
	Detalles              []xmlInvoiceLine   `xml:"detalles>detalle"`
	Reembolsos            *struct{}          `xml:"reembolsos"`
	InfoAdicional         *xmlInfoAdicional  `xml:"infoAdicional"`
}

// ParsedPurchaseSettlement is a purchase settlement read from its XML.
type ParsedPurchaseSettlement struct {
	PurchaseSettlement PurchaseSettlement
	// Totals are the amounts printed in the XML (see ParsedInvoice).
	Totals Totals
	// Authorization is nil for a bare receipt.
	Authorization *AuthorizationInfo
}

// ParsePurchaseSettlement reads a purchase settlement (liquidación de compra
// 03, versions 1.0.0 and 1.1.0) from the bare receipt or its <autorizacion>
// envelope. The same rules as ParseInvoice apply, except that only VAT is
// read: the schema of the 03 has no ICE or IRBPNR, so a line or a total with
// tax code 3 or 5 is an error. A receipt with the reembolsos block is an
// error too: this version does not read it.
func ParsePurchaseSettlement(data []byte) (*ParsedPurchaseSettlement, error) {
	p, err := parsePurchaseSettlement(data)
	if err != nil {
		return nil, fmt.Errorf("no se pudo leer la liquidación de compra: %w", err)
	}
	return p, nil
}

func parsePurchaseSettlement(data []byte) (*ParsedPurchaseSettlement, error) {
	var doc readPurchaseSettlement
	env, err := decodeReceipt(data, &doc)
	if err != nil {
		return nil, err
	}
	const notSettlement = "el XML no es una liquidación de compra (03)"
	if doc.XMLName.Local != "liquidacionCompra" {
		return nil, errors.New(notSettlement)
	}
	r, err := readTributaria(doc.InfoTributaria, DocPurchaseSettlement, notSettlement)
	if err != nil {
		return nil, err
	}
	si := doc.InfoLiquidacionCompra
	if si == nil {
		return nil, errors.New("falta infoLiquidacionCompra")
	}
	if doc.Reembolsos != nil {
		return nil, errors.New("la liquidación de compra tiene reembolsos, que esta versión no lee")
	}
	taxes := make([]taxTotal, len(si.TotalConImpuestos))
	for i, t := range si.TotalConImpuestos {
		taxes[i] = taxTotal(t)
		if err := onlyVAT(t.Codigo, t.CodigoPorcentaje); err != nil {
			return nil, err
		}
	}
	for _, d := range doc.Detalles {
		for _, t := range d.Impuestos {
			if err := onlyVAT(t.Codigo, t.CodigoPorcentaje); err != nil {
				return nil, err
			}
		}
	}
	ps := PurchaseSettlement{Header: r.header, Issuer: r.issuer, Additional: readAdditional(doc.InfoAdicional)}
	if ps.Header.IssueDate, err = readDate(si.FechaEmision); err != nil {
		return nil, err
	}
	var totals Totals
	if err := readTaxTotals(&totals, taxes); err != nil {
		return nil, err
	}
	if totals.Subtotal, err = readAmount(si.TotalSinImpuestos); err != nil {
		return nil, err
	}
	if totals.Discount, err = readAmount(si.TotalDescuento); err != nil {
		return nil, err
	}
	if totals.Total, err = readAmount(si.ImporteTotal); err != nil {
		return nil, err
	}
	ps.Issuer.EstablishmentAddress = trim(si.DirEstablecimiento)
	ps.Issuer.SpecialTaxpayerNumber = trim(si.ContribuyenteEspecial)
	ps.Issuer.KeepsAccounting = trim(si.ObligadoContabilidad) == "SI"
	ps.Supplier = Party{IDType: IDType(trim(si.TipoIdentificacionProveedor)), ID: trim(si.IdentificacionProveedor),
		Name: trim(si.RazonSocialProveedor), Address: trim(si.DireccionProveedor)}
	for _, d := range doc.Detalles {
		l, lt, err := readLine(d.CodigoPrincipal, d.CodigoAuxiliar, d.Descripcion, d.Cantidad, d.PrecioUnitario, d.Descuento, d.PrecioTotalSinImpuesto, d.Impuestos)
		if err != nil {
			return nil, err
		}
		ps.Lines = append(ps.Lines, l)
		totals.Lines = append(totals.Lines, lt)
	}
	for _, p := range si.Pagos {
		pay, err := readPayment(p)
		if err != nil {
			return nil, err
		}
		ps.Payments = append(ps.Payments, pay)
	}
	info, err := env.info(r)
	if err != nil {
		return nil, err
	}
	return &ParsedPurchaseSettlement{PurchaseSettlement: ps, Totals: totals, Authorization: info}, nil
}

// onlyVAT refuses an ICE or IRBPNR code: the schema of the 03 does not admit
// them. Any other unknown code is refused later by the shared readers.
func onlyVAT(codigo, pct string) error {
	if k := TaxKind(trim(codigo)); k == TaxICE || k == TaxIRBPNR {
		return fmt.Errorf("la liquidación de compra tiene un impuesto que su esquema no admite: %q", trim(codigo)+"/"+trim(pct))
	}
	return nil
}

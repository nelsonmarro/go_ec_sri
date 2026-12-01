package sri

import (
	"encoding/xml"
	"strconv"
)

// xmlDebitNote is the debit note (05), schema version 1.0.0.
type xmlDebitNote struct {
	XMLName        xml.Name          `xml:"notaDebito"`
	ID             string            `xml:"id,attr"`
	Version        string            `xml:"version,attr"`
	InfoTributaria xmlInfoTributaria `xml:"infoTributaria"`
	InfoNotaDebito xmlDebitNoteInfo  `xml:"infoNotaDebito"`
	Motivos        []xmlDebitReason  `xml:"motivos>motivo"`
	InfoAdicional  *xmlInfoAdicional `xml:"infoAdicional,omitempty"`
}

type xmlDebitNoteInfo struct {
	FechaEmision                string              `xml:"fechaEmision"`
	DirEstablecimiento          string              `xml:"dirEstablecimiento,omitempty"`
	TipoIdentificacionComprador string              `xml:"tipoIdentificacionComprador"`
	RazonSocialComprador        string              `xml:"razonSocialComprador"`
	IdentificacionComprador     string              `xml:"identificacionComprador"`
	ContribuyenteEspecial       string              `xml:"contribuyenteEspecial,omitempty"`
	ObligadoContabilidad        string              `xml:"obligadoContabilidad"`
	CodDocModificado            string              `xml:"codDocModificado"`
	NumDocModificado            string              `xml:"numDocModificado"`
	FechaEmisionDocSustento     string              `xml:"fechaEmisionDocSustento"`
	TotalSinImpuestos           string              `xml:"totalSinImpuestos"`
	Impuestos                   []xmlLineTax        `xml:"impuestos>impuesto"`
	ValorTotal                  string              `xml:"valorTotal"`
	Pagos                       []xmlInvoicePayment `xml:"pagos>pago"`
}

type xmlDebitReason struct {
	Razon string `xml:"razon"`
	Valor string `xml:"valor"`
}

// DebitNoteXML validates the debit note and builds its unsigned XML
// (notaDebito, schema 1.0.0) for the invoice it modifies. Invalid input
// returns the ValidationErrors of Validate and no XML. When Header.AccessKey
// is empty a key is generated with a random numeric code (crypto/rand).
//
// The impuestos print the ICE (with the rate given), the VAT once per entry
// of n.VAT in the order of table 17 over the base given, then the IRBPNR;
// valorTotal is the total with all of them.
// ModifiedDate is printed as a calendar date in its own location.
func DebitNoteXML(n DebitNote) (Built, error) {
	if err := n.Validate(); err != nil {
		return Built{}, err
	}
	totals := n.Totals()
	key, err := accessKey(n.Header, DocDebitNote, n.Issuer.RUC)
	if err != nil {
		return Built{}, err
	}
	doc := xmlDebitNote{
		ID: documentID, Version: "1.0.0",
		InfoTributaria: infoTributaria(n.Issuer, n.Header, DocDebitNote, key),
		InfoNotaDebito: xmlDebitNoteInfo{
			FechaEmision:                n.Header.IssueDate.Format(dateLayout),
			DirEstablecimiento:          normalizeText(n.Issuer.EstablishmentAddress),
			TipoIdentificacionComprador: string(n.Buyer.IDType),
			RazonSocialComprador:        buyerName(n.Buyer),
			IdentificacionComprador:     n.Buyer.ID,
			ContribuyenteEspecial:       n.Issuer.SpecialTaxpayerNumber,
			ObligadoContabilidad:        siNo(n.Issuer.KeepsAccounting),
			CodDocModificado:            string(DocInvoice),
			NumDocModificado:            n.ModifiedNumber,
			FechaEmisionDocSustento:     n.ModifiedDate.Format(dateLayout),
			TotalSinImpuestos:           totals.Subtotal.StringFixed(2),
			ValorTotal:                  totals.Total.StringFixed(2),
		},
	}
	rates := map[[2]string]string{}
	for _, o := range n.OtherTaxes {
		rates[[2]string{string(o.Kind), o.Code}] = o.Rate.String()
	}
	for _, t := range taxTotals(totals) {
		if t.Codigo != vatTaxCode { // ICE and IRBPNR print the rate given
			t.Tarifa = rates[[2]string{t.Codigo, t.CodigoPorcentaje}]
		}
		doc.InfoNotaDebito.Impuestos = append(doc.InfoNotaDebito.Impuestos, xmlLineTax{
			Codigo: t.Codigo, CodigoPorcentaje: t.CodigoPorcentaje, Tarifa: t.Tarifa, BaseImponible: t.BaseImponible, Valor: t.Valor,
		})
	}
	for _, p := range n.Payments {
		pay := xmlInvoicePayment{FormaPago: p.Method, Total: p.Amount.StringFixed(2)}
		if p.TermDays > 0 {
			pay.Plazo, pay.UnidadTiempo = strconv.Itoa(p.TermDays), termUnitDays
		}
		doc.InfoNotaDebito.Pagos = append(doc.InfoNotaDebito.Pagos, pay)
	}
	for _, r := range n.Reasons {
		doc.Motivos = append(doc.Motivos, xmlDebitReason{Razon: normalizeText(r.Reason), Valor: r.Amount.StringFixed(2)})
	}
	doc.InfoAdicional = infoAdicional(n.Additional)
	out, err := marshalDocument(doc)
	if err != nil {
		return Built{}, err
	}
	return Built{XML: out, AccessKey: key}, nil
}

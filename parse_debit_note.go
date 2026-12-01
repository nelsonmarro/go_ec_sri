package sri

import (
	"encoding/xml"
	"errors"
	"fmt"
)

type readDebitNote struct {
	XMLName        xml.Name
	InfoTributaria *xmlInfoTributaria `xml:"infoTributaria"`
	InfoNotaDebito *xmlDebitNoteInfo  `xml:"infoNotaDebito"`
	Motivos        []xmlDebitReason   `xml:"motivos>motivo"`
	InfoAdicional  *xmlInfoAdicional  `xml:"infoAdicional"`
}

// ParsedDebitNote is a debit note read from its XML.
type ParsedDebitNote struct {
	DebitNote DebitNote
	// Totals are the amounts printed in the XML; Lines is empty.
	Totals Totals
	// Authorization is nil for a bare receipt.
	Authorization *AuthorizationInfo
}

// ParseDebitNote reads a debit note (nota de débito 05, version 1.0.0) that
// modifies an invoice (codDocModificado 01). The same rules as ParseInvoice
// apply: every VAT code of table 17 is read, ICE and IRBPNR go to
// Totals.OtherTaxes, and Totals holds the amounts as printed, not recomputed.
//
// A reason does not carry its VAT code in the XML. When the note prints a
// single VAT code, every reason receives it; when it prints several,
// DebitReason.VAT stays empty and the reliable amounts are the ones in Totals.
func ParseDebitNote(data []byte) (*ParsedDebitNote, error) {
	p, err := parseDebitNote(data)
	if err != nil {
		return nil, fmt.Errorf("no se pudo leer la nota de débito: %w", err)
	}
	return p, nil
}

func parseDebitNote(data []byte) (*ParsedDebitNote, error) {
	var doc readDebitNote
	env, err := decodeReceipt(data, &doc)
	if err != nil {
		return nil, err
	}
	if doc.XMLName.Local != "notaDebito" {
		return nil, errors.New("el XML no es una nota de débito (05)")
	}
	r, err := readTributaria(doc.InfoTributaria, DocDebitNote, "el XML no es una nota de débito (05)")
	if err != nil {
		return nil, err
	}
	ni := doc.InfoNotaDebito
	if ni == nil {
		return nil, errors.New("falta infoNotaDebito")
	}
	if trim(ni.CodDocModificado) != string(DocInvoice) {
		return nil, errors.New("la nota de débito no modifica una factura (01)")
	}
	n := DebitNote{Header: r.header, Issuer: r.issuer, Additional: readAdditional(doc.InfoAdicional),
		ModifiedNumber: trim(ni.NumDocModificado)}
	if n.Header.IssueDate, err = readDate(ni.FechaEmision); err != nil {
		return nil, err
	}
	if n.ModifiedDate, err = readDate(ni.FechaEmisionDocSustento); err != nil {
		return nil, err
	}
	var totals Totals
	taxes := make([]taxTotal, len(ni.Impuestos))
	for i, t := range ni.Impuestos {
		taxes[i] = taxTotal{Codigo: t.Codigo, CodigoPorcentaje: t.CodigoPorcentaje, Tarifa: t.Tarifa, BaseImponible: t.BaseImponible, Valor: t.Valor}
	}
	if err := readTaxTotals(&totals, taxes); err != nil {
		return nil, err
	}
	if totals.Subtotal, err = readAmount(ni.TotalSinImpuestos); err != nil {
		return nil, err
	}
	if totals.Total, err = readAmount(ni.ValorTotal); err != nil {
		return nil, err
	}
	n.Issuer.EstablishmentAddress = trim(ni.DirEstablecimiento)
	n.Issuer.SpecialTaxpayerNumber = trim(ni.ContribuyenteEspecial)
	n.Issuer.KeepsAccounting = trim(ni.ObligadoContabilidad) == "SI"
	n.Buyer = Party{IDType: IDType(trim(ni.TipoIdentificacionComprador)), ID: trim(ni.IdentificacionComprador),
		Name: trim(ni.RazonSocialComprador)}
	for _, p := range ni.Pagos {
		pay, err := readPayment(p)
		if err != nil {
			return nil, err
		}
		n.Payments = append(n.Payments, pay)
	}
	var only VATCode
	if len(totals.VAT) == 1 {
		only = totals.VAT[0].Code
	}
	for _, m := range doc.Motivos {
		amount, err := readAmount(m.Valor)
		if err != nil {
			return nil, err
		}
		n.Reasons = append(n.Reasons, DebitReason{Reason: trim(m.Razon), Amount: amount, VAT: only})
	}
	info, err := env.info(r)
	if err != nil {
		return nil, err
	}
	return &ParsedDebitNote{DebitNote: n, Totals: totals, Authorization: info}, nil
}

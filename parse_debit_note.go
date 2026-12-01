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
	// Unmodeled lists, in document order and without repeats, what the receipt
	// carries and the library does not model: the path of every element outside
	// the reader's known set (the local names of the elements below the root
	// joined with "/", the root itself omitted; only the outermost element of a
	// subtree), then, after the paths, notes (always with the "note:" prefix)
	// for what is read but would not be issued again as it was. It is nil for
	// every receipt the library issues. When it is not empty, issuing the parsed
	// value again does not reproduce the receipt. The paths and the notes are
	// described in unmodeled.go.
	Unmodeled []string
}

// ParseDebitNote reads a debit note (nota de débito 05, version 1.0.0) that
// modifies an invoice (codDocModificado 01). The same rules as ParseInvoice
// apply: every VAT code of table 17 is read, ICE and IRBPNR go to
// Totals.OtherTaxes, and Totals holds the amounts as printed, not recomputed.
//
// DebitNote.VAT holds the code and base of every VAT printed, in the order of
// table 17, and DebitNote.OtherTaxes the ICE and IRBPNR as printed (with their
// tarifa), so the note read can be validated and issued again. On re-issue the
// VAT is computed again from those bases: a note whose printed VAT is a cent
// away from base × rate does not re-issue as it was (Totals keeps what was
// printed, and the payments no longer add up to the computed total); Unmodeled
// then holds "note:debit-note-printed-vat-differs". Any tax code that is not a
// VAT of table 17, an ICE or an IRBPNR is an error.
//
// Reproducible reports whether issuing the parsed value again reproduces what
// was read: Unmodeled is empty and the value passes Validate.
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
	for _, t := range ni.Impuestos {
		if kind, _ := classifyTax(t.Codigo, t.CodigoPorcentaje); kind == TaxICE || kind == TaxIRBPNR {
			tax, err := readLineTax(kind, t) // keeps the printed tarifa
			if err != nil {
				return nil, err
			}
			n.OtherTaxes = append(n.OtherTaxes, tax)
		}
	}
	for _, v := range totals.VAT {
		n.VAT = append(n.VAT, VATBase{Code: v.Code, Base: v.Base})
	}
	for _, m := range doc.Motivos {
		amount, err := readAmount(m.Valor)
		if err != nil {
			return nil, err
		}
		n.Reasons = append(n.Reasons, DebitReason{Reason: trim(m.Razon), Amount: amount})
	}
	info, err := env.info(r)
	if err != nil {
		return nil, err
	}
	var notes []string
	if debitNoteVATDiffers(n, totals) {
		notes = append(notes, UnmodeledNoteDebitNoteVATDiffers)
	}
	if totalsDiffer(totals, n.Totals(), vatMerged(taxes, totals), totalsScope{}) {
		notes = append(notes, UnmodeledNoteTotalsDiffer)
	}
	if tributariaNotKept(doc.InfoTributaria) || notYesNo(ni.ObligadoContabilidad) || paymentsNotKept(ni.Pagos, n.Payments) || vatTarifaNotKept(taxes) {
		notes = append(notes, UnmodeledNoteValueNotKept)
	}
	return &ParsedDebitNote{DebitNote: n, Totals: totals, Authorization: info,
		Unmodeled: unmodeledElements(env, knownDebitNote, notes...)}, nil
}

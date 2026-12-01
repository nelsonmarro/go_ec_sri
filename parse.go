package sri

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/shopspring/decimal"
)

// Reading the authorized XML: the six Parse functions (ParseInvoice,
// ParseCreditNote, ParseDebitNote, ParsePurchaseSettlement,
// ParseDeliveryGuide and ParseWithholding) accept the bare receipt or the <autorizacion> envelope (the
// receipt in CDATA or as escaped text, at any nesting, as the SRI answers it),
// in UTF-8 or ISO-8859-1. They only turn the XML into the library types: they
// do not validate the document (call Validate for that) and they do not check
// the signature.

// readInvoice is what ParseInvoice reads; the root element is checked apart so
// a wrong document gets a clear error. Unknown elements are not an error: they
// are listed in Unmodeled.
type readInvoice struct {
	XMLName        xml.Name
	InfoTributaria *xmlInfoTributaria `xml:"infoTributaria"`
	InfoFactura    *xmlInvoiceInfo    `xml:"infoFactura"`
	Detalles       []xmlInvoiceLine   `xml:"detalles>detalle"`
	Reembolsos     []xmlReimbursement `xml:"reembolsos>reembolsoDetalle"`
	InfoAdicional  *xmlInfoAdicional  `xml:"infoAdicional"`
}

type readCreditNote struct {
	XMLName         xml.Name
	InfoTributaria  *xmlInfoTributaria  `xml:"infoTributaria"`
	InfoNotaCredito *xmlCreditNoteInfo  `xml:"infoNotaCredito"`
	Detalles        []xmlCreditNoteLine `xml:"detalles>detalle"`
	InfoAdicional   *xmlInfoAdicional   `xml:"infoAdicional"`
}

// ParsedInvoice is an invoice read from its XML.
type ParsedInvoice struct {
	Invoice Invoice
	// Totals are the amounts printed in the XML, the ones the SRI authorized,
	// not a recomputation from the lines.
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

// ParseInvoice reads an invoice (factura 01, versions 1.0.0 and 1.1.0) from
// the bare receipt or its <autorizacion> envelope; Authorization is nil for a
// bare receipt. An envelope must be authorized: entries whose estado is not
// AUTORIZADO are skipped and, when none is, it is an error.
//
// Every VAT code of table 17 is read, and the ICE and IRBPNR of lines and
// totals are read as printed (Line.OtherTaxes, Totals.OtherTaxes), never
// recomputed; any other tax code is an error. Totals.Subtotal is the printed
// totalSinImpuestos. Some data cannot come back as it was built:
//   - calendar dates come back at midnight in Ecuador's time;
//   - the buyer's email and phone are not in the XML (they stay in
//     Additional when the issuer wrote them there);
//   - the two RIMPE legends of annex 22 read as their regime; any other
//     non-empty legend reads as RimpeEntrepreneur;
//   - a payment term in months counts 30 days per month;
//   - amounts keep the scale written in the XML (2.000000 equals 2).
//
// Invoice.Export is set when the XML has comercioExterior (a charge that is
// not printed reads as zero) and Totals.ExportCharges is their sum;
// Invoice.DeliveryGuideNumber is the printed guiaRemision. The vouchers of the
// reembolsos block are read into Invoice.Reimbursements (the number is
// rebuilt as 001-002-000000045). The four reimbursement totals are not kept:
// they are derived from the vouchers and checked against them (a printed one
// that is not their sum is an error); compensacionesReembolso is not
// modelled: it reads and is listed in Unmodeled.
//
// ParsedInvoice.Unmodeled lists the elements of the XSD the library does not
// model (subsidy, compensations, rise, maquinaFiscal, tipoNegociable,
// otrosRubrosTerceros, retenciones, ...) by path, an empty reembolsos block,
// and, as "note:export-elements-without-comercioExterior", export elements
// printed without comercioExterior (they are dropped). The same applies to
// the other five readers, which also add "note:printed-totals-differ" when the
// printed totals are not what the parsed value computes (invoice, credit note,
// debit note and purchase settlement) and "note:value-not-kept-on-reissue" for
// a value that re-issuing prints differently (a moneda other than DOLAR, an
// unknown RIMPE legend, a payment term in months, ...).
//
// Errors start with a Spanish sentence; the XML decoder's own detail, in
// English, may follow in parentheses.
//
// Reproducible reports whether issuing the parsed value again reproduces what
// was read: Unmodeled is empty and the value passes Validate.
func ParseInvoice(data []byte) (*ParsedInvoice, error) {
	p, err := parseInvoice(data)
	if err != nil {
		return nil, fmt.Errorf("no se pudo leer la factura: %w", err)
	}
	return p, nil
}

func parseInvoice(data []byte) (*ParsedInvoice, error) {
	var doc readInvoice
	env, err := decodeReceipt(data, &doc)
	if err != nil {
		return nil, err
	}
	if doc.XMLName.Local != "factura" {
		return nil, errors.New("el XML no es una factura (01)")
	}
	r, err := readTributaria(doc.InfoTributaria, DocInvoice, "el XML no es una factura (01)")
	if err != nil {
		return nil, err
	}
	fi := doc.InfoFactura
	if fi == nil {
		return nil, errors.New("falta infoFactura")
	}
	inv := Invoice{Header: r.header, Issuer: r.issuer, Additional: readAdditional(doc.InfoAdicional)}
	if inv.Header.IssueDate, err = readDate(fi.FechaEmision); err != nil {
		return nil, err
	}
	var totals Totals
	taxes := make([]taxTotal, len(fi.TotalConImpuestos))
	for i, t := range fi.TotalConImpuestos {
		taxes[i] = taxTotal(t)
	}
	if err := readTaxTotals(&totals, taxes); err != nil {
		return nil, err
	}
	if totals.Subtotal, err = readAmount(fi.TotalSinImpuestos); err != nil {
		return nil, err
	}
	if totals.Discount, err = readAmount(fi.TotalDescuento); err != nil {
		return nil, err
	}
	if totals.Total, err = readAmount(fi.ImporteTotal); err != nil {
		return nil, err
	}
	if trim(fi.Propina) != "" {
		if inv.Tip, err = readAmount(fi.Propina); err != nil {
			return nil, err
		}
	}
	totals.Tip = inv.Tip
	inv.DeliveryGuideNumber = trim(fi.GuiaRemision)
	if trim(fi.ComercioExterior) != "" {
		if inv.Export, err = readExport(fi); err != nil {
			return nil, err
		}
		totals.ExportCharges = inv.Totals().ExportCharges
	}
	if inv.Reimbursements, err = readReimbursements(doc.Reembolsos,
		fi.CodDocReembolso, fi.TotalComprobantesReembolso, fi.TotalBaseImponibleReembolso, fi.TotalImpuestoReembolso); err != nil {
		return nil, err
	}
	inv.Issuer.EstablishmentAddress = trim(fi.DirEstablecimiento)
	inv.Issuer.SpecialTaxpayerNumber = trim(fi.ContribuyenteEspecial)
	inv.Issuer.KeepsAccounting = trim(fi.ObligadoContabilidad) == "SI"
	inv.Buyer = Party{IDType: IDType(trim(fi.TipoIdentificacionComprador)), ID: trim(fi.IdentificacionComprador),
		Name: trim(fi.RazonSocialComprador), Address: trim(fi.DireccionComprador)}
	for _, d := range doc.Detalles {
		l, lt, err := readLine(d.CodigoPrincipal, d.CodigoAuxiliar, d.Descripcion, d.UnidadMedida, d.Cantidad, d.PrecioUnitario, d.Descuento, d.PrecioTotalSinImpuesto, d.Detalles, d.Impuestos)
		if err != nil {
			return nil, err
		}
		inv.Lines = append(inv.Lines, l)
		totals.Lines = append(totals.Lines, lt)
	}
	for _, p := range fi.Pagos {
		pay, err := readPayment(p)
		if err != nil {
			return nil, err
		}
		inv.Payments = append(inv.Payments, pay)
	}
	info, err := env.info(r)
	if err != nil {
		return nil, err
	}
	var notes []string
	if exportElementsWithoutBlock(fi) {
		notes = append(notes, UnmodeledNoteExportWithoutComercioExterior)
	}
	if totalsDiffer(totals, inv.Totals(), vatMerged(taxes, totals), totalsScope{discount: true, vat: true, lineVAT: true, total: true}) {
		notes = append(notes, UnmodeledNoteTotalsDiffer)
	}
	if trim(fi.Moneda) != currency || tributariaNotKept(doc.InfoTributaria) || notYesNo(fi.ObligadoContabilidad) ||
		(trim(fi.ComercioExterior) != "" && trim(fi.ComercioExterior) != exportKind) || paymentsNotKept(fi.Pagos, inv.Payments) ||
		vatTarifaNotKept(taxes, lineTaxes(doc.Detalles, func(d xmlInvoiceLine) []xmlLineTax { return d.Impuestos })...) || emptyItemCode(inv.Lines) {
		notes = append(notes, UnmodeledNoteValueNotKept)
	}
	return &ParsedInvoice{Invoice: inv, Totals: totals, Authorization: info,
		Unmodeled: unmodeledElements(env, knownInvoice, notes...)}, nil
}

// ParseCreditNote reads a credit note (nota de crédito 04, versions 1.0.0 and
// 1.1.0) that modifies an invoice. The same rules as ParseInvoice apply (all
// VAT codes, ICE and IRBPNR as printed); the credit note prints no total
// discount, so Totals.Discount is the sum of the printed line discounts.
//
// A printed VAT that is one cent away from the computed one, over the same
// base, is kept in CreditNote.ExactVAT so that CreditNoteXML(parsed.CreditNote)
// prints that VAT total again. Only the total of each rate is kept: the VAT of
// each line is spread again by the library, so the lines of a note written by
// another system may carry the cent on a different line. If the printed VAT is
// further away (or the base differs) ExactVAT stays empty: the document still
// reads, Totals has the printed amounts and the re-issue prints the computed
// VAT. Compare Totals with CreditNote.Totals() to see whether they differ.
// Unmodeled says it too: "note:credit-note-printed-vat-not-kept" when a VAT
// printed is not what the re-issue prints, and
// "note:credit-note-line-vat-spread-differs" when the VAT printed on the lines
// is not the spread the library makes.
//
// Reproducible reports whether issuing the parsed value again reproduces what
// was read: Unmodeled is empty and the value passes Validate.
func ParseCreditNote(data []byte) (*ParsedCreditNote, error) {
	p, err := parseCreditNote(data)
	if err != nil {
		return nil, fmt.Errorf("no se pudo leer la nota de crédito: %w", err)
	}
	return p, nil
}

// ParsedCreditNote is a credit note read from its XML.
type ParsedCreditNote struct {
	CreditNote CreditNote
	// Totals are the amounts printed in the XML (see ParsedInvoice).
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

func parseCreditNote(data []byte) (*ParsedCreditNote, error) {
	var doc readCreditNote
	env, err := decodeReceipt(data, &doc)
	if err != nil {
		return nil, err
	}
	if doc.XMLName.Local != "notaCredito" {
		return nil, errors.New("el XML no es una nota de crédito (04)")
	}
	r, err := readTributaria(doc.InfoTributaria, DocCreditNote, "el XML no es una nota de crédito (04)")
	if err != nil {
		return nil, err
	}
	ni := doc.InfoNotaCredito
	if ni == nil {
		return nil, errors.New("falta infoNotaCredito")
	}
	if trim(ni.CodDocModificado) != string(DocInvoice) {
		return nil, errors.New("la nota de crédito no modifica una factura (01)")
	}
	cn := CreditNote{Header: r.header, Issuer: r.issuer, Additional: readAdditional(doc.InfoAdicional),
		ModifiedNumber: trim(ni.NumDocModificado), Reason: trim(ni.Motivo)}
	if cn.Header.IssueDate, err = readDate(ni.FechaEmision); err != nil {
		return nil, err
	}
	if cn.ModifiedDate, err = readDate(ni.FechaEmisionDocSustento); err != nil {
		return nil, err
	}
	var totals Totals
	taxes := make([]taxTotal, len(ni.TotalConImpuestos))
	for i, t := range ni.TotalConImpuestos {
		taxes[i] = taxTotal{Codigo: t.Codigo, CodigoPorcentaje: t.CodigoPorcentaje, BaseImponible: t.BaseImponible, Valor: t.Valor}
	}
	if err := readTaxTotals(&totals, taxes); err != nil {
		return nil, err
	}
	if totals.Subtotal, err = readAmount(ni.TotalSinImpuestos); err != nil {
		return nil, err
	}
	if totals.Total, err = readAmount(ni.ValorModificacion); err != nil {
		return nil, err
	}
	cn.Issuer.EstablishmentAddress = trim(ni.DirEstablecimiento)
	cn.Issuer.SpecialTaxpayerNumber = trim(ni.ContribuyenteEspecial)
	cn.Issuer.KeepsAccounting = trim(ni.ObligadoContabilidad) == "SI"
	cn.Buyer = Party{IDType: IDType(trim(ni.TipoIdentificacionComprador)), ID: trim(ni.IdentificacionComprador),
		Name: trim(ni.RazonSocialComprador)}
	for _, d := range doc.Detalles {
		l, lt, err := readLine(d.CodigoInterno, d.CodigoAdicional, d.Descripcion, "", d.Cantidad, d.PrecioUnitario, d.Descuento, d.PrecioTotalSinImpuesto, d.Detalles, d.Impuestos)
		if err != nil {
			return nil, err
		}
		cn.Lines = append(cn.Lines, l)
		totals.Lines = append(totals.Lines, lt)
		// The credit note prints no total discount: it is the sum of the
		// printed line discounts.
		totals.Discount = totals.Discount.Add(l.Discount)
	}
	info, err := env.info(r)
	if err != nil {
		return nil, err
	}
	cn.ExactVAT = printedExactVAT(cn.Totals(), totals)
	var notes []string
	if vat, spread := creditNoteDiffers(cn, totals); vat || spread {
		if vat {
			notes = append(notes, UnmodeledNoteCreditNoteVATNotKept)
		}
		if spread {
			notes = append(notes, UnmodeledNoteCreditNoteLineVATSpread)
		}
	}
	if totalsDiffer(totals, cn.Totals(), vatMerged(taxes, totals), totalsScope{}) {
		notes = append(notes, UnmodeledNoteTotalsDiffer)
	}
	if trim(ni.Moneda) != currency || tributariaNotKept(doc.InfoTributaria) || notYesNo(ni.ObligadoContabilidad) ||
		vatTarifaNotKept(taxes, lineTaxes(doc.Detalles, func(d xmlCreditNoteLine) []xmlLineTax { return d.Impuestos })...) || emptyItemCode(cn.Lines) {
		notes = append(notes, UnmodeledNoteValueNotKept)
	}
	return &ParsedCreditNote{CreditNote: cn, Totals: totals, Authorization: info,
		Unmodeled: unmodeledElements(env, knownCreditNote, notes...)}, nil
}

// printedExactVAT returns the ExactVAT that makes a re-issued credit note
// print the VAT it was read with: for each printed VAT entry of a positive
// rate whose base is positive and equals the computed one and whose amount is not the computed
// one but at most one cent away from it (the same limit Validate enforces).
// Anything else is left out: the re-issue then prints the computed VAT and the
// printed amounts stay in ParsedCreditNote.Totals.
func printedExactVAT(computed, printed Totals) []VATAmount {
	var exact []VATAmount
	for _, v := range printed.VAT {
		rate, known := v.Code.Rate()
		if !known || !rate.IsPositive() || !v.Base.IsPositive() || !computed.VATBase(v.Code).Equal(v.Base) {
			continue
		}
		diff := v.Amount.Sub(computed.VATOf(v.Code)).Abs()
		if diff.IsPositive() && !diff.GreaterThan(oneCent) {
			exact = append(exact, VATAmount{Code: v.Code, Amount: v.Amount})
		}
	}
	return exact
}

// tributaria is what infoTributaria gives: the header (without the issue
// date, which lives in the info block), the issuer and the access key fields.
type tributaria struct {
	header Header
	issuer Issuer
	parts  AccessKeyParts
}

// readTributaria reads infoTributaria and checks that it is a doc and that
// its access key is valid and belongs to it (same RUC and type).
func readTributaria(it *xmlInfoTributaria, doc DocType, wrongType string) (tributaria, error) {
	if it == nil || trim(it.CodDoc) != string(doc) {
		return tributaria{}, errors.New(wrongType)
	}
	key := trim(it.ClaveAcceso)
	parts, err := ParseAccessKey(key)
	if err != nil {
		return tributaria{}, err
	}
	ruc := trim(it.Ruc)
	if parts.RUC != ruc || parts.Doc != doc {
		return tributaria{}, errors.New("la clave de acceso no corresponde al comprobante")
	}
	var env Environment
	switch trim(it.Ambiente) {
	case "1":
		env = EnvironmentTest
	case "2":
		env = EnvironmentProduction
	default:
		return tributaria{}, fmt.Errorf("el ambiente no es válido: %q", trim(it.Ambiente))
	}
	return tributaria{
		header: Header{Environment: env, Establishment: trim(it.Estab), EmissionPoint: trim(it.PtoEmi),
			Sequential: trim(it.Secuencial), AccessKey: key},
		issuer: Issuer{RUC: ruc, BusinessName: trim(it.RazonSocial), TradeName: trim(it.NombreComercial),
			MainAddress: trim(it.DirMatriz), WithholdingAgentResolution: trim(it.AgenteRetencion),
			Rimpe: readRimpe(it.ContribuyenteRimpe)},
		parts: parts,
	}, nil
}

// readExport reads the foreign-trade elements of infoFactura; a charge that is
// not printed reads as zero (the schema makes each optional).
func readExport(fi *xmlInvoiceInfo) (*Export, error) {
	e := &Export{
		Incoterm: trim(fi.IncoTermFactura), TotalIncoterm: trim(fi.IncoTermTotalSinImpuestos),
		IncotermPlace: trim(fi.LugarIncoTerm), LoadingPort: trim(fi.PuertoEmbarque), DestinationPort: trim(fi.PuertoDestino),
		OriginCountry: trim(fi.PaisOrigen), DestinationCountry: trim(fi.PaisDestino), AcquisitionCountry: trim(fi.PaisAdquisicion),
	}
	for _, c := range []struct {
		text string
		dst  *decimal.Decimal
	}{{fi.FleteInternacional, &e.Freight}, {fi.SeguroInternacional, &e.Insurance}, {fi.GastosAduaneros, &e.Customs}, {fi.GastosTransporteOtros, &e.OtherTransport}} {
		if trim(c.text) == "" {
			continue
		}
		d, err := readAmount(c.text)
		if err != nil {
			return nil, err
		}
		*c.dst = d
	}
	return e, nil
}

// readRimpe maps the RIMPE legend: the negocio popular legend of annex 22
// (or any text containing NEGOCIO POPULAR) reads as RimpePopularBusiness and
// any other non-empty legend as RimpeEntrepreneur.
func readRimpe(legend string) RimpeRegime {
	switch l := strings.ToUpper(trim(legend)); {
	case l == "":
		return RimpeNone
	case strings.Contains(l, "NEGOCIO POPULAR"):
		return RimpePopularBusiness
	default:
		return RimpeEntrepreneur
	}
}

// readLine reads an invoice or credit note item with its printed subtotal
// and taxes. It has exactly one VAT (any code of table 17; a tarifa, when
// written, must agree with the code, except for code 8, which takes any
// number) and may have ICE and IRBPNR, which are read as printed.
func readLine(code, aux, description, unit, qty, price, discount, subtotal string, details *xmlDetallesAdicionales, taxes []xmlLineTax) (Line, LineTotals, error) {
	l := Line{Code: trim(code), AuxCode: trim(aux), Description: trim(description), Unit: trim(unit)}
	if details != nil {
		for _, d := range details.Det {
			l.Details = append(l.Details, AdditionalField{Name: trim(d.Nombre), Value: trim(d.Valor)})
		}
	}
	var lt LineTotals
	var err error
	for _, f := range []struct {
		dst *decimal.Decimal
		src string
	}{{&l.Quantity, qty}, {&l.UnitPrice, price}, {&l.Discount, discount}, {&lt.Subtotal, subtotal}} {
		if *f.dst, err = readAmount(f.src); err != nil {
			return Line{}, LineTotals{}, err
		}
	}
	var vats []xmlLineTax
	for _, t := range taxes {
		switch kind, _ := classifyTax(t.Codigo, t.CodigoPorcentaje); kind {
		case TaxVAT:
			vats = append(vats, t)
		case TaxICE, TaxIRBPNR:
			lt2, err := readLineTax(kind, t)
			if err != nil {
				return Line{}, LineTotals{}, err
			}
			l.OtherTaxes = append(l.OtherTaxes, lt2)
		default:
			return Line{}, LineTotals{}, otherTax("un ítem", t.Codigo, t.CodigoPorcentaje)
		}
	}
	switch {
	case len(vats) == 0:
		return Line{}, LineTotals{}, errors.New("un ítem no tiene IVA")
	case len(vats) > 1:
		return Line{}, LineTotals{}, errors.New("un ítem tiene más de un IVA")
	}
	t := vats[0]
	vc := VATCode(trim(t.CodigoPorcentaje))
	if tarifa := trim(t.Tarifa); tarifa != "" {
		d, err := decimal.NewFromString(tarifa)
		rate, _ := vc.Rate()
		if err != nil || (vc != VATDifferentiated && !d.Equal(rate)) {
			return Line{}, LineTotals{}, fmt.Errorf("la tarifa de IVA no es válida: %q", tarifa)
		}
	}
	l.VAT = vc
	if lt.VATBase, err = readAmount(t.BaseImponible); err != nil {
		return Line{}, LineTotals{}, err
	}
	if lt.IVA, err = readAmount(t.Valor); err != nil {
		return Line{}, LineTotals{}, err
	}
	return l, lt, nil
}

// readLineTax reads the ICE or IRBPNR of a line exactly as printed.
func readLineTax(kind TaxKind, t xmlLineTax) (Tax, error) {
	out := Tax{Kind: kind, Code: trim(t.CodigoPorcentaje)}
	var err error
	if trim(t.Tarifa) != "" {
		if out.Rate, err = readAmount(t.Tarifa); err != nil {
			return Tax{}, err
		}
	}
	if out.Base, err = readAmount(t.BaseImponible); err != nil {
		return Tax{}, err
	}
	if out.Amount, err = readAmount(t.Valor); err != nil {
		return Tax{}, err
	}
	return out, nil
}

// classifyTax says what a codigo/codigoPorcentaje pair is: a VAT of table 17
// (TaxVAT), an ICE (TaxICE), an IRBPNR (TaxIRBPNR) or none of them (empty).
func classifyTax(codigo, pct string) (TaxKind, bool) {
	switch kind := TaxKind(trim(codigo)); kind {
	case TaxVAT:
		if _, ok := VATCode(trim(pct)).Rate(); ok {
			return TaxVAT, true
		}
	case TaxICE, TaxIRBPNR:
		return kind, true
	}
	return "", false
}

// otherTax is the error for a tax this version does not read.
func otherTax(where, codigo, pct string) error {
	return fmt.Errorf("%s tiene un impuesto que esta versión no lee: %q", where, trim(codigo)+"/"+trim(pct))
}

// readTaxTotals adds the printed totals to t: the VAT entries one per code in
// code order (entries of the same code summed), IVA as the sum of their
// printed values, and the ICE and IRBPNR entries as printed. Any other tax is
// an error. Subtotal is not touched: it is the printed totalSinImpuestos.
func readTaxTotals(t *Totals, taxes []taxTotal) error {
	for _, tax := range taxes {
		kind, _ := classifyTax(tax.Codigo, tax.CodigoPorcentaje)
		if kind == "" {
			return otherTax("el comprobante", tax.Codigo, tax.CodigoPorcentaje)
		}
		base, err := readAmount(tax.BaseImponible)
		if err != nil {
			return err
		}
		value, err := readAmount(tax.Valor)
		if err != nil {
			return err
		}
		if kind != TaxVAT {
			t.OtherTaxes = append(t.OtherTaxes, TaxTotal{Kind: kind, Code: trim(tax.CodigoPorcentaje), Base: base, Amount: value})
			continue
		}
		code := VATCode(trim(tax.CodigoPorcentaje))
		t.IVA = t.IVA.Add(value)
		merged := false
		for i := range t.VAT {
			if t.VAT[i].Code == code {
				t.VAT[i].Base, t.VAT[i].Amount = t.VAT[i].Base.Add(base), t.VAT[i].Amount.Add(value)
				merged = true
			}
		}
		if !merged {
			t.VAT = append(t.VAT, VATTotal{Code: code, Base: base, Amount: value})
		}
	}
	sort.SliceStable(t.VAT, func(a, b int) bool { return vatOrder(t.VAT[a].Code, t.VAT[b].Code) })
	return nil
}

// readPayment reads an invoice payment; the term is turned into days (a
// month counts as 30).
func readPayment(p xmlInvoicePayment) (Payment, error) {
	pay := Payment{Method: trim(p.FormaPago)}
	var err error
	if pay.Amount, err = readAmount(p.Total); err != nil {
		return Payment{}, err
	}
	if trim(p.Plazo) == "" {
		return pay, nil
	}
	term, err := decimal.NewFromString(trim(p.Plazo))
	if err != nil || !term.IsInteger() || term.IsNegative() {
		return Payment{}, fmt.Errorf("el plazo no es válido: %q", trim(p.Plazo))
	}
	days := term
	switch unit := strings.ToLower(trim(p.UnidadTiempo)); unit {
	case "", termUnitDays, "días":
	case "meses":
		days = term.Mul(decimal.NewFromInt(30))
	default:
		return Payment{}, fmt.Errorf("la unidad del plazo no es válida: %q", trim(p.UnidadTiempo))
	}
	// The schema takes up to 14 digits of days; the limit also keeps the
	// number inside an int on 32-bit platforms.
	if days.GreaterThan(decimal.NewFromInt(min(maxTermDays, math.MaxInt))) {
		return Payment{}, fmt.Errorf("el plazo no es válido: %q", trim(p.Plazo))
	}
	pay.TermDays = int(days.IntPart())
	return pay, nil
}

func readAdditional(info *xmlInfoAdicional) []AdditionalField {
	if info == nil || len(info.Campos) == 0 {
		return nil
	}
	out := make([]AdditionalField, len(info.Campos))
	for i, c := range info.Campos {
		out[i] = AdditionalField{Name: trim(c.Nombre), Value: trim(c.Valor)}
	}
	return out
}

func readAmount(s string) (decimal.Decimal, error) {
	d, err := decimal.NewFromString(trim(s))
	if err != nil {
		return decimal.Decimal{}, fmt.Errorf("el valor no es un número: %q", trim(s))
	}
	return d, nil
}

// readDate reads a dd/mm/aaaa date as midnight in Ecuador's time.
func readDate(s string) (time.Time, error) {
	d, err := time.ParseInLocation(dateLayout, trim(s), ecuadorTime)
	if err != nil {
		return time.Time{}, fmt.Errorf("la fecha no es válida: %q", trim(s))
	}
	return d, nil
}

func trim(s string) string { return strings.TrimSpace(s) }

// envelope is what an <autorizacion> says around the receipt.
type envelope struct {
	found        bool
	number, date string
	// body is the receipt without its envelope and convert tells whether it is
	// in a single-byte charset (to read it again, for Unmodeled).
	body    []byte
	convert bool
}

// info returns the authorization of an enveloped receipt (nil for a bare
// one): the number, or the access key when it is empty, and the date in
// Ecuador's time (zero when the envelope has none).
func (e envelope) info(r tributaria) (*AuthorizationInfo, error) {
	if !e.found {
		return nil, nil
	}
	info := &AuthorizationInfo{Number: trim(e.number), Environment: r.parts.Environment}
	if info.Number == "" {
		info.Number = r.header.AccessKey
	}
	if d := trim(e.date); d != "" {
		t, err := readAuthorizationDate(d)
		if err != nil {
			return nil, err
		}
		info.Date = t
	}
	return info, nil
}

// readAuthorizationDate reads the fechaAutorizacion the SRI writes: RFC 3339
// (with or without fractions of a second) or the older dd/mm/aaaa hh:mm:ss in
// Ecuador's time.
func readAuthorizationDate(s string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.In(ecuadorTime), nil
	}
	if t, err := time.ParseInLocation("02/01/2006 15:04:05", s, ecuadorTime); err == nil {
		return t, nil
	}
	return time.Time{}, fmt.Errorf("la fecha de autorización no es válida: %q", s)
}

// decodeReceipt decodes the receipt in data into doc, from inside the
// envelope when there is one. Only bytes that are not valid UTF-8 are decoded
// by their declared Latin-1 label: the receipt the SRI returns is UTF-8 text
// that keeps the prolog its system wrote, and decoding it again would mangle
// every accented letter.
func decodeReceipt(data []byte, doc any) (envelope, error) {
	convert := !utf8.Valid(data)
	env, receipt, err := readEnvelope(data, convert)
	var notAuthorized errNotAuthorized
	if errors.As(err, &notAuthorized) {
		return envelope{}, err
	}
	if err != nil {
		return envelope{}, malformed(err)
	}
	if env.found {
		env.body, env.convert = []byte(receipt), false
	} else {
		env.body, env.convert = data, convert
	}
	if err = newDecoder(env.body, env.convert).Decode(doc); err != nil {
		return envelope{}, malformed(err)
	}
	return env, nil
}

func malformed(err error) error { return fmt.Errorf("el XML está mal formado (%v)", err) }

// readEnvelope finds the receipt of the first authorized entry, at any
// nesting, with the authorization number and date of that entry. An entry
// (<autorizacion>) whose estado is present and is not AUTORIZADO is skipped;
// when the answer has entries but none is authorized it is an error. An
// envelope without estado is read as authorized. A bare receipt has no
// entry (a receipt in CDATA or escaped text is not markup, so nothing inside
// it is taken for the envelope).
func readEnvelope(data []byte, convert bool) (envelope, string, error) {
	var env envelope
	var estado, rejected string
	dec := newDecoder(data, convert)
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			if rejected != "" {
				return envelope{}, "", errNotAuthorized{rejected}
			}
			return envelope{}, "", nil
		}
		if err != nil {
			return envelope{}, "", err
		}
		start, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		var text string
		switch start.Name.Local {
		case "autorizacion":
			env, estado = envelope{}, ""
			continue
		case "estado", "numeroAutorizacion", "fechaAutorizacion", "comprobante":
			if err := dec.DecodeElement(&text, &start); err != nil {
				return envelope{}, "", err
			}
		default:
			continue
		}
		switch start.Name.Local {
		case "estado":
			if estado = trim(text); estado != string(StatusAuthorized) {
				rejected = estado
			}
		case "numeroAutorizacion":
			env.number = text
		case "fechaAutorizacion":
			env.date = text
		default:
			if estado != "" && estado != string(StatusAuthorized) {
				continue
			}
			env.found = true
			return env, trim(text), nil
		}
	}
}

// errNotAuthorized is an SRI answer whose entries are not authorized.
type errNotAuthorized struct{ state string }

func (e errNotAuthorized) Error() string {
	return "el comprobante no está autorizado (" + e.state + ")"
}

// newDecoder reads UTF-8 and, when convert is set, the single-byte charsets
// older systems declare. Without convert the content is already UTF-8 (the
// receipt inside an envelope, or valid UTF-8 text) whatever its declaration
// says, so the label is accepted and nothing is converted.
func newDecoder(data []byte, convert bool) *xml.Decoder {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.CharsetReader = func(label string, in io.Reader) (io.Reader, error) {
		l := strings.ToLower(trim(label))
		if !convert || l == "utf-8" || l == "utf8" {
			return in, nil
		}
		table, ok := singleByteCharsets[l]
		if !ok {
			return nil, fmt.Errorf("codificación no admitida: %s", label)
		}
		return singleByteReader(in, table)
	}
	return dec
}

// singleByteCharsets maps a declared label to the runes of bytes 0x80–0x9F;
// every other byte is its own code point (ISO-8859-1). windows-1252 differs
// from ISO-8859-1 only in that range.
var singleByteCharsets = map[string]*[32]rune{
	"iso-8859-1": &latin1High, "iso8859-1": &latin1High, "latin1": &latin1High, "latin-1": &latin1High,
	"windows-1252": &cp1252High, "cp1252": &cp1252High,
}

var latin1High = func() (t [32]rune) {
	for i := range t {
		t[i] = rune(0x80 + i)
	}
	return t
}()

// cp1252High is windows-1252 from 0x80 to 0x9F; its five undefined bytes keep
// their ISO-8859-1 code point.
var cp1252High = [32]rune{
	'€', 0x81, '‚', 'ƒ', '„', '…', '†', '‡', 'ˆ', '‰', 'Š', '‹', 'Œ', 0x8D, 'Ž', 0x8F,
	0x90, '‘', '’', '“', '”', '•', '–', '—', '˜', '™', 'š', '›', 'œ', 0x9D, 'ž', 'Ÿ',
}

// singleByteReader decodes the whole single-byte input to UTF-8.
func singleByteReader(in io.Reader, high *[32]rune) (io.Reader, error) {
	raw, err := io.ReadAll(in)
	if err != nil {
		return nil, err
	}
	out := make([]byte, 0, len(raw)+len(raw)/8)
	for _, b := range raw {
		r := rune(b)
		if b >= 0x80 && b <= 0x9F {
			r = high[b-0x80]
		}
		out = utf8.AppendRune(out, r)
	}
	return bytes.NewReader(out), nil
}

// readReimbursements reads the vouchers of the reembolsos block and checks
// what the document printed about them against them: codDocReembolso must be
// 41 and the three totals the sums of the vouchers (a total that is not
// printed is not an error: it is derived when the document is issued). The
// totals printed without vouchers and a tax other than VAT, ICE or IRBPNR are
// errors, so that nothing the document says is dropped silently. A voucher
// with compensations (not modelled) reads and is listed in Unmodeled.
func readReimbursements(xs []xmlReimbursement, code, total, base, tax string) ([]Reimbursement, error) {
	printed := trim(code) != "" || trim(total) != "" || trim(base) != "" || trim(tax) != ""
	if len(xs) == 0 {
		if printed {
			return nil, errors.New("el documento imprime totales de reembolso pero no trae comprobantes")
		}
		return nil, nil
	}
	out := make([]Reimbursement, 0, len(xs))
	for _, x := range xs {
		r, err := readReimbursement(x)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	if c := trim(code); c != "" && c != reimbursementDocCode {
		return nil, fmt.Errorf("el codDocReembolso del documento debe ser %s, no %q", reimbursementDocCode, c)
	}
	b, t := ReimbursementTotals(out)
	for _, c := range []struct {
		name, printed string
		sum           decimal.Decimal
	}{{"totalComprobantesReembolso", total, b.Add(t)}, {"totalBaseImponibleReembolso", base, b}, {"totalImpuestoReembolso", tax, t}} {
		if trim(c.printed) == "" {
			continue
		}
		d, err := readAmount(c.printed)
		if err != nil {
			return nil, err
		}
		if !d.Equal(c.sum) {
			return nil, fmt.Errorf("%s impreso %s no es la suma de los comprobantes (%s)", c.name, trim(c.printed), c.sum.StringFixed(2))
		}
	}
	return out, nil
}

// readReimbursement reads one reembolsoDetalle. The VAT must print the rate
// of its code (the library prints it from the code); the ICE and IRBPNR keep
// the rate as printed.
func readReimbursement(x xmlReimbursement) (Reimbursement, error) {
	r := Reimbursement{
		SupplierIDType: IDType(trim(x.TipoIdentificacion)), SupplierID: trim(x.Identificacion),
		SupplierKind: SupplierKind(trim(x.TipoProveedor)), Country: trim(x.CodPais),
		DocType: DocType(trim(x.CodDoc)), Number: trim(x.Estab) + "-" + trim(x.PtoEmi) + "-" + trim(x.Secuencial),
		Authorization: trim(x.Autorizacion),
	}
	var err error
	if r.IssueDate, err = readDate(x.FechaEmision); err != nil {
		return Reimbursement{}, err
	}
	for _, it := range x.Impuestos {
		kind, ok := classifyTax(it.Codigo, it.CodigoPorcentaje)
		if !ok {
			return Reimbursement{}, otherTax("un comprobante de reembolso", it.Codigo, it.CodigoPorcentaje)
		}
		t := Tax{Kind: kind, Code: trim(it.CodigoPorcentaje)}
		if kind == TaxVAT {
			if tarifa := trim(it.Tarifa); tarifa != "" {
				rate, _ := VATCode(t.Code).Rate()
				if d, err := decimal.NewFromString(tarifa); err != nil || !d.Equal(rate) {
					return Reimbursement{}, fmt.Errorf("la tarifa de IVA de un comprobante de reembolso no es la de su código: %q", tarifa)
				}
			}
		} else if trim(it.Tarifa) != "" {
			if t.Rate, err = readAmount(it.Tarifa); err != nil {
				return Reimbursement{}, err
			}
		}
		if t.Base, err = readAmount(it.Base); err != nil {
			return Reimbursement{}, err
		}
		if t.Amount, err = readAmount(it.Impuesto); err != nil {
			return Reimbursement{}, err
		}
		r.Taxes = append(r.Taxes, t)
	}
	return r, nil
}

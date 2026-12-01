package sri

import (
	"encoding/xml"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/shopspring/decimal"
)

// readWithholding is what ParseWithholding reads: version 2.0.0 groups the
// withholdings by support document (docsSustento); version 1.0.0 lists taxes
// that each name their support document (impuestos).
type readWithholding struct {
	XMLName           xml.Name
	InfoTributaria    *xmlInfoTributaria  `xml:"infoTributaria"`
	InfoCompRetencion *xmlWithholdingInfo `xml:"infoCompRetencion"`
	DocsSustento      []xmlDocSustento    `xml:"docsSustento>docSustento"`
	Impuestos         []readTaxV100       `xml:"impuestos>impuesto"`
	InfoAdicional     *xmlInfoAdicional   `xml:"infoAdicional"`
}

// readTaxV100 is a version 1.0.0 <impuesto>: one withholding and its support
// document.
type readTaxV100 struct {
	xmlRetencion
	CodDocSustento          string `xml:"codDocSustento"`
	NumDocSustento          string `xml:"numDocSustento"`
	FechaEmisionDocSustento string `xml:"fechaEmisionDocSustento"`
}

// ParseWithholding reads a withholding certificate (comprobante de retención
// 07, versions 2.0.0 and 1.0.0). The same rules as ParseInvoice apply.
//
// Every support document is read, in order of appearance. A 2.0.0 support
// document's taxes are VAT (any code of table 17; Rate zero), ICE or IRBPNR
// (read with their Kind and their tarifa as Rate), and each withholding is
// renta, IVA or ISD (código 6, read-only: Validate refuses it). A 1.0.0
// certificate lists taxes that name their support document: they are grouped
// by (type, number), and a group carries no sustento code, authorization,
// taxes, totals or payments; its date is optional, so those come back empty.
//
// A 2.0.0 support document's printed totalSinImpuestos is not kept: when it
// differs from SupportDocument.Subtotal() (the example of annex 10 has an ICE
// inside the VAT base without an entry of its own) Unmodeled holds
// "note:withholding-support-subtotal-differs". SupportDocument.Tip of an
// invoice is inferred from an excess of importeTotal (the XML does not print
// it), so a rounding excess reads as a tip: it cannot be told from a real one.
//
// Reproducible reports whether issuing the parsed value again reproduces what
// was read: Unmodeled is empty and the value passes Validate.
func ParseWithholding(data []byte) (*ParsedWithholding, error) {
	w, info, unmodeled, err := parseWithholding(data)
	if err != nil {
		return nil, fmt.Errorf("no se pudo leer la retención: %w", err)
	}
	return &ParsedWithholding{Withholding: w, Authorization: info, Unmodeled: unmodeled}, nil
}

// ParsedWithholding is a withholding certificate read from its XML. Its
// amounts are the ones printed: the support document's totals and each
// line's withheld value.
type ParsedWithholding struct {
	Withholding Withholding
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

func parseWithholding(data []byte) (Withholding, *AuthorizationInfo, []string, error) {
	var doc readWithholding
	env, err := decodeReceipt(data, &doc)
	if err != nil {
		return Withholding{}, nil, nil, err
	}
	const wrongType = "el XML no es un comprobante de retención (07)"
	if doc.XMLName.Local != "comprobanteRetencion" {
		return Withholding{}, nil, nil, errors.New(wrongType)
	}
	r, err := readTributaria(doc.InfoTributaria, DocWithholding, wrongType)
	if err != nil {
		return Withholding{}, nil, nil, err
	}
	wi := doc.InfoCompRetencion
	if wi == nil {
		return Withholding{}, nil, nil, errors.New("falta infoCompRetencion")
	}
	w := Withholding{Header: r.header, Issuer: r.issuer, Additional: readAdditional(doc.InfoAdicional)}
	if w.Header.IssueDate, err = readDate(wi.FechaEmision); err != nil {
		return Withholding{}, nil, nil, err
	}
	if w.FiscalPeriod, err = readPeriod(wi.PeriodoFiscal); err != nil {
		return Withholding{}, nil, nil, err
	}
	w.Issuer.EstablishmentAddress = trim(wi.DirEstablecimiento)
	w.Issuer.SpecialTaxpayerNumber = trim(wi.ContribuyenteEspecial)
	w.Issuer.KeepsAccounting = trim(wi.ObligadoContabilidad) == "SI"
	w.Supplier = Party{IDType: IDType(trim(wi.TipoIdentificacionSujetoRetenido)), ID: trim(wi.IdentificacionSujetoRetenido),
		Name: trim(wi.RazonSocialSujetoRetenido), RelatedParty: trim(wi.ParteRel) == "SI"}
	w.SupplierKind = SupplierKind(trim(wi.TipoSujetoRetenido))
	var notes []string
	// parteRel only exists in 2.0.0, the version that is re-issued.
	if tributariaNotKept(doc.InfoTributaria) || notYesNo(wi.ObligadoContabilidad) ||
		len(doc.DocsSustento) > 0 && notYesNo(wi.ParteRel) {
		notes = append(notes, UnmodeledNoteValueNotKept)
	}
	switch {
	case len(doc.DocsSustento) > 0:
		if len(doc.Impuestos) > 0 {
			notes = append(notes, UnmodeledNoteWithholdingImpuestosBesideDocsSustento)
		}
		for _, d := range doc.DocsSustento {
			var s SupportDocument
			if s, err = readSupportV200(d); err != nil {
				break
			}
			if supportSubtotalDiffers(d.TotalSinImpuestos, s) {
				notes = append(notes, UnmodeledNoteWithholdingSupportSubtotal)
			}
			if supportNotKept(d) {
				notes = append(notes, UnmodeledNoteValueNotKept)
			}
			w.Supports = append(w.Supports, s)
		}
	case len(doc.Impuestos) > 0:
		w.Supports, err = readSupportsV100(doc.Impuestos)
	default:
		err = errors.New("la retención no tiene documento de sustento")
	}
	if err != nil {
		return Withholding{}, nil, nil, err
	}
	info, err := env.info(r)
	if err != nil {
		return Withholding{}, nil, nil, err
	}
	return w, info, unmodeledElements(env, knownWithholding, notes...), nil
}

// readSupportV200 reads a 2.0.0 docSustento: its taxes (VAT of table 17, ICE
// and IRBPNR; any other is an error), totals, payments and withholdings.
func readSupportV200(d xmlDocSustento) (SupportDocument, error) {
	s := SupportDocument{DocType: DocType(trim(d.CodDocSustento)), Number: readDocumentNumber(d.NumDocSustento),
		Authorization: trim(d.NumAutDocSustento), SustentoCode: trim(d.CodSustento)}
	var err error
	if s.IssueDate, err = readDate(d.FechaEmisionDocSustento); err != nil {
		return SupportDocument{}, err
	}
	// A payment abroad (02) is read as written, without validating it; 01 or
	// an empty value is a local payment.
	if trim(d.PagoLocExt) == "02" {
		s.ForeignPayment = &ForeignPayment{Regime: FiscalRegime(trim(d.TipoRegi)), Country: trim(d.PaisEfecPago),
			DoubleTaxTreaty:      trim(d.AplicConvDobTrib) == "SI",
			SubjectToWithholding: trim(d.PagExtSujRetNorLeg) == "SI",
			PreferentialRegime:   trim(d.PagoRegFis) == "SI"}
	}
	if s.Total, err = readAmount(d.ImporteTotal); err != nil {
		return SupportDocument{}, err
	}
	for _, t := range d.Impuestos {
		base, err := readAmount(t.BaseImponible)
		if err != nil {
			return SupportDocument{}, err
		}
		value, err := readAmount(t.ValorImpuesto)
		if err != nil {
			return SupportDocument{}, err
		}
		kind, _ := classifyTax(t.CodImpuestoDocSustento, t.CodigoPorcentaje)
		if kind == "" {
			return SupportDocument{}, otherTax("el documento de sustento", t.CodImpuestoDocSustento, t.CodigoPorcentaje)
		}
		if tarifa := trim(t.Tarifa); kind == TaxVAT && tarifa != "" {
			vc := VATCode(trim(t.CodigoPorcentaje))
			d, err := decimal.NewFromString(tarifa)
			rate, _ := vc.Rate()
			if err != nil || (vc != VATDifferentiated && !d.Equal(rate)) {
				return SupportDocument{}, fmt.Errorf("la tarifa de IVA no es válida: %q", tarifa)
			}
		}
		tax := Tax{Kind: kind, Code: trim(t.CodigoPorcentaje), Base: base, Amount: value}
		// The rate is read for ICE and IRBPNR; the VAT has the one of its
		// code, so its Rate stays zero.
		if kind != TaxVAT {
			if tax.Rate, err = readAmount(t.Tarifa); err != nil {
				return SupportDocument{}, err
			}
		}
		s.Taxes = append(s.Taxes, tax)
	}
	s.Tip = readSupportTip(s)
	for _, p := range d.Pagos {
		amount, err := readAmount(p.Total)
		if err != nil {
			return SupportDocument{}, err
		}
		s.Payments = append(s.Payments, Payment{Method: trim(p.FormaPago), Amount: amount})
	}
	for _, r := range d.Retenciones {
		l, err := readWithholdingLine(r)
		if err != nil {
			return SupportDocument{}, err
		}
		s.Lines = append(s.Lines, l)
	}
	return s, nil
}

// readSupportTip explains the part of importeTotal above the VAT bases plus
// the VAT plus the IRBPNR of an invoice as its tip (the XML does not print
// it): only a positive excess of 2 decimals, up to 10 % of the subtotal.
// Anything else is no tip and the document does not validate.
func readSupportTip(s SupportDocument) decimal.Decimal {
	if s.DocType != DocInvoice {
		return decimal.Zero
	}
	var sum decimal.Decimal
	for _, t := range s.Taxes {
		switch t.Kind {
		case TaxVAT:
			sum = sum.Add(t.Base).Add(t.Amount)
		case TaxIRBPNR:
			sum = sum.Add(t.Amount)
		}
	}
	excess := s.Total.Sub(sum)
	if !excess.IsPositive() || tooManyDecimals(excess, moneyPlaces) || excess.GreaterThan(s.Subtotal().Mul(maxTipRate)) {
		return decimal.Zero
	}
	return excess
}

// readSupportsV100 groups the 1.0.0 taxes by support document (type and
// number), in order of appearance; each group is a SupportDocument with its
// lines.
func readSupportsV100(taxes []readTaxV100) ([]SupportDocument, error) {
	var out []SupportDocument
	index := map[[2]string]int{} // (type, number) -> position in out
	for _, t := range taxes {
		docType, number := DocType(trim(t.CodDocSustento)), readDocumentNumber(t.NumDocSustento)
		key := [2]string{string(docType), number}
		k, found := index[key]
		if !found {
			s := SupportDocument{DocType: docType, Number: number}
			// The date is optional in 1.0.0: an empty one stays zero.
			if date := trim(t.FechaEmisionDocSustento); date != "" {
				var err error
				if s.IssueDate, err = readDate(date); err != nil {
					return nil, err
				}
			}
			out = append(out, s)
			k = len(out) - 1
			index[key] = k
		}
		l, err := readWithholdingLine(t.xmlRetencion)
		if err != nil {
			return nil, err
		}
		out[k].Lines = append(out[k].Lines, l)
	}
	return out, nil
}

// supportNotKept reports the payment-location fields of a docSustento that
// re-issuing prints differently: the foreign-payment fields beside a local
// payment (they are dropped), a pagoLocExt that is neither 01 nor 02, and a SI/NO
// flag that is something else. pagExtSujRetNorLeg is only printed without a
// double-taxation treaty.
func supportNotKept(d xmlDocSustento) bool {
	switch trim(d.PagoLocExt) {
	case "01":
		for _, f := range []string{d.TipoRegi, d.PaisEfecPago, d.AplicConvDobTrib, d.PagExtSujRetNorLeg, d.PagoRegFis} {
			if trim(f) != "" {
				return true
			}
		}
		return false
	case "02":
		if notYesNo(d.AplicConvDobTrib, d.PagoRegFis) {
			return true
		}
		if trim(d.AplicConvDobTrib) == "SI" {
			return trim(d.PagExtSujRetNorLeg) != ""
		}
		return notYesNo(d.PagExtSujRetNorLeg)
	}
	return true
}

func readWithholdingLine(r xmlRetencion) (WithholdingLine, error) {
	l := WithholdingLine{Code: trim(r.CodigoRetencion)}
	switch trim(r.Codigo) {
	case "1":
		l.Tax = WithholdingRenta
	case "2":
		l.Tax = WithholdingIVA
	case "6":
		l.Tax = WithholdingISD
	default:
		return WithholdingLine{}, fmt.Errorf("el impuesto retenido no es renta, IVA ni ISD: %q", trim(r.Codigo))
	}
	var err error
	if l.Base, err = readAmount(r.BaseImponible); err != nil {
		return WithholdingLine{}, err
	}
	if l.Percentage, err = readAmount(r.PorcentajeRetener); err != nil {
		return WithholdingLine{}, err
	}
	if l.Amount, err = readAmount(r.ValorRetenido); err != nil {
		return WithholdingLine{}, err
	}
	return l, nil
}

var fifteenDigits = regexp.MustCompile(`^\d{15}$`)

// readDocumentNumber prints a 15-digit document number as 001-001-000000123;
// any other text is kept as written.
func readDocumentNumber(s string) string {
	s = trim(s)
	if fifteenDigits.MatchString(s) {
		return s[0:3] + "-" + s[3:6] + "-" + s[6:]
	}
	return s
}

// readPeriod reads a mm/aaaa fiscal period as the first day of the month in
// Ecuador's time.
func readPeriod(s string) (time.Time, error) {
	t, err := time.ParseInLocation(periodLayout, trim(s), ecuadorTime)
	if err != nil {
		return time.Time{}, fmt.Errorf("el período fiscal no es válido: %q", trim(s))
	}
	return t, nil
}

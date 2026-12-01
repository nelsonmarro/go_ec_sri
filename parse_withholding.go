package sri

import (
	"encoding/xml"
	"errors"
	"fmt"
	"regexp"
	"slices"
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
// document's taxes are VAT (any code of table 17), ICE or IRBPNR (read with
// their Kind; such a support document does not pass Validate), and each
// withholding is renta or IVA. A 1.0.0 certificate lists taxes that name their
// support document: they are grouped by (type, number), and a group carries
// no sustento code, authorization, taxes, totals or payments; its date is
// optional, so those come back empty.
func ParseWithholding(data []byte) (*ParsedWithholding, error) {
	w, info, err := parseWithholding(data)
	if err != nil {
		return nil, fmt.Errorf("no se pudo leer la retención: %w", err)
	}
	return &ParsedWithholding{Withholding: w, Authorization: info}, nil
}

// ParsedWithholding is a withholding certificate read from its XML. Its
// amounts are the ones printed: the support document's totals and each
// line's withheld value.
type ParsedWithholding struct {
	Withholding Withholding
	// Authorization is nil for a bare receipt.
	Authorization *AuthorizationInfo
}

func parseWithholding(data []byte) (Withholding, *AuthorizationInfo, error) {
	var doc readWithholding
	env, err := decodeReceipt(data, &doc)
	if err != nil {
		return Withholding{}, nil, err
	}
	const wrongType = "el XML no es un comprobante de retención (07)"
	if doc.XMLName.Local != "comprobanteRetencion" {
		return Withholding{}, nil, errors.New(wrongType)
	}
	r, err := readTributaria(doc.InfoTributaria, DocWithholding, wrongType)
	if err != nil {
		return Withholding{}, nil, err
	}
	wi := doc.InfoCompRetencion
	if wi == nil {
		return Withholding{}, nil, errors.New("falta infoCompRetencion")
	}
	w := Withholding{Header: r.header, Issuer: r.issuer, Additional: readAdditional(doc.InfoAdicional)}
	if w.Header.IssueDate, err = readDate(wi.FechaEmision); err != nil {
		return Withholding{}, nil, err
	}
	if w.FiscalPeriod, err = readPeriod(wi.PeriodoFiscal); err != nil {
		return Withholding{}, nil, err
	}
	w.Issuer.EstablishmentAddress = trim(wi.DirEstablecimiento)
	w.Issuer.SpecialTaxpayerNumber = trim(wi.ContribuyenteEspecial)
	w.Issuer.KeepsAccounting = trim(wi.ObligadoContabilidad) == "SI"
	w.Supplier = Party{IDType: IDType(trim(wi.TipoIdentificacionSujetoRetenido)), ID: trim(wi.IdentificacionSujetoRetenido),
		Name: trim(wi.RazonSocialSujetoRetenido), RelatedParty: trim(wi.ParteRel) == "SI"}
	w.SupplierKind = SupplierKind(trim(wi.TipoSujetoRetenido))
	switch {
	case len(doc.DocsSustento) > 0:
		for _, d := range doc.DocsSustento {
			var s SupportDocument
			if s, err = readSupportV200(d); err != nil {
				break
			}
			w.Supports = append(w.Supports, s)
		}
	case len(doc.Impuestos) > 0:
		w.Supports, err = readSupportsV100(doc.Impuestos)
	default:
		err = errors.New("la retención no tiene documento de sustento")
	}
	if err != nil {
		return Withholding{}, nil, err
	}
	info, err := env.info(r)
	if err != nil {
		return Withholding{}, nil, err
	}
	return w, info, nil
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
		s.Taxes = append(s.Taxes, SupportTax{Kind: kind, Code: trim(t.CodigoPorcentaje), Base: base, Amount: value})
	}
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

// readSupportsV100 groups the 1.0.0 taxes by support document (type and
// number), in order of appearance; each group is a SupportDocument with its
// lines.
func readSupportsV100(taxes []readTaxV100) ([]SupportDocument, error) {
	var out []SupportDocument
	for _, t := range taxes {
		docType, number := DocType(trim(t.CodDocSustento)), readDocumentNumber(t.NumDocSustento)
		k := slices.IndexFunc(out, func(s SupportDocument) bool { return s.DocType == docType && s.Number == number })
		if k < 0 {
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
		}
		l, err := readWithholdingLine(t.xmlRetencion)
		if err != nil {
			return nil, err
		}
		out[k].Lines = append(out[k].Lines, l)
	}
	return out, nil
}

func readWithholdingLine(r xmlRetencion) (WithholdingLine, error) {
	l := WithholdingLine{Code: trim(r.CodigoRetencion)}
	switch trim(r.Codigo) {
	case "1":
		l.Tax = WithholdingRenta
	case "2":
		l.Tax = WithholdingIVA
	default:
		return WithholdingLine{}, fmt.Errorf("el impuesto retenido no es renta ni IVA: %q", trim(r.Codigo))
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

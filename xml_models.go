package sri

import (
	"bytes"
	"crypto/rand"
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"
)

// Built is a document's unsigned XML and its access key.
type Built struct {
	// XML is the document, UTF-8 with its XML declaration, ready to sign.
	XML []byte
	// AccessKey is the header's access key, or the one generated for it.
	AccessKey string
}

// Fixed values of the schemas.
const (
	documentID     = "comprobante"
	xmlDeclaration = `<?xml version="1.0" encoding="UTF-8"?>`
	// Legends of contribuyenteRimpe (ficha técnica 2.34, annex 22). The
	// published schemas (February 2022) only admit the first one.
	rimpeLegend        = "CONTRIBUYENTE RÉGIMEN RIMPE"
	rimpePopularLegend = "CONTRIBUYENTE NEGOCIO POPULAR - RÉGIMEN RIMPE"
	// finalConsumerName is the name the SRI expects for a final consumer.
	finalConsumerName = "CONSUMIDOR FINAL"
	vatTaxCode        = "2" // codigo of the VAT in the totals and the lines
	dateLayout        = "02/01/2006"
	periodLayout      = "01/2006"
	currency          = "DOLAR"
	termUnitDays      = "dias"
)

// xmlInfoTributaria is the infoTributaria block every document shares.
type xmlInfoTributaria struct {
	Ambiente           string `xml:"ambiente"`
	TipoEmision        string `xml:"tipoEmision"`
	RazonSocial        string `xml:"razonSocial"`
	NombreComercial    string `xml:"nombreComercial,omitempty"`
	Ruc                string `xml:"ruc"`
	ClaveAcceso        string `xml:"claveAcceso"`
	CodDoc             string `xml:"codDoc"`
	Estab              string `xml:"estab"`
	PtoEmi             string `xml:"ptoEmi"`
	Secuencial         string `xml:"secuencial"`
	DirMatriz          string `xml:"dirMatriz"`
	AgenteRetencion    string `xml:"agenteRetencion,omitempty"`
	ContribuyenteRimpe string `xml:"contribuyenteRimpe,omitempty"`
}

// xmlInfoAdicional is the optional infoAdicional block (up to 15 fields).
type xmlInfoAdicional struct {
	Campos []xmlCampoAdicional `xml:"campoAdicional"`
}

type xmlCampoAdicional struct {
	Nombre string `xml:"nombre,attr"`
	Valor  string `xml:",chardata"`
}

// xmlInvoice is the invoice (01), schema version 1.1.0.
type xmlInvoice struct {
	XMLName        xml.Name           `xml:"factura"`
	ID             string             `xml:"id,attr"`
	Version        string             `xml:"version,attr"`
	InfoTributaria xmlInfoTributaria  `xml:"infoTributaria"`
	InfoFactura    xmlInvoiceInfo     `xml:"infoFactura"`
	Detalles       []xmlInvoiceLine   `xml:"detalles>detalle"`
	Reembolsos     *xmlReimbursements `xml:"reembolsos"`
	InfoAdicional  *xmlInfoAdicional  `xml:"infoAdicional,omitempty"`
}

type xmlInvoiceInfo struct {
	FechaEmision                string               `xml:"fechaEmision"`
	DirEstablecimiento          string               `xml:"dirEstablecimiento,omitempty"`
	ContribuyenteEspecial       string               `xml:"contribuyenteEspecial,omitempty"`
	ObligadoContabilidad        string               `xml:"obligadoContabilidad"`
	ComercioExterior            string               `xml:"comercioExterior,omitempty"`
	IncoTermFactura             string               `xml:"incoTermFactura,omitempty"`
	LugarIncoTerm               string               `xml:"lugarIncoTerm,omitempty"`
	PaisOrigen                  string               `xml:"paisOrigen,omitempty"`
	PuertoEmbarque              string               `xml:"puertoEmbarque,omitempty"`
	PuertoDestino               string               `xml:"puertoDestino,omitempty"`
	PaisDestino                 string               `xml:"paisDestino,omitempty"`
	PaisAdquisicion             string               `xml:"paisAdquisicion,omitempty"`
	TipoIdentificacionComprador string               `xml:"tipoIdentificacionComprador"`
	GuiaRemision                string               `xml:"guiaRemision,omitempty"`
	RazonSocialComprador        string               `xml:"razonSocialComprador"`
	IdentificacionComprador     string               `xml:"identificacionComprador"`
	DireccionComprador          string               `xml:"direccionComprador,omitempty"`
	TotalSinImpuestos           string               `xml:"totalSinImpuestos"`
	IncoTermTotalSinImpuestos   string               `xml:"incoTermTotalSinImpuestos,omitempty"`
	TotalDescuento              string               `xml:"totalDescuento"`
	CodDocReembolso             string               `xml:"codDocReembolso,omitempty"`
	TotalComprobantesReembolso  string               `xml:"totalComprobantesReembolso,omitempty"`
	TotalBaseImponibleReembolso string               `xml:"totalBaseImponibleReembolso,omitempty"`
	TotalImpuestoReembolso      string               `xml:"totalImpuestoReembolso,omitempty"`
	TotalConImpuestos           []xmlInvoiceTotalTax `xml:"totalConImpuestos>totalImpuesto"`
	Propina                     string               `xml:"propina"`
	FleteInternacional          string               `xml:"fleteInternacional,omitempty"`
	SeguroInternacional         string               `xml:"seguroInternacional,omitempty"`
	GastosAduaneros             string               `xml:"gastosAduaneros,omitempty"`
	GastosTransporteOtros       string               `xml:"gastosTransporteOtros,omitempty"`
	ImporteTotal                string               `xml:"importeTotal"`
	Moneda                      string               `xml:"moneda"`
	Pagos                       []xmlInvoicePayment  `xml:"pagos>pago"`
}

type xmlInvoiceTotalTax struct {
	Codigo           string `xml:"codigo"`
	CodigoPorcentaje string `xml:"codigoPorcentaje"`
	BaseImponible    string `xml:"baseImponible"`
	Tarifa           string `xml:"tarifa,omitempty"` // only the VAT prints it
	Valor            string `xml:"valor"`
}

type xmlInvoicePayment struct {
	FormaPago    string `xml:"formaPago"`
	Total        string `xml:"total"`
	Plazo        string `xml:"plazo,omitempty"`
	UnidadTiempo string `xml:"unidadTiempo,omitempty"`
}

type xmlInvoiceLine struct {
	CodigoPrincipal        string                  `xml:"codigoPrincipal"`
	CodigoAuxiliar         string                  `xml:"codigoAuxiliar,omitempty"`
	Descripcion            string                  `xml:"descripcion"`
	UnidadMedida           string                  `xml:"unidadMedida,omitempty"`
	Cantidad               string                  `xml:"cantidad"`
	PrecioUnitario         string                  `xml:"precioUnitario"`
	Descuento              string                  `xml:"descuento"`
	PrecioTotalSinImpuesto string                  `xml:"precioTotalSinImpuesto"`
	Detalles               *xmlDetallesAdicionales `xml:"detallesAdicionales"`
	Impuestos              []xmlLineTax            `xml:"impuestos>impuesto"`
}

// xmlDetAdicional is one detAdicional of a line: name and value are
// attributes.
type xmlDetAdicional struct {
	Nombre string `xml:"nombre,attr"`
	Valor  string `xml:"valor,attr"`
}

// xmlDetallesAdicionales is the detallesAdicionales wrapper of a line. It is a
// pointer in the line so that a line without details prints no element (a
// nested path over an empty slice would print an empty one, which the schema
// refuses).
type xmlDetallesAdicionales struct {
	Det []xmlDetAdicional `xml:"detAdicional"`
}

// lineDetails returns the detallesAdicionales of a line, normalized; nil
// without details so the element is left out.
func lineDetails(l Line) *xmlDetallesAdicionales {
	if len(l.Details) == 0 {
		return nil
	}
	out := &xmlDetallesAdicionales{}
	for _, d := range l.Details {
		out.Det = append(out.Det, xmlDetAdicional{Nombre: normalizeText(d.Name), Valor: normalizeText(d.Value)})
	}
	return out
}

// xmlLineTax is one tax of a line (VAT, ICE or IRBPNR), the same in the invoice and the credit note.
type xmlLineTax struct {
	Codigo           string `xml:"codigo"`
	CodigoPorcentaje string `xml:"codigoPorcentaje"`
	Tarifa           string `xml:"tarifa"`
	BaseImponible    string `xml:"baseImponible"`
	Valor            string `xml:"valor"`
}

// xmlCreditNote is the credit note (04), schema version 1.1.0. Its element
// order differs from the invoice.
type xmlCreditNote struct {
	XMLName         xml.Name            `xml:"notaCredito"`
	ID              string              `xml:"id,attr"`
	Version         string              `xml:"version,attr"`
	InfoTributaria  xmlInfoTributaria   `xml:"infoTributaria"`
	InfoNotaCredito xmlCreditNoteInfo   `xml:"infoNotaCredito"`
	Detalles        []xmlCreditNoteLine `xml:"detalles>detalle"`
	InfoAdicional   *xmlInfoAdicional   `xml:"infoAdicional,omitempty"`
}

type xmlCreditNoteInfo struct {
	FechaEmision                string                  `xml:"fechaEmision"`
	DirEstablecimiento          string                  `xml:"dirEstablecimiento,omitempty"`
	TipoIdentificacionComprador string                  `xml:"tipoIdentificacionComprador"`
	RazonSocialComprador        string                  `xml:"razonSocialComprador"`
	IdentificacionComprador     string                  `xml:"identificacionComprador"`
	ContribuyenteEspecial       string                  `xml:"contribuyenteEspecial,omitempty"`
	ObligadoContabilidad        string                  `xml:"obligadoContabilidad"`
	CodDocModificado            string                  `xml:"codDocModificado"`
	NumDocModificado            string                  `xml:"numDocModificado"`
	FechaEmisionDocSustento     string                  `xml:"fechaEmisionDocSustento"`
	TotalSinImpuestos           string                  `xml:"totalSinImpuestos"`
	ValorModificacion           string                  `xml:"valorModificacion"`
	Moneda                      string                  `xml:"moneda"`
	TotalConImpuestos           []xmlCreditNoteTotalTax `xml:"totalConImpuestos>totalImpuesto"`
	Motivo                      string                  `xml:"motivo"`
}

// xmlCreditNoteTotalTax has no tarifa: the schema does not allow it here.
type xmlCreditNoteTotalTax struct {
	Codigo           string `xml:"codigo"`
	CodigoPorcentaje string `xml:"codigoPorcentaje"`
	BaseImponible    string `xml:"baseImponible"`
	Valor            string `xml:"valor"`
}

type xmlCreditNoteLine struct {
	CodigoInterno          string                  `xml:"codigoInterno"`
	CodigoAdicional        string                  `xml:"codigoAdicional,omitempty"`
	Descripcion            string                  `xml:"descripcion"`
	Cantidad               string                  `xml:"cantidad"`
	PrecioUnitario         string                  `xml:"precioUnitario"`
	Descuento              string                  `xml:"descuento"`
	PrecioTotalSinImpuesto string                  `xml:"precioTotalSinImpuesto"`
	Detalles               *xmlDetallesAdicionales `xml:"detallesAdicionales"`
	Impuestos              []xmlLineTax            `xml:"impuestos>impuesto"`
}

// xmlWithholding is the withholding certificate (07), schema version 2.0.0.
type xmlWithholding struct {
	XMLName           xml.Name           `xml:"comprobanteRetencion"`
	ID                string             `xml:"id,attr"`
	Version           string             `xml:"version,attr"`
	InfoTributaria    xmlInfoTributaria  `xml:"infoTributaria"`
	InfoCompRetencion xmlWithholdingInfo `xml:"infoCompRetencion"`
	DocsSustento      []xmlDocSustento   `xml:"docsSustento>docSustento"`
	InfoAdicional     *xmlInfoAdicional  `xml:"infoAdicional,omitempty"`
}

type xmlWithholdingInfo struct {
	FechaEmision                     string `xml:"fechaEmision"`
	DirEstablecimiento               string `xml:"dirEstablecimiento,omitempty"`
	ContribuyenteEspecial            string `xml:"contribuyenteEspecial,omitempty"`
	ObligadoContabilidad             string `xml:"obligadoContabilidad"`
	TipoIdentificacionSujetoRetenido string `xml:"tipoIdentificacionSujetoRetenido"`
	TipoSujetoRetenido               string `xml:"tipoSujetoRetenido,omitempty"`
	ParteRel                         string `xml:"parteRel"`
	RazonSocialSujetoRetenido        string `xml:"razonSocialSujetoRetenido"`
	IdentificacionSujetoRetenido     string `xml:"identificacionSujetoRetenido"`
	PeriodoFiscal                    string `xml:"periodoFiscal"`
}

type xmlDocSustento struct {
	CodSustento             string              `xml:"codSustento"`
	CodDocSustento          string              `xml:"codDocSustento"`
	NumDocSustento          string              `xml:"numDocSustento"`
	FechaEmisionDocSustento string              `xml:"fechaEmisionDocSustento"`
	NumAutDocSustento       string              `xml:"numAutDocSustento,omitempty"`
	PagoLocExt              string              `xml:"pagoLocExt"`
	TipoRegi                string              `xml:"tipoRegi,omitempty"`
	PaisEfecPago            string              `xml:"paisEfecPago,omitempty"`
	AplicConvDobTrib        string              `xml:"aplicConvDobTrib,omitempty"`
	PagExtSujRetNorLeg      string              `xml:"pagExtSujRetNorLeg,omitempty"`
	PagoRegFis              string              `xml:"pagoRegFis,omitempty"`
	TotalSinImpuestos       string              `xml:"totalSinImpuestos"`
	ImporteTotal            string              `xml:"importeTotal"`
	Impuestos               []xmlSupportTax     `xml:"impuestosDocSustento>impuestoDocSustento"`
	Retenciones             []xmlRetencion      `xml:"retenciones>retencion"`
	Pagos                   []xmlSupportPayment `xml:"pagos>pago"`
}

type xmlSupportTax struct {
	CodImpuestoDocSustento string `xml:"codImpuestoDocSustento"`
	CodigoPorcentaje       string `xml:"codigoPorcentaje"`
	BaseImponible          string `xml:"baseImponible"`
	Tarifa                 string `xml:"tarifa"`
	ValorImpuesto          string `xml:"valorImpuesto"`
}

type xmlRetencion struct {
	Codigo            string `xml:"codigo"`
	CodigoRetencion   string `xml:"codigoRetencion"`
	BaseImponible     string `xml:"baseImponible"`
	PorcentajeRetener string `xml:"porcentajeRetener"`
	ValorRetenido     string `xml:"valorRetenido"`
}

type xmlSupportPayment struct {
	FormaPago string `xml:"formaPago"`
	Total     string `xml:"total"`
}

// infoTributaria fills the shared block; key is the access key to print.
func infoTributaria(is Issuer, h Header, doc DocType, key string) xmlInfoTributaria {
	it := xmlInfoTributaria{
		Ambiente:        strconv.Itoa(int(h.Environment)),
		TipoEmision:     emissionTypeCode,
		RazonSocial:     normalizeText(is.BusinessName),
		NombreComercial: normalizeText(is.TradeName),
		Ruc:             is.RUC,
		ClaveAcceso:     key,
		CodDoc:          string(doc),
		Estab:           h.Establishment,
		PtoEmi:          h.EmissionPoint,
		Secuencial:      paddedSequential(h.Sequential),
		DirMatriz:       normalizeText(is.MainAddress),
		AgenteRetencion: is.WithholdingAgentResolution,
	}
	switch is.Rimpe {
	case RimpeEntrepreneur:
		it.ContribuyenteRimpe = rimpeLegend
	case RimpePopularBusiness:
		it.ContribuyenteRimpe = rimpePopularLegend
	}
	return it
}

// accessKey returns the header's access key or, when it is empty, a new one
// with a random numeric code from crypto/rand.
func accessKey(h Header, doc DocType, ruc string) (string, error) {
	if h.AccessKey != "" {
		return h.AccessKey, nil
	}
	return GenerateAccessKey(h.IssueDate, doc, ruc, h.Environment, h.Establishment, h.EmissionPoint, paddedSequential(h.Sequential), rand.Reader)
}

// siNo is the SI/NO value of obligadoContabilidad and parteRel.
func siNo(b bool) string {
	if b {
		return "SI"
	}
	return "NO"
}

// infoAdicional returns the additional fields, or nil when there are none so
// the block is left out.
func infoAdicional(fields []AdditionalField) *xmlInfoAdicional {
	if len(fields) == 0 {
		return nil
	}
	out := &xmlInfoAdicional{Campos: make([]xmlCampoAdicional, len(fields))}
	for i, f := range fields {
		out.Campos[i] = xmlCampoAdicional{Nombre: normalizeText(f.Name), Valor: normalizeText(f.Value)}
	}
	return out
}

// buyerName is the razonSocialComprador: the fixed name for a final consumer,
// the normalized name otherwise.
func buyerName(p Party) string {
	if p.IDType == IDFinalConsumer {
		return finalConsumerName
	}
	return normalizeText(p.Name)
}

// lineCode is the normalized item code (validated to 25 characters), or GEN
// when it is empty.
func lineCode(code string) string {
	if c := normalizeText(code); c != "" {
		return c
	}
	return "GEN"
}

// lineTax returns the tax elements of a line with its computed totals: the
// ICE entries in the order given, the VAT (its base includes the ICE), then
// the IRBPNR entries. Rate is printed as it is, without padding zeros.
func lineTax(l Line, t LineTotals) []xmlLineTax {
	other := func(kind TaxKind) (out []xmlLineTax) {
		for _, o := range l.OtherTaxes {
			if o.Kind == kind {
				out = append(out, xmlLineTax{Codigo: string(kind), CodigoPorcentaje: o.Code, Tarifa: o.Rate.String(),
					BaseImponible: o.Base.StringFixed(2), Valor: o.Amount.StringFixed(2)})
			}
		}
		return out
	}
	rate, _ := l.VAT.Rate()
	out := other(TaxICE)
	out = append(out, xmlLineTax{Codigo: vatTaxCode, CodigoPorcentaje: string(l.VAT), Tarifa: rate.StringFixed(0),
		BaseImponible: t.VATBase.StringFixed(2), Valor: t.IVA.StringFixed(2)})
	return append(out, other(TaxIRBPNR)...)
}

// marshalDocument serializes doc after the XML declaration.
func marshalDocument(doc any) ([]byte, error) {
	out, err := xml.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("serializar el comprobante: %w", err)
	}
	var buf bytes.Buffer
	buf.WriteString(xmlDeclaration)
	buf.Write(out)
	return buf.Bytes(), nil
}

// reimbursementDocCode is codDocReembolso of the document: 41, the code of
// the reembolso de gastos.
const reimbursementDocCode = "41"

// xmlReimbursement is one reembolsoDetalle. The tarifa belongs to each tax
// entry; compensacionesReembolso (factura only) is not modelled: the readers
// list it in Unmodeled, the builders never print it.
type xmlReimbursement struct {
	TipoIdentificacion string                `xml:"tipoIdentificacionProveedorReembolso"`
	Identificacion     string                `xml:"identificacionProveedorReembolso"`
	CodPais            string                `xml:"codPaisPagoProveedorReembolso,omitempty"`
	TipoProveedor      string                `xml:"tipoProveedorReembolso"`
	CodDoc             string                `xml:"codDocReembolso"`
	Estab              string                `xml:"estabDocReembolso"`
	PtoEmi             string                `xml:"ptoEmiDocReembolso"`
	Secuencial         string                `xml:"secuencialDocReembolso"`
	FechaEmision       string                `xml:"fechaEmisionDocReembolso"`
	Autorizacion       string                `xml:"numeroautorizacionDocReemb"`
	Impuestos          []xmlReimbursementTax `xml:"detalleImpuestos>detalleImpuesto"`
	Compensaciones     *struct{}             `xml:"compensacionesReembolso"`
}

type xmlReimbursementTax struct {
	Codigo           string `xml:"codigo"`
	CodigoPorcentaje string `xml:"codigoPorcentaje"`
	Tarifa           string `xml:"tarifa"`
	Base             string `xml:"baseImponibleReembolso"`
	Impuesto         string `xml:"impuestoReembolso"`
}

// reimbursementTotals returns the four elements of the totals of the vouchers
// (codDocReembolso, totalComprobantesReembolso, totalBaseImponibleReembolso
// and totalImpuestoReembolso); all empty without vouchers so that nothing is
// printed.
func reimbursementTotals(rs []Reimbursement) (code, total, base, tax string) {
	if len(rs) == 0 {
		return "", "", "", ""
	}
	b, t := ReimbursementTotals(rs)
	return reimbursementDocCode, b.Add(t).StringFixed(2), b.StringFixed(2), t.StringFixed(2)
}

// xmlReimbursements is the reembolsos wrapper. The documents hold it by
// pointer so that one without vouchers prints no element (a nested path over
// an empty slice would print an empty one, which the schema refuses).
type xmlReimbursements struct {
	Detalle []xmlReimbursement `xml:"reembolsoDetalle"`
}

// buildReimbursements builds the reembolsos of a validated document; nil
// without vouchers. The number
// (001-002-000000045) goes in its three pieces; the tarifa of a VAT is the
// one of its code and the one of an ICE or IRBPNR the rate it carries.
func buildReimbursements(rs []Reimbursement) *xmlReimbursements {
	if len(rs) == 0 {
		return nil
	}
	out := &xmlReimbursements{}
	for _, r := range rs {
		n := strings.Split(r.Number, "-")
		x := xmlReimbursement{
			TipoIdentificacion: string(r.SupplierIDType), Identificacion: r.SupplierID, CodPais: r.Country,
			TipoProveedor: string(r.SupplierKind), CodDoc: string(r.DocType),
			Estab: n[0], PtoEmi: n[1], Secuencial: n[2],
			FechaEmision: r.IssueDate.Format(dateLayout), Autorizacion: r.Authorization,
		}
		for _, t := range r.Taxes {
			rate := t.Rate
			if t.Kind == TaxVAT {
				rate, _ = VATCode(t.Code).Rate()
			}
			x.Impuestos = append(x.Impuestos, xmlReimbursementTax{
				Codigo: string(t.Kind), CodigoPorcentaje: t.Code, Tarifa: rate.String(),
				Base: t.Base.StringFixed(2), Impuesto: t.Amount.StringFixed(2),
			})
		}
		out.Detalle = append(out.Detalle, x)
	}
	return out
}

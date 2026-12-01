package sri

import (
	"strings"
)

// WithholdingXML validates the withholding and builds its unsigned XML
// (comprobanteRetencion, schema 2.0.0) with one docSustento per support document, in the order given. Invalid
// input returns the ValidationErrors of Validate and no XML. When
// Header.AccessKey is empty a key is generated with a random numeric code
// (crypto/rand).
//
// Each support document's amounts and payments are printed as given (Validate
// checks that they add up); parteRel is SI when Supplier.RelatedParty is set
// and NO otherwise, and the payment is local (pagoLocExt 01) unless a support document
// has a ForeignPayment (pagoLocExt 02). tipoSujetoRetenido is printed when
// SupplierKind is set. The fiscal
// period is the month of FiscalPeriod. Texts follow the same rules as
// InvoiceXML.
func WithholdingXML(w Withholding) (Built, error) {
	if err := w.Validate(); err != nil {
		return Built{}, err
	}
	key, err := accessKey(w.Header, DocWithholding, w.Issuer.RUC)
	if err != nil {
		return Built{}, err
	}
	doc := xmlWithholding{
		ID: documentID, Version: "2.0.0",
		InfoTributaria: infoTributaria(w.Issuer, w.Header, DocWithholding, key),
		InfoCompRetencion: xmlWithholdingInfo{
			FechaEmision:                     w.Header.IssueDate.Format(dateLayout),
			DirEstablecimiento:               normalizeText(w.Issuer.EstablishmentAddress),
			ContribuyenteEspecial:            w.Issuer.SpecialTaxpayerNumber,
			ObligadoContabilidad:             siNo(w.Issuer.KeepsAccounting),
			TipoIdentificacionSujetoRetenido: string(w.Supplier.IDType),
			TipoSujetoRetenido:               string(w.SupplierKind),
			ParteRel:                         siNo(w.Supplier.RelatedParty),
			RazonSocialSujetoRetenido:        normalizeText(w.Supplier.Name),
			IdentificacionSujetoRetenido:     w.Supplier.ID,
			PeriodoFiscal:                    w.FiscalPeriod.Format(periodLayout),
		},
	}
	for _, s := range w.Supports {
		doc.DocsSustento = append(doc.DocsSustento, supportXML(s))
	}
	doc.InfoAdicional = infoAdicional(w.Additional)
	out, err := marshalDocument(doc)
	if err != nil {
		return Built{}, err
	}
	return Built{XML: out, AccessKey: key}, nil
}

// supportXML is the docSustento with its taxes, withholdings and payments.
// Validate guarantees at least one VAT entry with a positive total base, so
// impuestosDocSustento is never empty.
func supportXML(s SupportDocument) xmlDocSustento {
	d := xmlDocSustento{
		CodSustento:             s.SustentoCode,
		CodDocSustento:          string(s.DocType),
		NumDocSustento:          strings.ReplaceAll(s.Number, "-", ""),
		FechaEmisionDocSustento: s.IssueDate.Format(dateLayout),
		NumAutDocSustento:       s.Authorization,
		PagoLocExt:              "01",
		TotalSinImpuestos:       s.Subtotal().StringFixed(2),
		ImporteTotal:            s.Total.StringFixed(2),
	}
	if f := s.ForeignPayment; f != nil {
		d.PagoLocExt, d.TipoRegi, d.PaisEfecPago = "02", string(f.Regime), f.Country
		d.AplicConvDobTrib = siNo(f.DoubleTaxTreaty)
		// pagExtSujRetNorLeg only applies without a double-taxation treaty.
		if !f.DoubleTaxTreaty {
			d.PagExtSujRetNorLeg = siNo(f.SubjectToWithholding)
		}
		d.PagoRegFis = siNo(f.PreferentialRegime)
	}
	for _, t := range s.Taxes {
		// The VAT prints the rate of its code; ICE and IRBPNR the rate given.
		rate := t.Rate
		if t.Kind == TaxVAT {
			rate, _ = VATCode(t.Code).Rate()
		}
		d.Impuestos = append(d.Impuestos, xmlSupportTax{CodImpuestoDocSustento: string(t.Kind), CodigoPorcentaje: t.Code,
			BaseImponible: t.Base.StringFixed(2), Tarifa: rate.String(), ValorImpuesto: t.Amount.StringFixed(2)})
	}
	for _, l := range s.Lines {
		codigo := "1"
		if l.Tax == WithholdingIVA {
			codigo = "2"
		}
		d.Retenciones = append(d.Retenciones, xmlRetencion{
			Codigo: codigo, CodigoRetencion: normalizeText(l.Code),
			BaseImponible:     l.Base.StringFixed(2),
			PorcentajeRetener: l.Percentage.String(),
			ValorRetenido:     l.Amount.StringFixed(2),
		})
	}
	for _, p := range s.Payments {
		d.Pagos = append(d.Pagos, xmlSupportPayment{FormaPago: p.Method, Total: p.Amount.StringFixed(2)})
	}
	return d
}

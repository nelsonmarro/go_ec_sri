package sri

import "encoding/xml"

// xmlDeliveryGuide is the delivery guide (06), schema version 1.1.0.
type xmlDeliveryGuide struct {
	XMLName          xml.Name            `xml:"guiaRemision"`
	ID               string              `xml:"id,attr"`
	Version          string              `xml:"version,attr"`
	InfoTributaria   xmlInfoTributaria   `xml:"infoTributaria"`
	InfoGuiaRemision xmlGuideInfo        `xml:"infoGuiaRemision"`
	Destinatarios    []xmlGuideRecipient `xml:"destinatarios>destinatario"`
	InfoAdicional    *xmlInfoAdicional   `xml:"infoAdicional,omitempty"`
}

type xmlGuideInfo struct {
	DirEstablecimiento              string `xml:"dirEstablecimiento,omitempty"`
	DirPartida                      string `xml:"dirPartida"`
	RazonSocialTransportista        string `xml:"razonSocialTransportista"`
	TipoIdentificacionTransportista string `xml:"tipoIdentificacionTransportista"`
	RucTransportista                string `xml:"rucTransportista"`
	ObligadoContabilidad            string `xml:"obligadoContabilidad"`
	ContribuyenteEspecial           string `xml:"contribuyenteEspecial,omitempty"`
	FechaIniTransporte              string `xml:"fechaIniTransporte"`
	FechaFinTransporte              string `xml:"fechaFinTransporte"`
	Placa                           string `xml:"placa"`
}

type xmlGuideRecipient struct {
	IdentificacionDestinatario string         `xml:"identificacionDestinatario"`
	RazonSocialDestinatario    string         `xml:"razonSocialDestinatario"`
	DirDestinatario            string         `xml:"dirDestinatario"`
	MotivoTraslado             string         `xml:"motivoTraslado"`
	DocAduaneroUnico           string         `xml:"docAduaneroUnico,omitempty"`
	CodEstabDestino            string         `xml:"codEstabDestino,omitempty"`
	Ruta                       string         `xml:"ruta,omitempty"`
	CodDocSustento             string         `xml:"codDocSustento,omitempty"`
	NumDocSustento             string         `xml:"numDocSustento,omitempty"`
	NumAutDocSustento          string         `xml:"numAutDocSustento,omitempty"`
	FechaEmisionDocSustento    string         `xml:"fechaEmisionDocSustento,omitempty"`
	Detalles                   []xmlGuideItem `xml:"detalles>detalle"`
}

type xmlGuideItem struct {
	CodigoInterno   string `xml:"codigoInterno,omitempty"`
	CodigoAdicional string `xml:"codigoAdicional,omitempty"`
	Descripcion     string `xml:"descripcion"`
	Cantidad        string `xml:"cantidad"`
}

// DeliveryGuideXML validates the guide and builds its unsigned XML
// (guiaRemision, schema 1.1.0). Invalid input returns the ValidationErrors of
// Validate and no XML. When Header.AccessKey is empty a key is generated with
// a random numeric code (crypto/rand).
//
// The schema has no fechaEmision, so Header.IssueDate only reaches the access
// key. numDocSustento is printed with its dashes, as this schema requires;
// the item codes are left out when empty (there is no GEN code here).
// Quantities print 6 decimals and dates as dd/mm/yyyy, as given.
func DeliveryGuideXML(g DeliveryGuide) (Built, error) {
	if err := g.Validate(); err != nil {
		return Built{}, err
	}
	key, err := accessKey(g.Header, DocDeliveryGuide, g.Issuer.RUC)
	if err != nil {
		return Built{}, err
	}
	doc := xmlDeliveryGuide{
		ID: documentID, Version: "1.1.0",
		InfoTributaria: infoTributaria(g.Issuer, g.Header, DocDeliveryGuide, key),
		InfoGuiaRemision: xmlGuideInfo{
			DirEstablecimiento:              normalizeText(g.Issuer.EstablishmentAddress),
			DirPartida:                      normalizeText(g.Origin),
			RazonSocialTransportista:        normalizeText(g.Carrier.Name),
			TipoIdentificacionTransportista: string(g.Carrier.IDType),
			RucTransportista:                g.Carrier.ID,
			ObligadoContabilidad:            siNo(g.Issuer.KeepsAccounting),
			ContribuyenteEspecial:           g.Issuer.SpecialTaxpayerNumber,
			FechaIniTransporte:              g.TransportStart.Format(dateLayout),
			FechaFinTransporte:              g.TransportEnd.Format(dateLayout),
			Placa:                           normalizeText(g.Plate),
		},
	}
	for _, r := range g.Recipients {
		d := xmlGuideRecipient{
			IdentificacionDestinatario: normalizeText(r.ID),
			RazonSocialDestinatario:    normalizeText(r.Name),
			DirDestinatario:            normalizeText(r.Address),
			MotivoTraslado:             normalizeText(r.Reason),
			DocAduaneroUnico:           normalizeText(r.CustomsDocument),
			CodEstabDestino:            r.DestinationEstablishment,
			Ruta:                       normalizeText(r.Route),
		}
		if s := r.Support; s != nil {
			d.CodDocSustento, d.NumDocSustento = string(DocInvoice), s.Number
			d.NumAutDocSustento, d.FechaEmisionDocSustento = s.Authorization, s.IssueDate.Format(dateLayout)
		}
		for _, it := range r.Items {
			d.Detalles = append(d.Detalles, xmlGuideItem{
				CodigoInterno: normalizeText(it.Code), CodigoAdicional: normalizeText(it.AuxCode),
				Descripcion: normalizeText(it.Description), Cantidad: it.Quantity.StringFixed(6),
			})
		}
		doc.Destinatarios = append(doc.Destinatarios, d)
	}
	doc.InfoAdicional = infoAdicional(g.Additional)
	out, err := marshalDocument(doc)
	if err != nil {
		return Built{}, err
	}
	return Built{XML: out, AccessKey: key}, nil
}

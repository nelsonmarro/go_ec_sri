package sri

import (
	"encoding/xml"
	"errors"
	"fmt"
	"time"
)

// readDeliveryGuide is what ParseDeliveryGuide reads; versions 1.0.0 and
// 1.1.0 share these elements.
type readDeliveryGuide struct {
	XMLName          xml.Name
	InfoTributaria   *xmlInfoTributaria  `xml:"infoTributaria"`
	InfoGuiaRemision *xmlGuideInfo       `xml:"infoGuiaRemision"`
	Destinatarios    []xmlGuideRecipient `xml:"destinatarios>destinatario"`
	InfoAdicional    *xmlInfoAdicional   `xml:"infoAdicional"`
}

// ParsedDeliveryGuide is a delivery guide read from its XML.
type ParsedDeliveryGuide struct {
	DeliveryGuide DeliveryGuide
	// Authorization is nil for a bare receipt.
	Authorization *AuthorizationInfo
}

// ParseDeliveryGuide reads a delivery guide (guía de remisión 06, versions
// 1.0.0 and 1.1.0). The same rules as ParseInvoice apply.
//
// The guide has no fechaEmision: Header.IssueDate is the date of the access
// key, at midnight in Ecuador's time. A recipient without codDocSustento has
// no Support; numDocSustento is read with or without dashes.
func ParseDeliveryGuide(data []byte) (*ParsedDeliveryGuide, error) {
	g, info, err := parseDeliveryGuide(data)
	if err != nil {
		return nil, fmt.Errorf("no se pudo leer la guía de remisión: %w", err)
	}
	return &ParsedDeliveryGuide{DeliveryGuide: g, Authorization: info}, nil
}

func parseDeliveryGuide(data []byte) (DeliveryGuide, *AuthorizationInfo, error) {
	var doc readDeliveryGuide
	env, err := decodeReceipt(data, &doc)
	if err != nil {
		return DeliveryGuide{}, nil, err
	}
	const wrongType = "el XML no es una guía de remisión (06)"
	if doc.XMLName.Local != "guiaRemision" {
		return DeliveryGuide{}, nil, errors.New(wrongType)
	}
	r, err := readTributaria(doc.InfoTributaria, DocDeliveryGuide, wrongType)
	if err != nil {
		return DeliveryGuide{}, nil, err
	}
	gi := doc.InfoGuiaRemision
	if gi == nil {
		return DeliveryGuide{}, nil, errors.New("falta infoGuiaRemision")
	}
	g := DeliveryGuide{Header: r.header, Issuer: r.issuer, Additional: readAdditional(doc.InfoAdicional)}
	y, m, d := r.parts.IssueDate.Date()
	g.Header.IssueDate = time.Date(y, m, d, 0, 0, 0, 0, ecuadorTime)
	g.Issuer.EstablishmentAddress = trim(gi.DirEstablecimiento)
	g.Issuer.SpecialTaxpayerNumber = trim(gi.ContribuyenteEspecial)
	g.Issuer.KeepsAccounting = trim(gi.ObligadoContabilidad) == "SI"
	g.Origin = trim(gi.DirPartida)
	g.Carrier = Party{IDType: IDType(trim(gi.TipoIdentificacionTransportista)), ID: trim(gi.RucTransportista), Name: trim(gi.RazonSocialTransportista)}
	g.Plate = trim(gi.Placa)
	if g.TransportStart, err = readDate(gi.FechaIniTransporte); err != nil {
		return DeliveryGuide{}, nil, err
	}
	if g.TransportEnd, err = readDate(gi.FechaFinTransporte); err != nil {
		return DeliveryGuide{}, nil, err
	}
	if len(doc.Destinatarios) == 0 {
		return DeliveryGuide{}, nil, errors.New("la guía no tiene destinatarios")
	}
	for _, x := range doc.Destinatarios {
		rec, err := readRecipient(x)
		if err != nil {
			return DeliveryGuide{}, nil, err
		}
		g.Recipients = append(g.Recipients, rec)
	}
	info, err := env.info(r)
	if err != nil {
		return DeliveryGuide{}, nil, err
	}
	return g, info, nil
}

func readRecipient(x xmlGuideRecipient) (GuideRecipient, error) {
	r := GuideRecipient{ID: trim(x.IdentificacionDestinatario), Name: trim(x.RazonSocialDestinatario), Address: trim(x.DirDestinatario),
		Reason: trim(x.MotivoTraslado), CustomsDocument: trim(x.DocAduaneroUnico),
		DestinationEstablishment: trim(x.CodEstabDestino), Route: trim(x.Ruta)}
	if trim(x.CodDocSustento) != "" {
		s := &GuideSupport{DocType: DocType(trim(x.CodDocSustento)), Number: readDocumentNumber(x.NumDocSustento), Authorization: trim(x.NumAutDocSustento)}
		var err error
		if s.IssueDate, err = readDate(x.FechaEmisionDocSustento); err != nil {
			return GuideRecipient{}, err
		}
		r.Support = s
	}
	for _, it := range x.Detalles {
		q, err := readAmount(it.Cantidad)
		if err != nil {
			return GuideRecipient{}, err
		}
		r.Items = append(r.Items, GuideItem{Code: trim(it.CodigoInterno), AuxCode: trim(it.CodigoAdicional),
			Description: trim(it.Descripcion), Quantity: q})
	}
	return r, nil
}

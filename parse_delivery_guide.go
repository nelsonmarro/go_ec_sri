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

// ParseDeliveryGuide reads a delivery guide (guía de remisión 06, versions
// 1.0.0 and 1.1.0). The same rules as ParseInvoice apply.
//
// The guide has no fechaEmision: Header.IssueDate is the date of the access
// key, at midnight in Ecuador's time. A recipient without codDocSustento has
// no Support; numDocSustento is read with or without dashes.
//
// Reproducible reports whether issuing the parsed value again reproduces what
// was read: Unmodeled is empty and the value passes Validate.
func ParseDeliveryGuide(data []byte) (*ParsedDeliveryGuide, error) {
	g, info, unmodeled, err := parseDeliveryGuide(data)
	if err != nil {
		return nil, fmt.Errorf("no se pudo leer la guía de remisión: %w", err)
	}
	return &ParsedDeliveryGuide{DeliveryGuide: g, Authorization: info, Unmodeled: unmodeled}, nil
}

func parseDeliveryGuide(data []byte) (DeliveryGuide, *AuthorizationInfo, []string, error) {
	var doc readDeliveryGuide
	env, err := decodeReceipt(data, &doc)
	if err != nil {
		return DeliveryGuide{}, nil, nil, err
	}
	const wrongType = "el XML no es una guía de remisión (06)"
	if doc.XMLName.Local != "guiaRemision" {
		return DeliveryGuide{}, nil, nil, errors.New(wrongType)
	}
	r, err := readTributaria(doc.InfoTributaria, DocDeliveryGuide, wrongType)
	if err != nil {
		return DeliveryGuide{}, nil, nil, err
	}
	gi := doc.InfoGuiaRemision
	if gi == nil {
		return DeliveryGuide{}, nil, nil, errors.New("falta infoGuiaRemision")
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
		return DeliveryGuide{}, nil, nil, err
	}
	if g.TransportEnd, err = readDate(gi.FechaFinTransporte); err != nil {
		return DeliveryGuide{}, nil, nil, err
	}
	if len(doc.Destinatarios) == 0 {
		return DeliveryGuide{}, nil, nil, errors.New("la guía no tiene destinatarios")
	}
	for _, x := range doc.Destinatarios {
		rec, err := readRecipient(x)
		if err != nil {
			return DeliveryGuide{}, nil, nil, err
		}
		g.Recipients = append(g.Recipients, rec)
	}
	info, err := env.info(r)
	if err != nil {
		return DeliveryGuide{}, nil, nil, err
	}
	var notes []string
	if tributariaNotKept(doc.InfoTributaria) || notYesNo(gi.ObligadoContabilidad) || supportWithoutType(doc.Destinatarios) {
		notes = append(notes, UnmodeledNoteValueNotKept)
	}
	return g, info, unmodeledElements(env, knownDeliveryGuide, notes...), nil
}

func readRecipient(x xmlGuideRecipient) (GuideRecipient, error) {
	r := GuideRecipient{ID: trim(x.IdentificacionDestinatario), Name: trim(x.RazonSocialDestinatario), Address: trim(x.DirDestinatario),
		Reason: trim(x.MotivoTraslado), CustomsDocument: trim(x.DocAduaneroUnico),
		DestinationEstablishment: trim(x.CodEstabDestino), Route: trim(x.Ruta)}
	// Any of the four support elements makes a support, so that none is dropped
	// silently; Validate judges a support without its type.
	if trim(x.CodDocSustento) != "" || trim(x.NumDocSustento) != "" || trim(x.NumAutDocSustento) != "" || trim(x.FechaEmisionDocSustento) != "" {
		s := &GuideSupport{DocType: DocType(trim(x.CodDocSustento)), Number: readDocumentNumber(x.NumDocSustento), Authorization: trim(x.NumAutDocSustento)}
		if trim(x.FechaEmisionDocSustento) != "" { // a missing date stays zero: Validate refuses it
			var err error
			if s.IssueDate, err = readDate(x.FechaEmisionDocSustento); err != nil {
				return GuideRecipient{}, err
			}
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

// supportWithoutType reports a recipient with support data but without
// codDocSustento: re-issuing prints the type (01), which was not there.
func supportWithoutType(rs []xmlGuideRecipient) bool {
	for _, x := range rs {
		if trim(x.CodDocSustento) == "" &&
			(trim(x.NumDocSustento) != "" || trim(x.NumAutDocSustento) != "" || trim(x.FechaEmisionDocSustento) != "") {
			return true
		}
	}
	return false
}

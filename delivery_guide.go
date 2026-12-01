package sri

import (
	"fmt"
	"time"

	"github.com/shopspring/decimal"
)

// maxPlateLen is the length of placa in the 06 schema.
const maxPlateLen = MaxIDLen

// DeliveryGuide is a guía de remisión (06), version 1.1.0. It has no amounts.
type DeliveryGuide struct {
	// Header.IssueDate goes only into the access key: the guide's schema has
	// no fechaEmision.
	Header Header
	Issuer Issuer
	// Origin is dirPartida.
	Origin string
	// Carrier is the transportista: RUC, cédula, passport or foreign
	// identification (not a final consumer).
	Carrier Party
	Plate   string
	// TransportStart and TransportEnd are calendar dates (as given, in the
	// value's own location); the start cannot precede Header.IssueDate.
	TransportStart, TransportEnd time.Time
	Recipients                   []GuideRecipient
	Additional                   []AdditionalField
}

// GuideRecipient is one destinatario with the items it receives.
type GuideRecipient struct {
	ID, Name, Address string
	// Reason is motivoTraslado.
	Reason string
	// CustomsDocument is docAduaneroUnico, optional.
	CustomsDocument string
	// DestinationEstablishment is codEstabDestino, optional, 3 digits.
	DestinationEstablishment string
	// Route is optional.
	Route string
	// Support is the invoice the transfer is based on, optional.
	Support *GuideSupport
	Items   []GuideItem
}

// GuideSupport is the sustento of a transfer: an invoice.
type GuideSupport struct {
	// DocType must be DocInvoice; empty means DocInvoice.
	DocType DocType
	// Number is 001-001-000000123.
	Number string
	// Authorization is optional: 10, 37 or 49 digits when given.
	Authorization string
	IssueDate     time.Time
}

// GuideItem is one detalle of a recipient.
type GuideItem struct {
	Code, AuxCode, Description string
	Quantity                   decimal.Decimal
}

// calendarDay is the calendar date of t in its own location, at midnight UTC,
// so two values compare by date only.
func calendarDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// Validate checks the guide and returns nil or ValidationErrors with every
// problem found.
func (g DeliveryGuide) Validate() error {
	var v validation
	g.Issuer.validate(&v)
	g.Header.validate(&v, DocDeliveryGuide, g.Issuer.RUC)
	if normalizeText(g.Origin) == "" {
		v.add("origin", CodeGuideOriginRequired)
	} else if textTooLong(g.Origin, MaxTextLen) {
		v.add("origin", CodeTextTooLong)
	}
	g.Carrier.validate(&v, "carrier", CodePartyIDTypeInvalid)
	if p := normalizeText(g.Plate); p == "" || textTooLong(p, maxPlateLen) {
		v.add("plate", CodeGuidePlateInvalid)
	}
	g.validateDates(&v)
	if len(g.Recipients) == 0 {
		v.add("recipients", CodeGuideRecipientsRequired)
	}
	for i, r := range g.Recipients {
		r.validate(&v, fmt.Sprintf("recipients[%d]", i))
	}
	validateAdditional(&v, g.Additional)
	return v.result()
}

// validateDates checks both transport dates are present, the start is not
// before the issue date (SRI error 82) and the end is not before the start.
func (g DeliveryGuide) validateDates(v *validation) {
	if !validCalendarDate(g.TransportStart) {
		v.add("transport_start", CodeGuideTransportDatesInvalid)
	} else if validCalendarDate(g.Header.IssueDate) && calendarDay(g.TransportStart).Before(calendarDay(g.Header.IssueDate)) {
		v.add("transport_start", CodeGuideTransportDatesInvalid)
	}
	if !validCalendarDate(g.TransportEnd) {
		v.add("transport_end", CodeGuideTransportDatesInvalid)
	} else if validCalendarDate(g.TransportStart) && calendarDay(g.TransportEnd).Before(calendarDay(g.TransportStart)) {
		v.add("transport_end", CodeGuideTransportDatesInvalid)
	}
}

// maxCustomsDocLen is the length of docAduaneroUnico in the 06 schema.
const maxCustomsDocLen = 20

func (r GuideRecipient) validate(v *validation, p string) {
	if id := normalizeText(r.ID); id == "" || textTooLong(id, MaxIDLen) {
		v.add(p+".id", CodeGuideRecipientInvalid)
	}
	for _, f := range []struct{ field, value string }{{"name", r.Name}, {"address", r.Address}, {"reason", r.Reason}} {
		if normalizeText(f.value) == "" {
			v.add(p+"."+f.field, CodeGuideRecipientInvalid)
		} else if textTooLong(f.value, MaxTextLen) {
			v.add(p+"."+f.field, CodeTextTooLong)
		}
	}
	if e := r.DestinationEstablishment; e != "" && !threeDigits.MatchString(e) {
		v.add(p+".destination_establishment", CodeGuideRecipientInvalid)
	}
	if textTooLong(r.CustomsDocument, maxCustomsDocLen) {
		v.add(p+".customs_document", CodeGuideRecipientInvalid)
	}
	if textTooLong(r.Route, MaxTextLen) {
		v.add(p+".route", CodeTextTooLong)
	}
	if s := r.Support; s != nil {
		if (s.DocType != DocInvoice && s.DocType != "") || !documentNumber.MatchString(s.Number) || !validCalendarDate(s.IssueDate) ||
			(s.Authorization != "" && !supportAuthorization.MatchString(s.Authorization)) {
			v.add(p+".support", CodeGuideSupportInvalid)
		}
	}
	if len(r.Items) == 0 {
		v.add(p+".items", CodeGuideItemsRequired)
	}
	for j, it := range r.Items {
		q := fmt.Sprintf("%s.items[%d]", p, j)
		if normalizeText(it.Description) == "" {
			v.add(q+".description", CodeGuideItemInvalid)
		} else if textTooLong(it.Description, MaxTextLen) {
			v.add(q+".description", CodeTextTooLong)
		}
		if !it.Quantity.IsPositive() {
			v.add(q+".quantity", CodeGuideItemInvalid)
		} else if tooManyDecimals(it.Quantity, quantityPlaces) {
			v.add(q+".quantity", CodeAmountTooManyDecimals)
		}
		if textTooLong(it.Code, MaxCodeLen) {
			v.add(q+".code", CodeTextTooLong)
		}
		if textTooLong(it.AuxCode, MaxCodeLen) {
			v.add(q+".aux_code", CodeTextTooLong)
		}
	}
}

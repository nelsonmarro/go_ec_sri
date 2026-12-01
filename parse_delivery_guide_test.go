package sri

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// assertGuideEqual compares two guides field by field (decimals and dates by
// value, since 2 and 2.000000 are the same quantity).
func assertGuideEqual(t *testing.T, want, got DeliveryGuide) {
	t.Helper()
	assert.Equal(t, want.Header.Environment, got.Header.Environment)
	assert.Equal(t, want.Header.Establishment, got.Header.Establishment)
	assert.Equal(t, want.Header.EmissionPoint, got.Header.EmissionPoint)
	assert.Equal(t, want.Header.Sequential, got.Header.Sequential)
	assert.Equal(t, want.Header.AccessKey, got.Header.AccessKey)
	assert.True(t, want.Header.IssueDate.Equal(got.Header.IssueDate), "issue date %v, want %v", got.Header.IssueDate, want.Header.IssueDate)
	assert.Equal(t, want.Issuer, got.Issuer)
	assert.Equal(t, want.Origin, got.Origin)
	assert.Equal(t, want.Carrier, got.Carrier)
	assert.Equal(t, want.Plate, got.Plate)
	assert.True(t, want.TransportStart.Equal(got.TransportStart), "start %v, want %v", got.TransportStart, want.TransportStart)
	assert.True(t, want.TransportEnd.Equal(got.TransportEnd), "end %v, want %v", got.TransportEnd, want.TransportEnd)
	assert.Equal(t, want.Additional, got.Additional)
	require.Len(t, got.Recipients, len(want.Recipients))
	for i, w := range want.Recipients {
		g := got.Recipients[i]
		assert.Equal(t, w.ID, g.ID, i)
		assert.Equal(t, w.Name, g.Name, i)
		assert.Equal(t, w.Address, g.Address, i)
		assert.Equal(t, w.Reason, g.Reason, i)
		assert.Equal(t, w.CustomsDocument, g.CustomsDocument, i)
		assert.Equal(t, w.DestinationEstablishment, g.DestinationEstablishment, i)
		assert.Equal(t, w.Route, g.Route, i)
		if w.Support == nil {
			assert.Nil(t, g.Support, i)
		} else if assert.NotNil(t, g.Support, i) {
			assert.Equal(t, w.Support.DocType, g.Support.DocType, i)
			assert.Equal(t, w.Support.Number, g.Support.Number, i)
			assert.Equal(t, w.Support.Authorization, g.Support.Authorization, i)
			assert.True(t, w.Support.IssueDate.Equal(g.Support.IssueDate), i)
		}
		require.Len(t, g.Items, len(w.Items), i)
		for j, it := range w.Items {
			assert.Equal(t, it.Code, g.Items[j].Code, "%d/%d", i, j)
			assert.Equal(t, it.AuxCode, g.Items[j].AuxCode, "%d/%d", i, j)
			assert.Equal(t, it.Description, g.Items[j].Description, "%d/%d", i, j)
			assertDec(t, it.Quantity.String(), g.Items[j].Quantity, i, j)
		}
	}
}

func TestParseDeliveryGuideRoundTrip(t *testing.T) {
	want := goldenDeliveryGuide()
	p, err := ParseDeliveryGuide(readGolden(t, "delivery_guide_06.golden.xml"))
	require.NoError(t, err)
	assert.Nil(t, p.Authorization, "a bare receipt has no authorization")
	// The issue date comes from the access key: midnight in Ecuador.
	assert.True(t, p.DeliveryGuide.Header.IssueDate.Equal(time.Date(2026, 11, 20, 0, 0, 0, 0, ecuadorTime)))
	assertGuideEqual(t, want, p.DeliveryGuide)
}

func TestParseDeliveryGuideIssueDateIsNotTheTransportStart(t *testing.T) {
	g := goldenDeliveryGuide()
	g.TransportStart = time.Date(2026, 11, 25, 0, 0, 0, 0, ecuadorTime)
	g.TransportEnd = g.TransportStart
	b, err := DeliveryGuideXML(g)
	require.NoError(t, err)
	p, err := ParseDeliveryGuide(b.XML)
	require.NoError(t, err)
	assert.True(t, p.DeliveryGuide.Header.IssueDate.Equal(ecDate(2026, 11, 20)), "got %v", p.DeliveryGuide.Header.IssueDate)
	assert.True(t, p.DeliveryGuide.TransportStart.Equal(ecDate(2026, 11, 25)))
}

func TestParseDeliveryGuideV100Envelope(t *testing.T) {
	p, err := ParseDeliveryGuide(readFile(t, "read", "guia_100.xml"))
	require.NoError(t, err)
	want := DeliveryGuide{
		Header: Header{Environment: EnvironmentTest, Establishment: "002", EmissionPoint: "003", Sequential: "000000012",
			IssueDate: ecDate(2025, 2, 25), AccessKey: "2502202506179000000200110020030000000128765432110"},
		Issuer: Issuer{RUC: "1790000002001", BusinessName: "NEGOCIO DE PRUEBA S.A.", TradeName: "NEGOCIO", MainAddress: "Av. Colón 45",
			EstablishmentAddress: "Calle Bodega 9", SpecialTaxpayerNumber: "5368"},
		Origin:         "Calle Bodega 9, Quito",
		Carrier:        Party{IDType: IDRUC, ID: "1790000000001", Name: "TRANSPORTES ANDINOS S.A."},
		Plate:          "ABC-123",
		TransportStart: ecDate(2025, 2, 25), TransportEnd: ecDate(2025, 2, 27),
		Recipients: []GuideRecipient{
			{ID: "1700000001", Name: "MARÍA LÓPEZ", Address: "Av. 10 de Agosto 55, Ambato", Reason: "Venta",
				Support: &GuideSupport{DocType: DocInvoice, Number: "001-002-000000045", Authorization: "1234567890", IssueDate: ecDate(2025, 2, 24)},
				Items: []GuideItem{{Code: "P-100", AuxCode: "AUX-1", Description: "Silla de oficina", Quantity: dec("3")},
					{Description: "Mesa", Quantity: dec("10.5")}}},
			{ID: "1790000000001", Name: "ALMACENES DEL SUR S.A.", Address: "Calle Larga 1, Cuenca", Reason: "Traslado entre bodegas",
				DestinationEstablishment: "002", Route: "Quito - Cuenca",
				Items: []GuideItem{{Code: "P-200", Description: "Archivador", Quantity: dec("20")}}},
		},
		Additional: []AdditionalField{{Name: "Observación", Value: "Frágil"}},
	}
	assertGuideEqual(t, want, p.DeliveryGuide)
	assertInfo(t, p.Authorization, "2502202506179000000200110020030000000128765432110", time.Date(2025, 2, 25, 14, 15, 0, 0, time.UTC), EnvironmentTest)
}

func TestParseDeliveryGuideErrors(t *testing.T) {
	cases := map[string]struct {
		data []byte
		want string
	}{
		"an invoice is not a guide":    {readGolden(t, "invoice_01.golden.xml"), "no se pudo leer la guía de remisión: el XML no es una guía de remisión (06)"},
		"a withholding is not a guide": {readGolden(t, "withholding_07.golden.xml"), "no se pudo leer la guía de remisión: el XML no es una guía de remisión (06)"},
		"not XML":                      {[]byte("hola"), "no se pudo leer la guía de remisión: el XML está mal formado"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			p, err := ParseDeliveryGuide(c.data)
			assert.Nil(t, p)
			require.Error(t, err)
			assert.Contains(t, err.Error(), c.want)
		})
	}
}

func TestParseDeliveryGuideMissingInfo(t *testing.T) {
	b := readGolden(t, "delivery_guide_06.golden.xml")
	p, err := ParseDeliveryGuide([]byte(strings.ReplaceAll(string(b), "infoGuiaRemision", "otro")))
	assert.Nil(t, p)
	assert.EqualError(t, err, "no se pudo leer la guía de remisión: falta infoGuiaRemision")
	p, err = ParseDeliveryGuide([]byte(strings.Replace(string(b), "<fechaIniTransporte>20/11/2026", "<fechaIniTransporte>20-11-2026", 1)))
	assert.Nil(t, p)
	assert.EqualError(t, err, `no se pudo leer la guía de remisión: la fecha no es válida: "20-11-2026"`)
}

// authorizedGuideDate is the authorization of the guide sample: 14:00 UTC,
// 09:00 in Ecuador.
var authorizedGuideDate = time.Date(2026, 11, 20, 14, 0, 0, 0, time.UTC)

// TestAuthorizedDeliveryGuideSample keeps testdata/authorized/delivery_guide_06.xml
// (the golden inside its envelope) in step with the golden; -update rewrites it.
func TestAuthorizedDeliveryGuideSample(t *testing.T) {
	got, err := AuthorizedXML(Authorization{Status: StatusAuthorized, AccessKey: guideKey, Number: guideKey,
		Date: authorizedGuideDate, Environment: EnvironmentTest, XML: readGolden(t, "delivery_guide_06.golden.xml")})
	require.NoError(t, err)
	path := filepath.Join("testdata", "authorized", "delivery_guide_06.xml")
	if *update {
		require.NoError(t, os.WriteFile(path, got, 0o644))
	}
	want, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, string(want), string(got))
	p, err := ParseDeliveryGuide(want)
	require.NoError(t, err)
	assertInfo(t, p.Authorization, guideKey, authorizedGuideDate, EnvironmentTest)
	assertGuideEqual(t, goldenDeliveryGuide(), p.DeliveryGuide)
}

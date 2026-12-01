package sri

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// guideKey is the hand-built access key of goldenDeliveryGuide: date
// 20112026, type 06, RUC, environment 1, series 001001, sequential 4, code
// 12345678, emission 1 and its check digit.
const guideKey = "2011202606179000000200110010010000000041234567810"

func goldenDeliveryGuide() DeliveryGuide {
	return DeliveryGuide{
		Header: Header{Environment: EnvironmentTest, Establishment: "001", EmissionPoint: "001", Sequential: "000000004",
			IssueDate: time.Date(2026, 11, 20, 0, 0, 0, 0, ecuadorTime), AccessKey: guideKey},
		Issuer:         goldenIssuer(),
		Origin:         "Av. Amazonas N1-1",
		Carrier:        Party{IDType: IDCedula, ID: "1700000001", Name: "JUAN PÉREZ"},
		Plate:          "PBA1234",
		TransportStart: time.Date(2026, 11, 20, 0, 0, 0, 0, ecuadorTime),
		TransportEnd:   time.Date(2026, 11, 21, 0, 0, 0, 0, ecuadorTime),
		Recipients: []GuideRecipient{{
			ID: "1790000000001", Name: "CLIENTE & HIJOS S.A.", Address: "Calle Sucre 123, Quito", Reason: "Venta",
			DestinationEstablishment: "001", Route: "Quito - Ambato",
			Support: &GuideSupport{DocType: DocInvoice, Number: "001-001-000000007",
				Authorization: "1811202601179000000200110010010000000071234567818",
				IssueDate:     time.Date(2026, 11, 18, 0, 0, 0, 0, ecuadorTime)},
			Items: []GuideItem{{Code: "P-001", Description: "Libro", Quantity: dec("2")},
				{Description: "Caja de embalaje", Quantity: dec("1.5")}},
		}},
	}
}

func TestDeliveryGuideXMLGolden(t *testing.T) {
	got, err := DeliveryGuideXML(goldenDeliveryGuide())
	require.NoError(t, err)
	assert.Equal(t, string(readGolden(t, "delivery_guide_06.golden.xml")), string(got.XML))
	assert.Equal(t, guideKey, got.AccessKey)
	assert.NotContains(t, string(got.XML), "fechaEmision>", "the guide has no fechaEmision")
	assert.Contains(t, string(got.XML), "<numDocSustento>001-001-000000007</numDocSustento>")
}

func TestDeliveryGuideXMLValidatesAgainstXSD(t *testing.T) {
	second := GuideRecipient{ID: "1700000001", Name: "OTRO CLIENTE", Address: "Av. 10 de Agosto", Reason: "Traslado entre bodegas",
		Items: []GuideItem{{Description: "Mesa", Quantity: dec("3")}}}
	cases := map[string]func(*DeliveryGuide){
		"golden":         func(*DeliveryGuide) {},
		"no support":     func(g *DeliveryGuide) { g.Recipients[0].Support = nil },
		"no optionals":   func(g *DeliveryGuide) { g.Recipients[0] = second },
		"two recipients": func(g *DeliveryGuide) { g.Recipients = append(g.Recipients, second) },
		"carrier RUC": func(g *DeliveryGuide) {
			g.Carrier = Party{IDType: IDRUC, ID: "1790000000001", Name: "TRANSPORTES S.A."}
		},
		"carrier passport":   func(g *DeliveryGuide) { g.Carrier = Party{IDType: IDPassport, ID: "AB123456", Name: "JOHN SMITH"} },
		"carrier foreign id": func(g *DeliveryGuide) { g.Carrier = Party{IDType: IDForeign, ID: "X-99887766", Name: "JOHN SMITH"} },
		"rimpe and special":  func(g *DeliveryGuide) { g.Issuer.Rimpe = RimpeEntrepreneur; g.Issuer.SpecialTaxpayerNumber = "123" },
		"six decimals":       func(g *DeliveryGuide) { g.Recipients[0].Items[0].Quantity = dec("0.333333") },
		"fifteen additional": func(g *DeliveryGuide) { g.Additional = fifteenFields() },
		"escapes": func(g *DeliveryGuide) {
			g.Recipients[0].Name = escapingName
			g.Recipients[0].Items[0].Description = escapingName
		},
		"generated key": func(g *DeliveryGuide) { g.Header.AccessKey, g.Header.Sequential = "", "4" },
		"customs, aux code, same day": func(g *DeliveryGuide) {
			g.Recipients[0].CustomsDocument = "12345678901234567890"
			g.Recipients[0].Items[0].AuxCode = "AUX-1"
			g.TransportEnd = g.TransportStart
		},
		"texts of exactly 300 characters": func(g *DeliveryGuide) {
			g.Origin = strings.Repeat("ñ", 300)
			g.Recipients[0].Reason = strings.Repeat("á", 300)
			g.Recipients[0].Route = strings.Repeat("r", 300)
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			g := goldenDeliveryGuide()
			mutate(&g)
			got, err := DeliveryGuideXML(g)
			require.NoError(t, err)
			validateXSD(t, deliveryGuideXSD, got.XML)
		})
	}
}

func TestDeliveryGuideXMLOptionalsAreOmitted(t *testing.T) {
	g := goldenDeliveryGuide()
	g.Recipients[0].Support, g.Recipients[0].Route, g.Recipients[0].DestinationEstablishment = nil, "", ""
	g.Recipients[0].Items = []GuideItem{{Description: "Libro", Quantity: dec("2")}}
	got, err := DeliveryGuideXML(g)
	require.NoError(t, err)
	x := string(got.XML)
	for _, tag := range []string{"codDocSustento", "numDocSustento", "numAutDocSustento", "fechaEmisionDocSustento", "ruta",
		"codEstabDestino", "docAduaneroUnico", "codigoInterno", "codigoAdicional", "GEN"} {
		assert.NotContains(t, x, tag)
	}
	assert.Contains(t, x, "<cantidad>2.000000</cantidad>")
}

func TestDeliveryGuideXMLGeneratesAccessKey(t *testing.T) {
	g := goldenDeliveryGuide()
	g.Header.AccessKey, g.Header.Sequential = "", "4"
	got, err := DeliveryGuideXML(g)
	require.NoError(t, err)
	parts, err := ParseAccessKey(got.AccessKey)
	require.NoError(t, err)
	assert.Equal(t, DocDeliveryGuide, parts.Doc)
	assert.Equal(t, "20112026", got.AccessKey[:8])
	assert.Contains(t, string(got.XML), "<claveAcceso>"+got.AccessKey+"</claveAcceso>")
}

func TestDeliveryGuideXMLInvalidReturnsValidationErrors(t *testing.T) {
	g := goldenDeliveryGuide()
	g.Plate = ""
	got, err := DeliveryGuideXML(g)
	assert.Equal(t, g.Validate(), err)
	assert.Equal(t, []string{"plate guide_plate_invalid"}, problems(t, err))
	assert.Nil(t, got.XML)
}

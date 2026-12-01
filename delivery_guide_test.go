package sri

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDeliveryGuideValidateGolden(t *testing.T) {
	g := goldenDeliveryGuide()
	require.NoError(t, g.Validate())
}

func TestDeliveryGuideValidateRules(t *testing.T) {
	long := func(n int) string { return strings.Repeat("a", n) }
	day := func(d int) time.Time { return time.Date(2026, 11, d, 0, 0, 0, 0, ecuadorTime) }
	cases := []struct {
		name   string
		mutate func(*DeliveryGuide)
		want   []string
	}{
		{"issuer ruc", func(g *DeliveryGuide) { g.Header.AccessKey, g.Issuer.RUC = "", "123" }, []string{"issuer.ruc issuer_ruc_invalid"}},
		{"header sequential", func(g *DeliveryGuide) { g.Header.AccessKey, g.Header.Sequential = "", "0" }, []string{"header.sequential header_sequential_invalid"}},
		{"key of another type", func(g *DeliveryGuide) { g.Header.AccessKey = "1811202601179000000200110010010000000071234567818" }, []string{"header.access_key access_key_mismatch"}},
		{"origin empty", func(g *DeliveryGuide) { g.Origin = " " }, []string{"origin guide_origin_required"}},
		{"origin 301", func(g *DeliveryGuide) { g.Origin = long(301) }, []string{"origin text_too_long"}},
		{"carrier final consumer", func(g *DeliveryGuide) { g.Carrier = Party{IDType: IDFinalConsumer, ID: FinalConsumerID, Name: "X"} }, []string{"carrier.id_type party_id_type_invalid"}},
		{"carrier cedula", func(g *DeliveryGuide) { g.Carrier.ID = "1700000002" }, []string{"carrier.id party_cedula_invalid"}},
		{"carrier name", func(g *DeliveryGuide) { g.Carrier.Name = "" }, []string{"carrier.name party_name_required"}},
		{"plate empty", func(g *DeliveryGuide) { g.Plate = "  " }, []string{"plate guide_plate_invalid"}},
		{"plate 21", func(g *DeliveryGuide) { g.Plate = long(21) }, []string{"plate guide_plate_invalid"}},
		{"plate 20", func(g *DeliveryGuide) { g.Plate = long(20) }, nil},
		{"start zero", func(g *DeliveryGuide) { g.TransportStart = time.Time{} }, []string{"transport_start guide_transport_dates_invalid"}},
		{"end zero", func(g *DeliveryGuide) { g.TransportEnd = time.Time{} }, []string{"transport_end guide_transport_dates_invalid"}},
		{"start a day before issue", func(g *DeliveryGuide) { g.TransportStart = day(19) }, []string{"transport_start guide_transport_dates_invalid"}},
		{"start the same day, late hour", func(g *DeliveryGuide) { g.TransportStart = time.Date(2026, 11, 20, 23, 59, 0, 0, ecuadorTime) }, nil},
		{"end before start", func(g *DeliveryGuide) { g.TransportEnd = day(19) }, []string{"transport_end guide_transport_dates_invalid"}},
		{"no recipients", func(g *DeliveryGuide) { g.Recipients = nil }, []string{"recipients guide_recipients_required"}},
		{"recipient id empty", func(g *DeliveryGuide) { g.Recipients[0].ID = "" }, []string{"recipients[0].id guide_recipient_invalid"}},
		{"recipient id 21", func(g *DeliveryGuide) { g.Recipients[0].ID = long(21) }, []string{"recipients[0].id guide_recipient_invalid"}},
		{"recipient name empty", func(g *DeliveryGuide) { g.Recipients[0].Name = "" }, []string{"recipients[0].name guide_recipient_invalid"}},
		{"recipient address empty", func(g *DeliveryGuide) { g.Recipients[0].Address = "" }, []string{"recipients[0].address guide_recipient_invalid"}},
		{"recipient reason empty", func(g *DeliveryGuide) { g.Recipients[0].Reason = "" }, []string{"recipients[0].reason guide_recipient_invalid"}},
		{"establishment of 2 digits", func(g *DeliveryGuide) { g.Recipients[0].DestinationEstablishment = "01" }, []string{"recipients[0].destination_establishment guide_recipient_invalid"}},
		{"establishment with letters", func(g *DeliveryGuide) { g.Recipients[0].DestinationEstablishment = "00a" }, []string{"recipients[0].destination_establishment guide_recipient_invalid"}},
		{"customs 21", func(g *DeliveryGuide) { g.Recipients[0].CustomsDocument = long(21) }, []string{"recipients[0].customs_document guide_recipient_invalid"}},
		{"name 301", func(g *DeliveryGuide) { g.Recipients[0].Name = long(301) }, []string{"recipients[0].name text_too_long"}},
		{"address 301", func(g *DeliveryGuide) { g.Recipients[0].Address = long(301) }, []string{"recipients[0].address text_too_long"}},
		{"reason 301", func(g *DeliveryGuide) { g.Recipients[0].Reason = long(301) }, []string{"recipients[0].reason text_too_long"}},
		{"route 301", func(g *DeliveryGuide) { g.Recipients[0].Route = long(301) }, []string{"recipients[0].route text_too_long"}},
		{"support of a credit note", func(g *DeliveryGuide) { g.Recipients[0].Support.DocType = DocCreditNote }, []string{"recipients[0].support guide_support_invalid"}},
		{"support number", func(g *DeliveryGuide) { g.Recipients[0].Support.Number = "001001000000007" }, []string{"recipients[0].support guide_support_invalid"}},
		{"support date zero", func(g *DeliveryGuide) { g.Recipients[0].Support.IssueDate = time.Time{} }, []string{"recipients[0].support guide_support_invalid"}},
		{"support authorization 11", func(g *DeliveryGuide) { g.Recipients[0].Support.Authorization = "12345678901" }, []string{"recipients[0].support guide_support_invalid"}},
		{"support authorization 10", func(g *DeliveryGuide) { g.Recipients[0].Support.Authorization = "1234567890" }, nil},
		{"support authorization empty", func(g *DeliveryGuide) { g.Recipients[0].Support.Authorization = "" }, nil},
		{"no items", func(g *DeliveryGuide) { g.Recipients[0].Items = nil }, []string{"recipients[0].items guide_items_required"}},
		{"item description empty", func(g *DeliveryGuide) { g.Recipients[0].Items[1].Description = "" }, []string{"recipients[0].items[1].description guide_item_invalid"}},
		{"item quantity zero", func(g *DeliveryGuide) { g.Recipients[0].Items[0].Quantity = dec("0") }, []string{"recipients[0].items[0].quantity guide_item_invalid"}},
		{"item quantity negative", func(g *DeliveryGuide) { g.Recipients[0].Items[0].Quantity = dec("-1") }, []string{"recipients[0].items[0].quantity guide_item_invalid"}},
		{"item quantity 7 decimals", func(g *DeliveryGuide) { g.Recipients[0].Items[0].Quantity = dec("0.1234567") }, []string{"recipients[0].items[0].quantity amount_too_many_decimals"}},
		{"item description 301", func(g *DeliveryGuide) { g.Recipients[0].Items[0].Description = long(301) }, []string{"recipients[0].items[0].description text_too_long"}},
		{"item code 26", func(g *DeliveryGuide) { g.Recipients[0].Items[0].Code = long(26) }, []string{"recipients[0].items[0].code text_too_long"}},
		{"item aux code 26", func(g *DeliveryGuide) { g.Recipients[0].Items[0].AuxCode = long(26) }, []string{"recipients[0].items[0].aux_code text_too_long"}},
		{"second recipient indexed", func(g *DeliveryGuide) {
			g.Recipients = append(g.Recipients, GuideRecipient{ID: "1700000001", Name: "N", Address: "A", Reason: "R", Items: []GuideItem{{Description: "D", Quantity: dec("1")}}})
			g.Recipients[1].Reason = ""
		}, []string{"recipients[1].reason guide_recipient_invalid"}},
		{"additional over 15", func(g *DeliveryGuide) { g.Additional = append(fifteenFields(), AdditionalField{Name: "x", Value: "y"}) }, []string{"additional additional_fields_limit"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			g := goldenDeliveryGuide()
			c.mutate(&g)
			assert.Equal(t, c.want, problems(t, g.Validate()))
		})
	}
}

func TestGuideSupportDocTypeEmptyIsInvoice(t *testing.T) {
	g := goldenDeliveryGuide()
	g.Recipients[0].Support.DocType = ""
	assert.NoError(t, g.Validate())
	got, err := DeliveryGuideXML(g)
	require.NoError(t, err)
	assert.Contains(t, string(got.XML), "<codDocSustento>01</codDocSustento>")
	g.Recipients[0].Support.DocType = DocCreditNote
	assert.Equal(t, []string{"recipients[0].support guide_support_invalid"}, problems(t, g.Validate()))
}

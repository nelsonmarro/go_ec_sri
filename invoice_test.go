package sri

import (
	"bytes"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// code12345678 is the 4 bytes crypto/rand.Int reads to draw 12345678.
var code12345678 = []byte{0x00, 0xBC, 0x61, 0x4E}

func testIssuer() Issuer {
	return Issuer{RUC: "1790000002001", BusinessName: "NEGOCIO DE PRUEBA S.A.", MainAddress: "Av. Amazonas N1-1"}
}

func testHeader() Header {
	return Header{
		Environment: EnvironmentTest, Establishment: "001", EmissionPoint: "001", Sequential: "7",
		IssueDate: time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC),
	}
}

func testBuyer() Party {
	return Party{IDType: IDRUC, ID: "1790000000001", Name: "CLIENTE & HIJOS S.A.", Email: "cliente@ejemplo.com"}
}

// sampleInvoice totals 123.50: 20 at 0 % plus 90 at 15 % (13.50 of VAT).
func sampleInvoice() Invoice {
	return Invoice{
		Header:     testHeader(),
		Issuer:     testIssuer(),
		Buyer:      testBuyer(),
		Lines:      []Line{line("2", "10", "0", VAT0), line("1", "100", "10", VAT15)},
		Payments:   []Payment{{Method: "01", Amount: dec("123.50")}},
		Additional: []AdditionalField{{Name: "Correo", Value: "cliente@ejemplo.com"}},
	}
}

// keyFor generates the access key the header and issuer of a document imply.
func keyFor(t *testing.T, doc DocType, h Header, ruc string) string {
	t.Helper()
	seq := strings.Repeat("0", 9-len(h.Sequential)) + h.Sequential
	key, err := GenerateAccessKey(h.IssueDate, doc, ruc, h.Environment, h.Establishment, h.EmissionPoint, seq, bytes.NewReader(code12345678))
	require.NoError(t, err)
	return key
}

// problems returns "field code" for each problem and checks every message
// is the one of its code.
func problems(t *testing.T, err error) []string {
	t.Helper()
	if err == nil {
		return nil
	}
	var errs ValidationErrors
	require.True(t, errors.As(err, &errs), "error is %T, want ValidationErrors", err)
	out := make([]string, len(errs))
	for i, e := range errs {
		assert.Equal(t, validationMessages[e.Code], e.Message, e.Code)
		assert.NotEmpty(t, e.Message, e.Code)
		out[i] = e.Field + " " + e.Code
	}
	return out
}

// payTotal makes the single payment equal the invoice total, so a case that
// changes the lines reports only its own problem.
func payTotal(i *Invoice) { i.Payments = []Payment{{Method: "01", Amount: i.Totals().Total}} }

func TestInvoiceValidateSample(t *testing.T) {
	inv := sampleInvoice()
	require.NoError(t, inv.Validate())
	assert.Nil(t, inv.Validate())
	inv.Header.AccessKey = keyFor(t, DocInvoice, inv.Header, inv.Issuer.RUC)
	assert.Equal(t, "1811202601179000000200110010010000000071234567818", inv.Header.AccessKey)
	assert.NoError(t, inv.Validate())
}

func TestInvoiceValidate(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Invoice)
		want   []string
	}{
		// Issuer.
		{"issuer RUC with 12 digits", func(i *Invoice) { i.Issuer.RUC = "179000000200" }, []string{"issuer.ruc issuer_ruc_invalid"}},
		{"issuer RUC failing módulo 11 is accepted", func(i *Invoice) { i.Issuer.RUC = "1790000003001" }, nil},
		{"issuer without business name", func(i *Invoice) { i.Issuer.BusinessName = "  " }, []string{"issuer.business_name issuer_name_required"}},
		{"issuer business name of 300", func(i *Invoice) { i.Issuer.BusinessName = strings.Repeat("ñ", 300) }, nil},
		{"issuer business name of 301", func(i *Invoice) { i.Issuer.BusinessName = strings.Repeat("ñ", 301) }, []string{"issuer.business_name text_too_long"}},
		{"issuer trade name of 301", func(i *Invoice) { i.Issuer.TradeName = strings.Repeat("ñ", 301) }, []string{"issuer.trade_name text_too_long"}},
		{"issuer main address of 301", func(i *Invoice) { i.Issuer.MainAddress = strings.Repeat("ñ", 301) }, []string{"issuer.main_address text_too_long"}},
		{"issuer establishment address of 301", func(i *Invoice) { i.Issuer.EstablishmentAddress = strings.Repeat("ñ", 301) }, []string{"issuer.establishment_address text_too_long"}},
		{"buyer name of 301", func(i *Invoice) { i.Buyer.Name = strings.Repeat("ñ", 301) }, []string{"buyer.name text_too_long"}},
		{"buyer address of 300", func(i *Invoice) { i.Buyer.Address = strings.Repeat("ñ", 300) }, nil},
		{"buyer address of 301", func(i *Invoice) { i.Buyer.Address = strings.Repeat("ñ", 301) }, []string{"buyer.address text_too_long"}},
		{"line description of 301", func(i *Invoice) { i.Lines[0].Description = strings.Repeat("ñ", 301) }, []string{"lines[0].description text_too_long"}},
		{"line description of 300 padded with blanks", func(i *Invoice) {
			i.Lines[0].Description = strings.Repeat(" ", 301) + "\n" + strings.Repeat("ñ", 300) + "\n" + strings.Repeat(" ", 301)
		}, nil},
		{"issuer without main address", func(i *Invoice) { i.Issuer.MainAddress = "" }, []string{"issuer.main_address issuer_address_required"}},

		{"withholding agent resolution of 1 digit", func(i *Invoice) { i.Issuer.WithholdingAgentResolution = "1" }, nil},
		{"withholding agent resolution of 8 digits", func(i *Invoice) { i.Issuer.WithholdingAgentResolution = "12345678" }, nil},
		{"withholding agent resolution of 9 digits", func(i *Invoice) { i.Issuer.WithholdingAgentResolution = "123456789" }, []string{"issuer.withholding_agent_resolution issuer_withholding_agent_invalid"}},
		{"withholding agent resolution as printed", func(i *Invoice) {
			i.Issuer.WithholdingAgentResolution = "NAC-DNCRASC20-00000001"
		}, []string{"issuer.withholding_agent_resolution issuer_withholding_agent_invalid"}},
		{"special taxpayer number of 3 characters", func(i *Invoice) { i.Issuer.SpecialTaxpayerNumber = "A12" }, nil},
		{"special taxpayer number of 13 characters", func(i *Invoice) { i.Issuer.SpecialTaxpayerNumber = "ABCDEFG123456" }, nil},
		{"special taxpayer number of 2 characters", func(i *Invoice) { i.Issuer.SpecialTaxpayerNumber = "12" }, []string{"issuer.special_taxpayer_number issuer_special_taxpayer_invalid"}},
		{"special taxpayer number of 14 characters", func(i *Invoice) { i.Issuer.SpecialTaxpayerNumber = "ABCDEFG1234567" }, []string{"issuer.special_taxpayer_number issuer_special_taxpayer_invalid"}},
		{"special taxpayer number with a hyphen", func(i *Invoice) { i.Issuer.SpecialTaxpayerNumber = "123-45" }, []string{"issuer.special_taxpayer_number issuer_special_taxpayer_invalid"}},
		{"RIMPE entrepreneur", func(i *Invoice) { i.Issuer.Rimpe = RimpeEntrepreneur }, nil},
		{"RIMPE popular business", func(i *Invoice) { i.Issuer.Rimpe = RimpePopularBusiness }, nil},
		{"unknown RIMPE regime", func(i *Invoice) { i.Issuer.Rimpe = "rimpe" }, []string{"issuer.rimpe issuer_rimpe_invalid"}},

		// Header.
		{"environment 0", func(i *Invoice) { i.Header.Environment = 0 }, []string{"header.environment header_environment_invalid"}},
		{"environment 3", func(i *Invoice) { i.Header.Environment = 3 }, []string{"header.environment header_environment_invalid"}},
		{"production environment", func(i *Invoice) { i.Header.Environment = EnvironmentProduction }, nil},
		{"establishment with 1 digit", func(i *Invoice) { i.Header.Establishment = "1" }, []string{"header.establishment header_establishment_invalid"}},
		{"establishment with letters", func(i *Invoice) { i.Header.Establishment = "00A" }, []string{"header.establishment header_establishment_invalid"}},
		{"emission point with 4 digits", func(i *Invoice) { i.Header.EmissionPoint = "0011" }, []string{"header.emission_point header_emission_point_invalid"}},
		{"empty sequential", func(i *Invoice) { i.Header.Sequential = "" }, []string{"header.sequential header_sequential_invalid"}},
		{"zero sequential", func(i *Invoice) { i.Header.Sequential = "000000000" }, []string{"header.sequential header_sequential_invalid"}},
		{"sequential with 10 digits", func(i *Invoice) { i.Header.Sequential = "1234567890" }, []string{"header.sequential header_sequential_invalid"}},
		{"sequential with a letter", func(i *Invoice) { i.Header.Sequential = "12a" }, []string{"header.sequential header_sequential_invalid"}},
		{"sequential with 9 digits", func(i *Invoice) { i.Header.Sequential = "000000007" }, nil},
		{"sequential with 1 digit", func(i *Invoice) { i.Header.Sequential = "1" }, nil},
		{"no issue date", func(i *Invoice) { i.Header.IssueDate = time.Time{} }, []string{"header.issue_date header_issue_date_required"}},

		// Access key.
		{"access key with a wrong check digit", func(i *Invoice) {
			i.Header.AccessKey = "1811202601179000000200110010010000000071234567816"
		}, []string{"header.access_key access_key_invalid"}},
		{"access key of 48 digits", func(i *Invoice) {
			i.Header.AccessKey = "181120260117900000020011001001000000007123456781"
		}, []string{"header.access_key access_key_invalid"}},
		{"access key of another date", func(i *Invoice) {
			i.Header.AccessKey = keyFor(t, DocInvoice, i.Header, i.Issuer.RUC)
			i.Header.IssueDate = i.Header.IssueDate.AddDate(0, 0, 1)
		}, []string{"header.access_key access_key_mismatch"}},
		{"access key of another RUC", func(i *Invoice) {
			i.Header.AccessKey = keyFor(t, DocInvoice, i.Header, "1790000003001")
		}, []string{"header.access_key access_key_mismatch"}},
		{"access key of another environment", func(i *Invoice) {
			i.Header.AccessKey = keyFor(t, DocInvoice, i.Header, i.Issuer.RUC)
			i.Header.Environment = EnvironmentProduction
		}, []string{"header.access_key access_key_mismatch"}},
		{"access key of another establishment", func(i *Invoice) {
			i.Header.AccessKey = keyFor(t, DocInvoice, i.Header, i.Issuer.RUC)
			i.Header.Establishment = "002"
		}, []string{"header.access_key access_key_mismatch"}},
		{"access key of another emission point", func(i *Invoice) {
			i.Header.AccessKey = keyFor(t, DocInvoice, i.Header, i.Issuer.RUC)
			i.Header.EmissionPoint = "002"
		}, []string{"header.access_key access_key_mismatch"}},
		{"access key of another sequential", func(i *Invoice) {
			i.Header.AccessKey = keyFor(t, DocInvoice, i.Header, i.Issuer.RUC)
			i.Header.Sequential = "8"
		}, []string{"header.access_key access_key_mismatch"}},
		{"access key with emission type 2", func(i *Invoice) {
			key48 := keyFor(t, DocInvoice, i.Header, i.Issuer.RUC)[:47] + "2"
			i.Header.AccessKey = key48 + strconv.Itoa(checkDigit(key48))
			require.True(t, ValidAccessKey(i.Header.AccessKey))
		}, []string{"header.access_key access_key_mismatch"}},
		{"access key of another document type", func(i *Invoice) {
			i.Header.AccessKey = keyFor(t, DocCreditNote, i.Header, i.Issuer.RUC)
		}, []string{"header.access_key access_key_mismatch"}},
		{"access key with a 9 digit sequential", func(i *Invoice) {
			i.Header.Sequential = "000000007"
			i.Header.AccessKey = keyFor(t, DocInvoice, i.Header, i.Issuer.RUC)
		}, nil},
		{"access key with the padded sequential", func(i *Invoice) {
			i.Header.AccessKey = keyFor(t, DocInvoice, i.Header, i.Issuer.RUC)
			i.Header.Sequential = "0007"
		}, nil},

		// Buyer.
		{"unknown id type", func(i *Invoice) { i.Buyer.IDType = "09" }, []string{"buyer.id_type party_id_type_invalid"}},
		{"empty id type", func(i *Invoice) { i.Buyer.IDType = "" }, []string{"buyer.id_type party_id_type_invalid"}},
		{"malformed RUC", func(i *Invoice) { i.Buyer.ID = "1790000000002" }, []string{"buyer.id party_ruc_invalid"}},
		{"valid cédula", func(i *Invoice) { i.Buyer.IDType, i.Buyer.ID = IDCedula, "1700000001" }, nil},
		{"cédula with a wrong check digit", func(i *Invoice) { i.Buyer.IDType, i.Buyer.ID = IDCedula, "1700000002" }, []string{"buyer.id party_cedula_invalid"}},
		{"RUC sent as cédula", func(i *Invoice) { i.Buyer.IDType = IDCedula }, []string{"buyer.id party_cedula_invalid"}},
		{"passport", func(i *Invoice) { i.Buyer.IDType, i.Buyer.ID = IDPassport, "AB123456" }, nil},
		{"passport of 20", func(i *Invoice) { i.Buyer.IDType, i.Buyer.ID = IDPassport, strings.Repeat("A", 20) }, nil},
		{"passport of 21", func(i *Invoice) { i.Buyer.IDType, i.Buyer.ID = IDPassport, strings.Repeat("A", 21) }, []string{"buyer.id party_passport_invalid"}},
		{"passport too short", func(i *Invoice) { i.Buyer.IDType, i.Buyer.ID = IDPassport, "A1" }, []string{"buyer.id party_passport_invalid"}},
		{"foreign id", func(i *Invoice) { i.Buyer.IDType, i.Buyer.ID = IDForeign, "X-9988776" }, nil},
		{"foreign id with spaces", func(i *Invoice) { i.Buyer.IDType, i.Buyer.ID = IDForeign, "X 9988776" }, []string{"buyer.id party_passport_invalid"}},
		{"final consumer with another id", func(i *Invoice) {
			i.Buyer = Party{IDType: IDFinalConsumer, ID: "1790000000001", Name: "CONSUMIDOR FINAL"}
			i.Lines = []Line{line("1", "10", "0", VAT0)}
			payTotal(i)
		}, []string{"buyer.id party_final_consumer_id"}},
		{"final consumer at exactly 50.00 with VAT", func(i *Invoice) {
			i.Buyer = Party{IDType: IDFinalConsumer, ID: "9999999999999", Name: "CONSUMIDOR FINAL"}
			i.Lines = []Line{line("1", "43.48", "0", VAT15)} // 43.48 + 6.52
			payTotal(i)
		}, nil},
		{"final consumer at 50.01 with VAT", func(i *Invoice) {
			i.Buyer = Party{IDType: IDFinalConsumer, ID: "9999999999999", Name: "CONSUMIDOR FINAL"}
			i.Lines = []Line{line("1", "43.49", "0", VAT15)} // 43.49 + 6.52
			payTotal(i)
		}, []string{"buyer buyer_final_consumer_limit"}},
		{"final consumer at 50.01 without VAT", func(i *Invoice) {
			i.Buyer = Party{IDType: IDFinalConsumer, ID: "9999999999999", Name: "CONSUMIDOR FINAL"}
			i.Lines = []Line{line("1", "50.01", "0", VAT0)}
			payTotal(i)
		}, []string{"buyer buyer_final_consumer_limit"}},
		// Tip.
		{"tip at exactly 10 % of the subtotal", func(i *Invoice) { i.Lines = []Line{line("1", "10.00", "0", VAT0)}; i.Tip = dec("1.00"); payTotal(i) }, nil},
		{"tip one cent above the limit", func(i *Invoice) { i.Lines = []Line{line("1", "10.00", "0", VAT0)}; i.Tip = dec("1.01"); payTotal(i) }, []string{"tip tip_exceeds_limit"}},
		{"the limit is on the subtotal, not on the total with VAT", func(i *Invoice) {
			i.Lines = []Line{line("1", "10.00", "0", VAT15)}
			i.Tip = dec("1.10")
			payTotal(i)
		}, []string{"tip tip_exceeds_limit"}},
		{"the limit is on the subtotal after the discount: at the limit", func(i *Invoice) { i.Lines = []Line{line("1", "10.00", "2.00", VAT0)}; i.Tip = dec("0.80"); payTotal(i) }, nil},
		{"the limit is on the subtotal after the discount: one cent above", func(i *Invoice) { i.Lines = []Line{line("1", "10.00", "2.00", VAT0)}; i.Tip = dec("0.81"); payTotal(i) }, []string{"tip tip_exceeds_limit"}},
		{"negative tip", func(i *Invoice) { i.Lines = []Line{line("1", "10.00", "0", VAT0)}; i.Tip = dec("-0.01"); payTotal(i) }, []string{"tip tip_invalid"}},
		{"tip with 3 decimals", func(i *Invoice) { i.Lines = []Line{line("1", "10.00", "0", VAT0)}; i.Tip = dec("0.001"); payTotal(i) }, []string{"tip tip_invalid", "payments[0].amount amount_too_many_decimals"}},
		{"tip with trailing zeros", func(i *Invoice) { i.Lines = []Line{line("1", "10.00", "0", VAT0)}; i.Tip = dec("0.500"); payTotal(i) }, nil},
		{"payments without the tip", func(i *Invoice) {
			i.Lines = []Line{line("1", "10.00", "0", VAT0)}
			i.Payments = []Payment{{Method: "01", Amount: dec("10.00")}}
			i.Tip = dec("1.00")
		}, []string{"payments payments_total_mismatch"}},
		{"final consumer under 50.00 with the tip", func(i *Invoice) {
			i.Buyer = Party{IDType: IDFinalConsumer, ID: "9999999999999", Name: "CONSUMIDOR FINAL"}
			i.Lines = []Line{line("1", "41.00", "0", VAT15)} // 41.00 + 6.15 = 47.15
			payTotal(i)
		}, nil},
		{"final consumer over 50.00 because of the tip", func(i *Invoice) {
			i.Buyer = Party{IDType: IDFinalConsumer, ID: "9999999999999", Name: "CONSUMIDOR FINAL"}
			i.Lines = []Line{line("1", "41.00", "0", VAT15)}
			i.Tip = dec("2.86") // 47.15 + 2.86 = 50.01
			payTotal(i)
		}, []string{"buyer buyer_final_consumer_limit"}},
		{"final consumer at exactly 50.00 with the tip", func(i *Invoice) {
			i.Buyer = Party{IDType: IDFinalConsumer, ID: "9999999999999", Name: "CONSUMIDOR FINAL"}
			i.Lines = []Line{line("1", "40.00", "0", VAT15)} // 40.00 + 6.00 = 46.00
			i.Tip = dec("4.00")
			payTotal(i)
		}, nil},
		{"buyer without name", func(i *Invoice) { i.Buyer.Name = " " }, []string{"buyer.name party_name_required"}},
		{"buyer without email", func(i *Invoice) { i.Buyer.Email = "" }, nil},
		{"buyer email without at", func(i *Invoice) { i.Buyer.Email = "cliente.ejemplo.com" }, []string{"buyer.email party_email_invalid"}},
		{"buyer email without a dotted domain", func(i *Invoice) { i.Buyer.Email = "cliente@ejemplo" }, []string{"buyer.email party_email_invalid"}},
		{"buyer email with a display name", func(i *Invoice) { i.Buyer.Email = "Cliente <cliente@ejemplo.com>" }, []string{"buyer.email party_email_invalid"}},
		{"buyer email with two addresses", func(i *Invoice) { i.Buyer.Email = "a@b.ec, c@d.ec" }, []string{"buyer.email party_email_invalid"}},

		// Lines.
		{"no lines", func(i *Invoice) { i.Lines = nil; i.Payments[0].Amount = dec("0") }, []string{"lines lines_required", "payments[0].amount payment_amount_invalid"}},
		{"every item worth zero", func(i *Invoice) {
			i.Lines = []Line{line("1", "0", "0", VAT15), line("3", "0", "0", VAT0)}
		}, []string{"lines total_zero", "payments payments_total_mismatch"}},
		{"every item fully discounted", func(i *Invoice) {
			i.Lines = []Line{line("1", "10", "10", VAT15)}
			i.Payments = nil
		}, []string{"lines total_zero", "payments payments_required"}},
		{"one cent of base is enough", func(i *Invoice) { i.Lines = []Line{line("1", "0.01", "0", VAT0)}; payTotal(i) }, nil},
		{"a single item with a discount above its value is not also total_zero", func(i *Invoice) {
			i.Lines = []Line{line("1", "10", "10.01", VAT0)}
			i.Payments = nil
		}, []string{"lines[0].discount line_discount_exceeds", "payments payments_required"}},
		{"blank description", func(i *Invoice) { i.Lines[1].Description = " \n " }, []string{"lines[1].description line_description_required"}},
		{"negative quantity", func(i *Invoice) { i.Lines[1].Quantity = dec("-1"); payTotal(i) }, []string{"lines[1].quantity line_negative_amount", "payments[0].amount payment_amount_invalid"}},
		{"negative price", func(i *Invoice) { i.Lines[1].UnitPrice = dec("-100"); payTotal(i) }, []string{"lines[1].unit_price line_negative_amount", "payments[0].amount payment_amount_invalid"}},
		{"negative discount", func(i *Invoice) { i.Lines[1].Discount = dec("-0.01"); payTotal(i) }, []string{"lines[1].discount line_negative_amount"}},
		{"discount above quantity × price", func(i *Invoice) { i.Lines[1].Discount = dec("100.01"); payTotal(i) }, []string{"lines[1].discount line_discount_exceeds"}},
		{"discount equal to quantity × price", func(i *Invoice) { i.Lines[1].Discount = dec("100"); payTotal(i) }, nil},
		{"rate 12", func(i *Invoice) { i.Lines[1].VAT = VAT12; payTotal(i) }, nil},
		{"rate 5", func(i *Invoice) { i.Lines[0].VAT = VAT5; payTotal(i) }, nil},
		{"rate 13", func(i *Invoice) { i.Lines[0].VAT = VAT13; payTotal(i) }, nil},
		{"unknown code 9", func(i *Invoice) { i.Lines[0].VAT = VATCode("9"); payTotal(i) }, []string{"lines[0].vat line_tax_rate_unsupported"}},
		{"percent 15 is not a code", func(i *Invoice) { i.Lines[0].VAT = VATCode("15"); payTotal(i) }, []string{"lines[0].vat line_tax_rate_unsupported"}},
		{"empty vat", func(i *Invoice) { i.Lines[0].VAT = ""; payTotal(i) }, []string{"lines[0].vat line_tax_rate_unsupported"}},
		{"an ICE the payment does not cover", func(i *Invoice) {
			i.Lines[0].OtherTaxes = []Tax{{Kind: TaxICE, Code: "3011", Rate: dec("10"), Base: dec("10"), Amount: dec("1")}}
		}, []string{"payments payments_total_mismatch"}},
		{"quantity with 6 decimals", func(i *Invoice) { i.Lines[1].Quantity = dec("1.000001"); payTotal(i) }, nil},
		{"quantity with 7 decimals", func(i *Invoice) { i.Lines[1].Quantity = dec("1.0000001"); payTotal(i) }, []string{"lines[1].quantity amount_too_many_decimals"}},
		{"unit price with 6 decimals", func(i *Invoice) { i.Lines[0].UnitPrice = dec("10.123456"); payTotal(i) }, nil},
		{"unit price with 7 decimals", func(i *Invoice) { i.Lines[0].UnitPrice = dec("10.1234567"); payTotal(i) }, []string{"lines[0].unit_price amount_too_many_decimals"}},
		{"trailing zeros do not count as decimals", func(i *Invoice) { i.Lines[0].UnitPrice = dec("10.00000000"); payTotal(i) }, nil},
		{"discount with 2 decimals", func(i *Invoice) { i.Lines[1].Discount = dec("0.33"); payTotal(i) }, nil},
		{"discount with 3 decimals", func(i *Invoice) { i.Lines[1].Discount = dec("0.333"); payTotal(i) }, []string{"lines[1].discount amount_too_many_decimals"}},
		{"code of 26 characters", func(i *Invoice) { i.Lines[1].Code = strings.Repeat("C", 26) }, []string{"lines[1].code text_too_long"}},
		{"code of 25 characters", func(i *Invoice) { i.Lines[1].Code = strings.Repeat("Ñ", 25) }, nil},
		{"aux code of 26 characters", func(i *Invoice) { i.Lines[0].AuxCode = strings.Repeat("A", 26) }, []string{"lines[0].aux_code text_too_long"}},
		{"unit of 50 characters", func(i *Invoice) { i.Lines[0].Unit = strings.Repeat("ñ", 50) }, nil},
		{"unit of 51 characters", func(i *Invoice) { i.Lines[0].Unit = strings.Repeat("ñ", 51) }, []string{"lines[0].unit text_too_long"}},
		{"three details of 300 characters", func(i *Invoice) {
			d := AdditionalField{Name: strings.Repeat("n", 300), Value: strings.Repeat("v", 300)}
			i.Lines[0].Details = []AdditionalField{d, d, d}
		}, nil},
		{"four details", func(i *Invoice) {
			d := AdditionalField{Name: "Marca", Value: "X"}
			i.Lines[0].Details = []AdditionalField{d, d, d, d}
		}, []string{"lines[0].details line_detail_invalid"}},
		{"detail without name", func(i *Invoice) { i.Lines[0].Details = []AdditionalField{{Name: " ", Value: "X"}} }, []string{"lines[0].details[0] line_detail_invalid"}},
		{"detail without value", func(i *Invoice) {
			i.Lines[0].Details = []AdditionalField{{Name: "Marca", Value: "X"}, {Name: "Lote", Value: "\n"}}
		}, []string{"lines[0].details[1] line_detail_invalid"}},
		{"detail value of 301 characters", func(i *Invoice) {
			i.Lines[0].Details = []AdditionalField{{Name: "Marca", Value: "X"}, {Name: "Lote", Value: strings.Repeat("v", 301)}}
		}, []string{"lines[0].details[1] line_detail_invalid"}},
		{"detail name of 301 characters", func(i *Invoice) {
			i.Lines[0].Details = []AdditionalField{{Name: strings.Repeat("n", 301), Value: "X"}}
		}, []string{"lines[0].details[0] line_detail_invalid"}},
		{"long description is rejected, not cut", func(i *Invoice) { i.Lines[0].Description = strings.Repeat("d", 400) }, []string{"lines[0].description text_too_long"}},
		{"empty code is allowed", func(i *Invoice) { i.Lines[0].Code = "" }, nil},

		// Payments.
		{"no payments", func(i *Invoice) { i.Payments = nil }, []string{"payments payments_required"}},
		{"unknown payment method", func(i *Invoice) { i.Payments[0].Method = "99" }, []string{"payments[0].method payment_method_invalid"}},
		{"payments one cent short", func(i *Invoice) { i.Payments[0].Amount = dec("123.49") }, []string{"payments payments_total_mismatch"}},
		{"payment amounts with 3 decimals", func(i *Invoice) {
			i.Payments = []Payment{{Method: "19", Amount: dec("100.005")}, {Method: "20", Amount: dec("23.495")}}
		}, []string{"payments[0].amount amount_too_many_decimals", "payments[1].amount amount_too_many_decimals"}},
		{"a negative payment that keeps the sum", func(i *Invoice) {
			i.Payments = []Payment{{Method: "01", Amount: dec("133.50")}, {Method: "20", Amount: dec("-10")}}
		}, []string{"payments[1].amount payment_amount_invalid"}},
		{"a zero payment", func(i *Invoice) {
			i.Payments = append(i.Payments, Payment{Method: "20", Amount: dec("0")})
		}, []string{"payments[1].amount payment_amount_invalid"}},
		{"negative term", func(i *Invoice) { i.Payments[0].TermDays = -5 }, []string{"payments[0].term_days payment_amount_invalid"}},
		{"zero term", func(i *Invoice) { i.Payments[0].TermDays = 0 }, nil},
		{"payments split across methods", func(i *Invoice) {
			i.Payments = []Payment{{Method: "19", Amount: dec("100"), TermDays: 30}, {Method: "20", Amount: dec("23.50")}}
		}, nil},

		// Additional fields.
		{"16 additional fields", func(i *Invoice) {
			i.Additional = make([]AdditionalField, 16)
			for n := range i.Additional {
				i.Additional[n] = AdditionalField{Name: "Campo", Value: "valor"}
			}
		}, []string{"additional additional_fields_limit"}},
		{"15 additional fields", func(i *Invoice) {
			i.Additional = make([]AdditionalField, 15)
			for n := range i.Additional {
				i.Additional[n] = AdditionalField{Name: "Campo", Value: "valor"}
			}
		}, nil},
		{"additional field without name", func(i *Invoice) { i.Additional[0].Name = " " }, []string{"additional[0] additional_field_invalid"}},
		{"additional field without value", func(i *Invoice) { i.Additional[0].Value = "" }, []string{"additional[0] additional_field_invalid"}},
		{"additional value of 301 characters", func(i *Invoice) { i.Additional[0].Value = strings.Repeat("v", 301) }, []string{"additional[0] additional_field_invalid"}},
		{"additional value of 300 characters", func(i *Invoice) { i.Additional[0].Value = strings.Repeat("v", 300) }, nil},
		{"additional name of 301 characters", func(i *Invoice) { i.Additional[0].Name = strings.Repeat("n", 301) }, []string{"additional[0] additional_field_invalid"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inv := sampleInvoice()
			tt.mutate(&inv)
			assert.Equal(t, tt.want, problems(t, inv.Validate()))
		})
	}
}

func TestInvoiceValidateAcceptsEveryVATCode(t *testing.T) {
	for _, code := range []VATCode{VAT0, VAT12, VAT14, VAT15, VAT5, VATNotSubject, VATExempt, VATDifferentiated, VAT13} {
		t.Run(string(code), func(t *testing.T) {
			inv := sampleInvoice()
			inv.Lines[0].VAT = code
			inv.Payments = []Payment{{Method: "20", Amount: inv.Totals().Total}}
			assert.NoError(t, inv.Validate())
		})
	}
}

func TestInvoiceValidateReturnsEveryProblem(t *testing.T) {
	inv := sampleInvoice()
	inv.Issuer.RUC = ""
	inv.Header.Establishment = "1"
	inv.Buyer.Name = ""
	inv.Lines[0].Quantity = dec("-1")
	inv.Lines[1].VAT = VATCode("9")
	inv.Payments[0].Method = "00"
	assert.Equal(t, []string{
		"issuer.ruc issuer_ruc_invalid",
		"header.establishment header_establishment_invalid",
		"buyer.name party_name_required",
		"lines[0].quantity line_negative_amount",
		"lines[1].vat line_tax_rate_unsupported",
		"payments[0].method payment_method_invalid",
		"payments payments_total_mismatch",
	}, problems(t, inv.Validate()))
}

func TestFinalConsumerNeedsNoName(t *testing.T) {
	for name, buyerName := range map[string]string{"empty": "", "301 characters": strings.Repeat("n", 301)} {
		t.Run(name, func(t *testing.T) {
			inv := sampleInvoice()
			inv.Buyer = Party{IDType: IDFinalConsumer, ID: FinalConsumerID, Name: buyerName}
			inv.Lines = []Line{line("1", "10", "0", VAT15)}
			inv.Payments = []Payment{{Method: "01", Amount: dec("11.50")}}
			require.NoError(t, inv.Validate())
			got, err := InvoiceXML(inv)
			require.NoError(t, err)
			assert.Contains(t, string(got.XML), "<razonSocialComprador>CONSUMIDOR FINAL</razonSocialComprador>")
		})
	}
	inv := sampleInvoice()
	inv.Buyer.Name = ""
	assert.Equal(t, []string{"buyer.name party_name_required"}, problems(t, inv.Validate()))
}

// iceInvoice is the reference case of the spec paid in full: 37.00.
func iceInvoice() Invoice {
	inv := sampleInvoice()
	inv.Lines = otherTaxesLines()
	inv.Payments = []Payment{{Method: "01", Amount: dec("37.00")}}
	return inv
}

func TestInvoiceWithICEAndIRBPNR(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Invoice)
		want   []string
	}{
		{"the reference case validates", func(i *Invoice) {}, nil},
		{"a tip of 10 % of the subtotal", func(i *Invoice) { i.Tip = dec("3.00"); i.Payments[0].Amount = dec("40.00") }, nil},
		{"a tip above 10 % of the subtotal, the ICE does not count", func(i *Invoice) { i.Tip = dec("3.01"); i.Payments[0].Amount = dec("40.01") }, []string{"tip tip_exceeds_limit"}},
		{"a payment that omits the ICE", func(i *Invoice) { i.Payments[0].Amount = dec("36.80") }, []string{"payments payments_total_mismatch"}},
		{"an amount of 13 integer digits through the ICE", func(i *Invoice) {
			i.Lines = []Line{line("1", "999999999999.00", "0", VAT0)}
			i.Lines[0].OtherTaxes = []Tax{{Kind: TaxICE, Code: "3054", Rate: dec("10"), Base: dec("1.00"), Amount: dec("1.00")}}
			i.Payments[0].Amount = dec("1000000000000.00")
		}, []string{"lines amount_too_many_decimals", "payments[0].amount amount_too_many_decimals"}},
		// Each invalid entry gives only other_tax_invalid: no total_zero, no payments mismatch.
		{"kind VAT", func(i *Invoice) { i.Lines[0].OtherTaxes[0].Kind = TaxVAT }, []string{"lines[0].other_taxes[0] other_tax_invalid"}},
		{"unknown kind", func(i *Invoice) { i.Lines[0].OtherTaxes[0].Kind = "4" }, []string{"lines[0].other_taxes[0] other_tax_invalid"}},
		{"empty code", func(i *Invoice) { i.Lines[0].OtherTaxes[0].Code = "" }, []string{"lines[0].other_taxes[0] other_tax_invalid"}},
		{"code of 5 digits", func(i *Invoice) { i.Lines[0].OtherTaxes[0].Code = "30541" }, []string{"lines[0].other_taxes[0] other_tax_invalid"}},
		{"code with a letter", func(i *Invoice) { i.Lines[0].OtherTaxes[0].Code = "3A54" }, []string{"lines[0].other_taxes[0] other_tax_invalid"}},
		{"code of 1 digit", func(i *Invoice) { i.Lines[0].OtherTaxes[0].Code = "7" }, nil},
		{"repeated kind and code", func(i *Invoice) {
			i.Lines[0].OtherTaxes = append(i.Lines[0].OtherTaxes, i.Lines[0].OtherTaxes[0])
		}, []string{"lines[0].other_taxes[2] other_tax_invalid"}},
		{"same code under another kind is not a repeat", func(i *Invoice) {
			i.Lines[0].OtherTaxes[1].Code = "3054"
		}, nil},
		{"negative rate", func(i *Invoice) { i.Lines[0].OtherTaxes[0].Rate = dec("-1") }, []string{"lines[0].other_taxes[0] other_tax_invalid"}},
		{"rate with 3 decimals", func(i *Invoice) { i.Lines[0].OtherTaxes[0].Rate = dec("0.025") }, []string{"lines[0].other_taxes[0] other_tax_invalid"}},
		{"rate of 5 digits", func(i *Invoice) { i.Lines[0].OtherTaxes[0].Rate = dec("100.25") }, []string{"lines[0].other_taxes[0] other_tax_invalid"}},
		{"rate of 4 digits", func(i *Invoice) { i.Lines[0].OtherTaxes[0].Rate = dec("100.2") }, nil},
		{"rate of 4 digits with trailing zeros", func(i *Invoice) { i.Lines[0].OtherTaxes[0].Rate = dec("10.2000") }, nil},
		{"zero rate", func(i *Invoice) { i.Lines[0].OtherTaxes[0].Rate = dec("0") }, nil},
		{"negative base", func(i *Invoice) { i.Lines[0].OtherTaxes[0].Base = dec("-1.00") }, []string{"lines[0].other_taxes[0] other_tax_invalid"}},
		{"base with 3 decimals", func(i *Invoice) { i.Lines[0].OtherTaxes[0].Base = dec("20.001") }, []string{"lines[0].other_taxes[0] other_tax_invalid"}},
		{"base of 13 integer digits", func(i *Invoice) { i.Lines[0].OtherTaxes[0].Base = dec("1000000000000") }, []string{"lines[0].other_taxes[0] other_tax_invalid"}},
		{"amount with 3 decimals", func(i *Invoice) { i.Lines[0].OtherTaxes[0].Amount = dec("2.001") }, []string{"lines[0].other_taxes[0] other_tax_invalid"}},
		{"negative amount", func(i *Invoice) { i.Lines[0].OtherTaxes[0].Amount = dec("-2.00") }, []string{"lines[0].other_taxes[0] other_tax_invalid"}},
		{"the second entry is the bad one", func(i *Invoice) { i.Lines[0].OtherTaxes[1].Code = "" }, []string{"lines[0].other_taxes[1] other_tax_invalid"}},
		{"an invalid ICE on an otherwise zero invoice is not also total_zero", func(i *Invoice) {
			i.Lines = []Line{line("1", "0", "0", VAT0)}
			i.Lines[0].OtherTaxes = []Tax{{Kind: TaxVAT, Code: "2", Base: dec("1"), Amount: dec("1")}}
			i.Payments = nil
		}, []string{"lines[0].other_taxes[0] other_tax_invalid", "payments payments_required"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inv := iceInvoice()
			tt.mutate(&inv)
			assert.Equal(t, tt.want, problems(t, inv.Validate()))
		})
	}
}

// The export fields are validated one by one, each in its own field, and the
// charges are part of the total the payments and the schema limits are
// checked against.
func TestInvoiceExportValidate(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Invoice)
		want   []string
	}{
		{"the golden is valid", func(*Invoice) {}, nil},
		{"no export is valid", func(i *Invoice) { *i = goldenInvoice() }, nil},
		{"optional countries empty", func(i *Invoice) { i.Export.DestinationCountry, i.Export.AcquisitionCountry = "", "" }, nil},
		{"incoterm in lower case", func(i *Invoice) { i.Export.Incoterm = "fob" }, []string{"export.incoterm export_invalid"}},
		{"empty incoterm", func(i *Invoice) { i.Export.Incoterm = "" }, []string{"export.incoterm export_invalid"}},
		{"incoterm of 10 letters", func(i *Invoice) { i.Export.Incoterm = "ABCDEFGHIJ" }, nil},
		{"incoterm of 11 letters", func(i *Invoice) { i.Export.Incoterm = "ABCDEFGHIJK" }, []string{"export.incoterm export_invalid"}},
		{"incoterm with a digit", func(i *Invoice) { i.Export.Incoterm = "FOB1" }, []string{"export.incoterm export_invalid"}},
		{"incoterm with a blank", func(i *Invoice) { i.Export.Incoterm = " FOB" }, []string{"export.incoterm export_invalid"}},
		{"total incoterm of 11 letters", func(i *Invoice) { i.Export.TotalIncoterm = "ABCDEFGHIJK" }, []string{"export.total_incoterm export_invalid"}},
		{"empty total incoterm", func(i *Invoice) { i.Export.TotalIncoterm = "" }, []string{"export.total_incoterm export_invalid"}},
		{"empty incoterm place", func(i *Invoice) { i.Export.IncotermPlace = " \n " }, []string{"export.incoterm_place export_invalid"}},
		{"incoterm place of 301", func(i *Invoice) { i.Export.IncotermPlace = strings.Repeat("ñ", 301) }, []string{"export.incoterm_place export_invalid"}},
		{"incoterm place of 300", func(i *Invoice) { i.Export.IncotermPlace = strings.Repeat("ñ", 300) }, nil},
		{"empty loading port", func(i *Invoice) { i.Export.LoadingPort = "" }, []string{"export.loading_port export_invalid"}},
		{"loading port of 301", func(i *Invoice) { i.Export.LoadingPort = strings.Repeat("ñ", 301) }, []string{"export.loading_port export_invalid"}},
		{"empty destination port", func(i *Invoice) { i.Export.DestinationPort = "" }, []string{"export.destination_port export_invalid"}},
		{"destination port of 300 padded with blanks", func(i *Invoice) {
			i.Export.DestinationPort = strings.Repeat(" ", 5) + strings.Repeat("ñ", 300) + "\n"
		}, nil},
		{"destination port of 301", func(i *Invoice) { i.Export.DestinationPort = strings.Repeat("ñ", 301) }, []string{"export.destination_port export_invalid"}},
		{"empty origin country", func(i *Invoice) { i.Export.OriginCountry = "" }, []string{"export.origin_country export_invalid"}},
		{"unknown origin country", func(i *Invoice) { i.Export.OriginCountry = "999" }, []string{"export.origin_country export_invalid"}},
		{"unknown destination country", func(i *Invoice) { i.Export.DestinationCountry = "999" }, []string{"export.destination_country export_invalid"}},
		{"unknown acquisition country", func(i *Invoice) { i.Export.AcquisitionCountry = "999" }, []string{"export.acquisition_country export_invalid"}},
		{"negative freight", func(i *Invoice) { i.Export.Freight = dec("-1") }, []string{"export.freight export_invalid", "payments payments_total_mismatch"}},
		{"insurance with 3 decimals", func(i *Invoice) { i.Export.Insurance = dec("1.001") }, []string{"export.insurance export_invalid", "payments payments_total_mismatch"}},
		{"negative customs", func(i *Invoice) { i.Export.Customs = dec("-0.01") }, []string{"export.customs export_invalid", "payments payments_total_mismatch"}},
		{"other transport with 3 decimals", func(i *Invoice) { i.Export.OtherTransport = dec("0.005") }, []string{"export.other_transport export_invalid", "payments payments_total_mismatch"}},
		{"payment of the subtotal only", func(i *Invoice) { i.Payments[0].Amount = dec("1250.00") }, []string{"payments payments_total_mismatch"}},
		{"payment of the total", func(i *Invoice) { i.Payments[0].Amount = dec("1375.00") }, nil},
		{"charges over the schema digits", func(i *Invoice) {
			i.Export.Freight, i.Export.Insurance = dec("999999999999.99"), dec("999999999999.99")
			payTotal(i)
		}, []string{"lines amount_too_many_decimals", "payments[0].amount amount_too_many_decimals"}},
		{"total reaching exactly 12 digits", func(i *Invoice) {
			i.Export.Freight = dec("999999998724.99") // 1250.00 + 999999998724.99 + 20.00 + 5.00 = 999999999999.99
			payTotal(i)
		}, nil},
		{"total one cent over 12 digits", func(i *Invoice) {
			i.Export.Freight = dec("999999998725.00") // the total is 1000000000000.00
			payTotal(i)
		}, []string{"lines amount_too_many_decimals", "payments[0].amount amount_too_many_decimals"}},
		{"charge of 13 digits", func(i *Invoice) { i.Export.OtherTransport = dec("1000000000000"); payTotal(i) },
			[]string{"export.other_transport export_invalid", "lines amount_too_many_decimals", "payments[0].amount amount_too_many_decimals"}},
		{"guide in the form 001-001-000000009", func(i *Invoice) { i.DeliveryGuideNumber = "001-001-000000009" }, nil},
		{"guide 1-1-9", func(i *Invoice) { i.DeliveryGuideNumber = "1-1-9" }, []string{"delivery_guide invoice_delivery_guide_invalid"}},
		{"guide with a trailing line break", func(i *Invoice) { i.DeliveryGuideNumber = "001-001-000000009\n" }, []string{"delivery_guide invoice_delivery_guide_invalid"}},
		{"guide with non-ASCII digits", func(i *Invoice) { i.DeliveryGuideNumber = "٠٠١-001-000000009" }, []string{"delivery_guide invoice_delivery_guide_invalid"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			inv := goldenInvoiceExport()
			tc.mutate(&inv)
			assert.ElementsMatch(t, tc.want, problems(t, inv.Validate()))
		})
	}
}

// The final-consumer cap (USD 50) is checked against the total with the
// export charges.
func TestInvoiceExportCountsTowardsFinalConsumerLimit(t *testing.T) {
	inv := Invoice{
		Header: goldenInvoice().Header, Issuer: goldenIssuer(),
		Buyer:    Party{IDType: IDFinalConsumer, ID: FinalConsumerID, Name: "CONSUMIDOR FINAL"},
		Lines:    []Line{line("1", "40.00", "0", VAT0)},
		Payments: []Payment{{Method: "01", Amount: dec("40.00")}},
	}
	inv.Header.AccessKey = ""
	require.NoError(t, inv.Validate())
	inv.Export = goldenInvoiceExport().Export
	inv.Payments[0].Amount = dec("165.00")
	assert.Equal(t, []string{"buyer buyer_final_consumer_limit"}, problems(t, inv.Validate()))
}

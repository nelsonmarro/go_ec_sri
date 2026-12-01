package sri

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// asJSON renders v for comparison: decimals print without trailing zeros, so
// 2.00 and 2 compare equal, and times print with their offset.
func asJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	require.NoError(t, err)
	return string(b)
}

func readFile(t *testing.T, parts ...string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(append([]string{"testdata"}, parts...)...))
	require.NoError(t, err)
	return b
}

// invoiceOf, creditNoteOf and withholdingOf unpack a Parsed* result for the
// tests that look only at the document and its authorization.
func invoiceOf(p *ParsedInvoice, err error) (Invoice, *AuthorizationInfo, error) {
	if p == nil {
		return Invoice{}, nil, err
	}
	return p.Invoice, p.Authorization, err
}

func creditNoteOf(p *ParsedCreditNote, err error) (CreditNote, *AuthorizationInfo, error) {
	if p == nil {
		return CreditNote{}, nil, err
	}
	return p.CreditNote, p.Authorization, err
}

func withholdingOf(p *ParsedWithholding, err error) (Withholding, *AuthorizationInfo, error) {
	if p == nil {
		return Withholding{}, nil, err
	}
	return p.Withholding, p.Authorization, err
}

func ecDate(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, ecuadorTime) }

func assertInfo(t *testing.T, info *AuthorizationInfo, number string, date time.Time, env Environment) {
	t.Helper()
	require.NotNil(t, info)
	assert.Equal(t, number, info.Number)
	assert.True(t, date.Equal(info.Date), "date %v, want %v", info.Date, date)
	_, offset := info.Date.Zone()
	assert.Equal(t, -5*3600, offset, "the date is in Ecuador's time")
	assert.Equal(t, env, info.Environment)
}

// Round trip: build → AuthorizedXML → parse gives back the input. What the
// XML cannot carry is adjusted in the expected value and listed here:
//   - issue dates (and the support document's date) are calendar dates: they
//     come back at midnight in Ecuador's time;
//   - Party.Email and Party.Phone are not printed (callers add them as
//     additional fields, which come back in Additional);
//   - an empty item code comes back as GEN, a final consumer's name as
//     CONSUMIDOR FINAL;
//   - decimals keep the scale printed in the XML (2 comes back as 2.000000),
//     equal in value.
func TestParseRoundTrip(t *testing.T) {
	auth := authorizedSamples(t)
	t.Run("invoice", func(t *testing.T) {
		in := goldenInvoice()
		p, err := ParseInvoice(readFile(t, "authorized", "invoice_01.xml"))
		require.NoError(t, err)
		want := in
		want.Header.IssueDate = ecDate(2026, 11, 18)
		assert.JSONEq(t, asJSON(t, want), asJSON(t, p.Invoice))
		assert.JSONEq(t, asJSON(t, in.Totals()), asJSON(t, p.Totals), "the printed totals are the input's")
		assertInfo(t, p.Authorization, in.Header.AccessKey, auth["invoice_01.xml"].Date, EnvironmentTest)
	})
	t.Run("invoice with the nine rates", func(t *testing.T) {
		in := goldenInvoiceRates()
		p, err := ParseInvoice(readGolden(t, "invoice_01_rates.golden.xml"))
		require.NoError(t, err)
		want := in
		want.Header.IssueDate = ecDate(2026, 11, 18)
		assert.JSONEq(t, asJSON(t, want), asJSON(t, p.Invoice))
		assert.JSONEq(t, asJSON(t, in.Totals()), asJSON(t, p.Totals), "the printed totals are the input's")
	})
	t.Run("invoice with a tip (golden round trip)", func(t *testing.T) {
		in := goldenInvoiceTip()
		p, err := ParseInvoice(readGolden(t, "invoice_01_tip.golden.xml"))
		require.NoError(t, err)
		want := in
		want.Header.IssueDate = ecDate(2026, 11, 18)
		assert.JSONEq(t, asJSON(t, want), asJSON(t, p.Invoice))
		assert.JSONEq(t, asJSON(t, in.Totals()), asJSON(t, p.Totals), "the printed totals are the input's")
		assertDec(t, "5.00", p.Invoice.Tip)
		assertDec(t, "5.00", p.Totals.Tip)
		assertDec(t, "138.00", p.Totals.Total)
	})
	t.Run("credit note", func(t *testing.T) {
		in := goldenCreditNote()
		p, err := ParseCreditNote(readFile(t, "authorized", "credit_note_04.xml"))
		require.NoError(t, err)
		want := in
		want.Header.IssueDate = ecDate(2026, 11, 19)
		assert.JSONEq(t, asJSON(t, want), asJSON(t, p.CreditNote))
		assert.JSONEq(t, asJSON(t, in.Totals()), asJSON(t, p.Totals), "the printed totals are the input's")
		assertInfo(t, p.Authorization, in.Header.AccessKey, auth["credit_note_04.xml"].Date, EnvironmentTest)
	})
	for _, c := range []struct {
		file string
		in   Withholding
	}{
		{"withholding_07.xml", goldenWithholding()},
		{"withholding_07_informative.xml", goldenInformativeWithholding()},
		{"withholding_07_two_supports.xml", goldenTwoSupports()},
	} {
		t.Run(c.file, func(t *testing.T) {
			got, info, err := withholdingOf(ParseWithholding(readFile(t, "authorized", c.file)))
			require.NoError(t, err)
			want := c.in
			want.Supports[0].IssueDate = ecDate(2026, 11, 14)
			if len(want.Supports) > 1 {
				want.Supports[1].IssueDate = ecDate(2026, 11, 15)
			}
			assert.JSONEq(t, asJSON(t, want), asJSON(t, got))
			assertInfo(t, info, c.in.Header.AccessKey, auth[c.file].Date, EnvironmentTest)
		})
	}
	t.Run("withholding to a foreign supplier (golden round trip)", func(t *testing.T) {
		in := goldenForeign()
		got, info, err := withholdingOf(ParseWithholding(readGolden(t, "withholding_07_foreign.golden.xml")))
		require.NoError(t, err)
		assert.Nil(t, info, "a bare receipt has no authorization")
		want := in
		want.Supports[0].IssueDate = ecDate(2026, 11, 14)
		assert.JSONEq(t, asJSON(t, want), asJSON(t, got))
		assert.Equal(t, SupplierCompany, got.SupplierKind)
		assert.Equal(t, &ForeignPayment{Regime: RegimeGeneral, Country: "110", SubjectToWithholding: true}, got.Supports[0].ForeignPayment)
	})
}

// The support document with VAT, ICE and IRBPNR comes back field by field,
// with the rates of the ICE and the IRBPNR, and issues the same bytes again.
func TestParseWithholdingICERoundTrip(t *testing.T) {
	in := goldenWithholdingICE()
	golden := readGolden(t, "withholding_07_ice.golden.xml")
	got, _, err := withholdingOf(ParseWithholding(golden))
	require.NoError(t, err)
	require.Len(t, got.Supports, 1)
	s := got.Supports[0]
	require.Len(t, s.Taxes, 3)
	for i, want := range in.Supports[0].Taxes {
		assert.Equal(t, want.Kind, s.Taxes[i].Kind, i)
		assert.Equal(t, want.Code, s.Taxes[i].Code, i)
		assert.True(t, want.Rate.Equal(s.Taxes[i].Rate), "rate %d: %s", i, s.Taxes[i].Rate)
		assert.True(t, want.Base.Equal(s.Taxes[i].Base), "base %d", i)
		assert.True(t, want.Amount.Equal(s.Taxes[i].Amount), "amount %d", i)
	}
	assertDec(t, "37.00", s.Total)
	assertDec(t, "30.00", s.Subtotal())
	assert.Equal(t, "001-001-000000045", s.Number)
	assert.NoError(t, got.Validate())
	again, err := WithholdingXML(got)
	require.NoError(t, err)
	assert.Equal(t, string(golden), string(again.XML), "the same bytes again")
}

// Every field the builders print comes back, with the optional ones set.
func TestParseRoundTripOptionalFields(t *testing.T) {
	inv := goldenInvoice()
	inv.Header.IssueDate = ecDate(2026, 11, 18)
	inv.Issuer.SpecialTaxpayerNumber, inv.Issuer.WithholdingAgentResolution, inv.Issuer.Rimpe = "5368", "1", RimpeEntrepreneur
	inv.Buyer.Address = "Calle Sucre 123, Quito"
	inv.Lines[0].AuxCode = "AUX-1"
	inv.Payments = []Payment{{Method: "01", Amount: dec("33.00")}, {Method: "19", Amount: dec("100.00"), TermDays: 60}}
	inv.Additional = []AdditionalField{{Name: "Email", Value: "cliente@ejemplo.com"}, {Name: "Teléfono", Value: "022000000"}}
	b, err := InvoiceXML(inv)
	require.NoError(t, err)
	got, info, err := invoiceOf(ParseInvoice(b.XML))
	require.NoError(t, err)
	assert.Nil(t, info, "a bare receipt has no authorization")
	assert.JSONEq(t, asJSON(t, inv), asJSON(t, got))

	cn := goldenCreditNote()
	cn.Header.IssueDate = ecDate(2026, 11, 19)
	cn.Issuer.Rimpe = RimpeEntrepreneur
	cn.Lines[1].AuxCode = "AUX-2"
	cn.Additional = []AdditionalField{{Name: "Motivo interno", Value: "Devolución"}}
	b, err = CreditNoteXML(cn)
	require.NoError(t, err)
	gotCN, info, err := creditNoteOf(ParseCreditNote(b.XML))
	require.NoError(t, err)
	assert.Nil(t, info)
	assert.JSONEq(t, asJSON(t, cn), asJSON(t, gotCN))

	w := goldenWithholding()
	w.Supports[0].IssueDate = ecDate(2026, 11, 14)
	w.Supplier.RelatedParty = true
	w.Issuer.SpecialTaxpayerNumber = "5368"
	w.Supports[0].Authorization = "1411202601179000000000110010010000001231234567811"
	w.Additional = []AdditionalField{{Name: "Email", Value: "proveedor@ejemplo.com"}}
	b, err = WithholdingXML(w)
	require.NoError(t, err)
	gotW, info, err := withholdingOf(ParseWithholding(b.XML))
	require.NoError(t, err)
	assert.Nil(t, info)
	assert.JSONEq(t, asJSON(t, w), asJSON(t, gotW))
}

func TestParseAsymmetries(t *testing.T) {
	inv := goldenInvoice()
	inv.Header.IssueDate = ecDate(2026, 11, 18)
	inv.Buyer = Party{IDType: IDFinalConsumer, ID: FinalConsumerID, Name: "Juan", Email: "a@b.ec", Phone: "099"}
	inv.Lines = inv.Lines[1:]
	inv.Lines[0].Code = ""
	payAll(&inv)
	b, err := InvoiceXML(inv)
	require.NoError(t, err)
	got, _, err := invoiceOf(ParseInvoice(b.XML))
	require.NoError(t, err)
	assert.Equal(t, Party{IDType: IDFinalConsumer, ID: FinalConsumerID, Name: "CONSUMIDOR FINAL"}, got.Buyer, "email and phone are not printed")
	assert.Equal(t, "GEN", got.Lines[0].Code)
}

// The two annex 22 legends come back as the regime that printed them.
func TestParseRimpeRoundTrip(t *testing.T) {
	for _, regime := range []RimpeRegime{RimpeEntrepreneur, RimpePopularBusiness} {
		inv := goldenInvoice()
		inv.Issuer.Rimpe = regime
		b, err := InvoiceXML(inv)
		require.NoError(t, err)
		got, _, err := invoiceOf(ParseInvoice(b.XML))
		require.NoError(t, err)
		assert.Equal(t, regime, got.Issuer.Rimpe)
		again, err := InvoiceXML(got)
		require.NoError(t, err)
		assert.Equal(t, string(b.XML), string(again.XML), "re-issue is byte-identical")
	}
	got, _, err := invoiceOf(ParseInvoice(readGolden(t, "invoice_01_rimpe_popular.golden.xml")))
	require.NoError(t, err)
	assert.Equal(t, RimpePopularBusiness, got.Issuer.Rimpe)
}

// The bare goldens read like their envelopes, without authorization.
func TestParseBareReceipts(t *testing.T) {
	inv, info, err := invoiceOf(ParseInvoice(readGolden(t, "invoice_01.golden.xml")))
	require.NoError(t, err)
	assert.Nil(t, info)
	assert.Equal(t, "1811202601179000000200110010010000000071234567818", inv.Header.AccessKey)
	cn, info, err := creditNoteOf(ParseCreditNote(readGolden(t, "credit_note_04.golden.xml")))
	require.NoError(t, err)
	assert.Nil(t, info)
	assert.Equal(t, "001-001-000000007", cn.ModifiedNumber)
	w, info, err := withholdingOf(ParseWithholding(readGolden(t, "withholding_07.golden.xml")))
	require.NoError(t, err)
	assert.Nil(t, info)
	assert.Equal(t, "001-001-000000123", w.Supports[0].Number)
}

// A 07 version 1.0.0 in ISO-8859-1, without envelope: each tax names its
// support document and the document carries no totals.
func TestParseWithholdingV100Latin1(t *testing.T) {
	got, info, err := withholdingOf(ParseWithholding(readFile(t, "read", "retencion_100_latin1.xml")))
	require.NoError(t, err)
	assert.Nil(t, info)
	want := Withholding{
		Header: Header{Environment: EnvironmentProduction, Establishment: "002", EmissionPoint: "001", Sequential: "000000077",
			IssueDate: ecDate(2025, 3, 5), AccessKey: "0503202507179000000000120020010000000771234567818"},
		Issuer:       Issuer{RUC: "1790000000001", BusinessName: "COMERCIAL PEÑA CÍA. LTDA.", MainAddress: "Av. Colón 45", KeepsAccounting: true},
		Supplier:     Party{IDType: IDRUC, ID: "1790000002001", Name: "NEGOCIO DE PRUEBA S.A."},
		FiscalPeriod: ecDate(2025, 3, 1),
		Supports: []SupportDocument{{DocType: DocInvoice, Number: "002-001-000004567", IssueDate: ecDate(2025, 3, 3),
			Lines: []WithholdingLine{
				{Tax: WithholdingRenta, Code: "303", Base: dec("100.00"), Percentage: dec("10"), Amount: dec("10.00")},
				{Tax: WithholdingIVA, Code: "1", Base: dec("15.00"), Percentage: dec("30"), Amount: dec("4.50")},
			}}},
	}
	assert.JSONEq(t, asJSON(t, want), asJSON(t, got))
}

// The same Latin-1 receipt inside a Latin-1 envelope: the envelope is decoded
// once and the receipt's own ISO-8859-1 prolog is not decoded again.
func TestParseLatin1Envelope(t *testing.T) {
	receipt := readFile(t, "read", "retencion_100_latin1.xml")
	env := []byte("<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?><autorizacion><estado>AUTORIZADO</estado>" +
		"<numeroAutorizacion>0503202507179000000000120020010000000771234567818</numeroAutorizacion>" +
		"<fechaAutorizacion>2025-03-05T11:00:00-05:00</fechaAutorizacion><ambiente>PRODUCCI\xd3N</ambiente><comprobante><![CDATA[")
	env = append(append(env, receipt...), []byte("]]></comprobante></autorizacion>")...)
	got, info, err := withholdingOf(ParseWithholding(env))
	require.NoError(t, err)
	assert.Equal(t, "COMERCIAL PEÑA CÍA. LTDA.", got.Issuer.BusinessName)
	assert.Equal(t, "Av. Colón 45", got.Issuer.MainAddress)
	assertInfo(t, info, "0503202507179000000000120020010000000771234567818", time.Date(2025, 3, 5, 16, 0, 0, 0, time.UTC), EnvironmentProduction)
}

// The SRI returns UTF-8 text that keeps the prolog its system wrote: valid
// UTF-8 is never decoded again by a Latin-1 label.
func TestParseUTF8DeclaredLatin1(t *testing.T) {
	doc := strings.Replace(string(readGolden(t, "withholding_07_informative.golden.xml")), `encoding="UTF-8"`, `encoding="ISO-8859-1"`, 1)
	got, _, err := withholdingOf(ParseWithholding([]byte(doc)))
	require.NoError(t, err)
	assert.Equal(t, "TIENDA DOÑA ROSA", got.Supplier.Name)
}

// A 07 version 2.0.0 another system wrote, indented, inside the envelope.
func TestParseWithholdingV200Envelope(t *testing.T) {
	got, info, err := withholdingOf(ParseWithholding(readFile(t, "read", "retencion_200_autorizacion.xml")))
	require.NoError(t, err)
	want := Withholding{
		Header: Header{Environment: EnvironmentProduction, Establishment: "001", EmissionPoint: "003", Sequential: "000000009",
			IssueDate: ecDate(2026, 11, 12), AccessKey: "1211202607179000000000120010030000000091234567815"},
		Issuer:       Issuer{RUC: "1790000000001", BusinessName: "CLIENTE & HIJOS S.A.", MainAddress: "Calle Sucre 123, Quito", KeepsAccounting: true},
		Supplier:     Party{IDType: IDRUC, ID: "1790000002001", Name: "NEGOCIO DE PRUEBA S.A."},
		FiscalPeriod: ecDate(2026, 11, 1),
		Supports: []SupportDocument{{DocType: DocInvoice, Number: "001-002-000000123", IssueDate: ecDate(2026, 11, 10), SustentoCode: "01",
			Taxes: []Tax{{Kind: TaxVAT, Code: "4", Base: dec("33.33"), Amount: dec("4.99")}}, Total: dec("38.32"),
			Payments: []Payment{{Method: "20", Amount: dec("38.32")}},
			Lines: []WithholdingLine{
				{Tax: WithholdingRenta, Code: "312", Base: dec("33.33"), Percentage: dec("1.75"), Amount: dec("0.58")},
				{Tax: WithholdingIVA, Code: "2", Base: dec("4.99"), Percentage: dec("70"), Amount: dec("3.49")},
			}}},
	}
	assert.JSONEq(t, asJSON(t, want), asJSON(t, got))
	assertInfo(t, info, "1211202607179000000000120010030000000091234567815", time.Date(2026, 11, 12, 14, 15, 0, 0, time.UTC), EnvironmentProduction)
}

// The SRI may return the receipt as escaped text instead of CDATA.
func TestParseCreditNoteEscapedEnvelope(t *testing.T) {
	got, info, err := creditNoteOf(ParseCreditNote(readFile(t, "read", "nota_credito_escapada.xml")))
	require.NoError(t, err)
	assert.Equal(t, "CLIENTE & HIJOS S.A.", got.Buyer.Name)
	assert.Equal(t, "001-002-000000123", got.ModifiedNumber)
	assert.True(t, ecDate(2025, 3, 15).Equal(got.ModifiedDate))
	assert.Equal(t, "Devolución", got.Reason)
	assert.Empty(t, got.Lines)
	assert.Equal(t, []AdditionalField{{Name: "e-mail", Value: "cliente@ejemplo.com"}}, got.Additional)
	assertInfo(t, info, "2004202504179000000200120010020000000151234567813", time.Date(2025, 4, 20, 14, 0, 0, 0, time.UTC), EnvironmentProduction)
}

// The envelope may come nested in the authorization answer.
func TestParseNestedEnvelope(t *testing.T) {
	doc := "<RespuestaAutorizacionComprobante><claveAccesoConsultada>x</claveAccesoConsultada><autorizaciones><autorizacion>" +
		"<estado>AUTORIZADO</estado><numeroAutorizacion>1811202601179000000200110010010000000071234567818</numeroAutorizacion>" +
		"<fechaAutorizacion>2026-11-18T10:30:00.512-05:00</fechaAutorizacion><ambiente>PRUEBAS</ambiente><comprobante><![CDATA[" +
		string(readGolden(t, "invoice_01.golden.xml")) + "]]></comprobante></autorizacion></autorizaciones></RespuestaAutorizacionComprobante>"
	got, info, err := invoiceOf(ParseInvoice([]byte(doc)))
	require.NoError(t, err)
	assert.Equal(t, "CLIENTE & HIJOS S.A.", got.Buyer.Name)
	assertInfo(t, info, "1811202601179000000200110010010000000071234567818", time.Date(2026, 11, 18, 15, 30, 0, 512_000_000, time.UTC), EnvironmentTest)
}

// invoiceEnvelope wraps the invoice golden in an envelope with the given number and date.
func invoiceEnvelope(t *testing.T, number, date string) []byte {
	t.Helper()
	return []byte("<autorizacion><estado>AUTORIZADO</estado><numeroAutorizacion>" + number + "</numeroAutorizacion>" +
		"<fechaAutorizacion>" + date + "</fechaAutorizacion><comprobante><![CDATA[" +
		string(readGolden(t, "invoice_01.golden.xml")) + "]]></comprobante></autorizacion>")
}

func TestParseEnvelopeAuthorization(t *testing.T) {
	key := "1811202601179000000200110010010000000071234567818"
	t.Run("the older SRI date format, in Ecuador's time", func(t *testing.T) {
		_, info, err := invoiceOf(ParseInvoice(invoiceEnvelope(t, key, "18/11/2026 10:30:00")))
		require.NoError(t, err)
		assertInfo(t, info, key, time.Date(2026, 11, 18, 15, 30, 0, 0, time.UTC), EnvironmentTest)
	})
	t.Run("a date in another zone is converted to Ecuador's time", func(t *testing.T) {
		_, info, err := invoiceOf(ParseInvoice(invoiceEnvelope(t, key, "2026-11-18T15:30:00Z")))
		require.NoError(t, err)
		assertInfo(t, info, key, time.Date(2026, 11, 18, 15, 30, 0, 0, time.UTC), EnvironmentTest)
	})
	t.Run("an empty number falls back to the access key", func(t *testing.T) {
		_, info, err := invoiceOf(ParseInvoice(invoiceEnvelope(t, " ", "2026-11-18T10:30:00-05:00")))
		require.NoError(t, err)
		assert.Equal(t, key, info.Number)
	})
	t.Run("no date leaves it zero", func(t *testing.T) {
		_, info, err := invoiceOf(ParseInvoice(invoiceEnvelope(t, key, "")))
		require.NoError(t, err)
		assert.True(t, info.Date.IsZero())
	})
	t.Run("an unreadable date is an error", func(t *testing.T) {
		_, info, err := invoiceOf(ParseInvoice(invoiceEnvelope(t, key, "ayer")))
		require.EqualError(t, err, `no se pudo leer la factura: la fecha de autorización no es válida: "ayer"`)
		assert.Nil(t, info)
	})
}

// replaceIn returns the golden with old replaced by new, failing if old is missing.
func replaceIn(t *testing.T, golden, old, new string) []byte {
	t.Helper()
	doc := string(readGolden(t, golden))
	require.Contains(t, doc, old)
	return []byte(strings.Replace(doc, old, new, 1))
}

func TestParseErrors(t *testing.T) {
	const inv, cn, wh = "invoice_01.golden.xml", "credit_note_04.golden.xml", "withholding_07.golden.xml"
	parse := map[string]func([]byte) error{
		inv: func(b []byte) error { _, _, err := invoiceOf(ParseInvoice(b)); return err },
		cn:  func(b []byte) error { _, _, err := creditNoteOf(ParseCreditNote(b)); return err },
		wh:  func(b []byte) error { _, _, err := withholdingOf(ParseWithholding(b)); return err },
	}
	cases := []struct {
		name, parser string
		doc          func(t *testing.T) []byte
		want         string
	}{
		{"broken XML", inv, func(*testing.T) []byte { return []byte("<factura><infoTributaria>") }, "no se pudo leer la factura: el XML está mal formado"},
		{"empty", wh, func(*testing.T) []byte { return nil }, "no se pudo leer la retención: el XML está mal formado"},
		{"broken envelope", cn, func(*testing.T) []byte { return []byte("<autorizacion><comprobante>") }, "no se pudo leer la nota de crédito: el XML está mal formado"},
		{"a credit note is not an invoice", inv, func(t *testing.T) []byte { return readGolden(t, cn) }, "no se pudo leer la factura: el XML no es una factura (01)"},
		{"an invoice is not a credit note", cn, func(t *testing.T) []byte { return readGolden(t, inv) }, "no se pudo leer la nota de crédito: el XML no es una nota de crédito (04)"},
		{"an invoice is not a withholding", wh, func(t *testing.T) []byte { return readGolden(t, inv) }, "no se pudo leer la retención: el XML no es un comprobante de retención (07)"},
		{"wrong codDoc", inv, func(t *testing.T) []byte { return replaceIn(t, inv, "<codDoc>01</codDoc>", "<codDoc>04</codDoc>") }, "no se pudo leer la factura: el XML no es una factura (01)"},
		{"another root with codDoc 01", inv, func(t *testing.T) []byte {
			doc := strings.Replace(string(readGolden(t, inv)), "<factura ", "<liquidacionCompra ", 1)
			return []byte(strings.Replace(doc, "</factura>", "</liquidacionCompra>", 1))
		}, "no se pudo leer la factura: el XML no es una factura (01)"},
		{"another root with codDoc 04", cn, func(t *testing.T) []byte {
			doc := strings.Replace(string(readGolden(t, cn)), "<notaCredito ", "<notaDebito ", 1)
			return []byte(strings.Replace(doc, "</notaCredito>", "</notaDebito>", 1))
		}, "no se pudo leer la nota de crédito: el XML no es una nota de crédito (04)"},
		{"another root with codDoc 07", wh, func(t *testing.T) []byte {
			doc := strings.Replace(string(readGolden(t, wh)), "<comprobanteRetencion ", "<guiaRemision ", 1)
			return []byte(strings.Replace(doc, "</comprobanteRetencion>", "</guiaRemision>", 1))
		}, "no se pudo leer la retención: el XML no es un comprobante de retención (07)"},
		{"no infoTributaria", inv, func(*testing.T) []byte { return []byte("<factura><infoFactura/></factura>") }, "no se pudo leer la factura: el XML no es una factura (01)"},
		{"no infoFactura", inv, func(t *testing.T) []byte {
			return []byte(strings.Split(string(readGolden(t, inv)), "<infoFactura>")[0] + "</factura>")
		}, "no se pudo leer la factura: falta infoFactura"},
		{"invalid access key", inv, func(t *testing.T) []byte {
			return replaceIn(t, inv, "<claveAcceso>1811202601179000000200110010010000000071234567818", "<claveAcceso>1811202601179000000200110010010000000071234567810")
		}, "no se pudo leer la factura: la clave de acceso no es válida (49 dígitos con su dígito verificador)"},
		{"access key of another RUC", inv, func(t *testing.T) []byte {
			return replaceIn(t, inv, "<ruc>1790000002001</ruc>", "<ruc>1790000000001</ruc>")
		}, "no se pudo leer la factura: la clave de acceso no corresponde al comprobante"},
		{"bad environment", inv, func(t *testing.T) []byte {
			return replaceIn(t, inv, "<ambiente>1</ambiente>", "<ambiente>x</ambiente>")
		}, `no se pudo leer la factura: el ambiente no es válido: "x"`},
		{"bad issue date", inv, func(t *testing.T) []byte {
			return replaceIn(t, inv, "<fechaEmision>18/11/2026</fechaEmision>", "<fechaEmision>2026-11-18</fechaEmision>")
		}, `no se pudo leer la factura: la fecha no es válida: "2026-11-18"`},
		{"bad amount", inv, func(t *testing.T) []byte {
			return replaceIn(t, inv, "<cantidad>1.000000</cantidad>", "<cantidad>uno</cantidad>")
		}, `no se pudo leer la factura: el valor no es un número: "uno"`},
		{"bad tax rate", inv, func(t *testing.T) []byte {
			return replaceIn(t, inv, "<tarifa>15</tarifa><baseImponible>100.00", "<tarifa>12.5</tarifa><baseImponible>100.00")
		}, `no se pudo leer la factura: la tarifa de IVA no es válida: "12.5"`},
		{"a line without VAT", inv, func(t *testing.T) []byte {
			return replaceIn(t, inv, "<impuestos><impuesto><codigo>2</codigo><codigoPorcentaje>4</codigoPorcentaje><tarifa>15</tarifa><baseImponible>100.00</baseImponible><valor>15.00</valor></impuesto></impuestos>", "")
		}, "no se pudo leer la factura: un ítem no tiene IVA"},
		{"bad term", inv, func(t *testing.T) []byte { return replaceIn(t, inv, "<plazo>30</plazo>", "<plazo>treinta</plazo>") }, `no se pudo leer la factura: el plazo no es válido: "treinta"`},
		{"unknown term unit", inv, func(t *testing.T) []byte {
			return replaceIn(t, inv, "<unidadTiempo>dias</unidadTiempo>", "<unidadTiempo>semanas</unidadTiempo>")
		}, `no se pudo leer la factura: la unidad del plazo no es válida: "semanas"`},
		{"credit note on another document", cn, func(t *testing.T) []byte {
			return replaceIn(t, cn, "<codDocModificado>01</codDocModificado>", "<codDocModificado>05</codDocModificado>")
		}, "no se pudo leer la nota de crédito: la nota de crédito no modifica una factura (01)"},
		{"bad modified date", cn, func(t *testing.T) []byte {
			return replaceIn(t, cn, "<fechaEmisionDocSustento>18/11/2026", "<fechaEmisionDocSustento>18-11-2026")
		}, `no se pudo leer la nota de crédito: la fecha no es válida: "18-11-2026"`},
		{"no infoNotaCredito", cn, func(t *testing.T) []byte {
			return []byte(strings.Split(string(readGolden(t, cn)), "<infoNotaCredito>")[0] + "</notaCredito>")
		}, "no se pudo leer la nota de crédito: falta infoNotaCredito"},
		{"no infoCompRetencion", wh, func(t *testing.T) []byte {
			return []byte(strings.Split(string(readGolden(t, wh)), "<infoCompRetencion>")[0] + "</comprobanteRetencion>")
		}, "no se pudo leer la retención: falta infoCompRetencion"},
		{"bad fiscal period", wh, func(t *testing.T) []byte { return replaceIn(t, wh, "<periodoFiscal>11/2026", "<periodoFiscal>2026-11") }, `no se pudo leer la retención: el período fiscal no es válido: "2026-11"`},
		{"no support document", wh, func(t *testing.T) []byte {
			doc := string(readGolden(t, wh))
			return []byte(doc[:strings.Index(doc, "<docsSustento>")] + doc[strings.Index(doc, "</docsSustento>")+len("</docsSustento>"):])
		}, "no se pudo leer la retención: la retención no tiene documento de sustento"},
		{"another withheld tax", wh, func(t *testing.T) []byte {
			return replaceIn(t, wh, "<retencion><codigo>2</codigo>", "<retencion><codigo>9</codigo>")
		}, `no se pudo leer la retención: el impuesto retenido no es renta, IVA ni ISD: "9"`},
		{"support tax 6", wh, func(t *testing.T) []byte {
			return replaceIn(t, wh, "<codImpuestoDocSustento>2</codImpuestoDocSustento><codigoPorcentaje>0</codigoPorcentaje>", "<codImpuestoDocSustento>6</codImpuestoDocSustento><codigoPorcentaje>0</codigoPorcentaje>")
		}, `no se pudo leer la retención: el documento de sustento tiene un impuesto que esta versión no lee: "6/0"`},
		{"support VAT with a tarifa that does not match", wh, func(t *testing.T) []byte {
			return replaceIn(t, wh, "<codigoPorcentaje>4</codigoPorcentaje><baseImponible>100.00</baseImponible><tarifa>15", "<codigoPorcentaje>4</codigoPorcentaje><baseImponible>100.00</baseImponible><tarifa>12")
		}, `no se pudo leer la retención: la tarifa de IVA no es válida: "12"`},
		{"bad support amount", wh, func(t *testing.T) []byte { return replaceIn(t, wh, "<importeTotal>135.00", "<importeTotal>mucho") }, `no se pudo leer la retención: el valor no es un número: "mucho"`},
		{"bad support date", wh, func(t *testing.T) []byte {
			return replaceIn(t, wh, "<fechaEmisionDocSustento>14/11/2026", "<fechaEmisionDocSustento>14.11.2026")
		}, `no se pudo leer la retención: la fecha no es válida: "14.11.2026"`},
		{"unknown encoding", inv, func(t *testing.T) []byte {
			return append([]byte(`<?xml version="1.0" encoding="KOI8-R"?><factura>`), 0xff)
		}, "no se pudo leer la factura: el XML está mal formado"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := parse[c.parser](c.doc(t))
			require.Error(t, err)
			assert.True(t, strings.HasPrefix(err.Error(), c.want), "got %q, want prefix %q", err, c.want)
		})
	}
}

func TestParseTermUnitsAndRates(t *testing.T) {
	const inv = "invoice_01.golden.xml"
	months, _, err := invoiceOf(ParseInvoice(replaceIn(t, inv, "<unidadTiempo>dias</unidadTiempo>", "<unidadTiempo> Meses </unidadTiempo>")))
	require.NoError(t, err)
	assert.Equal(t, 900, months.Payments[0].TermDays, "a month counts as 30 days")
	days, _, err := invoiceOf(ParseInvoice(replaceIn(t, inv, "<unidadTiempo>dias</unidadTiempo>", "<unidadTiempo>Días</unidadTiempo>")))
	require.NoError(t, err)
	assert.Equal(t, 30, days.Payments[0].TermDays)
	rate, _, err := invoiceOf(ParseInvoice(replaceIn(t, inv, "<tarifa>15</tarifa><baseImponible>100.00", "<tarifa>15.00</tarifa><baseImponible>100.00")))
	require.NoError(t, err)
	assert.Equal(t, VAT15, rate.Lines[0].VAT, "a tarifa written with decimals")

	// Code 8 (differentiated) accepts any tarifa and keeps the printed VAT.
	line15 := "<codigoPorcentaje>4</codigoPorcentaje><tarifa>15</tarifa><baseImponible>100.00</baseImponible><valor>15.00</valor>"
	total15 := "<codigoPorcentaje>4</codigoPorcentaje><baseImponible>100.00</baseImponible><tarifa>15</tarifa><valor>15.00</valor>"
	doc := replaceIn(t, inv, line15, "<codigoPorcentaje>8</codigoPorcentaje><tarifa>10</tarifa><baseImponible>100.00</baseImponible><valor>10.00</valor>")
	doc = []byte(strings.Replace(string(doc), total15, "<codigoPorcentaje>8</codigoPorcentaje><baseImponible>100.00</baseImponible><tarifa>10</tarifa><valor>10.00</valor>", 1))
	diff, err := ParseInvoice(doc)
	require.NoError(t, err)
	assert.Equal(t, VATDifferentiated, diff.Invoice.Lines[0].VAT)
	assertDec(t, "10.00", diff.Totals.VATOf(VATDifferentiated))
	assertDec(t, "10.00", diff.Totals.Lines[0].IVA)

	// A tarifa is compared as a number: 12 equals 12.00.
	twelve := strings.Replace(strings.Replace(line15, "<codigoPorcentaje>4<", "<codigoPorcentaje>2<", 1), "<tarifa>15<", "<tarifa>12.00<", 1)
	got, _, err := invoiceOf(ParseInvoice(replaceIn(t, inv, line15, twelve)))
	require.NoError(t, err)
	assert.Equal(t, VAT12, got.Lines[0].VAT)
}

func TestParseInvoiceWithICEAndIRBPNR(t *testing.T) {
	p, err := ParseInvoice(readFile(t, "read", "factura_ice_irbpnr.xml"))
	require.NoError(t, err)
	l := p.Invoice.Lines[0]
	assert.Equal(t, VAT15, l.VAT)
	assert.Equal(t, []string{"3 3051 10 10.00 1.00", "5 5001 0.02 1.00 0.02"}, taxesOf(l.OtherTaxes))
	assert.Equal(t, LineTotals{Subtotal: dec("10.00"), VATBase: dec("11.00"), IVA: dec("1.65")}, p.Totals.Lines[0])
	assertDec(t, "10.00", p.Totals.Subtotal)
	assertDec(t, "11.00", p.Totals.VATBase(VAT15))
	assertDec(t, "1.65", p.Totals.IVA)
	assertDec(t, "12.67", p.Totals.Total)
	require.Len(t, p.Totals.OtherTaxes, 2)
	assert.Equal(t, TaxTotal{Kind: TaxICE, Code: "3051", Base: dec("10.00"), Amount: dec("1.00")}, p.Totals.OtherTaxes[0])
	assert.Equal(t, TaxTotal{Kind: TaxIRBPNR, Code: "5001", Base: dec("1.00"), Amount: dec("0.02")}, p.Totals.OtherTaxes[1])
	// The ICE and IRBPNR are read and recomputed: the receipt is valid as it is.
	assert.NoError(t, p.Invoice.Validate())
	validateXSD(t, invoiceXSD, readFile(t, "read", "factura_ice_irbpnr.xml"))
}

// assertSameOtherTaxes compares the ICE and IRBPNR entries field by field,
// the amounts with Equal.
func assertSameOtherTaxes(t *testing.T, want, got []Tax) {
	t.Helper()
	require.Len(t, got, len(want))
	for i := range want {
		assert.Equal(t, want[i].Kind, got[i].Kind, "kind %d", i)
		assert.Equal(t, want[i].Code, got[i].Code, "code %d", i)
		assert.True(t, want[i].Rate.Equal(got[i].Rate), "rate %d: %s", i, got[i].Rate)
		assert.True(t, want[i].Base.Equal(got[i].Base), "base %d: %s", i, got[i].Base)
		assert.True(t, want[i].Amount.Equal(got[i].Amount), "amount %d: %s", i, got[i].Amount)
	}
}

func assertSameTotals(t *testing.T, want, got Totals) {
	t.Helper()
	assert.True(t, want.Subtotal.Equal(got.Subtotal), "subtotal %s", got.Subtotal)
	assert.True(t, want.IVA.Equal(got.IVA), "iva %s", got.IVA)
	assert.True(t, want.Total.Equal(got.Total), "total %s", got.Total)
	require.Len(t, got.VAT, len(want.VAT))
	for i := range want.VAT {
		assert.Equal(t, want.VAT[i].Code, got.VAT[i].Code)
		assert.True(t, want.VAT[i].Base.Equal(got.VAT[i].Base), "vat base %s", got.VAT[i].Base)
		assert.True(t, want.VAT[i].Amount.Equal(got.VAT[i].Amount), "vat amount %s", got.VAT[i].Amount)
	}
	require.Len(t, got.OtherTaxes, len(want.OtherTaxes))
	for i := range want.OtherTaxes {
		assert.Equal(t, want.OtherTaxes[i].Kind, got.OtherTaxes[i].Kind)
		assert.Equal(t, want.OtherTaxes[i].Code, got.OtherTaxes[i].Code)
		assert.True(t, want.OtherTaxes[i].Base.Equal(got.OtherTaxes[i].Base), "other base %s", got.OtherTaxes[i].Base)
		assert.True(t, want.OtherTaxes[i].Amount.Equal(got.OtherTaxes[i].Amount), "other amount %s", got.OtherTaxes[i].Amount)
	}
	require.Len(t, got.Lines, len(want.Lines))
	for i := range want.Lines {
		assert.True(t, want.Lines[i].VATBase.Equal(got.Lines[i].VATBase), "line %d base %s", i, got.Lines[i].VATBase)
		assert.True(t, want.Lines[i].IVA.Equal(got.Lines[i].IVA), "line %d iva %s", i, got.Lines[i].IVA)
	}
}

// The ICE goldens read back into the same lines, totals and ICE entries.
func TestParseICEGoldensRoundTrip(t *testing.T) {
	t.Run("invoice", func(t *testing.T) {
		in := goldenInvoiceICE()
		p, err := ParseInvoice(readGolden(t, "invoice_01_ice.golden.xml"))
		require.NoError(t, err)
		require.Len(t, p.Invoice.Lines, 2)
		for i, l := range in.Lines {
			assertSameOtherTaxes(t, l.OtherTaxes, p.Invoice.Lines[i].OtherTaxes)
			assert.Equal(t, l.VAT, p.Invoice.Lines[i].VAT)
			assert.True(t, l.Quantity.Equal(p.Invoice.Lines[i].Quantity))
			assert.True(t, l.UnitPrice.Equal(p.Invoice.Lines[i].UnitPrice))
		}
		assertSameTotals(t, in.Totals(), p.Totals)
		assertDec(t, "37.00", p.Totals.Total)
		require.Len(t, p.Invoice.Payments, 1)
		assertDec(t, "37.00", p.Invoice.Payments[0].Amount)
		assert.Equal(t, iceKey, p.Invoice.Header.AccessKey)
		assert.NoError(t, p.Invoice.Validate())
		again, err := InvoiceXML(p.Invoice)
		require.NoError(t, err)
		assert.Equal(t, string(readGolden(t, "invoice_01_ice.golden.xml")), string(again.XML), "re-issuing gives the same bytes")
	})
	t.Run("credit note", func(t *testing.T) {
		in := goldenCreditNoteICE()
		p, err := ParseCreditNote(readGolden(t, "credit_note_04_ice.golden.xml"))
		require.NoError(t, err)
		require.Len(t, p.CreditNote.Lines, 2)
		for i, l := range in.Lines {
			assertSameOtherTaxes(t, l.OtherTaxes, p.CreditNote.Lines[i].OtherTaxes)
			assert.Equal(t, l.VAT, p.CreditNote.Lines[i].VAT)
		}
		assertSameTotals(t, in.Totals(), p.Totals)
		assert.Equal(t, "Devolución", p.CreditNote.Reason)
		assert.NoError(t, p.CreditNote.Validate())
	})
	t.Run("the authorized sample", func(t *testing.T) {
		p, err := ParseInvoice(readFile(t, "authorized", "invoice_01_ice.xml"))
		require.NoError(t, err)
		assertSameOtherTaxes(t, goldenInvoiceICE().Lines[0].OtherTaxes, p.Invoice.Lines[0].OtherTaxes)
	})
}

func taxesOf(taxes []Tax) []string {
	var out []string
	for _, x := range taxes {
		out = append(out, string(x.Kind)+" "+x.Code+" "+x.Rate.String()+" "+x.Base.StringFixed(2)+" "+x.Amount.StringFixed(2))
	}
	return out
}

// The printed ICE is read, never recomputed.
func TestParseICEIsPrintedNotComputed(t *testing.T) {
	doc := strings.Replace(string(readFile(t, "read", "factura_ice_irbpnr.xml")), "<valor>1.00</valor>", "<valor>1.07</valor>", 2)
	p, err := ParseInvoice([]byte(doc))
	require.NoError(t, err)
	assertDec(t, "1.07", p.Invoice.Lines[0].OtherTaxes[0].Amount)
	assertDec(t, "1.07", p.Totals.OtherTaxes[0].Amount)
}

func TestParseRimpeLegends(t *testing.T) {
	legend := func(t *testing.T, text string) RimpeRegime {
		t.Helper()
		doc := replaceIn(t, "invoice_01.golden.xml", "</dirMatriz>", "</dirMatriz><contribuyenteRimpe>"+text+"</contribuyenteRimpe>")
		got, _, err := invoiceOf(ParseInvoice(doc))
		require.NoError(t, err)
		return got.Issuer.Rimpe
	}
	assert.Equal(t, RimpeEntrepreneur, legend(t, "CONTRIBUYENTE RÉGIMEN RIMPE"))
	assert.Equal(t, RimpePopularBusiness, legend(t, "CONTRIBUYENTE NEGOCIO POPULAR - RÉGIMEN RIMPE"))
	assert.Equal(t, RimpePopularBusiness, legend(t, "Contribuyente Negocio Popular - Régimen RIMPE"))
	got, _, err := invoiceOf(ParseInvoice(readGolden(t, "invoice_01.golden.xml")))
	require.NoError(t, err)
	assert.Equal(t, RimpeNone, got.Issuer.Rimpe)
}

func TestParseDecimalTerm(t *testing.T) {
	const inv = "invoice_01.golden.xml"
	got, _, err := invoiceOf(ParseInvoice(replaceIn(t, inv, "<plazo>30</plazo>", "<plazo>30.00</plazo>")))
	require.NoError(t, err)
	assert.Equal(t, 30, got.Payments[0].TermDays)
	_, _, err = invoiceOf(ParseInvoice(replaceIn(t, inv, "<plazo>30</plazo>", "<plazo>30.5</plazo>")))
	require.EqualError(t, err, `no se pudo leer la factura: el plazo no es válido: "30.5"`)
}

// windows-1252 differs from ISO-8859-1 only in 0x80–0x9F (curly quotes, €).
func TestParseWindows1252(t *testing.T) {
	doc := string(readFile(t, "read", "retencion_100_latin1.xml"))
	doc = strings.Replace(doc, `encoding="ISO-8859-1"`, `encoding="windows-1252"`, 1)
	doc = strings.Replace(doc, "<dirMatriz>", "<dirMatriz>\x93Local\x94 \x80 ", 1)
	got, _, err := withholdingOf(ParseWithholding([]byte(doc)))
	require.NoError(t, err)
	assert.Equal(t, "“Local” € Av. Colón 45", got.Issuer.MainAddress)
	assert.Equal(t, "COMERCIAL PEÑA CÍA. LTDA.", got.Issuer.BusinessName)
}

// A support number another system already printed with dashes is kept.
func TestParseSupportNumberWithDashes(t *testing.T) {
	doc := strings.ReplaceAll(string(readFile(t, "read", "retencion_100_latin1.xml")), "<numDocSustento>002001000004567</numDocSustento>", "<numDocSustento>002-001-000004567</numDocSustento>")
	got, _, err := withholdingOf(ParseWithholding([]byte(doc)))
	require.NoError(t, err)
	assert.Equal(t, "002-001-000004567", got.Supports[0].Number)
	assert.Len(t, got.Supports[0].Lines, 2)
}

// The totals are the ones printed in the XML, even when the lines would
// compute others (a receipt another system rounded differently).
func TestParsePrintedTotals(t *testing.T) {
	const inv, cn = "invoice_01.golden.xml", "credit_note_04.golden.xml"
	doc := replaceIn(t, inv, "<importeTotal>133.00</importeTotal>", "<importeTotal>133.01</importeTotal>")
	doc = []byte(strings.Replace(string(doc), "<precioTotalSinImpuesto>100.00</precioTotalSinImpuesto><impuestos><impuesto><codigo>2</codigo><codigoPorcentaje>4</codigoPorcentaje><tarifa>15</tarifa><baseImponible>100.00</baseImponible><valor>15.00</valor>",
		"<precioTotalSinImpuesto>100.01</precioTotalSinImpuesto><impuestos><impuesto><codigo>2</codigo><codigoPorcentaje>4</codigoPorcentaje><tarifa>15</tarifa><baseImponible>100.01</baseImponible><valor>14.99</valor>", 1))
	doc = []byte(strings.Replace(string(doc), "<totalDescuento>2.00</totalDescuento>", "<totalDescuento>2.10</totalDescuento>", 1))
	doc = []byte(strings.Replace(string(doc), "<baseImponible>18.00</baseImponible><tarifa>0</tarifa><valor>0.00</valor></totalImpuesto>", "<baseImponible>18.02</baseImponible><tarifa>0</tarifa><valor>0.00</valor></totalImpuesto>", 1))
	doc = []byte(strings.Replace(string(doc), "<baseImponible>100.00</baseImponible><tarifa>15</tarifa><valor>15.00</valor></totalImpuesto>", "<baseImponible>100.03</baseImponible><tarifa>15</tarifa><valor>15.04</valor></totalImpuesto>", 1))
	doc = []byte(strings.Replace(string(doc), "<totalSinImpuestos>118.00</totalSinImpuestos>", "<totalSinImpuestos>118.07</totalSinImpuestos>", 1))
	p, err := ParseInvoice(doc)
	require.NoError(t, err)
	want := Totals{Subtotal: dec("118.07"), VAT: []VATTotal{{Code: VAT0, Base: dec("18.02"), Amount: dec("0.00")}, {Code: VAT15, Base: dec("100.03"), Amount: dec("15.04")}}, Discount: dec("2.10"), IVA: dec("15.04"), Total: dec("133.01"),
		Lines: []LineTotals{{Subtotal: dec("100.01"), VATBase: dec("100.01"), IVA: dec("14.99")}, {Subtotal: dec("18.00"), VATBase: dec("18.00"), IVA: dec("0.00")}}}
	assert.JSONEq(t, asJSON(t, want), asJSON(t, p.Totals))
	assert.Equal(t, "133", p.Invoice.Totals().Total.String(), "the lines still compute their own")

	// The credit note prints no total discount: it is the sum of the printed line discounts.
	ncDoc := replaceIn(t, cn, "<valorModificacion>133.00</valorModificacion>", "<valorModificacion>133.02</valorModificacion>")
	ncDoc = []byte(strings.Replace(string(ncDoc), "<baseImponible>100.00</baseImponible><valor>15.00</valor></totalImpuesto>", "<baseImponible>100.00</baseImponible><valor>15.02</valor></totalImpuesto>", 1))
	ncDoc = []byte(strings.Replace(string(ncDoc), "<descuento>0.00</descuento>", "<descuento>0.50</descuento>", 1))
	ncDoc = []byte(strings.Replace(string(ncDoc), "<totalSinImpuestos>118.00</totalSinImpuestos>", "<totalSinImpuestos>118.09</totalSinImpuestos>", 1))
	pn, err := ParseCreditNote(ncDoc)
	require.NoError(t, err)
	wantNC := Totals{Subtotal: dec("118.09"), VAT: []VATTotal{{Code: VAT0, Base: dec("18.00"), Amount: dec("0.00")}, {Code: VAT15, Base: dec("100.00"), Amount: dec("15.02")}}, Discount: dec("2.50"), IVA: dec("15.02"), Total: dec("133.02"),
		Lines: []LineTotals{{Subtotal: dec("100.00"), VATBase: dec("100.00"), IVA: dec("15.00")}, {Subtotal: dec("18.00"), VATBase: dec("18.00"), IVA: dec("0.00")}}}
	assert.JSONEq(t, asJSON(t, wantNC), asJSON(t, pn.Totals))
}

func TestParseErrorReturnsNil(t *testing.T) {
	inv, err := ParseInvoice([]byte("<x/>"))
	assert.Error(t, err)
	assert.Nil(t, inv)
	cn, err := ParseCreditNote([]byte("<x/>"))
	assert.Error(t, err)
	assert.Nil(t, cn)
	w, err := ParseWithholding([]byte("<x/>"))
	assert.Error(t, err)
	assert.Nil(t, w)
}

// entry is one <autorizacion> of an SRI answer around the invoice golden.
func entry(t *testing.T, estado, date string) string {
	t.Helper()
	e := "<autorizacion>"
	if estado != "" {
		e += "<estado>" + estado + "</estado>"
	}
	return e + "<numeroAutorizacion>1811202601179000000200110010010000000071234567818</numeroAutorizacion>" +
		"<fechaAutorizacion>" + date + "</fechaAutorizacion><comprobante><![CDATA[" +
		string(readGolden(t, "invoice_01.golden.xml")) + "]]></comprobante><mensajes/></autorizacion>"
}

func TestParseEnvelopeState(t *testing.T) {
	answer := func(entries ...string) []byte {
		return []byte("<RespuestaAutorizacionComprobante><autorizaciones>" + strings.Join(entries, "") + "</autorizaciones></RespuestaAutorizacionComprobante>")
	}
	t.Run("a rejected envelope is not read as authorized", func(t *testing.T) {
		p, err := ParseInvoice([]byte(entry(t, "NO AUTORIZADO", "2026-11-18T10:00:00-05:00")))
		require.EqualError(t, err, "no se pudo leer la factura: el comprobante no está autorizado (NO AUTORIZADO)")
		assert.Nil(t, p)
	})
	t.Run("in process is not authorized either", func(t *testing.T) {
		_, err := ParseCreditNote(answer(entry(t, "EN PROCESO", "2026-11-18T10:00:00-05:00")))
		require.EqualError(t, err, "no se pudo leer la nota de crédito: el comprobante no está autorizado (EN PROCESO)")
	})
	t.Run("the authorized entry wins over a rejected one before it", func(t *testing.T) {
		p, err := ParseInvoice(answer(entry(t, "NO AUTORIZADO", "2026-11-18T10:00:00-05:00"), entry(t, " AUTORIZADO ", "2026-11-18T10:30:00-05:00")))
		require.NoError(t, err)
		assertInfo(t, p.Authorization, "1811202601179000000200110010010000000071234567818", time.Date(2026, 11, 18, 15, 30, 0, 0, time.UTC), EnvironmentTest)
	})
	t.Run("the first authorized entry is read", func(t *testing.T) {
		p, err := ParseInvoice(answer(entry(t, "AUTORIZADO", "2026-11-18T10:30:00-05:00"), entry(t, "NO AUTORIZADO", "2026-11-18T11:00:00-05:00")))
		require.NoError(t, err)
		assert.True(t, time.Date(2026, 11, 18, 15, 30, 0, 0, time.UTC).Equal(p.Authorization.Date))
	})
	t.Run("an envelope without estado is read as before", func(t *testing.T) {
		p, err := ParseInvoice([]byte(entry(t, "", "2026-11-18T10:30:00-05:00")))
		require.NoError(t, err)
		require.NotNil(t, p.Authorization)
	})
	t.Run("a rejected entry without receipt", func(t *testing.T) {
		_, err := ParseInvoice(answer("<autorizacion><estado>NO AUTORIZADO</estado><mensajes/></autorizacion>"))
		require.EqualError(t, err, "no se pudo leer la factura: el comprobante no está autorizado (NO AUTORIZADO)")
	})
	t.Run("the rejected entry's date does not leak into the authorized one", func(t *testing.T) {
		rejected := "<autorizacion><estado>NO AUTORIZADO</estado><numeroAutorizacion>X</numeroAutorizacion><fechaAutorizacion>2026-11-18T10:00:00-05:00</fechaAutorizacion><mensajes/></autorizacion>"
		authorized := "<autorizacion><estado>AUTORIZADO</estado><comprobante><![CDATA[" + string(readGolden(t, "invoice_01.golden.xml")) + "]]></comprobante></autorizacion>"
		p, err := ParseInvoice(answer(rejected, authorized))
		require.NoError(t, err)
		assert.Equal(t, "1811202601179000000200110010010000000071234567818", p.Authorization.Number)
		assert.True(t, p.Authorization.Date.IsZero())
	})
}

// ICE and IRBPNR are read; any other tax code, on a line or in the totals, is
// an error instead of a silent loss, and a VAT code must agree with its tarifa.
func TestParseRejectsOtherTaxes(t *testing.T) {
	const inv, cn = "invoice_01.golden.xml", "credit_note_04.golden.xml"
	line15 := "<impuesto><codigo>2</codigo><codigoPorcentaje>4</codigoPorcentaje><tarifa>15</tarifa><baseImponible>100.00</baseImponible><valor>15.00</valor></impuesto>"
	total15 := "<totalImpuesto><codigo>2</codigo><codigoPorcentaje>4</codigoPorcentaje><baseImponible>100.00</baseImponible><tarifa>15</tarifa><valor>15.00</valor></totalImpuesto>"
	ncTotal15 := "<totalImpuesto><codigo>2</codigo><codigoPorcentaje>4</codigoPorcentaje><baseImponible>100.00</baseImponible><valor>15.00</valor></totalImpuesto>"
	const unread = "tiene un impuesto que esta versión no lee: "
	cases := []struct {
		name, doc, old, new, want string
	}{
		{"code 6 on a line", inv, line15, line15 + "<impuesto><codigo>6</codigo><codigoPorcentaje>1</codigoPorcentaje><tarifa>1</tarifa><baseImponible>100.00</baseImponible><valor>1.00</valor></impuesto>",
			`no se pudo leer la factura: un ítem ` + unread + `"6/1"`},
		{"an item with only an ICE has no VAT", inv, line15, strings.Replace(line15, "<codigo>2<", "<codigo>3<", 1),
			`no se pudo leer la factura: un ítem no tiene IVA`},
		{"a percentage 9 under tax 2", inv, line15, strings.Replace(line15, "<codigoPorcentaje>4<", "<codigoPorcentaje>9<", 1),
			`no se pudo leer la factura: un ítem ` + unread + `"2/9"`},
		{"two VATs on a line", inv, line15, line15 + line15, "no se pudo leer la factura: un ítem tiene más de un IVA"},
		{"a tarifa that does not match its code", inv, line15, strings.Replace(line15, "<tarifa>15<", "<tarifa>12<", 1), `no se pudo leer la factura: la tarifa de IVA no es válida: "12"`},
		{"code 6 in the totals", inv, total15, total15 + "<totalImpuesto><codigo>6</codigo><codigoPorcentaje>1</codigoPorcentaje><baseImponible>100.00</baseImponible><valor>7.00</valor></totalImpuesto>",
			`no se pudo leer la factura: el comprobante ` + unread + `"6/1"`},
		{"an unknown VAT percentage in the totals", inv, total15, strings.Replace(total15, "<codigoPorcentaje>4<", "<codigoPorcentaje>9<", 1),
			`no se pudo leer la factura: el comprobante ` + unread + `"2/9"`},
		{"code 6 on a credit note line", cn, line15, line15 + "<impuesto><codigo>6</codigo><codigoPorcentaje>1</codigoPorcentaje><tarifa>7</tarifa><baseImponible>100.00</baseImponible><valor>7.00</valor></impuesto>",
			`no se pudo leer la nota de crédito: un ítem ` + unread + `"6/1"`},
		{"an unknown VAT percentage in the credit note totals", cn, ncTotal15, strings.Replace(ncTotal15, "<codigoPorcentaje>4<", "<codigoPorcentaje>9<", 1),
			`no se pudo leer la nota de crédito: el comprobante ` + unread + `"2/9"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			doc := replaceIn(t, c.doc, c.old, c.new)
			var err error
			if c.doc == inv {
				_, err = ParseInvoice(doc)
			} else {
				_, err = ParseCreditNote(doc)
			}
			require.EqualError(t, err, c.want)
		})
	}
}

// In a 1.0.0 07 the support document's date is optional.
func TestParseWithholdingV100WithoutSupportDate(t *testing.T) {
	doc := strings.ReplaceAll(string(readFile(t, "read", "retencion_100_latin1.xml")), "<fechaEmisionDocSustento>03/03/2025</fechaEmisionDocSustento>", "")
	got, _, err := withholdingOf(ParseWithholding([]byte(doc)))
	require.NoError(t, err)
	assert.True(t, got.Supports[0].IssueDate.IsZero())
	assert.Equal(t, "002-001-000004567", got.Supports[0].Number)
	bad := strings.Replace(string(readFile(t, "read", "retencion_100_latin1.xml")), "<fechaEmisionDocSustento>03/03/2025", "<fechaEmisionDocSustento>2025-03-03", 1)
	_, err = ParseWithholding([]byte(bad))
	require.EqualError(t, err, `no se pudo leer la retención: la fecha no es válida: "2025-03-03"`)
}

func TestParseInvoiceWithTip(t *testing.T) {
	p, err := ParseInvoice(readFile(t, "read", "factura_propina.xml"))
	require.NoError(t, err)
	assertDec(t, "5.00", p.Invoice.Tip)
	assertDec(t, "5.00", p.Totals.Tip)
	assertDec(t, "133.00", p.Totals.Total.Sub(p.Totals.Tip))
	assertDec(t, "138.00", p.Totals.Total)
	validateXSD(t, invoiceXSD, readFile(t, "read", "factura_propina.xml"))
}

func TestParseInvoiceEmptyTipIsZero(t *testing.T) {
	for name, repl := range map[string]string{"empty": "<propina></propina>", "absent": ""} {
		t.Run(name, func(t *testing.T) {
			x := strings.Replace(string(readFile(t, "read", "factura_propina.xml")), "<propina>5.00</propina>", repl, 1)
			p, err := ParseInvoice([]byte(x))
			require.NoError(t, err)
			assertDec(t, "0", p.Invoice.Tip)
			assertDec(t, "0", p.Totals.Tip)
		})
	}
}

// A 2.0.0 07 with two support documents reads both, lines inside each.
func TestParseWithholdingTwoSupportDocuments(t *testing.T) {
	got, _, err := withholdingOf(ParseWithholding(readFile(t, "authorized", "withholding_07_two_supports.xml")))
	require.NoError(t, err)
	require.Len(t, got.Supports, 2)
	assert.Equal(t, "001-001-000000123", got.Supports[0].Number)
	assert.Equal(t, "001-001-000000124", got.Supports[1].Number)
	assert.Len(t, got.Supports[0].Lines, 2)
	require.Len(t, got.Supports[1].Lines, 1)
	assertDec(t, "1.00", got.Supports[1].Lines[0].Amount)
	assertDec(t, "56.00", got.Supports[1].Total)
	require.Len(t, got.Supports[1].Taxes, 1)
	assert.Equal(t, "2", got.Supports[1].Taxes[0].Code)
	assertDec(t, "50.00", got.Supports[1].Subtotal())
}

// In a 1.0.0 07 the taxes group by support document in order of appearance.
func TestParseWithholdingV100SeveralSupportDocuments(t *testing.T) {
	got, _, err := withholdingOf(ParseWithholding(readFile(t, "read", "retencion_100_dos_sustentos.xml")))
	require.NoError(t, err)
	require.Len(t, got.Supports, 2)
	assert.Equal(t, "001-001-000000123", got.Supports[0].Number)
	assert.Equal(t, "001-001-000000124", got.Supports[1].Number)
	require.Len(t, got.Supports[0].Lines, 2)
	assert.Equal(t, "303", got.Supports[0].Lines[0].Code)
	assert.Equal(t, WithholdingIVA, got.Supports[0].Lines[1].Tax)
	require.Len(t, got.Supports[1].Lines, 1)
	assert.Equal(t, "312", got.Supports[1].Lines[0].Code)
	assert.Empty(t, got.Supports[0].Taxes)
	// Same number, another type: a different support document.
	x := strings.Replace(string(readFile(t, "read", "retencion_100_dos_sustentos.xml")),
		"<codDocSustento>01</codDocSustento>\n      <numDocSustento>001001000000124", "<codDocSustento>03</codDocSustento>\n      <numDocSustento>001001000000123", 1)
	got, _, err = withholdingOf(ParseWithholding([]byte(x)))
	require.NoError(t, err)
	require.Len(t, got.Supports, 2)
	assert.Equal(t, DocType("03"), got.Supports[1].DocType)
}

// An ICE of a 2.0.0 support document is read with its rate. The ICE sits
// between two VAT entries, so the assertions pin its index; the ICE is taken
// off the subtotal and the document still validates.
func TestParseWithholdingSupportICE(t *testing.T) {
	const vatEnd = "</impuestoDocSustento>"
	x := strings.Replace(string(readFile(t, "authorized", "withholding_07.xml")), vatEnd,
		vatEnd+"<impuestoDocSustento><codImpuestoDocSustento>3</codImpuestoDocSustento><codigoPorcentaje>3011</codigoPorcentaje><baseImponible>5.00</baseImponible><tarifa>10</tarifa><valorImpuesto>0.50</valorImpuesto></impuestoDocSustento>", 1)
	got, _, err := withholdingOf(ParseWithholding([]byte(x)))
	require.NoError(t, err)
	s := got.Supports[0]
	require.Len(t, s.Taxes, 3)
	assert.Equal(t, TaxVAT, s.Taxes[0].Kind)
	assert.Equal(t, TaxICE, s.Taxes[1].Kind)
	assert.Equal(t, TaxVAT, s.Taxes[2].Kind)
	assertDec(t, "0.50", s.Taxes[1].Amount)
	assertDec(t, "10", s.Taxes[1].Rate)
	assertDec(t, "0", s.Taxes[0].Rate)
	assertDec(t, "119.50", s.Subtotal())
	assert.NoError(t, got.Validate(), "the ICE is part of the VAT bases, not of the total")
}

// In a 1.0.0 07 the same type and number with two different dates is one
// support document and the date of its first appearance is kept. This is
// deliberate: the 1.0.0 schema repeats the date per tax, and the first one
// wins rather than rejecting the document.
func TestParseWithholdingV100SameSupportTwoDates(t *testing.T) {
	x := strings.Replace(string(readFile(t, "read", "retencion_100_dos_sustentos.xml")),
		"<numDocSustento>001001000000124</numDocSustento>", "<numDocSustento>001001000000123</numDocSustento>", 1)
	// Three taxes of one document with three dates: 03/03, 04/03 and 05/03.
	const last = "<fechaEmisionDocSustento>03/03/2025<"
	require.Contains(t, x, last)
	i := strings.LastIndex(x, last)
	x = x[:i] + "<fechaEmisionDocSustento>05/03/2025<" + x[i+len(last):]
	got, _, err := withholdingOf(ParseWithholding([]byte(x)))
	require.NoError(t, err)
	require.Len(t, got.Supports, 1)
	assert.Equal(t, ecDate(2025, 3, 3), got.Supports[0].IssueDate, "03/03/2025 appears first; the later dates are dropped")
	assert.Len(t, got.Supports[0].Lines, 3)
}

func TestParseWithholdingUnreadTaxes(t *testing.T) {
	doc := string(readFile(t, "authorized", "withholding_07.xml"))
	for name, c := range map[string][2]string{
		"support tax 6":      {"<codImpuestoDocSustento>2</codImpuestoDocSustento>", "<codImpuestoDocSustento>6</codImpuestoDocSustento>"},
		"withholding code 9": {"<retencion><codigo>1</codigo>", "<retencion><codigo>9</codigo>"},
	} {
		t.Run(name, func(t *testing.T) {
			require.Contains(t, doc, c[0])
			_, err := ParseWithholding([]byte(strings.Replace(doc, c[0], c[1], 1)))
			require.Error(t, err)
		})
	}
}

// A 2.0.0 withholding another system wrote: a foreign supplier of kind 02
// and three support documents, the last with a payment abroad.
func TestParseWithholdingForeign(t *testing.T) {
	got, info, err := withholdingOf(ParseWithholding(readFile(t, "read", "retencion_200_tres_sustentos.xml")))
	require.NoError(t, err)
	require.NotNil(t, info)
	assert.Equal(t, Party{IDType: IDForeign, ID: "X-99887766", Name: "PROVEEDOR DEL EXTERIOR LLC"}, got.Supplier)
	assert.Equal(t, SupplierCompany, got.SupplierKind)
	require.Len(t, got.Supports, 3)
	assert.Equal(t, []string{"001-002-000000123", "001-002-000000124", "001-001-000000001"},
		[]string{got.Supports[0].Number, got.Supports[1].Number, got.Supports[2].Number})
	assert.Nil(t, got.Supports[0].ForeignPayment)
	assert.Nil(t, got.Supports[1].ForeignPayment)
	assert.Equal(t, &ForeignPayment{Regime: RegimeGeneral, Country: "110", DoubleTaxTreaty: false, SubjectToWithholding: true, PreferentialRegime: false},
		got.Supports[2].ForeignPayment)
	assert.Equal(t, DocForeignVoucher, got.Supports[2].DocType)
}

// The fixture is a valid 2.0.0 receipt: its inner document passes the XSD.
func TestParseWithholdingForeignFixtureValidatesAgainstXSD(t *testing.T) {
	doc := string(readFile(t, "read", "retencion_200_tres_sustentos.xml"))
	_, rest, ok := strings.Cut(doc, "<![CDATA[")
	require.True(t, ok)
	inner, _, ok := strings.Cut(rest, "]]>")
	require.True(t, ok)
	validateXSD(t, withholdingXSD, []byte(inner))
}

// The payment-abroad flags read as written: SI is true, NO or absent is
// false, with the treaty and the preferential regime set.
func TestParseForeignPaymentFlags(t *testing.T) {
	doc := strings.NewReplacer(
		"<aplicConvDobTrib>NO</aplicConvDobTrib><pagExtSujRetNorLeg>SI</pagExtSujRetNorLeg><pagoRegFis>NO</pagoRegFis>",
		"<aplicConvDobTrib>SI</aplicConvDobTrib><pagoRegFis>SI</pagoRegFis>",
		"<tipoRegi>01</tipoRegi>", "<tipoRegi>03</tipoRegi>",
	).Replace(string(readGolden(t, "withholding_07_foreign.golden.xml")))
	got, _, err := withholdingOf(ParseWithholding([]byte(doc)))
	require.NoError(t, err)
	assert.Equal(t, &ForeignPayment{Regime: RegimePreferential, Country: "110", DoubleTaxTreaty: true, SubjectToWithholding: false, PreferentialRegime: true},
		got.Supports[0].ForeignPayment)
}

// The tip is not printed: reading the golden brings it back as the part of
// importeTotal above the bases and the taxes, and the same bytes come out.
func TestParseWithholdingTipRoundTrip(t *testing.T) {
	in := goldenWithholdingTip()
	golden := readGolden(t, "withholding_07_tip.golden.xml")
	got, _, err := withholdingOf(ParseWithholding(golden))
	require.NoError(t, err)
	require.Len(t, got.Supports, 1)
	s := got.Supports[0]
	assertDec(t, "10.00", s.Tip)
	assertDec(t, "125.00", s.Total)
	assertDec(t, "100.00", s.Subtotal())
	require.Len(t, s.Taxes, 1)
	assert.Equal(t, in.Supports[0].Taxes[0].Code, s.Taxes[0].Code)
	assertDec(t, "100.00", s.Taxes[0].Base)
	assertDec(t, "15.00", s.Taxes[0].Amount)
	assert.Equal(t, DocInvoice, s.DocType)
	assert.Equal(t, "001-001-000000046", s.Number)
	assert.NoError(t, got.Validate())
	again, err := WithholdingXML(got)
	require.NoError(t, err)
	assert.Equal(t, string(golden), string(again.XML), "the same bytes again")
}

// The tip is inferred only on an invoice and only for a positive excess of
// up to 10 % of the subtotal with 2 decimals; anything else stays unexplained.
func TestParseWithholdingTipInference(t *testing.T) {
	golden := string(readGolden(t, "withholding_07_tip.golden.xml"))
	read := func(t *testing.T, mutate func(string) string) SupportDocument {
		t.Helper()
		x := mutate(golden)
		require.NotEqual(t, golden, x, "the mutation changed nothing")
		got, _, err := withholdingOf(ParseWithholding([]byte(x)))
		require.NoError(t, err)
		return got.Supports[0]
	}
	total := func(v string) func(string) string {
		return func(x string) string {
			return strings.Replace(x, "<importeTotal>125.00</importeTotal>", "<importeTotal>"+v+"</importeTotal>", 1)
		}
	}
	t.Run("settlement with the excess", func(t *testing.T) {
		got, _, err := withholdingOf(ParseWithholding([]byte(strings.Replace(golden, "<codDocSustento>01</codDocSustento>", "<codDocSustento>03</codDocSustento>", 1))))
		require.NoError(t, err)
		assertDec(t, "0", got.Supports[0].Tip)
		assert.Contains(t, problems(t, got.Validate()), "supports[0].total support_totals_mismatch")
	})
	t.Run("excess over the limit", func(t *testing.T) {
		s := read(t, total("125.01"))
		assertDec(t, "0", s.Tip)
		assertDec(t, "125.01", s.Total)
	})
	t.Run("no excess", func(t *testing.T) {
		assertDec(t, "0", read(t, total("115.00")).Tip)
	})
	t.Run("total below the taxes", func(t *testing.T) {
		assertDec(t, "0", read(t, total("114.00")).Tip)
	})
	t.Run("a cent of tip", func(t *testing.T) {
		assertDec(t, "0.01", read(t, total("115.01")).Tip)
	})
}

// adjustedNote is a credit note with the lines given and an ExactVAT.
func adjustedNote(lines []Line, exact ...VATAmount) CreditNote {
	cn := goldenCreditNote()
	cn.Lines = lines
	cn.ExactVAT = exact
	return cn
}

func exactOf(t *testing.T, cn CreditNote) []string {
	t.Helper()
	b, err := CreditNoteXML(cn)
	require.NoError(t, err)
	p, err := ParseCreditNote(b.XML)
	require.NoError(t, err)
	var out []string
	for _, e := range p.CreditNote.ExactVAT {
		out = append(out, string(e.Code)+" "+e.Amount.String())
	}
	return out
}

// A credit note keeps the VAT it printed when it is one cent off the computed
// one, so that re-issuing it gives the same document.
func TestParseCreditNoteKeepsPrintedVAT(t *testing.T) {
	one := []Line{line("1", "33.33", "0", VAT15)}
	t.Run("one cent up and down re-issue the same bytes", func(t *testing.T) {
		for _, amount := range []string{"5.01", "4.99"} {
			cn := adjustedNote(one, VATAmount{Code: VAT15, Amount: dec(amount)})
			b, err := CreditNoteXML(cn)
			require.NoError(t, err)
			p, err := ParseCreditNote(b.XML)
			require.NoError(t, err)
			require.Len(t, p.CreditNote.ExactVAT, 1, amount)
			assert.Equal(t, VAT15, p.CreditNote.ExactVAT[0].Code)
			assertDec(t, amount, p.CreditNote.ExactVAT[0].Amount)
			assert.NoError(t, p.CreditNote.Validate())
			again, err := CreditNoteXML(p.CreditNote)
			require.NoError(t, err)
			assert.Equal(t, string(b.XML), string(again.XML), amount)
		}
	})
	t.Run("equal to the computed VAT leaves ExactVAT empty", func(t *testing.T) {
		assert.Nil(t, exactOf(t, adjustedNote(one)))
		assert.Nil(t, exactOf(t, adjustedNote(one, VATAmount{Code: VAT15, Amount: dec("5.00")})))
	})
	t.Run("the golden has none", func(t *testing.T) {
		p, err := ParseCreditNote(readGolden(t, "credit_note_04.golden.xml"))
		require.NoError(t, err)
		assert.Nil(t, p.CreditNote.ExactVAT)
	})
	t.Run("two cents off is not kept", func(t *testing.T) {
		b, err := CreditNoteXML(adjustedNote(one))
		require.NoError(t, err)
		doc := strings.ReplaceAll(string(b.XML), "<valor>5.00</valor>", "<valor>5.02</valor>")
		require.NotEqual(t, string(b.XML), doc)
		p, err := ParseCreditNote([]byte(doc))
		require.NoError(t, err, "the document still reads")
		assert.Nil(t, p.CreditNote.ExactVAT)
		assertDec(t, "5.02", p.Totals.VATOf(VAT15))
		// The re-issue prints the computed VAT, not the printed one.
		again, err := CreditNoteXML(p.CreditNote)
		require.NoError(t, err)
		assert.Equal(t, string(b.XML), string(again.XML))
		assertDec(t, "5.00", p.CreditNote.Totals().VATOf(VAT15))
	})
	t.Run("a printed base that differs is not kept", func(t *testing.T) {
		b, err := CreditNoteXML(adjustedNote(one, VATAmount{Code: VAT15, Amount: dec("5.01")}))
		require.NoError(t, err)
		doc := strings.Replace(string(b.XML), "<baseImponible>33.33</baseImponible>", "<baseImponible>33.34</baseImponible>", 1)
		require.NotEqual(t, string(b.XML), doc)
		p, err := ParseCreditNote([]byte(doc))
		require.NoError(t, err)
		assertDec(t, "33.34", p.Totals.VATBase(VAT15))
		assert.Nil(t, p.CreditNote.ExactVAT)
	})
	t.Run("only the adjusted rate is kept", func(t *testing.T) {
		two := []Line{line("1", "33.33", "0", VAT15), line("1", "10.00", "0", VAT5)}
		assert.Equal(t, []string{"4 5.01"}, exactOf(t, adjustedNote(two, VATAmount{Code: VAT15, Amount: dec("5.01")})))
		assert.Equal(t, []string{"4 4.99", "5 0.51"}, exactOf(t, adjustedNote(two,
			VATAmount{Code: VAT5, Amount: dec("0.51")}, VATAmount{Code: VAT15, Amount: dec("4.99")})), "in table order")
		// A rate that is two cents off is left aside, the other is kept.
		b, err := CreditNoteXML(adjustedNote(two, VATAmount{Code: VAT15, Amount: dec("5.01")}))
		require.NoError(t, err)
		doc := strings.ReplaceAll(string(b.XML), "<valor>0.50</valor>", "<valor>0.52</valor>")
		require.NotEqual(t, string(b.XML), doc)
		p, err := ParseCreditNote([]byte(doc))
		require.NoError(t, err)
		require.Len(t, p.CreditNote.ExactVAT, 1)
		assert.Equal(t, VAT15, p.CreditNote.ExactVAT[0].Code)
		assertDec(t, "5.01", p.CreditNote.ExactVAT[0].Amount)
	})
	t.Run("with ICE the base includes the ICE", func(t *testing.T) {
		cn := adjustedNote(otherTaxesLines(), VATAmount{Code: VAT15, Amount: dec("4.81")})
		b, err := CreditNoteXML(cn)
		require.NoError(t, err)
		p, err := ParseCreditNote(b.XML)
		require.NoError(t, err)
		require.Len(t, p.CreditNote.ExactVAT, 1)
		assertDec(t, "4.81", p.CreditNote.ExactVAT[0].Amount)
		assertDec(t, "32.00", p.Totals.VATBase(VAT15))
		again, err := CreditNoteXML(p.CreditNote)
		require.NoError(t, err)
		assert.Equal(t, string(b.XML), string(again.XML))
	})
}

// Re-issuing a credit note read from a golden gives the golden's bytes.
func TestParseCreditNoteGoldensReissue(t *testing.T) {
	for _, name := range []string{"credit_note_04.golden.xml", "credit_note_04_ice.golden.xml"} {
		p, err := ParseCreditNote(readGolden(t, name))
		require.NoError(t, err, name)
		again, err := CreditNoteXML(p.CreditNote)
		require.NoError(t, err, name)
		assert.Equal(t, string(readGolden(t, name)), string(again.XML), name)
	}
}

// Unit and Details come back field by field and re-issue to the same bytes;
// the credit note reads only the details (its schema has no unit).
func TestParseLineUnitAndDetails(t *testing.T) {
	in := goldenInvoiceDetails()
	p, err := ParseInvoice(readGolden(t, "invoice_01_details.golden.xml"))
	require.NoError(t, err)
	l := p.Invoice.Lines[0]
	assert.Equal(t, "AUX-01", l.AuxCode)
	assert.Equal(t, "KG", l.Unit)
	assert.Equal(t, []AdditionalField{{Name: "Marca", Value: "Genérica"}, {Name: "Lote", Value: "L-2026-11"}}, l.Details)
	assert.Equal(t, "", p.Invoice.Lines[1].Unit)
	assert.Nil(t, p.Invoice.Lines[1].Details)
	want := in
	want.Header.IssueDate = ecDate(2026, 11, 18)
	assert.JSONEq(t, asJSON(t, want), asJSON(t, p.Invoice))
	again, err := InvoiceXML(p.Invoice)
	require.NoError(t, err)
	assert.Equal(t, string(readGolden(t, "invoice_01_details.golden.xml")), string(again.XML), "re-issue is byte-identical")

	ps := goldenSettlement()
	ps.Header.IssueDate = ecDate(2026, 11, 20)
	ps.Lines[0].Unit, ps.Lines[0].Details = "KG", in.Lines[0].Details
	b, err := PurchaseSettlementXML(ps)
	require.NoError(t, err)
	gotPS, err := ParsePurchaseSettlement(b.XML)
	require.NoError(t, err)
	assert.Equal(t, "KG", gotPS.PurchaseSettlement.Lines[0].Unit)
	assert.Equal(t, in.Lines[0].Details, gotPS.PurchaseSettlement.Lines[0].Details)
	again2, err := PurchaseSettlementXML(gotPS.PurchaseSettlement)
	require.NoError(t, err)
	assert.Equal(t, string(b.XML), string(again2.XML))

	cn := goldenCreditNote()
	cn.Lines[1].Details = in.Lines[0].Details
	cb, err := CreditNoteXML(cn)
	require.NoError(t, err)
	gotCN, err := ParseCreditNote(cb.XML)
	require.NoError(t, err)
	assert.Equal(t, in.Lines[0].Details, gotCN.CreditNote.Lines[1].Details)
	assert.Nil(t, gotCN.CreditNote.Lines[0].Details)
	assert.Equal(t, "", gotCN.CreditNote.Lines[1].Unit)
	again3, err := CreditNoteXML(gotCN.CreditNote)
	require.NoError(t, err)
	assert.Equal(t, string(cb.XML), string(again3.XML))
}

func TestPrintedExactVATSkipsWhatValidateWouldRefuse(t *testing.T) {
	vat := func(code VATCode, base, amount string) Totals {
		return Totals{VAT: []VATTotal{{Code: code, Base: dec(base), Amount: dec(amount)}}}
	}
	// A base of zero cannot carry an exact VAT: Validate refuses it.
	assert.Nil(t, printedExactVAT(vat(VAT15, "0.00", "0.00"), vat(VAT15, "0.00", "0.01")))
	// A code at 0 % never gets one, whatever was printed.
	for _, code := range []VATCode{VAT0, VATNotSubject, VATExempt} {
		assert.Nil(t, printedExactVAT(vat(code, "10.00", "0.00"), vat(code, "10.00", "0.01")), string(code))
	}
	// The plain case still fills it.
	assert.Equal(t, []VATAmount{{Code: VAT15, Amount: dec("1.51")}},
		printedExactVAT(vat(VAT15, "10.00", "1.50"), vat(VAT15, "10.00", "1.51")))
}

// The export invoice reads back field by field and re-issues the same bytes.
func TestParseExportInvoiceRoundTrip(t *testing.T) {
	in := goldenInvoiceExport()
	p, err := ParseInvoice(readGolden(t, "invoice_01_export.golden.xml"))
	require.NoError(t, err)
	require.NotNil(t, p.Invoice.Export)
	e, want := *p.Invoice.Export, *in.Export
	assert.Equal(t, want.Incoterm, e.Incoterm)
	assert.Equal(t, want.TotalIncoterm, e.TotalIncoterm)
	assert.Equal(t, want.IncotermPlace, e.IncotermPlace)
	assert.Equal(t, want.LoadingPort, e.LoadingPort)
	assert.Equal(t, want.DestinationPort, e.DestinationPort)
	assert.Equal(t, "593", e.OriginCountry)
	assert.Equal(t, "110", e.DestinationCountry)
	assert.Equal(t, "110", e.AcquisitionCountry)
	assertDec(t, "100.00", e.Freight, "freight")
	assertDec(t, "20.00", e.Insurance, "insurance")
	assertDec(t, "0.00", e.Customs, "customs")
	assertDec(t, "5.00", e.OtherTransport, "other transport")
	assert.Equal(t, "", p.Invoice.DeliveryGuideNumber)
	assert.Equal(t, IDForeign, p.Invoice.Buyer.IDType)
	assert.Equal(t, "EXT12345", p.Invoice.Buyer.ID)
	assert.Equal(t, "IMPORTADORA DE PRUEBA LLC", p.Invoice.Buyer.Name)
	require.Len(t, p.Invoice.Lines, 1)
	assert.Equal(t, "KG", p.Invoice.Lines[0].Unit)
	assert.Equal(t, "Cacao en grano", p.Invoice.Lines[0].Description)
	assertDec(t, "1250.00", p.Totals.Subtotal, "subtotal")
	assertDec(t, "125.00", p.Totals.ExportCharges, "charges")
	assertDec(t, "1375.00", p.Totals.Total, "total")
	require.Len(t, p.Invoice.Payments, 1)
	assertDec(t, "1375.00", p.Invoice.Payments[0].Amount, "payment")
	assertSameTotals(t, in.Totals(), p.Totals)
	assert.NoError(t, p.Invoice.Validate())
	assertDec(t, "1375.00", p.Invoice.Totals().Total, "recomputed total")
	again, err := InvoiceXML(p.Invoice)
	require.NoError(t, err)
	assert.Equal(t, string(readGolden(t, "invoice_01_export.golden.xml")), string(again.XML), "re-issuing gives the same bytes")
}

// Without comercioExterior there is no Export, and the delivery guide is read.
func TestParseDeliveryGuideAndLocalInvoice(t *testing.T) {
	p, err := ParseInvoice(readGolden(t, "invoice_01.golden.xml"))
	require.NoError(t, err)
	assert.Nil(t, p.Invoice.Export)
	assert.Equal(t, "", p.Invoice.DeliveryGuideNumber)
	assertDec(t, "0", p.Totals.ExportCharges, "no charges")

	in := goldenInvoice()
	in.DeliveryGuideNumber = "001-001-000000009"
	b, err := InvoiceXML(in)
	require.NoError(t, err)
	p, err = ParseInvoice(b.XML)
	require.NoError(t, err)
	assert.Equal(t, "001-001-000000009", p.Invoice.DeliveryGuideNumber)
	assert.Nil(t, p.Invoice.Export)
	again, err := InvoiceXML(p.Invoice)
	require.NoError(t, err)
	assert.Equal(t, string(b.XML), string(again.XML))
}

// An export with the optional countries and the charges absent reads with
// empty countries and zero charges, and re-issues them as 0.00.
func TestParseExportWithoutOptionalElements(t *testing.T) {
	doc := string(readGolden(t, "invoice_01_export.golden.xml"))
	for _, tag := range []string{"paisDestino", "paisAdquisicion", "fleteInternacional", "seguroInternacional", "gastosAduaneros", "gastosTransporteOtros"} {
		doc = regexp.MustCompile(`<`+tag+`>[^<]*</`+tag+`>`).ReplaceAllString(doc, "")
	}
	doc = strings.Replace(doc, "<importeTotal>1375.00</importeTotal>", "<importeTotal>1250.00</importeTotal>", 1)
	p, err := ParseInvoice([]byte(doc))
	require.NoError(t, err)
	require.NotNil(t, p.Invoice.Export)
	assert.Equal(t, "", p.Invoice.Export.DestinationCountry)
	assert.Equal(t, "", p.Invoice.Export.AcquisitionCountry)
	assertDec(t, "0", p.Invoice.Export.Freight, "freight")
	assertDec(t, "0", p.Totals.ExportCharges, "charges")
	assertDec(t, "1250.00", p.Totals.Total, "total")
}

// assertSameReimbursements compares the vouchers field by field: the amounts
// with Equal and the dates by calendar day.
func assertSameReimbursements(t *testing.T, want, got []Reimbursement) {
	t.Helper()
	require.Len(t, got, len(want))
	for i, w := range want {
		g := got[i]
		assert.Equal(t, w.SupplierIDType, g.SupplierIDType, "voucher %d id type", i)
		assert.Equal(t, w.SupplierID, g.SupplierID, "voucher %d id", i)
		assert.Equal(t, w.SupplierKind, g.SupplierKind, "voucher %d kind", i)
		assert.Equal(t, w.Country, g.Country, "voucher %d country", i)
		assert.Equal(t, w.DocType, g.DocType, "voucher %d doc type", i)
		assert.Equal(t, w.Number, g.Number, "voucher %d number", i)
		wy, wm, wd := w.IssueDate.Date()
		gy, gm, gd := g.IssueDate.Date()
		assert.Equal(t, []int{wy, int(wm), wd}, []int{gy, int(gm), gd}, "voucher %d date", i)
		assert.Equal(t, w.Authorization, g.Authorization, "voucher %d authorization", i)
		require.Len(t, g.Taxes, len(w.Taxes), "voucher %d taxes", i)
		for k, wt := range w.Taxes {
			gt := g.Taxes[k]
			assert.Equal(t, wt.Kind, gt.Kind, "voucher %d tax %d kind", i, k)
			assert.Equal(t, wt.Code, gt.Code, "voucher %d tax %d code", i, k)
			assert.True(t, wt.Rate.Equal(gt.Rate), "voucher %d tax %d rate %s", i, k, gt.Rate)
			assert.True(t, wt.Base.Equal(gt.Base), "voucher %d tax %d base %s", i, k, gt.Base)
			assert.True(t, wt.Amount.Equal(gt.Amount), "voucher %d tax %d amount %s", i, k, gt.Amount)
		}
	}
}

// The reimbursement invoice reads back field by field and re-issues the same
// bytes; so does one with two vouchers, a country and an ICE.
func TestParseInvoiceReimbursementRoundTrip(t *testing.T) {
	in := goldenInvoiceReimbursement()
	p, err := ParseInvoice(readGolden(t, "invoice_01_reimbursement.golden.xml"))
	require.NoError(t, err)
	require.Len(t, p.Invoice.Reimbursements, 1)
	r := p.Invoice.Reimbursements[0]
	assert.Equal(t, "001-002-000000045", r.Number)
	assert.Equal(t, IDRUC, r.SupplierIDType)
	assert.Equal(t, "1790000000001", r.SupplierID)
	assert.Equal(t, SupplierCompany, r.SupplierKind)
	assert.Equal(t, "593", r.Country)
	assert.Equal(t, DocInvoice, r.DocType)
	assert.Equal(t, "1111111111", r.Authorization)
	require.Len(t, r.Taxes, 1)
	assert.Equal(t, Tax{Kind: TaxVAT, Code: "4", Base: r.Taxes[0].Base, Amount: r.Taxes[0].Amount}, r.Taxes[0])
	assertDec(t, "100.00", r.Taxes[0].Base, "base")
	assertDec(t, "15.00", r.Taxes[0].Amount, "tax")
	assertSameReimbursements(t, in.Reimbursements, p.Invoice.Reimbursements)
	assertSameTotals(t, in.Totals(), p.Totals)
	assert.NoError(t, p.Invoice.Validate())
	again, err := InvoiceXML(p.Invoice)
	require.NoError(t, err)
	assert.Equal(t, string(readGolden(t, "invoice_01_reimbursement.golden.xml")), string(again.XML), "re-issuing gives the same bytes")

	in.Reimbursements = []Reimbursement{validReimbursement(), secondReimbursement()}
	in.Reimbursements[1].Country = "593"
	built, err := InvoiceXML(in)
	require.NoError(t, err)
	p, err = ParseInvoice(built.XML)
	require.NoError(t, err)
	assertSameReimbursements(t, in.Reimbursements, p.Invoice.Reimbursements)
	assert.Equal(t, "593", p.Invoice.Reimbursements[1].Country)
	assert.Equal(t, "002-003-000000007", p.Invoice.Reimbursements[1].Number)
	again, err = InvoiceXML(p.Invoice)
	require.NoError(t, err)
	assert.Equal(t, string(built.XML), string(again.XML))
}

// Without the block there are no vouchers.
func TestParseInvoiceWithoutReimbursements(t *testing.T) {
	p, err := ParseInvoice(readGolden(t, "invoice_01.golden.xml"))
	require.NoError(t, err)
	assert.Empty(t, p.Invoice.Reimbursements)
}

// What the reader cannot reproduce is an error, never a silent drop: the
// compensations, a printed total that is not the sum of the vouchers, totals
// without vouchers, a code that is not 41, a rate that is not the code's, a
// tax other than IVA, ICE and IRBPNR, and an unreadable date or amount.
func TestParseReimbursementRefuses(t *testing.T) {
	golden := string(readGolden(t, "invoice_01_reimbursement.golden.xml"))
	const prefix = "no se pudo leer la factura: "
	block := golden[strings.Index(golden, "<reembolsos>") : strings.Index(golden, "</reembolsos>")+len("</reembolsos>")]
	cases := map[string]struct{ old, new, want string }{
		"total of bases":   {"<totalBaseImponibleReembolso>100.00<", "<totalBaseImponibleReembolso>100.01<", `totalBaseImponibleReembolso impreso 100.01 no es la suma de los comprobantes (100.00)`},
		"total of taxes":   {"<totalImpuestoReembolso>15.00<", "<totalImpuestoReembolso>14.00<", `totalImpuestoReembolso impreso 14.00 no es la suma de los comprobantes (15.00)`},
		"total of both":    {"<totalComprobantesReembolso>115.00<", "<totalComprobantesReembolso>116.00<", `totalComprobantesReembolso impreso 116.00 no es la suma de los comprobantes (115.00)`},
		"document code":    {"<codDocReembolso>41<", "<codDocReembolso>01<", `el codDocReembolso del documento debe ser 41, no "01"`},
		"totals only":      {block, "", "el documento imprime totales de reembolso pero no trae comprobantes"},
		"rate of the code": {"<codigoPorcentaje>4</codigoPorcentaje><tarifa>15</tarifa><baseImponibleReembolso>", "<codigoPorcentaje>4</codigoPorcentaje><tarifa>12</tarifa><baseImponibleReembolso>", `la tarifa de IVA de un comprobante de reembolso no es la de su código: "12"`},
		"unknown VAT code": {"<codigoPorcentaje>4</codigoPorcentaje><tarifa>15</tarifa><baseImponibleReembolso>", "<codigoPorcentaje>99</codigoPorcentaje><tarifa>15</tarifa><baseImponibleReembolso>", `un comprobante de reembolso tiene un impuesto que esta versión no lee: "2/99"`},
		"other tax":        {"<codigo>2</codigo><codigoPorcentaje>4</codigoPorcentaje><tarifa>15</tarifa><baseImponibleReembolso>", "<codigo>4</codigo><codigoPorcentaje>4</codigoPorcentaje><tarifa>15</tarifa><baseImponibleReembolso>", `un comprobante de reembolso tiene un impuesto que esta versión no lee: "4/4"`},
		"voucher date":     {"<fechaEmisionDocReembolso>10/11/2026<", "<fechaEmisionDocReembolso>31/02/2026<", `la fecha no es válida: "31/02/2026"`},
		"voucher amount":   {"<impuestoReembolso>15.00<", "<impuestoReembolso>abc<", `el valor no es un número: "abc"`},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			x := strings.Replace(golden, c.old, c.new, 1)
			require.NotEqual(t, golden, x)
			p, err := ParseInvoice([]byte(x))
			assert.Nil(t, p)
			require.EqualError(t, err, prefix+c.want)
		})
	}
}

// The totals the document does not print are not an error: they are derived
// from the vouchers when it is issued again.
func TestParseReimbursementTotalsAbsent(t *testing.T) {
	x := string(readGolden(t, "invoice_01_reimbursement.golden.xml"))
	for _, tag := range []string{"codDocReembolso>41", "totalComprobantesReembolso>115.00", "totalBaseImponibleReembolso>100.00", "totalImpuestoReembolso>15.00"} {
		name := tag[:strings.Index(tag, ">")]
		x = strings.Replace(x, "<"+tag+"</"+name+">", "", 1)
	}
	require.NotContains(t, x, "<totalComprobantesReembolso>")
	require.NotContains(t, x, "<codDocReembolso>41")
	p, err := ParseInvoice([]byte(x))
	require.NoError(t, err)
	assertSameReimbursements(t, goldenInvoiceReimbursement().Reimbursements, p.Invoice.Reimbursements)
	again, err := InvoiceXML(p.Invoice)
	require.NoError(t, err)
	assert.Equal(t, string(readGolden(t, "invoice_01_reimbursement.golden.xml")), string(again.XML))
}

// An ICE of a voucher reads its whole rate as printed.
func TestParseReimbursementICERate(t *testing.T) {
	in := goldenInvoiceReimbursement()
	in.Reimbursements = []Reimbursement{secondReimbursement()}
	in.Reimbursements[0].Taxes[1].Rate = dec("10")
	built, err := InvoiceXML(in)
	require.NoError(t, err)
	assert.Contains(t, string(built.XML), "<codigoPorcentaje>3011</codigoPorcentaje><tarifa>10</tarifa>")
	p, err := ParseInvoice(built.XML)
	require.NoError(t, err)
	assertSameReimbursements(t, in.Reimbursements, p.Invoice.Reimbursements)
}

// The ISD withholding (codigo 6) is read: its line keeps the table 20 code, the
// base, the percentage and the value. Validate refuses the read document with
// the one error of the ISD line and nothing else, so it cannot be re-issued;
// WithholdingXML never prints a 6.
func TestParseWithholdingISD(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "read", "retencion_200_isd.xml"))
	require.NoError(t, err)
	p, err := ParseWithholding(data)
	require.NoError(t, err)
	require.Len(t, p.Withholding.Supports, 1)
	require.Len(t, p.Withholding.Supports[0].Lines, 1)
	l := p.Withholding.Supports[0].Lines[0]
	assert.Equal(t, WithholdingISD, l.Tax)
	assert.Equal(t, "4580", l.Code)
	assertDec(t, "1000.00", l.Base, "base")
	assertDec(t, "5", l.Percentage, "percentage")
	assertDec(t, "50.00", l.Amount, "amount")

	err = p.Withholding.Validate()
	var ve ValidationErrors
	require.ErrorAs(t, err, &ve)
	require.Len(t, ve, 1)
	assert.Equal(t, "supports[0].lines[0].tax", ve[0].Field)
	assert.Equal(t, "withholding_isd_unsupported", ve[0].Code)

	built, err := WithholdingXML(p.Withholding)
	assert.Error(t, err)
	assert.Empty(t, built.XML)
}

func TestParseWithholdingISDValidatesAgainstXSD(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "read", "retencion_200_isd.xml"))
	require.NoError(t, err)
	validateXSD(t, withholdingXSD, data)
}

// A version 1.0.0 certificate with an ISD line (codigo 6) reads it too.
func TestParseWithholdingISDVersion100(t *testing.T) {
	doc := string(readFile(t, "read", "retencion_100_dos_sustentos.xml"))
	old := "<codigo>1</codigo>\n      <codigoRetencion>303</codigoRetencion>"
	require.Contains(t, doc, old)
	p, err := ParseWithholding([]byte(strings.Replace(doc, old, "<codigo>6</codigo>\n      <codigoRetencion>4580</codigoRetencion>", 1)))
	require.NoError(t, err)
	var isd []WithholdingLine
	for _, s := range p.Withholding.Supports {
		for _, l := range s.Lines {
			if l.Tax == WithholdingISD {
				isd = append(isd, l)
			}
		}
	}
	require.Len(t, isd, 1)
	assert.Equal(t, "4580", isd[0].Code)
}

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

// authorizedDebitNote is the authorization of the debit note golden:
// authorized at 15:00 UTC, 10:00 in Ecuador.
func authorizedDebitNote(t *testing.T) Authorization {
	t.Helper()
	return Authorization{Status: StatusAuthorized, AccessKey: debitNoteKey, Number: debitNoteKey,
		Date:        time.Date(2026, 11, 20, 15, 0, 0, 0, time.UTC),
		Environment: EnvironmentTest, XML: readGolden(t, "debit_note_05.golden.xml")}
}

// Regenerate with: go test -run TestDebitNoteAuthorizedSample -update
func TestDebitNoteAuthorizedSample(t *testing.T) {
	got, err := AuthorizedXML(authorizedDebitNote(t))
	require.NoError(t, err)
	path := filepath.Join("testdata", "authorized", "debit_note_05.xml")
	if *update {
		require.NoError(t, os.WriteFile(path, got, 0o644))
	}
	want, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, string(want), string(got))
}

func readDebitSample(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "authorized", "debit_note_05.xml"))
	require.NoError(t, err)
	return b
}

// singleCodeDebitNote has two reasons at 15 %: 10.00 + 5.00 plus 2.25 of VAT.
func singleCodeDebitNote() DebitNote {
	n := goldenDebitNote()
	n.Header.AccessKey = ""
	n.Issuer.SpecialTaxpayerNumber = "5368"
	n.Reasons = []DebitReason{
		{Reason: "Intereses por mora", Amount: dec("10.00")},
		{Reason: "Gastos de cobranza", Amount: dec("5.00")},
	}
	n.VAT = []VATBase{{Code: VAT15, Base: dec("15.00")}}
	n.Payments = []Payment{{Method: "20", Amount: dec("17.25"), TermDays: 30}}
	n.Additional = []AdditionalField{{Name: "Correo", Value: "cliente@ejemplo.com"}}
	return n
}

func TestParseDebitNoteRoundTrip(t *testing.T) {
	want := singleCodeDebitNote()
	built, err := DebitNoteXML(want)
	require.NoError(t, err)
	p, err := ParseDebitNote(built.XML)
	require.NoError(t, err)
	got := p.DebitNote

	assert.Equal(t, want.Header.Environment, got.Header.Environment)
	assert.Equal(t, want.Header.Establishment, got.Header.Establishment)
	assert.Equal(t, want.Header.EmissionPoint, got.Header.EmissionPoint)
	assert.Equal(t, want.Header.Sequential, got.Header.Sequential)
	assert.Equal(t, built.AccessKey, got.Header.AccessKey)
	assert.True(t, time.Date(2026, 11, 20, 0, 0, 0, 0, ecuadorTime).Equal(got.Header.IssueDate), got.Header.IssueDate)
	assert.Equal(t, want.Issuer, got.Issuer)
	assert.Equal(t, want.Buyer, got.Buyer)
	assert.Equal(t, want.ModifiedNumber, got.ModifiedNumber)
	assert.True(t, time.Date(2026, 11, 18, 0, 0, 0, 0, ecuadorTime).Equal(got.ModifiedDate), got.ModifiedDate)
	require.Len(t, got.Reasons, 2)
	for i, r := range want.Reasons {
		assert.Equal(t, r.Reason, got.Reasons[i].Reason)
		assert.True(t, r.Amount.Equal(got.Reasons[i].Amount), "amount %d: %s", i, got.Reasons[i].Amount)
	}
	require.Len(t, got.VAT, 1)
	assert.Equal(t, VAT15, got.VAT[0].Code)
	assert.True(t, dec("15.00").Equal(got.VAT[0].Base), got.VAT[0].Base)
	require.Len(t, got.Payments, 1)
	assert.Equal(t, want.Payments[0].Method, got.Payments[0].Method)
	assert.True(t, want.Payments[0].Amount.Equal(got.Payments[0].Amount))
	assert.Equal(t, 30, got.Payments[0].TermDays)
	assert.Equal(t, want.Additional, got.Additional)

	assertDec(t, "15.00", p.Totals.Subtotal)
	assertDec(t, "2.25", p.Totals.IVA)
	assertDec(t, "17.25", p.Totals.Total)
	assert.Empty(t, p.Totals.Lines)
	assert.Nil(t, p.Authorization)
	assert.NoError(t, got.Validate())
}

func TestParseDebitNoteGoldenTwoCodes(t *testing.T) {
	p, err := ParseDebitNote(readGolden(t, "debit_note_05.golden.xml"))
	require.NoError(t, err)
	assert.Nil(t, p.Authorization)
	assertDec(t, "15.00", p.Totals.Subtotal)
	assertDec(t, "1.50", p.Totals.IVA)
	assertDec(t, "16.50", p.Totals.Total)
	assert.Empty(t, p.Totals.Lines)
	require.Len(t, p.Totals.VAT, 2)
	assert.Equal(t, VAT0, p.Totals.VAT[0].Code)
	assertDec(t, "5.00", p.Totals.VAT[0].Base)
	assertDec(t, "0.00", p.Totals.VAT[0].Amount)
	assert.Equal(t, VAT15, p.Totals.VAT[1].Code)
	assertDec(t, "10.00", p.Totals.VAT[1].Base)
	assertDec(t, "1.50", p.Totals.VAT[1].Amount)
	require.Len(t, p.DebitNote.Reasons, 2)
	assert.Equal(t, "Intereses por mora", p.DebitNote.Reasons[0].Reason)
	assertDec(t, "10.00", p.DebitNote.Reasons[0].Amount)
	assert.Equal(t, "Gastos de cobranza", p.DebitNote.Reasons[1].Reason)
	assertDec(t, "5.00", p.DebitNote.Reasons[1].Amount)
	require.Len(t, p.DebitNote.VAT, 2)
	assert.Equal(t, VAT0, p.DebitNote.VAT[0].Code)
	assertDec(t, "5.00", p.DebitNote.VAT[0].Base)
	assert.Equal(t, VAT15, p.DebitNote.VAT[1].Code)
	assertDec(t, "10.00", p.DebitNote.VAT[1].Base)
	assert.Equal(t, "001-001-000000007", p.DebitNote.ModifiedNumber)
}

func TestParseDebitNoteEnvelope(t *testing.T) {
	p, err := ParseDebitNote(readDebitSample(t))
	require.NoError(t, err)
	require.NotNil(t, p.Authorization)
	assert.Equal(t, debitNoteKey, p.Authorization.Number)
	assert.True(t, time.Date(2026, 11, 20, 15, 0, 0, 0, time.UTC).Equal(p.Authorization.Date))
	assertDec(t, "16.50", p.Totals.Total)
}

func TestParseDebitNoteReadsPrintedTotals(t *testing.T) {
	x := strings.Replace(string(readGolden(t, "debit_note_05.golden.xml")), "<valorTotal>16.50</valorTotal>", "<valorTotal>99.99</valorTotal>", 1)
	p, err := ParseDebitNote([]byte(x))
	require.NoError(t, err)
	assertDec(t, "99.99", p.Totals.Total)
}

func TestParseDebitNoteReadsIce(t *testing.T) {
	ice := `<impuesto><codigo>3</codigo><codigoPorcentaje>3023</codigoPorcentaje><tarifa>0.00</tarifa><baseImponible>2.00</baseImponible><valor>0.50</valor></impuesto>`
	x := strings.Replace(string(readGolden(t, "debit_note_05.golden.xml")), "</impuestos>", ice+"</impuestos>", 1)
	p, err := ParseDebitNote([]byte(x))
	require.NoError(t, err)
	require.Len(t, p.Totals.OtherTaxes, 1)
	assert.Equal(t, TaxICE, p.Totals.OtherTaxes[0].Kind)
	assert.Equal(t, "3023", p.Totals.OtherTaxes[0].Code)
	assertDec(t, "2.00", p.Totals.OtherTaxes[0].Base)
	assertDec(t, "0.50", p.Totals.OtherTaxes[0].Amount)
	assertDec(t, "1.50", p.Totals.IVA)
}

func TestParseDebitNoteErrors(t *testing.T) {
	const prefix = "no se pudo leer la nota de débito: "
	golden := string(readGolden(t, "debit_note_05.golden.xml"))
	invoice, err := os.ReadFile(filepath.Join("testdata", "golden", "invoice_01.golden.xml"))
	require.NoError(t, err)
	tests := []struct {
		name string
		xml  string
		want string
	}{
		{"an invoice", string(invoice), prefix + "el XML no es una nota de débito (05)"},
		{"not XML", "no es xml", prefix + "el XML está mal formado"},
		{"modified code 04", strings.Replace(golden, "<codDocModificado>01</codDocModificado>", "<codDocModificado>04</codDocModificado>", 1), prefix + "la nota de débito no modifica una factura (01)"},
		{"no infoNotaDebito", strings.Replace(strings.Replace(golden, "<infoNotaDebito>", "<otro>", 1), "</infoNotaDebito>", "</otro>", 1), prefix + "falta infoNotaDebito"},
		{"bad reason amount", strings.Replace(golden, "<valor>10.00</valor></motivo>", "<valor>diez</valor></motivo>", 1), prefix + `el valor no es un número: "diez"`},
		{"bad date", strings.Replace(golden, "<fechaEmision>20/11/2026</fechaEmision>", "<fechaEmision>2026-11-20</fechaEmision>", 1), prefix + `la fecha no es válida: "2026-11-20"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := ParseDebitNote([]byte(tt.xml))
			require.Error(t, err)
			assert.Nil(t, p)
			assert.True(t, strings.HasPrefix(err.Error(), tt.want), err.Error())
		})
	}
}

// The point of the VAT breakdown: a note read with several VAT codes is a
// complete DebitNote, valid and re-issued to the same bytes.
func TestParseDebitNoteTwoRatesRoundTripAndReissue(t *testing.T) {
	want := goldenDebitNoteTwoRates()
	golden := readGolden(t, "debit_note_05_two_rates.golden.xml")
	p, err := ParseDebitNote(golden)
	require.NoError(t, err)
	got := p.DebitNote

	assert.Equal(t, want.Header.Sequential, got.Header.Sequential)
	assert.Equal(t, debitNoteKey, got.Header.AccessKey)
	assert.Equal(t, want.Issuer, got.Issuer)
	assert.Equal(t, want.Buyer, got.Buyer)
	assert.Equal(t, want.ModifiedNumber, got.ModifiedNumber)
	require.Len(t, got.Reasons, 2)
	assert.Equal(t, "Interés por mora", got.Reasons[0].Reason)
	assertDec(t, "50.00", got.Reasons[0].Amount)
	assert.Equal(t, "Gastos de cobranza", got.Reasons[1].Reason)
	assertDec(t, "20.00", got.Reasons[1].Amount)
	require.Len(t, got.VAT, 2)
	assert.Equal(t, VAT0, got.VAT[0].Code, "table order: code 0 first")
	assertDec(t, "20.00", got.VAT[0].Base)
	assert.Equal(t, VAT15, got.VAT[1].Code)
	assertDec(t, "50.00", got.VAT[1].Base)
	require.Len(t, got.Payments, 1)
	assertDec(t, "77.50", got.Payments[0].Amount)
	assertDec(t, "70.00", p.Totals.Subtotal)
	assertDec(t, "7.50", p.Totals.IVA)
	assertDec(t, "77.50", p.Totals.Total)

	require.NoError(t, got.Validate())
	again, err := DebitNoteXML(got)
	require.NoError(t, err)
	assert.Equal(t, string(golden), string(again.XML))
}

// The note of part one, read and re-issued, keeps its bytes too.
func TestParseDebitNoteGoldenReissue(t *testing.T) {
	golden := readGolden(t, "debit_note_05.golden.xml")
	p, err := ParseDebitNote(golden)
	require.NoError(t, err)
	again, err := DebitNoteXML(p.DebitNote)
	require.NoError(t, err)
	assert.Equal(t, string(golden), string(again.XML))
}

// The note with ICE and IRBPNR read back field by field, valid, and re-issued
// to the same bytes.
func TestParseDebitNoteICERoundTripAndReissue(t *testing.T) {
	for name, tc := range map[string]struct {
		want   DebitNote
		file   string
		total  string
		nTaxes int
	}{
		"ICE":        {goldenDebitNoteICE(), "debit_note_05_ice.golden.xml", "126.50", 1},
		"ICE+IRBPNR": {goldenDebitNoteICEIRBPNR(), "", "126.70", 2},
	} {
		t.Run(name, func(t *testing.T) {
			var golden []byte
			if tc.file != "" {
				golden = readGolden(t, tc.file)
			} else { // no golden file: the bytes the library itself writes
				built, err := DebitNoteXML(tc.want)
				require.NoError(t, err)
				golden = built.XML
			}
			p, err := ParseDebitNote(golden)
			require.NoError(t, err)
			got := p.DebitNote
			require.Len(t, got.OtherTaxes, tc.nTaxes)
			for i, w := range tc.want.OtherTaxes {
				assert.Equal(t, w.Kind, got.OtherTaxes[i].Kind)
				assert.Equal(t, w.Code, got.OtherTaxes[i].Code)
				assert.True(t, w.Rate.Equal(got.OtherTaxes[i].Rate), "rate %s", got.OtherTaxes[i].Rate)
				assert.True(t, w.Base.Equal(got.OtherTaxes[i].Base))
				assert.True(t, w.Amount.Equal(got.OtherTaxes[i].Amount))
			}
			require.Len(t, got.Reasons, 1)
			assert.Equal(t, "Ajuste de precio", got.Reasons[0].Reason)
			assertDec(t, "100.00", got.Reasons[0].Amount)
			require.Len(t, got.VAT, 1)
			assert.Equal(t, VAT15, got.VAT[0].Code)
			assertDec(t, "110.00", got.VAT[0].Base)
			assertDec(t, tc.total, got.Payments[0].Amount)
			assertDec(t, tc.total, p.Totals.Total)
			require.Len(t, p.Totals.OtherTaxes, tc.nTaxes)
			require.NoError(t, got.Validate())
			again, err := DebitNoteXML(got)
			require.NoError(t, err)
			assert.Equal(t, string(golden), string(again.XML))
		})
	}
}

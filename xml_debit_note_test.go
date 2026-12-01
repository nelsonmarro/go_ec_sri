package sri

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// debitNoteKey is the hand-built access key of goldenDebitNote: date
// 20112026, type 05, RUC 1790000002001, environment 1, series 001001,
// sequential 000000009, numeric code 12345678, emission 1 and its check digit.
const debitNoteKey = "2011202605179000000200110010010000000091234567811"

// goldenDebitNote charges 10.00 of late-payment interest at 15 % and 5.00 of
// collection costs at 0 % over invoice 001-001-000000007: total 16.50.
func goldenDebitNote() DebitNote {
	inv := goldenInvoice()
	return DebitNote{
		Header: Header{Environment: EnvironmentTest, Establishment: "001", EmissionPoint: "001", Sequential: "000000009",
			IssueDate: time.Date(2026, 11, 20, 9, 0, 0, 0, ecuadorTime), AccessKey: debitNoteKey},
		Issuer:         inv.Issuer,
		Buyer:          inv.Buyer,
		ModifiedNumber: "001-001-000000007",
		ModifiedDate:   time.Date(2026, 11, 18, 0, 0, 0, 0, ecuadorTime),
		Reasons: []DebitReason{
			{Reason: "Intereses por mora", Amount: dec("10.00"), VAT: VAT15},
			{Reason: "Gastos de cobranza", Amount: dec("5.00"), VAT: VAT0},
		},
		Payments: []Payment{{Method: "20", Amount: dec("16.50")}},
	}
}

func TestDebitNoteXMLGolden(t *testing.T) {
	got, err := DebitNoteXML(goldenDebitNote())
	require.NoError(t, err)
	assert.Equal(t, string(readGolden(t, "debit_note_05.golden.xml")), string(got.XML))
	assert.Equal(t, debitNoteKey, got.AccessKey)
	validateXSD(t, debitNoteXSD, got.XML)
}

// The literal fragments of the golden: the amounts are the ones worked out by
// hand (15.00 base, 1.50 of VAT on 10.00, 16.50 in total).
func TestDebitNoteXMLAmounts(t *testing.T) {
	got, err := DebitNoteXML(goldenDebitNote())
	require.NoError(t, err)
	x := string(got.XML)
	for _, want := range []string{
		`<notaDebito id="comprobante" version="1.0.0">`,
		`<codDoc>05</codDoc>`,
		`<codDocModificado>01</codDocModificado>`,
		`<numDocModificado>001-001-000000007</numDocModificado>`,
		`<fechaEmisionDocSustento>18/11/2026</fechaEmisionDocSustento>`,
		`<totalSinImpuestos>15.00</totalSinImpuestos>`,
		`<impuestos><impuesto><codigo>2</codigo><codigoPorcentaje>0</codigoPorcentaje><tarifa>0</tarifa><baseImponible>5.00</baseImponible><valor>0.00</valor></impuesto>` +
			`<impuesto><codigo>2</codigo><codigoPorcentaje>4</codigoPorcentaje><tarifa>15</tarifa><baseImponible>10.00</baseImponible><valor>1.50</valor></impuesto></impuestos>`,
		`<valorTotal>16.50</valorTotal>`,
		`<motivos><motivo><razon>Intereses por mora</razon><valor>10.00</valor></motivo><motivo><razon>Gastos de cobranza</razon><valor>5.00</valor></motivo></motivos>`,
	} {
		assert.Contains(t, x, want)
	}
	assert.Equal(t, 2, strings.Count(x, "<impuesto>"), "one impuesto per VAT code, not per reason")
}

func TestDebitNoteXMLValidatesAgainstXSD(t *testing.T) {
	cases := map[string]func(*DebitNote){
		"one reason at 15 %": func(n *DebitNote) {
			n.Reasons = n.Reasons[:1]
			n.Payments = []Payment{{Method: "20", Amount: dec("11.50")}}
		},
		"12 % and exempt": func(n *DebitNote) {
			n.Reasons = []DebitReason{{Reason: "Intereses", Amount: dec("10.00"), VAT: VAT12}, {Reason: "Exento", Amount: dec("3.00"), VAT: VATExempt}}
			n.Payments = []Payment{{Method: "20", Amount: dec("14.20")}}
		},
		"cédula buyer":   func(n *DebitNote) { n.Buyer.IDType, n.Buyer.ID = IDCedula, "1700000001" },
		"passport buyer": func(n *DebitNote) { n.Buyer.IDType, n.Buyer.ID = IDPassport, "AB123456" },
		"payment with a term": func(n *DebitNote) {
			n.Payments = []Payment{{Method: "20", Amount: dec("16.50"), TermDays: 30}}
		},
		"fifteen additional fields": func(n *DebitNote) { n.Additional = fifteenFields() },
		"escapes": func(n *DebitNote) {
			n.Buyer.Name = escapingName
			n.Reasons[0].Reason = escapingName
		},
		"generated access key": func(n *DebitNote) { n.Header.AccessKey = "" },
		"special taxpayer and RIMPE": func(n *DebitNote) {
			n.Issuer.SpecialTaxpayerNumber = "5368"
			n.Issuer.Rimpe = RimpeEntrepreneur
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			n := goldenDebitNote()
			mutate(&n)
			got, err := DebitNoteXML(n)
			require.NoError(t, err)
			validateXSD(t, debitNoteXSD, got.XML)
			if n.Header.AccessKey == "" {
				assert.True(t, ValidAccessKey(got.AccessKey), got.AccessKey)
			}
		})
	}
}

func TestDebitNoteXMLRejectsInvalidInput(t *testing.T) {
	n := goldenDebitNote()
	n.Payments = nil
	got, err := DebitNoteXML(n)
	require.Error(t, err)
	assert.Empty(t, got.XML)
	assert.Equal(t, []string{"payments payments_required"}, problems(t, err))
}

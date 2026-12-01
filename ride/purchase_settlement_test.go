package ride

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func renderSettlement(w *bytes.Buffer, x []byte, o Options) error { return PurchaseSettlement(w, x, o) }

func TestPurchaseSettlementRendersPDF(t *testing.T) {
	var out bytes.Buffer
	require.NoError(t, PurchaseSettlement(&out, testdata(t, "authorized", "purchase_settlement_03.xml"), Options{}))
	assert.True(t, bytes.HasPrefix(out.Bytes(), []byte("%PDF")))
	assert.Greater(t, out.Len(), 2000)
}

func TestPurchaseSettlementPrintsTheAuthorizedData(t *testing.T) {
	texts := render1(t, renderSettlement, testdata(t, "authorized", "purchase_settlement_03.xml"))
	for _, want := range []string{
		"LIQUIDACIÓN DE COMPRA", "No. 001-001-000000003",
		"2011202603179000000200110010010000000031234567816", "20/11/2026 10:00:00", "AMBIENTE: PRUEBAS",
		"R.U.C.: 1790000002001", "Razón Social / Nombres y Apellidos: JUAN PÉREZ", "Identificación: 1700000001",
		"Fecha Emisión: 20/11/2026", "Cacao en grano", "Transporte",
		"01 - SIN UTILIZACION DEL SISTEMA FINANCIERO", "148.00",
	} {
		assert.Contains(t, texts, want)
	}
}

// The items table: header, then one row per line (code, description, quantity,
// unit price, discount, total), then the totals in order.
func TestPurchaseSettlementRowsInOrder(t *testing.T) {
	texts := render1(t, renderSettlement, testdata(t, "authorized", "purchase_settlement_03.xml"))
	head, body := itemsRuns(t, texts)
	assert.Equal(t, "Cód. Principal Cantidad Descripción Precio unitario Descuento Precio total", strings.Join(head, " "))
	assert.Equal(t, []string{
		"C-001", "10.00", "Cacao en grano", "12.50", "0.00", "125.00",
		"T-001", "1.00", "Transporte", "20.00", "0.00", "20.00",
	}, body)
	j := slices.Index(texts, "Subtotal 15 %")
	require.GreaterOrEqual(t, j, 0)
	assert.Equal(t, []string{"Subtotal 15 %", "Subtotal 0 %", "Subtotal sin impuestos", "Total descuento", "IVA 15 %", "VALOR TOTAL",
		"20.00", "125.00", "145.00", "0.00", "3.00", "148.00"}, texts[j:j+12])
	assert.NotContains(t, texts, "Propina")
}

// The title box says LIQUIDACIÓN DE COMPRA; the full name comes right after
// the issuer block and before the supplier.
func TestPurchaseSettlementTitleOrder(t *testing.T) {
	texts := render1(t, renderSettlement, testdata(t, "authorized", "purchase_settlement_03.xml"))
	box := slices.Index(texts, "LIQUIDACIÓN DE COMPRA")
	full := slices.Index(texts, "LIQUIDACIÓN DE COMPRA DE BIENES Y PRESTACIÓN DE SERVICIOS")
	supplier := slices.Index(texts, "Razón Social / Nombres y Apellidos: JUAN PÉREZ")
	require.GreaterOrEqual(t, box, 0)
	assert.Less(t, box, full)
	assert.Less(t, full, supplier)
}

func TestPurchaseSettlementPrintsThePrintedTotals(t *testing.T) {
	x := bytes.Replace(testdata(t, "authorized", "purchase_settlement_03.xml"), []byte("<importeTotal>148.00</importeTotal>"), []byte("<importeTotal>777.77</importeTotal>"), 1)
	assert.Contains(t, render1(t, renderSettlement, x), "777.77")
}

func TestPurchaseSettlementNeedsTheEnvelope(t *testing.T) {
	var out bytes.Buffer
	err := PurchaseSettlement(&out, testdata(t, "golden", "purchase_settlement_03.golden.xml"), Options{})
	require.Error(t, err)
	assert.Equal(t, errNotAuthorized, err)
	assert.Zero(t, out.Len())
}

func TestPurchaseSettlementMissingAuthorizationDateIsRefused(t *testing.T) {
	env := bytes.Replace(testdata(t, "authorized", "purchase_settlement_03.xml"), []byte("<fechaAutorizacion>2026-11-20T10:00:00-05:00</fechaAutorizacion>"), nil, 1)
	var out bytes.Buffer
	assert.Equal(t, errNoAuthorizationDate, PurchaseSettlement(&out, env, Options{}))
}

func TestPurchaseSettlementWrongDocumentIsRefused(t *testing.T) {
	var out bytes.Buffer
	err := PurchaseSettlement(&out, testdata(t, "authorized", "invoice_01.xml"), Options{})
	require.EqualError(t, err, "no se pudo leer la liquidación de compra: el XML no es una liquidación de compra (03)")
}

func TestPurchaseSettlementLogoAndWriterErrors(t *testing.T) {
	var out bytes.Buffer
	require.NoError(t, PurchaseSettlement(&out, testdata(t, "authorized", "purchase_settlement_03.xml"), Options{Logo: logoPNG(t)}))
	assert.Error(t, PurchaseSettlement(failingWriter{}, testdata(t, "authorized", "purchase_settlement_03.xml"), Options{}))
	assert.Error(t, PurchaseSettlement(&out, testdata(t, "authorized", "purchase_settlement_03.xml"), Options{Logo: []byte("no es imagen")}))
}

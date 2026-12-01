package ride

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func renderGuide(w *bytes.Buffer, x []byte, o Options) error { return DeliveryGuide(w, x, o) }

func TestDeliveryGuideRendersPDF(t *testing.T) {
	var out bytes.Buffer
	require.NoError(t, DeliveryGuide(&out, testdata(t, "authorized", "delivery_guide_06.xml"), Options{}))
	assert.True(t, bytes.HasPrefix(out.Bytes(), []byte("%PDF")))
	assert.Greater(t, out.Len(), 2000)
}

// guideContent returns the runs drawn after the authorization box: the
// transport block, each recipient and its items.
func guideContent(t *testing.T, texts []string) []string {
	t.Helper()
	for i, s := range texts {
		if strings.HasPrefix(s, "Identificación (Transportista): ") {
			return texts[i:]
		}
	}
	require.Fail(t, "transport block not found", "%v", texts)
	return nil
}

func TestDeliveryGuidePrintsHeaderAndContentInOrder(t *testing.T) {
	texts := render1(t, renderGuide, testdata(t, "authorized", "delivery_guide_06.xml"))
	assert.Contains(t, texts, "GUÍA DE REMISIÓN")
	assert.Contains(t, texts, "No. 001-001-000000004")
	assert.Contains(t, texts, "2011202606179000000200110010010000000041234567810")
	assert.Equal(t, []string{
		"Identificación (Transportista): 1700000001",
		"Razón Social / Nombres y Apellidos: JUAN PÉREZ",
		"Placa: PBA1234",
		"Punto de Partida: Av. Amazonas N1-1",
		"Fecha Inicio Transporte: 20/11/2026",
		"Fecha Fin Transporte: 21/11/2026",
		"Comprobante de Venta: FACTURA 001-001-000000007",
		"Fecha de Emisión: 18/11/2026",
		"Número de Autorización: 1811202601179000000200110010010000000071234567818",
		"Motivo Traslado: Venta",
		"Destino (Punto de llegada): Calle Sucre 123, Quito",
		"Identificación (Destinatario): 1790000000001",
		"Razón Social / Nombres y Apellidos: CLIENTE & HIJOS S.A.",
		"Cód. Establecimiento Destino: 001",
		"Ruta: Quito - Ambato",
		"Cantidad", "Descripción", "Código Principal", "Código Auxiliar",
		"2.00", "Libro", "P-001", "",
		"1.50", "Caja de embalaje", "", "",
	}, guideContent(t, texts))
}

// A 1.0.0 guide with two recipients prints each block with its own items, in
// order; the recipient without a support prints no support lines.
func TestDeliveryGuideTwoRecipientsInOrder(t *testing.T) {
	texts := render1(t, renderGuide, testdata(t, "read", "guia_100.xml"))
	assert.Equal(t, []string{
		"Identificación (Transportista): 1790000000001",
		"Razón Social / Nombres y Apellidos: TRANSPORTES ANDINOS S.A.",
		"Placa: ABC-123",
		"Punto de Partida: Calle Bodega 9, Quito",
		"Fecha Inicio Transporte: 25/02/2025",
		"Fecha Fin Transporte: 27/02/2025",
		"Comprobante de Venta: FACTURA 001-002-000000045",
		"Fecha de Emisión: 24/02/2025",
		"Número de Autorización: 1234567890",
		"Motivo Traslado: Venta",
		"Destino (Punto de llegada): Av. 10 de Agosto 55, Ambato",
		"Identificación (Destinatario): 1700000001",
		"Razón Social / Nombres y Apellidos: MARÍA LÓPEZ",
		"Cantidad", "Descripción", "Código Principal", "Código Auxiliar",
		"3.00", "Silla de oficina", "P-100", "AUX-1",
		"10.50", "Mesa", "", "",
		"Motivo Traslado: Traslado entre bodegas",
		"Destino (Punto de llegada): Calle Larga 1, Cuenca",
		"Identificación (Destinatario): 1790000000001",
		"Razón Social / Nombres y Apellidos: ALMACENES DEL SUR S.A.",
		"Cód. Establecimiento Destino: 002",
		"Ruta: Quito - Cuenca",
		"Cantidad", "Descripción", "Código Principal", "Código Auxiliar",
		"20.00", "Archivador", "P-200", "",
		"Información adicional", "Observación: Frágil", // the fixture carries one additional field
	}, guideContent(t, texts))
}

func TestDeliveryGuideRefusals(t *testing.T) {
	var out bytes.Buffer
	assert.Error(t, DeliveryGuide(&out, testdata(t, "golden", "delivery_guide_06.golden.xml"), Options{}), "a bare receipt")
	assert.Error(t, DeliveryGuide(&out, testdata(t, "authorized", "invoice_01.xml"), Options{}), "an invoice")
	assert.Error(t, DeliveryGuide(&out, []byte("no es xml"), Options{}))
	assert.Error(t, DeliveryGuide(&out, testdata(t, "authorized", "delivery_guide_06.xml"), Options{Logo: []byte("basura")}), "bad logo")
	assert.Zero(t, out.Len())
}

func TestDeliveryGuideWithoutAuthorizationDateIsRefused(t *testing.T) {
	x := bytes.Replace(testdata(t, "authorized", "delivery_guide_06.xml"), []byte("2026-11-20T09:00:00-05:00"), []byte(""), 1)
	var out bytes.Buffer
	assert.Error(t, DeliveryGuide(&out, x, Options{}))
	assert.Zero(t, out.Len())
}

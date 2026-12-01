package ride

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"strings"
	"testing"
	"time"

	"github.com/johnfercher/maroto/v2/pkg/core"
	"github.com/johnfercher/maroto/v2/pkg/props"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	sri "github.com/nelsonmarro/go_ec_sri"
)

func TestLogoMustBeAFullyDecodablePNGOrJPEG(t *testing.T) {
	var g bytes.Buffer
	require.NoError(t, gif.Encode(&g, image.NewPaletted(image.Rect(0, 0, 4, 4), color.Palette{color.Black, color.White}), nil))
	p := logoPNG(t)
	for name, logo := range map[string][]byte{
		"gif":             g.Bytes(),
		"png cut by 20":   p[:len(p)-20],
		"png cut to 33":   p[:33],
		"jpeg cut by 20":  logoJPEG(t)[:len(logoJPEG(t))-20],
		"png header only": p[:8],
	} {
		t.Run(name, func(t *testing.T) {
			var out bytes.Buffer
			var err error
			require.NotPanics(t, func() {
				err = Invoice(&out, testdata(t, "authorized", "invoice_01.xml"), Options{Logo: logo})
			})
			require.Error(t, err)
			assert.Contains(t, err.Error(), "logo")
			assert.Zero(t, out.Len())
		})
	}
}

// words builds n distinct words of eight letters separated by spaces.
func words(prefix string, n int) string {
	var ws []string
	for i := 0; i < n; i++ {
		ws = append(ws, prefix+string(rune('A'+i%26))+string(rune('A'+i/26))+"XXXX")
	}
	return strings.Join(ws, " ")
}

// containsInOrder reports whether the words of s appear consecutively, in
// order, in the words printed in texts.
func containsInOrder(texts []string, s string) bool {
	all := strings.Fields(strings.Join(texts, " "))
	want := strings.Fields(s)
	for i := 0; i+len(want) <= len(all); i++ {
		if strings.Join(all[i:i+len(want)], " ") == strings.Join(want, " ") {
			return true
		}
	}
	return false
}

func TestLongIssuerNamesAndAddressesKeepEveryWord(t *testing.T) {
	long := "COMPAÑÍA DE TRANSPORTE Y SERVICIOS LOGÍSTICOS DE PRUEBA DEL ECUADOR S.A."
	require.GreaterOrEqual(t, len([]rune(long)), 71)
	addr := words("DIR", 30)
	x := authorizedGolden(t, "invoice_01.golden.xml", "1811202601179000000200110010010000000071234567818")
	x = bytes.Replace(x, []byte("<razonSocial>NEGOCIO DE PRUEBA S.A.</razonSocial>"), []byte("<razonSocial>"+long+"</razonSocial>"), 1)
	x = bytes.Replace(x, []byte("<nombreComercial>NEGOCIO</nombreComercial>"), []byte("<nombreComercial>"+words("COM", 12)+"</nombreComercial>"), 1)
	x = bytes.Replace(x, []byte("<dirMatriz>Av. Amazonas N1-1</dirMatriz>"), []byte("<dirMatriz>"+addr+"</dirMatriz>"), 1)
	texts := render1(t, renderers["invoice"].render, x)
	assert.True(t, containsInOrder(texts, long), "razón social")
	assert.True(t, containsInOrder(texts, words("COM", 12)), "nombre comercial")
	assert.True(t, containsInOrder(texts, "Dirección Matriz: "+addr), "dirección matriz")
	assert.NotContains(t, texts, long, "the 71-character name is wrapped, not drawn on one line")
	assertNoLineLongerThan(t, texts, 80)
}

func TestLongBuyerNameAndAddressKeepEveryWord(t *testing.T) {
	name, addr := words("NOM", 33), words("CAL", 33)
	require.GreaterOrEqual(t, len(name), 290)
	x := authorizedGolden(t, "invoice_01.golden.xml", "1811202601179000000200110010010000000071234567818")
	x = bytes.Replace(x, []byte("CLIENTE &amp; HIJOS S.A."), []byte(name), 1)
	x = bytes.Replace(x, []byte("<identificacionComprador>1790000000001</identificacionComprador>"),
		[]byte("<identificacionComprador>1790000000001</identificacionComprador><direccionComprador>"+addr+"</direccionComprador>"), 1)
	texts := render1(t, renderers["invoice"].render, x)
	assert.True(t, containsInOrder(texts, "Razón Social / Nombres y Apellidos: "+name), "name")
	assert.True(t, containsInOrder(texts, "Dirección: "+addr), "address")
	assertNoLineLongerThan(t, texts, 80)
}

func TestLongGuideTextsKeepEveryWord(t *testing.T) {
	carrier, dest := words("TRA", 33), words("DES", 33)
	x := authorizedGolden(t, "delivery_guide_06.golden.xml", "2011202606179000000200110010010000000041234567810")
	x = bytes.Replace(x, []byte("<razonSocialTransportista>JUAN PÉREZ</razonSocialTransportista>"), []byte("<razonSocialTransportista>"+carrier+"</razonSocialTransportista>"), 1)
	x = bytes.Replace(x, []byte("<dirDestinatario>Calle Sucre 123, Quito</dirDestinatario>"), []byte("<dirDestinatario>"+dest+"</dirDestinatario>"), 1)
	texts := render1(t, renderGuide, x)
	assert.True(t, containsInOrder(texts, "Razón Social / Nombres y Apellidos: "+carrier))
	assert.True(t, containsInOrder(texts, "Destino (Punto de llegada): "+dest))
	assertNoLineLongerThan(t, texts, 78)
}

func TestPartyAddressIsPrinted(t *testing.T) {
	x := authorizedGolden(t, "invoice_01.golden.xml", "1811202601179000000200110010010000000071234567818")
	x = bytes.Replace(x, []byte("<identificacionComprador>1790000000001</identificacionComprador>"),
		[]byte("<identificacionComprador>1790000000001</identificacionComprador><direccionComprador>Calle Sucre 123, Quito</direccionComprador>"), 1)
	texts := render1(t, renderers["invoice"].render, x)
	i := debitIndexOf(texts, "Fecha Emisión: 18/11/2026")
	require.GreaterOrEqual(t, i, 0)
	assert.Equal(t, "Dirección: Calle Sucre 123, Quito", texts[i+1])

	s := render1(t, renderSettlement, testdata(t, "authorized", "purchase_settlement_03.xml"))
	assert.Contains(t, s, "Dirección: Recinto El Carmen")
	// no address, no row
	assert.NotContains(t, strings.Join(render1(t, renderers["credit note"].render, testdata(t, "authorized", "credit_note_04.xml")), "|"), "Dirección:")
}

func TestBranchAddressLabel(t *testing.T) {
	for _, d := range additionalDocs {
		texts := render1(t, d.render, authorizedGolden(t, d.golden, d.key))
		assert.Contains(t, texts, "Dirección Sucursal: Av. Amazonas N1-1", d.name)
		assert.NotContains(t, strings.Join(texts, "|"), "Dirección Establecimiento", d.name)
	}
}

func TestPaymentsTablePrintsCodeAndOfficialName(t *testing.T) {
	inv := render1(t, renderers["invoice"].render, testdata(t, "authorized", "invoice_01.xml"))
	i := debitIndexOf(inv, "Forma de pago")
	require.GreaterOrEqual(t, i, 0)
	assert.Equal(t, []string{"Forma de pago", "Valor", "133.00", "20 - TRANSFERENCIA U OTROS CON EL SISTEMA"}, inv[i:i+4])
	assert.Contains(t, inv, "FINANCIERO (plazo: 30 días)")

	set := render1(t, renderSettlement, testdata(t, "authorized", "purchase_settlement_03.xml"))
	i = debitIndexOf(set, "Forma de pago")
	require.GreaterOrEqual(t, i, 0)
	assert.Equal(t, []string{"Forma de pago", "Valor", "148.00", "01 - EFECTIVO"}, set[i:i+4])

	deb := render1(t, renderDebitNote, testdata(t, "authorized", "debit_note_05.xml"))
	i = debitIndexOf(deb, "Forma de pago")
	require.GreaterOrEqual(t, i, 0)
	assert.Equal(t, "Valor", deb[i+1])
	assert.Equal(t, "16.50", deb[i+2])
}

func TestAdditionalWideGlyphsKeepEveryCharacter(t *testing.T) {
	for name, v := range map[string]string{
		"wide":     strings.Repeat("W", 300),
		"no space": strings.Repeat("Mw", 150),
	} {
		t.Run(name, func(t *testing.T) {
			x := withAdditional(t, "invoice_01.golden.xml", additionalDocs[0].key, "factura", [2]string{"Nota", v})
			texts := render1(t, renderers["invoice"].render, x)
			i := debitIndexOf(texts, additionalTitle)
			require.GreaterOrEqual(t, i, 0)
			lines := texts[i+1:]
			joined := strings.Join(lines, "")
			require.Contains(t, joined, "Nota:"+v)
			n := 0
			for _, l := range lines {
				if strings.Contains(l, "W") || strings.Contains(l, "M") {
					n++
					assert.LessOrEqual(t, len([]rune(l)), additionalLineChars)
				}
			}
			assert.GreaterOrEqual(t, n*additionalLineChars, len(v))
		})
	}
	assert.LessOrEqual(t, additionalLineChars, 75, "a 7 pt W is about 2.3 mm: 75 of them fill the 186 mm of the box")
}

// assertNoLineLongerThan checks that no text run is longer than n runes, the
// widest line the layout budgets for the boxes of the RIDE (the authorization
// key and number are 49 digits).
func assertNoLineLongerThan(t *testing.T, texts []string, n int) {
	t.Helper()
	for _, s := range texts {
		assert.LessOrEqual(t, len([]rune(s)), n, s)
	}
}

func TestWrappedAdvancesByTheLineCount(t *testing.T) {
	comps, next := wrapped(words("AAA", 12), 20, props.Text{Size: 7}, 40, 4, 6)
	require.Len(t, comps, 6) // two nine-letter words fit per 20-character line
	assert.InDelta(t, 40+5*4+6, next, 0.001)
	_, next = wrapped("corto", 20, props.Text{Size: 7}, 40, 4, 6)
	assert.InDelta(t, 46, next, 0.001, "a single line advances by the gap alone")
}

// A party box with a long name and address grows past its minimum height.
func TestPartyBlockGrowsWithItsText(t *testing.T) {
	short := partyBlock(sri.Party{Name: "ANA", ID: "1"}, time.Time{}, "")
	long := partyBlock(sri.Party{Name: words("NOM", 33), ID: "1", Address: words("CAL", 33)}, time.Time{}, "")
	h := func(r []core.Row) float64 { return r[0].GetHeight(nil, nil) }
	assert.InDelta(t, 20, h(short), 0.001)
	assert.Greater(t, h(long), 50.0)
}

package ride

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/johnfercher/maroto/v2/pkg/consts/fontstyle"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	sri "github.com/nelsonmarro/go_ec_sri"
)

type renderFunc func(w *bytes.Buffer, xml []byte, o Options) error

var renderers = map[string]struct {
	file   string
	bare   string
	render renderFunc
}{
	"invoice":                 {"invoice_01.xml", "invoice_01.golden.xml", func(w *bytes.Buffer, x []byte, o Options) error { return Invoice(w, x, o) }},
	"credit note":             {"credit_note_04.xml", "credit_note_04.golden.xml", func(w *bytes.Buffer, x []byte, o Options) error { return CreditNote(w, x, o) }},
	"withholding":             {"withholding_07.xml", "withholding_07.golden.xml", func(w *bytes.Buffer, x []byte, o Options) error { return Withholding(w, x, o) }},
	"informative withholding": {"withholding_07_informative.xml", "withholding_07_informative.golden.xml", func(w *bytes.Buffer, x []byte, o Options) error { return Withholding(w, x, o) }},
}

func testdata(t *testing.T, dir, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "testdata", dir, name))
	require.NoError(t, err)
	return b
}

func logoPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 40, 20))
	for x := 0; x < 40; x++ {
		for y := 0; y < 20; y++ {
			img.Set(x, y, color.RGBA{R: 200, G: 30, B: 30, A: 255})
		}
	}
	var b bytes.Buffer
	require.NoError(t, png.Encode(&b, img))
	return b.Bytes()
}

func logoJPEG(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	require.NoError(t, jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, 40, 20)), nil))
	return b.Bytes()
}

func TestRendersPDF(t *testing.T) {
	for name, r := range renderers {
		for logoName, logo := range map[string][]byte{"no logo": nil, "png": logoPNG(t), "jpeg": logoJPEG(t)} {
			t.Run(name+"/"+logoName, func(t *testing.T) {
				var out bytes.Buffer
				require.NoError(t, r.render(&out, testdata(t, "authorized", r.file), Options{Logo: logo}))
				assert.True(t, bytes.HasPrefix(out.Bytes(), []byte("%PDF")))
				assert.Greater(t, out.Len(), 2000)
			})
		}
	}
}

func TestLogoChangesDocument(t *testing.T) {
	x := testdata(t, "authorized", "invoice_01.xml")
	var without, with bytes.Buffer
	require.NoError(t, Invoice(&without, x, Options{}))
	require.NoError(t, Invoice(&with, x, Options{Logo: logoPNG(t)}))
	assert.Greater(t, with.Len(), without.Len())
}

func TestBareReceiptIsRefused(t *testing.T) {
	for name, r := range renderers {
		t.Run(name, func(t *testing.T) {
			var out bytes.Buffer
			err := r.render(&out, testdata(t, "golden", r.bare), Options{})
			require.Error(t, err)
			assert.Contains(t, err.Error(), "autorizado")
			assert.Zero(t, out.Len(), "nothing is written")
		})
	}
}

func TestInvalidLogoIsAnError(t *testing.T) {
	for name, r := range renderers {
		for logoName, logo := range map[string][]byte{
			"garbage":   []byte("esto no es una imagen"),
			"truncated": logoPNG(t)[:30],
		} {
			t.Run(name+"/"+logoName, func(t *testing.T) {
				var out bytes.Buffer
				err := r.render(&out, testdata(t, "authorized", r.file), Options{Logo: logo})
				require.Error(t, err)
				assert.Contains(t, err.Error(), "logo")
				assert.Zero(t, out.Len())
			})
		}
	}
}

func TestWrongDocumentType(t *testing.T) {
	var out bytes.Buffer
	assert.Error(t, Invoice(&out, testdata(t, "authorized", "credit_note_04.xml"), Options{}))
	assert.Error(t, CreditNote(&out, testdata(t, "authorized", "invoice_01.xml"), Options{}))
	assert.Error(t, Withholding(&out, testdata(t, "authorized", "invoice_01.xml"), Options{}))
	assert.Error(t, Invoice(&out, []byte("no es xml"), Options{}))
	assert.Zero(t, out.Len())
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("disco lleno") }

func TestWriterErrorIsReturned(t *testing.T) {
	err := Invoice(failingWriter{}, testdata(t, "authorized", "invoice_01.xml"), Options{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "disco lleno")
}

var textRun = regexp.MustCompile(`\((.*)\) Tj`)

// pdfTexts returns the text runs of a PDF in drawing order. maroto writes the
// content stream uncompressed, in Windows-1252.
func pdfTexts(t *testing.T, pdf []byte) []string {
	t.Helper()
	var out []string
	for _, m := range textRun.FindAllSubmatch(pdf, -1) {
		var r []rune
		for _, b := range m[1] {
			r = append(r, rune(b)) // Windows-1252 letters used here equal their Latin-1 code points
		}
		out = append(out, strings.ReplaceAll(string(r), `\`, ""))
	}
	return out
}

func render1(t *testing.T, f renderFunc, xml []byte) []string {
	t.Helper()
	var out bytes.Buffer
	require.NoError(t, f(&out, xml, Options{}))
	return pdfTexts(t, out.Bytes())
}

func TestInvoicePrintsTheAuthorizedData(t *testing.T) {
	texts := render1(t, renderers["invoice"].render, testdata(t, "authorized", "invoice_01.xml"))
	for _, want := range []string{
		"No. 001-001-000000007", "1811202601179000000200110010010000000071234567818", "18/11/2026 10:30:00",
		"AMBIENTE: PRUEBAS", "R.U.C.: 1790000002001", "Identificación: 1790000000001", "Fecha Emisión: 18/11/2026",
		"Subtotal 15 %", "IVA 15 %", "133.00", "15.00", "P-002", "2.00", "10.00", "18.00",
		"20 - OTROS CON UTILIZACIÓN DEL SISTEMA FINANCIERO (plazo: 30 días)",
	} {
		assert.Contains(t, texts, want)
	}
}

// The RIDE prints what the authorized XML says, not a recomputation.
func TestInvoicePrintsThePrintedTotals(t *testing.T) {
	x := bytes.Replace(testdata(t, "authorized", "invoice_01.xml"), []byte("<importeTotal>133.00</importeTotal>"), []byte("<importeTotal>777.77</importeTotal>"), 1)
	x = bytes.Replace(x, []byte("<valor>15.00</valor>"), []byte("<valor>14.99</valor>"), 1)
	texts := render1(t, renderers["invoice"].render, x)
	assert.Contains(t, texts, "777.77")
	assert.Contains(t, texts, "14.99")
}

func TestCreditNotePrintsTheModifiedInvoice(t *testing.T) {
	texts := render1(t, renderers["credit note"].render, testdata(t, "authorized", "credit_note_04.xml"))
	for _, want := range []string{
		"NOTA DE CRÉDITO", "FECHA Y HORA DE AUTORIZACIÓN", "19/11/2026 09:05:00", "Comprobante que se modifica",
		"Razón de modificación: Anulación de la venta", "VALOR TOTAL", "133.00",
	} {
		assert.Contains(t, texts, want)
	}
	var modified string
	for _, s := range texts {
		if strings.HasPrefix(s, "FACTURA ") {
			modified = s
		}
	}
	assert.Regexp(t, `^FACTURA \d{3}-\d{3}-\d{9}$`, modified)
}

func TestWithholdingPrintsLinesAndTotal(t *testing.T) {
	texts := render1(t, renderers["withholding"].render, testdata(t, "authorized", "withholding_07.xml"))
	for _, want := range []string{
		"COMPROBANTE DE RETENCIÓN", "TOTAL RETENIDO", "6.90", "2.40", "4.50", "RENTA", "IVA", "FACTURA", "Período Fiscal: 11/2026", "001-001-000000123", "2.00 %", "30.00 %", "312",
	} {
		assert.Contains(t, texts, want)
	}
}

// Two support documents print one row per withholding with their own number,
// and the total sums all of them.
func TestWithholdingTwoSupportsPrintsBothAndSumsAll(t *testing.T) {
	texts := render1(t, renderers["withholding"].render, testdata(t, "authorized", "withholding_07_two_supports.xml"))
	for _, want := range []string{"001-001-000000123", "001-001-000000124", "15/11/2026", "2.00 %", "1.00", "7.90"} {
		assert.Contains(t, texts, want)
	}
}

// withholdingRows returns the table rows (nine text runs each) between the
// last column title and the total label, and the total printed after it.
func withholdingRows(t *testing.T, texts []string) (rows [][]string, total string) {
	t.Helper()
	start, end := -1, -1
	for i, s := range texts {
		switch s {
		case "Valor Retenido":
			start = i + 1
		case "TOTAL RETENIDO":
			end = i
		}
	}
	require.True(t, start > 0 && end > start, "table not found")
	body := texts[start:end]
	require.Zero(t, len(body)%9, "nine runs per row: %v", body)
	for i := 0; i < len(body); i += 9 {
		rows = append(rows, body[i:i+9])
	}
	return rows, texts[end+1]
}

// The rows come as: type, number, date, fiscal period, base, tax, code,
// percentage, amount (the column titles wrap over several runs).
func TestWithholdingTwoSupportsRowsInOrder(t *testing.T) {
	rows, total := withholdingRows(t, render1(t, renderers["withholding"].render, testdata(t, "authorized", "withholding_07_two_supports.xml")))
	assert.Equal(t, [][]string{
		{"FACTURA", "001-001-000000123", "14/11/2026", "11/2026", "120.00", "RENTA", "312", "2.00 %", "2.40"},
		{"FACTURA", "001-001-000000123", "14/11/2026", "11/2026", "15.00", "IVA", "1", "30.00 %", "4.50"},
		{"FACTURA", "001-001-000000124", "15/11/2026", "11/2026", "50.00", "RENTA", "312", "2.00 %", "1.00"},
	}, rows)
	assert.Equal(t, "7.90", total)
}

// A 1.0.0 withholding of two support documents, wrapped as authorized, prints both numbers.
func TestWithholdingV100SeveralSupportsPrintsBoth(t *testing.T) {
	bare, err := os.ReadFile(filepath.Join("..", "testdata", "read", "retencion_100_dos_sustentos.xml"))
	require.NoError(t, err)
	wrapped, err := sri.AuthorizedXML(sri.Authorization{Status: sri.StatusAuthorized, Number: "0503202507179000000000120020010000000771234567818",
		Date: time.Date(2025, 3, 5, 9, 0, 0, 0, time.FixedZone("ECT", -5*3600)), Environment: sri.EnvironmentTest, XML: bare})
	require.NoError(t, err)
	texts := render1(t, renderers["withholding"].render, wrapped)
	for _, want := range []string{"001-001-000000123", "001-001-000000124", "15.38"} {
		assert.Contains(t, texts, want)
	}
	rows, total := withholdingRows(t, texts)
	assert.Equal(t, [][]string{
		{"FACTURA", "001-001-000000123", "03/03/2025", "03/2025", "100.00", "RENTA", "303", "10.00 %", "10.00"},
		{"FACTURA", "001-001-000000123", "03/03/2025", "03/2025", "15.00", "IVA", "1", "30.00 %", "4.50"},
		{"FACTURA", "001-001-000000124", "04/03/2025", "03/2025", "50.00", "RENTA", "312", "1.75 %", "0.88"},
	}, rows)
	assert.Equal(t, "15.38", total)
}

// A foreign supplier's three support documents print three rows, each with its own number.
func TestWithholdingForeignThreeSupportsRows(t *testing.T) {
	texts := render1(t, renderers["withholding"].render, testdata(t, "read", "retencion_200_tres_sustentos.xml"))
	for _, want := range []string{"001-002-000000123", "001-002-000000124", "001-001-000000001"} {
		assert.Contains(t, texts, want)
	}
	rows, total := withholdingRows(t, texts)
	assert.Equal(t, [][]string{
		{"FACTURA", "001-002-000000123", "10/11/2026", "11/2026", "100.00", "RENTA", "312", "1.75 %", "1.75"},
		{"FACTURA", "001-002-000000124", "11/11/2026", "11/2026", "200.00", "RENTA", "312", "2.00 %", "4.00"},
		{"EXTERIOR", "001-001-000000001", "14/11/2026", "11/2026", "1000.00", "RENTA", "500", "25.00 %", "250.00"},
	}, rows)
	assert.Equal(t, "255.75", total)
}

func TestInformativeWithholdingTotalsZero(t *testing.T) {
	texts := render1(t, renderers["informative withholding"].render, testdata(t, "authorized", "withholding_07_informative.xml"))
	assert.Contains(t, texts, "TOTAL RETENIDO")
	assert.Contains(t, texts, "0.00")
}

func TestQuantityFormat(t *testing.T) {
	for in, want := range map[string]string{"1.000000": "1.00", "2.5": "2.50", "0.333333": "0.333333", "10.120000": "10.12", "7": "7.00", "100.00": "100.00"} {
		assert.Equal(t, want, quantity(decimal.RequireFromString(in)), in)
	}
}

func TestEnvironmentAndRimpe(t *testing.T) {
	assert.Equal(t, "PRODUCCIÓN", environmentName(sri.EnvironmentProduction))
	assert.Equal(t, "PRUEBAS", environmentName(sri.EnvironmentTest))
	assert.Equal(t, "PRUEBAS", environmentName(0), "a malformed code never claims production")
	assert.Equal(t, "", rimpeLegend(sri.RimpeNone))
	assert.Equal(t, "CONTRIBUYENTE NEGOCIO POPULAR - RÉGIMEN RIMPE", rimpeLegend(sri.RimpePopularBusiness))
}

// The totals block prints each amount next to its label, in order.
func TestInvoiceTotalsOrder(t *testing.T) {
	texts := render1(t, renderers["invoice"].render, testdata(t, "authorized", "invoice_01.xml"))
	i := slices.Index(texts, "Subtotal 15 %")
	require.GreaterOrEqual(t, i, 0)
	assert.Equal(t, []string{"Subtotal 15 %", "Subtotal 0 %", "Subtotal sin impuestos", "Total descuento", "IVA 15 %", "VALOR TOTAL", "100.00", "18.00", "118.00", "2.00", "15.00", "133.00"}, texts[i:i+12])
}

// authorizedGolden wraps a bare golden receipt in an authorization envelope.
func authorizedGolden(t *testing.T, golden, key string) []byte {
	t.Helper()
	x, err := sri.AuthorizedXML(sri.Authorization{Status: sri.StatusAuthorized, AccessKey: key, Number: key,
		Date: time.Date(2026, 11, 18, 15, 30, 0, 0, time.UTC), Environment: sri.EnvironmentTest, XML: testdata(t, "golden", golden)})
	require.NoError(t, err)
	return x
}

func TestInvoicePrintsTheTipBeforeTheTotal(t *testing.T) {
	texts := render1(t, renderers["invoice"].render, authorizedGolden(t, "invoice_01_tip.golden.xml", "1811202601179000000200110010010000000221234567811"))
	i := slices.Index(texts, "Subtotal 15 %")
	require.GreaterOrEqual(t, i, 0)
	assert.Equal(t, []string{"Subtotal 15 %", "Subtotal 0 %", "Subtotal sin impuestos", "Total descuento", "IVA 15 %", "Propina", "VALOR TOTAL",
		"100.00", "18.00", "118.00", "2.00", "15.00", "5.00", "138.00"}, texts[i:i+14])
	assert.NotContains(t, render1(t, renderers["invoice"].render, testdata(t, "authorized", "invoice_01.xml")), "Propina")
}

func labels(rows [][2]string) []string {
	var out []string
	for _, r := range rows {
		out = append(out, r[0]+"="+r[1])
	}
	return out
}

func TestTotalsRows(t *testing.T) {
	d := decimal.RequireFromString
	rows := func(t sri.Totals) [][2]string { return totalsRows(t, nil) }
	t.Run("the nine rates in the fixed order", func(t *testing.T) {
		var vat []sri.VATTotal
		for _, c := range []sri.VATCode{sri.VAT13, sri.VATDifferentiated, sri.VAT0, sri.VAT12, sri.VAT14, sri.VATExempt, sri.VAT15, sri.VAT5, sri.VATNotSubject} {
			vat = append(vat, sri.VATTotal{Code: c, Base: d("10.00"), Amount: d("1.00")})
		}
		got := labels(rows(sri.Totals{VAT: vat, Subtotal: d("90.00"), Discount: d("0.00"), Total: d("99.00")}))
		assert.Equal(t, []string{
			"Subtotal 15 %=10.00", "Subtotal 14 %=10.00", "Subtotal 13 %=10.00", "Subtotal 12 %=10.00", "Subtotal 5 %=10.00",
			"Subtotal 0 %=10.00", "Subtotal no objeto de IVA=10.00", "Subtotal exento de IVA=10.00", "Subtotal tarifa especial=10.00",
			"Subtotal sin impuestos=90.00", "Total descuento=0.00",
			"IVA 15 %=1.00", "IVA 14 %=1.00", "IVA 13 %=1.00", "IVA 12 %=1.00", "IVA 5 %=1.00", "IVA tarifa especial=1.00",
			"VALOR TOTAL=99.00"}, got)
	})
	t.Run("ICE before the VAT and IRBPNR after it", func(t *testing.T) {
		got := labels(rows(sri.Totals{
			VAT:      []sri.VATTotal{{Code: sri.VAT15, Base: d("11.00"), Amount: d("1.65")}},
			Subtotal: d("10.00"), Discount: d("0.00"), Total: d("12.67"),
			OtherTaxes: []sri.TaxTotal{{Kind: sri.TaxICE, Code: "3051", Base: d("10.00"), Amount: d("1.00")}, {Kind: sri.TaxIRBPNR, Code: "5001", Base: d("1.00"), Amount: d("0.02")}}}))
		assert.Equal(t, []string{"Subtotal 15 %=10.00", "Subtotal sin impuestos=10.00", "Total descuento=0.00", "ICE=1.00", "IVA 15 %=1.65", "IRBPNR=0.02", "VALOR TOTAL=12.67"}, got)
	})
	t.Run("the tip sits between the last IVA and the total, only when not zero", func(t *testing.T) {
		vat := []sri.VATTotal{{Code: sri.VAT15, Base: d("10.00"), Amount: d("1.50")}}
		got := labels(rows(sri.Totals{VAT: vat, Subtotal: d("10.00"), Discount: d("0.00"), Tip: d("1.00"), Total: d("12.50")}))
		assert.Equal(t, []string{"Subtotal 15 %=10.00", "Subtotal sin impuestos=10.00", "Total descuento=0.00", "IVA 15 %=1.50", "Propina=1.00", "VALOR TOTAL=12.50"}, got)
		got = labels(rows(sri.Totals{VAT: vat, Subtotal: d("10.00"), Discount: d("0.00"), Total: d("11.50")}))
		assert.NotContains(t, got, "Propina=0.00")
	})
	t.Run("only 0 % has no VAT row and no 15 % subtotal", func(t *testing.T) {
		got := labels(rows(sri.Totals{VAT: []sri.VATTotal{{Code: sri.VAT0, Base: d("5.00"), Amount: d("0.00")}}, Subtotal: d("5.00"), Discount: d("0.00"), Total: d("5.00")}))
		assert.Equal(t, []string{"Subtotal 0 %=5.00", "Subtotal sin impuestos=5.00", "Total descuento=0.00", "VALOR TOTAL=5.00"}, got)
	})
	t.Run("the printed amounts are used as they are", func(t *testing.T) {
		got := labels(rows(sri.Totals{VAT: []sri.VATTotal{{Code: sri.VAT15, Base: d("100.03"), Amount: d("15.04")}}, Subtotal: d("100.07"), Total: d("115.11")}))
		assert.Contains(t, got, "IVA 15 %=15.04")
		assert.Contains(t, got, "Subtotal sin impuestos=100.07")
	})
}

func TestInvoiceWithOtherTaxesRenders(t *testing.T) {
	x, err := sri.AuthorizedXML(sri.Authorization{Status: sri.StatusAuthorized, AccessKey: "2011202601179000000200110010010000000311234567816",
		Number: "2011202601179000000200110010010000000311234567816", Date: time.Date(2026, 11, 20, 14, 5, 0, 0, time.UTC),
		Environment: sri.EnvironmentTest, XML: testdata(t, "read", "factura_ice_irbpnr.xml")})
	require.NoError(t, err)
	texts := render1(t, renderers["invoice"].render, x)
	// The labels come first, then their amounts, in the same order.
	want := []string{"Subtotal 15 %", "Subtotal sin impuestos", "Total descuento", "ICE", "IVA 15 %", "IRBPNR", "VALOR TOTAL",
		"10.00", "10.00", "0.00", "1.00", "1.65", "0.02", "12.67"}
	i := slices.Index(texts, "Subtotal 15 %")
	require.GreaterOrEqual(t, i, 0)
	require.LessOrEqual(t, i+len(want), len(texts))
	assert.Equal(t, want, texts[i:i+len(want)])
}

func TestMissingAuthorizationDateIsRefused(t *testing.T) {
	re := regexp.MustCompile(`<fechaAutorizacion>[^<]*</fechaAutorizacion>`)
	for name, r := range renderers {
		t.Run(name, func(t *testing.T) {
			x := testdata(t, "authorized", r.file)
			require.True(t, re.Match(x), "fixture must carry the date")
			var out bytes.Buffer
			err := r.render(&out, re.ReplaceAll(x, nil), Options{})
			require.Error(t, err)
			assert.Contains(t, err.Error(), "fecha de autorización")
			assert.Zero(t, out.Len(), "nothing is written")
		})
	}
}

// The nine column titles of the withholding table are printed whole, in order,
// and each line of a title fits its column (it no longer touches the borders).
func TestWithholdingColumnTitlesFitTheirColumns(t *testing.T) {
	texts := render1(t, renderers["withholding"].render, testdata(t, "authorized", "withholding_07.xml"))
	start := debitIndexOf(texts, "Comprobante")
	end := debitIndexOf(texts, "FACTURA") // first body cell
	require.True(t, start >= 0 && end > start)
	head := texts[start:end]
	assert.Equal(t, "Comprobante Número Fecha Emisión Ejercicio Fiscal Base Imponible Impuesto Código Porcentaje Valor Retenido", strings.Join(head, " "))
	m := newMetrics()
	var want []string
	for _, c := range withholdingColumns {
		for _, l := range m.wrap(c.title, colWidth(c.size, tableMargin, tableMargin), fontstyle.Bold, 7) {
			assert.LessOrEqual(t, m.width(l, fontstyle.Bold, 7), colWidth(c.size, tableMargin, tableMargin), "the title %q fits its column", l)
			want = append(want, l)
		}
	}
	assert.Equal(t, want, head, "each title is cut by the width of its own column")
	assert.Len(t, withholdingColumns, 9)
	total := 0
	for _, c := range withholdingColumns {
		total += c.size
	}
	assert.Equal(t, 12, total)
}

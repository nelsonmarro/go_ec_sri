package ride

import (
	"strings"

	"github.com/johnfercher/maroto/v2/pkg/components/col"
	"github.com/johnfercher/maroto/v2/pkg/components/row"
	"github.com/johnfercher/maroto/v2/pkg/components/text"
	"github.com/johnfercher/maroto/v2/pkg/consts/align"
	"github.com/johnfercher/maroto/v2/pkg/consts/fontstyle"
	"github.com/johnfercher/maroto/v2/pkg/core"
	"github.com/johnfercher/maroto/v2/pkg/props"
	"github.com/phpdave11/gofpdf"
)

// pageTextWidth is the width in millimetres between the page margins: A4
// (210 mm) minus 10 mm on each side. A column of n twelfths is n/12 of it.
const pageTextWidth = 190.0

// metrics measures text the way the PDF will draw it. maroto does not expose
// the width of a string, but it draws with gofpdf and the core Arial font, so
// the same font here gives the same widths. Each public function of the
// package makes its own metrics: there is no shared state.
type metrics struct {
	pdf       *gofpdf.Fpdf
	translate func(string) string
}

func newMetrics() *metrics {
	pdf := gofpdf.New("P", "mm", "A4", "")
	return &metrics{pdf: pdf, translate: pdf.UnicodeTranslatorFromDescriptor("")}
}

func (m *metrics) setFont(style fontstyle.Type, size float64) {
	m.pdf.SetFont("Arial", string(style), size)
}

// width is the width in millimetres of s in the style and size (points). The
// text goes through the same character translation maroto applies before it
// draws it.
func (m *metrics) width(s string, style fontstyle.Type, size float64) float64 {
	m.setFont(style, size)
	return m.pdf.GetStringWidth(m.translate(s))
}

// wrap breaks s into lines no wider than width millimetres: at spaces, and a
// word that does not fit on a line by itself is split by characters. No
// character is lost (runs of spaces collapse into one) and the result always
// has at least one line.
func (m *metrics) wrap(s string, width float64, style fontstyle.Type, size float64) []string {
	var lines []string
	cur := ""
	fits := func(t string) bool { return m.width(t, style, size) <= width }
	for _, word := range strings.Fields(s) {
		switch {
		case cur == "" && fits(word):
			cur = word
			continue
		case cur != "" && fits(cur+" "+word):
			cur += " " + word
			continue
		case cur != "":
			lines = append(lines, cur)
			cur = ""
		}
		if fits(word) {
			cur = word
			continue
		}
		// The word is wider than the line: cut it by characters; the last
		// piece stays open so the next word can follow it.
		rest := []rune(word)
		for len(rest) > 0 {
			n := 1 // at least one character per line, so a narrow width still advances
			for n < len(rest) && fits(string(rest[:n+1])) {
				n++
			}
			if n == len(rest) {
				cur = string(rest)
				break
			}
			lines = append(lines, string(rest[:n]))
			rest = rest[n:]
		}
	}
	if cur != "" || len(lines) == 0 {
		lines = append(lines, cur)
	}
	return lines
}

// colWidth is the width in millimetres available to the text of a column of
// span twelfths: the column, minus the left and right margins of the text and
// 1 mm of slack.
func colWidth(span int, left, right float64) float64 {
	return pageTextWidth*float64(span)/12 - left - right - 1
}

// tableCol describes one column of a table: its width in twelfths and how its
// text is drawn.
type tableCol struct {
	span  int
	align align.Type
	style fontstyle.Type
}

const (
	tableSize     = 7.0 // pt
	tableLineStep = 3.2 // mm between the lines of a cell
	tableMargin   = 1.0 // mm of text margin inside a cell, each side
)

// tableRow draws one row of a bordered table. Every cell holds entries (one
// per line at least), each wrapped to the real width of its column; the row
// grows to the tallest cell and is never shorter than minHeight.
func tableRow(m *metrics, cols []tableCol, cells [][]string, minHeight float64) core.Row {
	lines := 1
	built := make([][]core.Component, len(cols))
	for i, c := range cols {
		var entries []string
		if i < len(cells) {
			entries = cells[i]
		}
		if len(entries) == 0 {
			entries = []string{""}
		}
		pr := props.Text{Style: c.style, Size: tableSize, Align: c.align, Left: tableMargin, Right: tableMargin}
		n := 0
		for _, e := range entries {
			for _, l := range m.wrap(e, colWidth(c.span, pr.Left, pr.Right), c.style, tableSize) {
				p := pr
				p.Top = 1 + float64(n)*tableLineStep
				built[i] = append(built[i], text.New(l, p))
				n++
			}
		}
		lines = max(lines, n)
	}
	r := row.New(max(minHeight, float64(lines)*tableLineStep+3.5))
	for i, c := range cols {
		r.Add(col.New(c.span).WithStyle(cellBorder).Add(built[i]...))
	}
	return r
}

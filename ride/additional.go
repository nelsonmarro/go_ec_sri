package ride

import (
	"github.com/johnfercher/maroto/v2/pkg/components/col"
	"github.com/johnfercher/maroto/v2/pkg/components/row"
	"github.com/johnfercher/maroto/v2/pkg/components/text"
	"github.com/johnfercher/maroto/v2/pkg/consts/fontstyle"
	"github.com/johnfercher/maroto/v2/pkg/core"
	"github.com/johnfercher/maroto/v2/pkg/props"

	sri "github.com/nelsonmarro/go_ec_sri"
)

// additionalLineChars is how many 7 pt characters fit on one line of the
// full-width «Información adicional» box. A 7 pt W is about 2.3 mm wide and
// the box leaves 186 mm, so 75 fit even in a run of the widest capitals; the
// row may end up a little taller than needed, never shorter.
const additionalLineChars = 75

// additionalInfoRows draws the «Información adicional» box: a title and one
// «name: value» entry per field, each wrapped over as many lines as it needs
// so nothing is cut. It returns no rows when there are no fields.
func additionalInfoRows(fields []sri.AdditionalField) []core.Row {
	if len(fields) == 0 {
		return nil
	}
	rows := []core.Row{row.New(7).WithStyle(cellBorder).Add(col.New(12).Add(
		text.New("Información adicional", props.Text{Style: fontstyle.Bold, Size: 7, Top: 2, Left: 2})))}
	for _, f := range fields {
		lines := wrapText(f.Name+": "+f.Value, additionalLineChars)
		comps := make([]core.Component, len(lines))
		for i, l := range lines {
			comps[i] = text.New(l, props.Text{Size: 7, Top: 1 + float64(i)*4, Left: 2})
		}
		rows = append(rows, row.New(float64(len(lines))*4+2).WithStyle(cellBorder).Add(col.New(12).Add(comps...)))
	}
	return rows
}

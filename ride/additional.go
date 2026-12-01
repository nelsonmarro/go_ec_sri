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

// additionalInfoRows draws the «Información adicional» box: a title and one
// «name: value» entry per field, each wrapped over as many lines as it needs
// so nothing is cut. It returns no rows when there are no fields.
func additionalInfoRows(m *metrics, fields []sri.AdditionalField) []core.Row {
	if len(fields) == 0 {
		return nil
	}
	rows := []core.Row{row.New(7).WithStyle(cellBorder).Add(col.New(12).Add(
		text.New("Información adicional", props.Text{Style: fontstyle.Bold, Size: 7, Top: 2, Left: 2})))}
	for _, f := range fields {
		pr := props.Text{Size: 7, Left: 2, Right: 2}
		comps, next := wrapped(m, f.Name+": "+f.Value, colWidth(12, pr.Left, pr.Right), pr, 1, 4, 5)
		rows = append(rows, row.New(next).WithStyle(cellBorder).Add(col.New(12).Add(comps...)))
	}
	return rows
}

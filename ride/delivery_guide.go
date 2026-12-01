package ride

import (
	"io"

	"github.com/johnfercher/maroto/v2/pkg/components/col"
	"github.com/johnfercher/maroto/v2/pkg/components/row"
	"github.com/johnfercher/maroto/v2/pkg/consts/align"
	"github.com/johnfercher/maroto/v2/pkg/consts/fontstyle"
	"github.com/johnfercher/maroto/v2/pkg/core"
	"github.com/johnfercher/maroto/v2/pkg/props"

	sri "github.com/nelsonmarro/go_ec_sri"
)

// DeliveryGuide writes the RIDE (PDF) of an authorized delivery guide (06) to
// w. authorizedXML must be the <autorizacion> envelope; a bare receipt is
// refused. The layout lists the carrier and the route, then each recipient
// with its sustento and items.
func DeliveryGuide(w io.Writer, authorizedXML []byte, opts Options) error {
	p, err := sri.ParseDeliveryGuide(authorizedXML)
	if err != nil {
		return err
	}
	if err := checkAuthorized(p.Authorization); err != nil {
		return err
	}
	m := newMetrics()
	logo, err := prepareLogo(opts.Logo)
	if err != nil {
		return err
	}
	g := p.DeliveryGuide
	blocks := [][]core.Row{
		issuerHeader(m, header{title: "GUÍA DE REMISIÓN", number: documentNumber(g.Header), issuer: g.Issuer,
			key: g.Header.AccessKey, auth: *p.Authorization, logo: logo}),
		guideTransportBlock(m, g),
	}
	for _, r := range g.Recipients {
		blocks = append(blocks, guideRecipientBlock(m, r), guideItemsTable(m, r.Items))
	}
	blocks = append(blocks, additionalInfoRows(m, g.Additional))
	return render(w, "la guía de remisión", blocks...)
}

// guideLines draws the lines as one bordered row: each entry wraps over as
// many lines as it needs and six millimetres separate the entries.
func guideLines(m *metrics, lines []string) []core.Row {
	var comps []core.Component
	y := 2.0
	for _, l := range lines {
		var c []core.Component
		pr := props.Text{Size: 7, Left: 2, Right: 2}
		c, y = wrapped(m, l, colWidth(12, pr.Left, pr.Right), pr, y, 4, 6)
		comps = append(comps, c...)
	}
	return []core.Row{row.New(y + 2).WithStyle(cellBorder).Add(col.New(12).Add(comps...))}
}

func guideTransportBlock(m *metrics, g sri.DeliveryGuide) []core.Row {
	return guideLines(m, []string{
		"Identificación (Transportista): " + g.Carrier.ID,
		"Razón Social / Nombres y Apellidos: " + g.Carrier.Name,
		"Placa: " + g.Plate,
		"Punto de Partida: " + g.Origin,
		"Fecha Inicio Transporte: " + formatDate(g.TransportStart),
		"Fecha Fin Transporte: " + formatDate(g.TransportEnd),
	})
}

// guideRecipientBlock lists the sustento (when there is one), the reason and
// the destination of a recipient; empty optionals are left out.
func guideRecipientBlock(m *metrics, r sri.GuideRecipient) []core.Row {
	var lines []string
	if s := r.Support; s != nil {
		lines = append(lines, "Comprobante de Venta: "+docName(s.DocType)+" "+s.Number, "Fecha de Emisión: "+formatDate(s.IssueDate))
		if s.Authorization != "" {
			lines = append(lines, "Número de Autorización: "+s.Authorization)
		}
	}
	lines = append(lines,
		"Motivo Traslado: "+r.Reason,
		"Destino (Punto de llegada): "+r.Address,
		"Identificación (Destinatario): "+r.ID,
		"Razón Social / Nombres y Apellidos: "+r.Name,
	)
	if r.CustomsDocument != "" {
		lines = append(lines, "Documento Aduanero: "+r.CustomsDocument)
	}
	if r.DestinationEstablishment != "" {
		lines = append(lines, "Cód. Establecimiento Destino: "+r.DestinationEstablishment)
	}
	if r.Route != "" {
		lines = append(lines, "Ruta: "+r.Route)
	}
	return guideLines(m, lines)
}

var guideItemColumns = []struct {
	title string
	size  int
}{{"Cantidad", 2}, {"Descripción", 6}, {"Código Principal", 2}, {"Código Auxiliar", 2}}

func guideItemsTable(m *metrics, items []sri.GuideItem) []core.Row {
	cols := make([]tableCol, len(guideItemColumns))
	titles := make([][]string, len(guideItemColumns))
	for i, h := range guideItemColumns {
		cols[i] = tableCol{span: h.size, align: align.Center, style: fontstyle.Bold}
		titles[i] = []string{h.title}
	}
	rows := []core.Row{tableRow(m, cols, titles, 8)}
	for i := range cols {
		cols[i].style = fontstyle.Normal
	}
	for _, it := range items {
		cells := [][]string{{quantity(it.Quantity)}, {it.Description}, {it.Code}, {it.AuxCode}}
		rows = append(rows, tableRow(m, cols, cells, 7))
	}
	return rows
}

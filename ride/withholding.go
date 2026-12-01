package ride

import (
	"io"

	"github.com/johnfercher/maroto/v2/pkg/components/col"
	"github.com/johnfercher/maroto/v2/pkg/components/row"
	"github.com/johnfercher/maroto/v2/pkg/components/text"
	"github.com/johnfercher/maroto/v2/pkg/consts/align"
	"github.com/johnfercher/maroto/v2/pkg/consts/fontstyle"
	"github.com/johnfercher/maroto/v2/pkg/core"
	"github.com/johnfercher/maroto/v2/pkg/props"
	"github.com/shopspring/decimal"

	sri "github.com/nelsonmarro/go_ec_sri"
)

// Withholding writes the RIDE (PDF) of an authorized withholding (07) to w.
// authorizedXML must be the <autorizacion> envelope; a bare receipt is
// refused. The values are the ones printed in the XML.
func Withholding(w io.Writer, authorizedXML []byte, opts Options) error {
	p, err := sri.ParseWithholding(authorizedXML)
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
	wh := p.Withholding
	head := issuerHeader(m, header{title: "COMPROBANTE DE RETENCIÓN", number: documentNumber(wh.Header), issuer: wh.Issuer,
		key: wh.Header.AccessKey, auth: *p.Authorization, logo: logo})
	period := wh.FiscalPeriod.Format("01/2006")
	return render(w, "la retención",
		head,
		partyBlock(m, wh.Supplier, wh.Header.IssueDate, "Período Fiscal: "+period),
		withholdingTable(m, withholdingRowValues(wh, period), money(withheldTotal(wh.Supports))),
		additionalInfoRows(m, wh.Additional),
	)
}

var withholdingColumns = []struct {
	title string
	size  int
}{
	{"Comprobante", 2}, {"Número", 2}, {"Fecha Emisión", 1}, {"Ejercicio Fiscal", 1},
	{"Base Imponible", 1}, {"Impuesto", 1}, {"Código", 1}, {"Porcentaje", 1}, {"Valor Retenido", 2},
}

// withholdingTable draws the header, one row per withholding line of every support document and the total.
func withholdingTable(m *metrics, values [][]string, total string) []core.Row {
	cols := make([]tableCol, len(withholdingColumns))
	titles := make([][]string, len(withholdingColumns))
	for i, h := range withholdingColumns {
		cols[i] = tableCol{span: h.size, align: align.Center, style: fontstyle.Bold}
		titles[i] = []string{h.title}
	}
	rows := []core.Row{tableRow(m, cols, titles, 8)}
	for i := range cols {
		cols[i].style = fontstyle.Normal
	}
	for _, cells := range values {
		entries := make([][]string, len(cells))
		for i, v := range cells {
			entries[i] = []string{v}
		}
		rows = append(rows, tableRow(m, cols, entries, 7))
	}
	return append(rows, row.New(8).Add(
		col.New(10).Add(text.New("TOTAL RETENIDO", props.Text{Style: fontstyle.Bold, Size: 8, Align: align.Right, Top: 2, Right: 2})),
		col.New(2).WithStyle(cellBorder).Add(text.New(total, props.Text{Style: fontstyle.Bold, Size: 8, Align: align.Center, Top: 2})),
	))
}

// withholdingRowValues returns the nine cells printed for each withholding
// line, in column order.
func withholdingRowValues(wh sri.Withholding, period string) [][]string {
	var rows [][]string
	for _, s := range wh.Supports {
		for _, l := range s.Lines {
			rows = append(rows, []string{
				docName(s.DocType), s.Number, formatDate(s.IssueDate), period,
				money(l.Base), taxName(l.Tax), l.Code, quantity(l.Percentage) + " %", money(l.Amount),
			})
		}
	}
	return rows
}

func taxName(t sri.WithholdingTax) string {
	switch t {
	case sri.WithholdingRenta:
		return "RENTA"
	case sri.WithholdingIVA:
		return "IVA"
	case sri.WithholdingISD:
		return "ISD"
	}
	return string(t)
}

// docName is the label of a support document type. The column is narrow, so
// short labels keep each row on one line where they can.
func docName(d sri.DocType) string {
	switch d {
	case sri.DocInvoice:
		return "FACTURA"
	case sri.DocSalesNote:
		return "NOTA DE VENTA"
	case sri.DocPurchaseSettlement:
		return "LIQUIDACIÓN"
	case sri.DocForeignVoucher:
		return "EXTERIOR"
	}
	return string(d)
}

// withheldTotal adds the withheld values as printed in each line of every
// support document.
func withheldTotal(supports []sri.SupportDocument) decimal.Decimal {
	total := decimal.Zero
	for _, s := range supports {
		for _, l := range s.Lines {
			total = total.Add(l.Amount)
		}
	}
	return total
}

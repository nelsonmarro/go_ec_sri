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

	sri "github.com/nelsonmarro/go_ec_sri"
)

// DebitNote writes the RIDE (PDF) of an authorized debit note to w.
// authorizedXML must be the <autorizacion> envelope; a bare receipt is
// refused. The amounts are the ones printed in the XML.
func DebitNote(w io.Writer, authorizedXML []byte, opts Options) error {
	p, err := sri.ParseDebitNote(authorizedXML)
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
	n := p.DebitNote
	head := issuerHeader(m, header{title: "NOTA DE DÉBITO", number: documentNumber(n.Header), issuer: n.Issuer,
		key: n.Header.AccessKey, auth: *p.Authorization, logo: logo})
	return render(w, "la nota de débito",
		head,
		partyBlock(m, n.Buyer, n.Header.IssueDate, ""),
		debitNoteModifiedBlock(n),
		debitReasonsTable(m, n.Reasons),
		bottomBlock(m, n.Additional, n.Payments, debitNoteTotalsRows(p.Totals)),
	)
}

// debitNoteModifiedBlock draws the invoice the debit note modifies.
func debitNoteModifiedBlock(n sri.DebitNote) []core.Row {
	return []core.Row{row.New(16).WithStyle(cellBorder).Add(col.New(12).Add(
		text.New("Comprobante que se modifica", props.Text{Style: fontstyle.Bold, Size: 7, Top: 1, Left: 2}),
		text.New("FACTURA "+n.ModifiedNumber, props.Text{Size: 7, Top: 6, Left: 2}),
		text.New("Fecha de emisión: "+formatDate(n.ModifiedDate), props.Text{Size: 7, Top: 11, Left: 2}),
	))}
}

// debitReasonsTable draws the reasons, one row each with the amount printed
// in the XML; a long reason wraps over as many lines as it needs.
func debitReasonsTable(m *metrics, reasons []sri.DebitReason) []core.Row {
	cols := []tableCol{{span: 10, align: align.Center, style: fontstyle.Bold}, {span: 2, align: align.Center, style: fontstyle.Bold}}
	rows := []core.Row{tableRow(m, cols, [][]string{{"Razón de la modificación"}, {"Valor de la modificación"}}, 8)}
	cols = []tableCol{{span: 10, align: align.Left}, {span: 2, align: align.Right}}
	for _, r := range reasons {
		rows = append(rows, tableRow(m, cols, [][]string{{r.Reason}, {money(r.Amount)}}, 7))
	}
	return rows
}

// debitNoteTotalsRows is totalsRows without the discount row: a debit note
// has no discount.
func debitNoteTotalsRows(t sri.Totals) [][2]string {
	var rows [][2]string
	for _, r := range totalsRows(t, nil) {
		if r[0] != "Total descuento" {
			rows = append(rows, r)
		}
	}
	return rows
}

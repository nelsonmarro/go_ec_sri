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
	logo, err := prepareLogo(opts.Logo)
	if err != nil {
		return err
	}
	n := p.DebitNote
	head := issuerHeader(header{title: "NOTA DE DÉBITO", number: documentNumber(n.Header), issuer: n.Issuer,
		key: n.Header.AccessKey, auth: *p.Authorization, logo: logo})
	return render(w, "la nota de débito",
		head,
		partyBlock(n.Buyer, n.Header.IssueDate, ""),
		debitNoteModifiedBlock(n),
		debitReasonsTable(n.Reasons),
		invoiceTotalsBlock(n.Payments, debitNoteTotalsRows(p.Totals)),
		additionalInfoRows(n.Additional),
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

// debitReasonChars is how many 7 pt characters fit in the reason column.
const debitReasonChars = 60

// debitReasonsTable draws the reasons, one row each with the amount printed
// in the XML; a long reason wraps over as many lines as it needs.
func debitReasonsTable(reasons []sri.DebitReason) []core.Row {
	rows := []core.Row{row.New(8).Add(
		col.New(10).WithStyle(cellBorder).Add(text.New("Razón de la modificación", props.Text{Style: fontstyle.Bold, Size: 7, Align: align.Center, Top: 1})),
		col.New(2).WithStyle(cellBorder).Add(text.New("Valor de la modificación", props.Text{Style: fontstyle.Bold, Size: 7, Align: align.Center, Top: 1})),
	)}
	for _, r := range reasons {
		lines := wrapText(r.Reason, debitReasonChars)
		comps := make([]core.Component, len(lines))
		for i, l := range lines {
			comps[i] = text.New(l, props.Text{Size: 7, Top: 1 + float64(i)*4, Left: 1})
		}
		rows = append(rows, row.New(float64(4*len(lines)+3)).Add(
			col.New(10).WithStyle(cellBorder).Add(comps...),
			col.New(2).WithStyle(cellBorder).Add(text.New(money(r.Amount), props.Text{Size: 7, Align: align.Right, Top: 1, Right: 1})),
		))
	}
	return rows
}

// debitNoteTotalsRows is totalsRows without the discount row: a debit note
// has no discount.
func debitNoteTotalsRows(t sri.Totals) [][2]string {
	var rows [][2]string
	for _, r := range totalsRows(t) {
		if r[0] != "Descuento" {
			rows = append(rows, r)
		}
	}
	return rows
}

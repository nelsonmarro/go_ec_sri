package ride

import (
	"io"

	"github.com/johnfercher/maroto/v2/pkg/components/col"
	"github.com/johnfercher/maroto/v2/pkg/components/row"
	"github.com/johnfercher/maroto/v2/pkg/components/text"
	"github.com/johnfercher/maroto/v2/pkg/consts/fontstyle"
	"github.com/johnfercher/maroto/v2/pkg/core"
	"github.com/johnfercher/maroto/v2/pkg/props"

	sri "github.com/nelsonmarro/go_ec_sri"
)

// CreditNote writes the RIDE (PDF) of an authorized credit note to w.
// authorizedXML must be the <autorizacion> envelope; a bare receipt is
// refused. The amounts are the ones printed in the XML.
func CreditNote(w io.Writer, authorizedXML []byte, opts Options) error {
	p, err := sri.ParseCreditNote(authorizedXML)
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
	cn := p.CreditNote
	head := issuerHeader(m, header{title: "NOTA DE CRÉDITO", number: documentNumber(cn.Header), issuer: cn.Issuer,
		key: cn.Header.AccessKey, auth: *p.Authorization, logo: logo})
	return render(w, "la nota de crédito",
		head,
		partyBlock(m, cn.Buyer, cn.Header.IssueDate, ""),
		modifiedBlock(m, cn),
		itemsTable(m, cn.Lines, p.Totals.Lines),
		bottomBlock(m, cn.Additional, nil, totalsRows(p.Totals, productSubtotals(cn.Lines, p.Totals))),
	)
}

// modifiedBlock draws the invoice the credit note modifies; the reason wraps
// over as many lines as it needs.
func modifiedBlock(m *metrics, cn sri.CreditNote) []core.Row {
	pr := props.Text{Size: 7, Left: 2, Right: 2}
	reason, next := wrapped(m, "Razón de modificación: "+cn.Reason, colWidth(12, pr.Left, pr.Right), pr, 16, 4, 4)
	height := next + 2
	comps := []core.Component{
		text.New("Comprobante que se modifica", props.Text{Style: fontstyle.Bold, Size: 7, Top: 1, Left: 2}),
		text.New("FACTURA "+cn.ModifiedNumber, props.Text{Size: 7, Top: 6, Left: 2}),
		text.New("Fecha de emisión: "+formatDate(cn.ModifiedDate), props.Text{Size: 7, Top: 11, Left: 2}),
	}
	comps = append(comps, reason...)
	return []core.Row{row.New(height).WithStyle(cellBorder).Add(col.New(12).Add(comps...))}
}

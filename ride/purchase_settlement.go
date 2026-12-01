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

// PurchaseSettlement writes the RIDE (PDF) of an authorized purchase
// settlement (liquidación de compra 03) to w. authorizedXML must be the
// <autorizacion> envelope the SRI returns: a bare receipt has no
// authorization number or date and is refused. The amounts are the ones
// printed in the XML. The layout is the invoice's with the supplier in place
// of the buyer. The full name of the document does not fit the authorization
// box at its size, so the box says LIQUIDACIÓN DE COMPRA and a full-width line
// below the issuer block gives the full name.
func PurchaseSettlement(w io.Writer, authorizedXML []byte, opts Options) error {
	p, err := sri.ParsePurchaseSettlement(authorizedXML)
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
	ps := p.PurchaseSettlement
	head := issuerHeader(m, header{title: "LIQUIDACIÓN DE COMPRA", number: documentNumber(ps.Header),
		issuer: ps.Issuer, key: ps.Header.AccessKey, auth: *p.Authorization, logo: logo})
	return render(w, "la liquidación de compra",
		head,
		settlementTitle(),
		partyBlock(m, ps.Supplier, ps.Header.IssueDate, ""),
		itemsTable(m, ps.Lines, p.Totals.Lines),
		reimbursementTable(m, ps.Reimbursements),
		bottomBlock(m, ps.Additional, ps.Payments, totalsRows(p.Totals, productSubtotals(ps.Lines, p.Totals))),
	)
}

// settlementTitle is the full name of the document, centered on its own line.
func settlementTitle() []core.Row {
	return []core.Row{row.New(8).Add(col.New(12).Add(
		text.New("LIQUIDACIÓN DE COMPRA DE BIENES Y PRESTACIÓN DE SERVICIOS",
			props.Text{Style: fontstyle.Bold, Size: 10, Align: align.Center, Top: 2})))}
}

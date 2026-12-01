package ride

import (
	"io"
	"strconv"
	"strings"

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

// Invoice writes the RIDE (PDF) of an authorized invoice to w. authorizedXML
// must be the <autorizacion> envelope the SRI returns: a bare receipt has no
// authorization number or date and is refused. The amounts are the ones
// printed in the XML.
func Invoice(w io.Writer, authorizedXML []byte, opts Options) error {
	p, err := sri.ParseInvoice(authorizedXML)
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
	inv := p.Invoice
	head := issuerHeader(header{title: "FACTURA", number: documentNumber(inv.Header), issuer: inv.Issuer,
		key: inv.Header.AccessKey, auth: *p.Authorization, logo: logo})
	return render(w, "la factura",
		head,
		partyBlock(inv.Buyer, inv.Header.IssueDate, ""),
		itemsTable(inv.Lines, p.Totals.Lines),
		invoiceTotalsBlock(inv.Payments, totalsRows(p.Totals)),
		additionalInfoRows(inv.Additional),
	)
}

var itemColumns = []struct {
	title string
	size  int
	align align.Type
}{
	{"Cód.", 2, align.Left}, {"Descripción", 4, align.Left}, {"Cant.", 1, align.Right},
	{"P. Unitario", 2, align.Right}, {"Descuento", 1, align.Right}, {"Total", 2, align.Right},
}

// descriptionLineChars approximates how many 7 pt characters fit in the description column.
const descriptionLineChars = 36

// itemsTable draws the detail lines; each line's total is the subtotal printed
// in the XML.
func itemsTable(lines []sri.Line, totals []sri.LineTotals) []core.Row {
	header := row.New(8)
	for _, h := range itemColumns {
		header.Add(col.New(h.size).WithStyle(cellBorder).
			Add(text.New(h.title, props.Text{Style: fontstyle.Bold, Size: 7, Align: align.Center, Top: 1})))
	}
	rows := []core.Row{header}
	for i, l := range lines {
		var subtotal decimal.Decimal
		if i < len(totals) {
			subtotal = totals[i].Subtotal
		}
		cells := []string{l.Code, l.Description, quantity(l.Quantity), quantity(l.UnitPrice), money(l.Discount), money(subtotal)}
		n := (len([]rune(l.Description)) + descriptionLineChars - 1) / descriptionLineChars
		if n < 1 {
			n = 1
		}
		line := row.New(float64(3*n + 4))
		for j, v := range cells {
			line.Add(col.New(itemColumns[j].size).WithStyle(cellBorder).
				Add(text.New(v, props.Text{Size: 7, Align: itemColumns[j].align, Top: 1, Left: 1, Right: 1})))
		}
		rows = append(rows, line)
	}
	return rows
}

// vatRows is the order and the labels of the VAT rows: the subtotal label and
// the IVA label ("" when the code has no VAT row).
var vatRows = []struct {
	code     sri.VATCode
	subtotal string
	iva      string
}{
	{sri.VAT15, "Subtotal 15 %", "IVA 15 %"},
	{sri.VAT14, "Subtotal 14 %", "IVA 14 %"},
	{sri.VAT13, "Subtotal 13 %", "IVA 13 %"},
	{sri.VAT12, "Subtotal 12 %", "IVA 12 %"},
	{sri.VAT5, "Subtotal 5 %", "IVA 5 %"},
	{sri.VAT0, "Subtotal 0 %", ""},
	{sri.VATNotSubject, "Subtotal no objeto de IVA", ""},
	{sri.VATExempt, "Subtotal exento de IVA", ""},
	{sri.VATDifferentiated, "Subtotal tarifa especial", "IVA tarifa especial"},
}

// totalsRows returns the label/amount pairs of the totals block, with the
// printed amounts: a subtotal per VAT code the receipt has, the subtotal
// without taxes, the discount, ICE and IRBPNR when present, the IVA of each
// code with a positive rate and the grand total.
func totalsRows(t sri.Totals) [][2]string {
	var rows [][2]string
	has := func(c sri.VATCode) bool {
		for _, v := range t.VAT {
			if v.Code == c {
				return true
			}
		}
		return false
	}
	for _, r := range vatRows {
		if has(r.code) {
			rows = append(rows, [2]string{r.subtotal, money(t.VATBase(r.code))})
		}
	}
	rows = append(rows, [2]string{"Subtotal sin impuestos", money(t.Subtotal)}, [2]string{"Descuento", money(t.Discount)})
	for _, k := range []struct {
		kind  sri.TaxKind
		label string
	}{{sri.TaxICE, "ICE"}, {sri.TaxIRBPNR, "IRBPNR"}} {
		var sum decimal.Decimal
		found := false
		for _, o := range t.OtherTaxes {
			if o.Kind == k.kind {
				sum, found = sum.Add(o.Amount), true
			}
		}
		if found {
			rows = append(rows, [2]string{k.label, money(sum)})
		}
	}
	for _, r := range vatRows {
		if r.iva != "" && has(r.code) {
			rows = append(rows, [2]string{r.iva, money(t.VATOf(r.code))})
		}
	}
	if !t.Tip.IsZero() {
		rows = append(rows, [2]string{"Propina", money(t.Tip)})
	}
	return append(rows, [2]string{"VALOR TOTAL", money(t.Total)})
}

// paymentRows returns the code and name, amount and term of each payment, as
// the Forma de pago / Valor table of annex 2 prints them: «01 - EFECTIVO». An
// unknown code keeps the raw code so it is never mislabeled.
func paymentRows(pays []sri.Payment) [][3]string {
	names := sri.PaymentMethods()
	var rows [][3]string
	for _, p := range pays {
		label := p.Method
		if name, ok := names[p.Method]; ok {
			label = p.Method + " - " + strings.ToUpper(name)
		}
		term := ""
		if p.TermDays > 0 {
			term = strconv.Itoa(p.TermDays) + " días"
		}
		rows = append(rows, [3]string{label, money(p.Amount), term})
	}
	return rows
}

// paymentLabelChars is the width of the Forma de pago column of the payments
// table, in 7 pt capital letters.
const paymentLabelChars = 42

// invoiceTotalsBlock puts the Forma de pago / Valor table on the left and the
// totals on the right.
func invoiceTotalsBlock(pays []sri.Payment, totals [][2]string) []core.Row {
	left := []core.Component{
		text.New("Forma de pago", props.Text{Style: fontstyle.Bold, Size: 7, Top: 1, Left: 2}),
		text.New("Valor", props.Text{Style: fontstyle.Bold, Size: 7, Top: 1, Align: align.Right, Right: 2}),
	}
	y := 6.0
	for _, p := range paymentRows(pays) {
		label := p[0]
		if p[2] != "" {
			label += " (plazo: " + p[2] + ")"
		}
		lines := wrapText(label, paymentLabelChars)
		left = append(left, text.New(p[1], props.Text{Size: 7, Top: y, Align: align.Right, Right: 2}))
		for i, l := range lines {
			left = append(left, text.New(l, props.Text{Size: 7, Top: y + float64(i)*4, Left: 2}))
		}
		y += float64(len(lines))*4 + 1
	}
	height := float64(len(totals)) * 6
	if min := y + 2; height < min {
		height = min
	}
	out := row.New(height)
	out.Add(col.New(6).WithStyle(cellBorder).Add(left...))
	labels, values := totalsColumns(totals)
	out.Add(col.New(4).Add(labels...), col.New(2).WithStyle(cellBorder).Add(values...))
	return []core.Row{out}
}

// totalsColumns lays the totals out as a column of labels and a column of
// values; the last row (the grand total) is bold.
func totalsColumns(totals [][2]string) (labels, values []core.Component) {
	for i, t := range totals {
		style := fontstyle.Normal
		if i == len(totals)-1 {
			style = fontstyle.Bold
		}
		labels = append(labels, text.New(t[0], props.Text{Style: style, Size: 7, Top: 1 + float64(i)*6, Align: align.Right, Right: 2}))
		values = append(values, text.New(t[1], props.Text{Style: style, Size: 7, Top: 1 + float64(i)*6, Align: align.Right, Right: 2}))
	}
	return labels, values
}

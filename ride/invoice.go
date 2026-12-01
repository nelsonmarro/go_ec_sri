package ride

import (
	"io"
	"slices"
	"strconv"

	"github.com/johnfercher/maroto/v2/pkg/components/col"
	"github.com/johnfercher/maroto/v2/pkg/components/line"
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
	m := newMetrics()
	logo, err := prepareLogo(opts.Logo)
	if err != nil {
		return err
	}
	inv := p.Invoice
	head := issuerHeader(m, header{title: "FACTURA", number: documentNumber(inv.Header), issuer: inv.Issuer,
		key: inv.Header.AccessKey, auth: *p.Authorization, logo: logo})
	guide := ""
	if inv.DeliveryGuideNumber != "" {
		guide = "Guía Remisión: " + inv.DeliveryGuideNumber
	}
	return render(w, "la factura",
		head,
		partyBlock(m, inv.Buyer, inv.Header.IssueDate, guide),
		exportBlock(m, inv.Export),
		itemsTable(m, inv.Lines, p.Totals.Lines),
		reimbursementTable(m, inv.Reimbursements),
		bottomBlock(m, inv.Additional, inv.Payments, invoiceTotalsRows(inv, p.Totals)),
	)
}

// countryLabel prints a country as «593 - ECUADOR»; a code the catalog does
// not know is printed as it is.
func countryLabel(code string) string {
	if name, ok := sri.Countries()[code]; ok {
		return code + " - " + name
	}
	return code
}

// exportBlock draws the «Comercio exterior» box of an export invoice under the
// buyer: Incoterms, place and ports on the left, countries on the right. It
// returns no rows for a local sale.
func exportBlock(m *metrics, e *sri.Export) []core.Row {
	if e == nil {
		return nil
	}
	entry := func(label, value string) string {
		if value == "" {
			return ""
		}
		return label + ": " + value
	}
	leftEntries := []string{
		entry("Incoterm", e.Incoterm), entry("Incoterm total sin impuestos", e.TotalIncoterm),
		entry("Lugar del Incoterm", e.IncotermPlace), entry("Puerto de embarque", e.LoadingPort), entry("Puerto de destino", e.DestinationPort),
	}
	rightEntries := []string{
		entry("País de origen", countryLabel(e.OriginCountry)),
		entry("País de destino", countryLabelOrEmpty(e.DestinationCountry)),
		entry("País de adquisición", countryLabelOrEmpty(e.AcquisitionCountry)),
	}
	pr := props.Text{Size: 7, Left: 2, Right: 2}
	side := func(span int, y float64, entries []string) ([]core.Component, float64) {
		var comps []core.Component
		for _, s := range entries {
			if s == "" {
				continue
			}
			var c []core.Component
			c, y = wrapped(m, s, colWidth(span, pr.Left, pr.Right), pr, y, 4, 4)
			comps = append(comps, c...)
		}
		return comps, y
	}
	left, yl := side(6, 6, leftEntries)
	right, yr := side(6, 6, rightEntries)
	title := text.New("Comercio exterior", props.Text{Style: fontstyle.Bold, Size: 7, Top: 1, Left: 2})
	left = append([]core.Component{title}, left...)
	return []core.Row{row.New(max(yl, yr)+3).WithStyle(cellBorder).Add(col.New(6).Add(left...), col.New(6).Add(right...))}
}

func countryLabelOrEmpty(code string) string {
	if code == "" {
		return ""
	}
	return countryLabel(code)
}

// reimbursementCells are the cells of one voucher of the reimbursement table:
// identification, document (type and number), date, base, tax and total. The
// base and the tax add every tax of the voucher, as the XML totals do.
func reimbursementCells(r sri.Reimbursement) []string {
	base, tax := sri.ReimbursementTotals([]sri.Reimbursement{r})
	return []string{r.SupplierID, docName(r.DocType) + " " + r.Number, formatDate(r.IssueDate), money(base), money(tax), money(base.Add(tax))}
}

// reimbursementTable draws the «Comprobantes de reembolso» table under the
// detail of an invoice or a purchase settlement: one row per voucher. It
// returns no rows when there are none.
func reimbursementTable(m *metrics, rs []sri.Reimbursement) []core.Row {
	if len(rs) == 0 {
		return nil
	}
	spans := []int{2, 3, 2, 2, 1, 2}
	titles := []string{"Identificación", "Documento", "Fecha", "Base imponible", "Impuesto", "Total"}
	head := make([]tableCol, len(spans))
	body := make([]tableCol, len(spans))
	headCells := make([][]string, len(spans))
	for i, sp := range spans {
		head[i] = tableCol{span: sp, align: align.Center, style: fontstyle.Bold}
		a := align.Left
		if i >= 3 {
			a = align.Right
		}
		body[i] = tableCol{span: sp, align: a}
		headCells[i] = []string{titles[i]}
	}
	rows := []core.Row{
		row.New(7).WithStyle(cellBorder).Add(col.New(12).Add(
			text.New("Comprobantes de reembolso", props.Text{Style: fontstyle.Bold, Size: 7, Top: 2, Left: 2}))),
		tableRow(m, head, headCells, 8),
	}
	for _, r := range rs {
		cells := reimbursementCells(r)
		entries := make([][]string, len(cells))
		for i, c := range cells {
			entries[i] = []string{c}
		}
		rows = append(rows, tableRow(m, body, entries, 7))
	}
	return rows
}

// invoiceTotalsRows are the totals rows of an invoice: the common ones and, for
// an export, the four charges (freight, insurance, customs and other
// transport) right before the grand total.
func invoiceTotalsRows(inv sri.Invoice, t sri.Totals) [][2]string {
	rows := totalsRows(t, productSubtotals(inv.Lines, t))
	e := inv.Export
	if e == nil {
		return rows
	}
	last := len(rows) - 1
	charges := [][2]string{
		{"Flete internacional", money(e.Freight)}, {"Seguro internacional", money(e.Insurance)},
		{"Gastos aduaneros", money(e.Customs)}, {"Otros gastos de transporte", money(e.OtherTransport)},
	}
	return append(append(slices.Clone(rows[:last]), charges...), rows[last])
}

// detailSpans are the widths, in twelfths, of the columns of the detail table
// (annex 2): Cód. Principal, [Cód. Auxiliar], Cantidad, Descripción,
// [Detalle adicional], Precio unitario, Descuento, Precio total. The brackets
// are the columns that appear only when some line has the data.
func detailSpans(aux, details bool) []int {
	switch {
	case aux && details:
		return []int{1, 1, 1, 3, 2, 1, 1, 2}
	case aux:
		return []int{2, 2, 1, 3, 1, 1, 2}
	case details:
		return []int{2, 1, 3, 2, 1, 1, 2}
	}
	return []int{2, 1, 4, 2, 1, 2}
}

// detailColumns returns the columns of the detail table and their titles.
func detailColumns(aux, details bool) ([]tableCol, []string) {
	spans := detailSpans(aux, details)
	type column struct {
		title string
		align align.Type
	}
	all := []column{{"Cód. Principal", align.Left}}
	if aux {
		all = append(all, column{"Cód. Auxiliar", align.Left})
	}
	all = append(all, column{"Cantidad", align.Right}, column{"Descripción", align.Left})
	if details {
		all = append(all, column{"Detalle adicional", align.Left})
	}
	all = append(all, column{"Precio unitario", align.Right}, column{"Descuento", align.Right}, column{"Precio total", align.Right})
	cols := make([]tableCol, len(all))
	titles := make([]string, len(all))
	for i, c := range all {
		cols[i] = tableCol{span: spans[i], align: c.align}
		titles[i] = c.title
	}
	return cols, titles
}

// quantityWithUnit prints the quantity followed by its unit of measure when
// the line has one: «100.00 KG».
func quantityWithUnit(l sri.Line) string {
	if l.Unit == "" {
		return quantity(l.Quantity)
	}
	return quantity(l.Quantity) + " " + l.Unit
}

// itemsTable draws the detail lines; each line's total is the subtotal printed
// in the XML. The auxiliary code and the additional detail columns appear only
// when some line has them; every cell wraps to its column and the row takes
// the height of its tallest cell.
func itemsTable(m *metrics, lines []sri.Line, totals []sri.LineTotals) []core.Row {
	var aux, details bool
	for _, l := range lines {
		aux = aux || l.AuxCode != ""
		details = details || len(l.Details) > 0
	}
	cols, titles := detailColumns(aux, details)
	head := slices.Clone(cols)
	headCells := make([][]string, len(cols))
	for i := range head {
		head[i].align = align.Center
		head[i].style = fontstyle.Bold
		headCells[i] = []string{titles[i]}
	}
	rows := []core.Row{tableRow(m, head, headCells, 8)}
	for i, l := range lines {
		var subtotal decimal.Decimal
		if i < len(totals) {
			subtotal = totals[i].Subtotal
		}
		cells := [][]string{{l.Code}}
		if aux {
			cells = append(cells, []string{l.AuxCode})
		}
		cells = append(cells, []string{quantityWithUnit(l)}, []string{l.Description})
		if details {
			var entries []string
			for _, d := range l.Details {
				entries = append(entries, d.Name+": "+d.Value)
			}
			cells = append(cells, entries)
		}
		cells = append(cells, []string{quantity(l.UnitPrice)}, []string{money(l.Discount)}, []string{money(subtotal)})
		rows = append(rows, tableRow(m, cols, cells, 7))
	}
	return rows
}

// productSubtotals adds, per IVA code, the totals of the lines without the
// ICE: the «Subtotal 15 %» row of the RIDE is the sum of the products (FT
// tabla 21), while the VAT base printed in the XML includes the ICE.
func productSubtotals(lines []sri.Line, t sri.Totals) map[sri.VATCode]decimal.Decimal {
	out := map[sri.VATCode]decimal.Decimal{}
	for i, l := range lines {
		if i < len(t.Lines) {
			out[l.VAT] = out[l.VAT].Add(t.Lines[i].Subtotal)
		}
	}
	return out
}

// spreadICE gives the product subtotal of each IVA code when the lines are
// not known (a debit note): the ICE is taken out of the bases in the order of
// the rows until it is used up. It is a guess when there is more than one
// rate, so totalsRows does not use it then (it prints the bases instead).
func spreadICE(t sri.Totals) map[sri.VATCode]decimal.Decimal {
	rest := t.OtherTax(sri.TaxICE)
	out := map[sri.VATCode]decimal.Decimal{}
	for _, r := range vatRows {
		base := t.VATBase(r.code)
		cut := decimal.Min(rest, base)
		out[r.code] = base.Sub(cut)
		rest = rest.Sub(cut)
	}
	return out
}

// vatRows is the order and the labels of the VAT rows: the subtotal label and
// the IVA label ("" when the code has no VAT row).
var vatRows = []struct {
	code     sri.VATCode
	subtotal string
	iva      string
	base     string // label of the base as printed in the XML (ICE included)
}{
	{sri.VAT15, "Subtotal 15 %", "IVA 15 %", "Base imponible IVA 15 %"},
	{sri.VAT14, "Subtotal 14 %", "IVA 14 %", "Base imponible IVA 14 %"},
	{sri.VAT13, "Subtotal 13 %", "IVA 13 %", "Base imponible IVA 13 %"},
	{sri.VAT12, "Subtotal 12 %", "IVA 12 %", "Base imponible IVA 12 %"},
	{sri.VAT5, "Subtotal 5 %", "IVA 5 %", "Base imponible IVA 5 %"},
	{sri.VAT0, "Subtotal 0 %", "", "Base imponible IVA 0 %"},
	{sri.VATNotSubject, "Subtotal no objeto de IVA", "", "Base imponible no objeto de IVA"},
	{sri.VATExempt, "Subtotal exento de IVA", "", "Base imponible exento de IVA"},
	{sri.VATDifferentiated, "Subtotal tarifa especial", "IVA tarifa especial", "Base imponible tarifa especial"},
}

// totalsRows returns the label/amount pairs of the totals block, in the order
// of annex 2: a subtotal per VAT code the receipt has (the sum of the
// products, without the ICE), the subtotal without taxes, the total discount,
// the ICE, the IVA of each code with a positive rate, the IRBPNR, the tip and
// the grand total. Only the rows with data appear. products is the product
// subtotal of each IVA code (productSubtotals); nil spreads the ICE over the
// bases, which is what a receipt without lines (a debit note) has.
func totalsRows(t sri.Totals, products map[sri.VATCode]decimal.Decimal) [][2]string {
	// A receipt without lines (a debit note) with ICE and more than one rate
	// cannot tell which rate the ICE belongs to: it prints the bases as the
	// XML has them, ICE included, under their own label.
	printBases := products == nil && len(t.VAT) > 1 && !t.OtherTax(sri.TaxICE).IsZero()
	if products == nil {
		products = spreadICE(t)
	}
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
		if !has(r.code) {
			continue
		}
		if printBases {
			rows = append(rows, [2]string{r.base, money(t.VATBase(r.code))})
			continue
		}
		sub, ok := products[r.code]
		if !ok {
			sub = t.VATBase(r.code)
		}
		rows = append(rows, [2]string{r.subtotal, money(sub)})
	}
	rows = append(rows, [2]string{"Subtotal sin impuestos", money(t.Subtotal)}, [2]string{"Total descuento", money(t.Discount)})
	otherTax := func(kind sri.TaxKind, label string) {
		var sum decimal.Decimal
		found := false
		for _, o := range t.OtherTaxes {
			if o.Kind == kind {
				sum, found = sum.Add(o.Amount), true
			}
		}
		if found {
			rows = append(rows, [2]string{label, money(sum)})
		}
	}
	otherTax(sri.TaxICE, "ICE")
	for _, r := range vatRows {
		if r.iva != "" && has(r.code) {
			rows = append(rows, [2]string{r.iva, money(t.VATOf(r.code))})
		}
	}
	otherTax(sri.TaxIRBPNR, "IRBPNR")
	if !t.Tip.IsZero() {
		rows = append(rows, [2]string{"Propina", money(t.Tip)})
	}
	return append(rows, [2]string{"VALOR TOTAL", money(t.Total)})
}

// paymentRows returns the code and name, amount and term of each payment, as
// the Forma de pago / Valor table of annex 2 prints them: «01 - SIN UTILIZACION DEL SISTEMA FINANCIERO». An
// unknown code keeps the raw code so it is never mislabeled.
func paymentRows(pays []sri.Payment) [][3]string {
	names := sri.PaymentMethods()
	var rows [][3]string
	for _, p := range pays {
		label := p.Method
		if name, ok := names[p.Method]; ok {
			label = p.Method + " - " + name
		}
		term := ""
		if p.TermDays > 0 {
			term = strconv.Itoa(p.TermDays) + " días"
		}
		rows = append(rows, [3]string{label, money(p.Amount), term})
	}
	return rows
}

// Widths of the bottom block, in twelfths: the left side (additional
// information and payments) and the totals (labels and amounts).
const (
	bottomLeftSpan   = 7
	totalsLabelSpan  = 3
	totalsValueSpan  = 2
	paymentValueSize = 18.0 // mm the amount of a payment takes on its line
)

// sideMargin is how much taller than the totals the left side of the bottom
// block may be and still sit beside them (mm). maroto cannot split a row, so a
// side-by-side row must fit a page; beyond this budget the left content goes
// below the totals as full-width rows that can continue on the next page.
const sideMargin = 20.0

// bottomLeft lays «Información adicional» and «Forma de pago / Valor» out in
// the narrow left column and returns its components, the tops of the
// dividers and the height it needs.
func bottomLeft(m *metrics, fields []sri.AdditionalField, pays []sri.Payment) (left []core.Component, dividers []float64, height float64) {
	y := 0.0
	if len(fields) > 0 {
		left = append(left, text.New("Información adicional", props.Text{Style: fontstyle.Bold, Size: 7, Top: 1, Left: 2}))
		y = 6
		for _, f := range fields {
			pr := props.Text{Size: 7, Left: 2, Right: 2}
			var comps []core.Component
			comps, y = wrapped(m, f.Name+": "+f.Value, colWidth(bottomLeftSpan, pr.Left, pr.Right), pr, y, 4, 4)
			left = append(left, comps...)
		}
		y += 1
	}
	if len(pays) > 0 {
		if len(fields) > 0 {
			dividers = append(dividers, y)
		}
		left = append(left,
			text.New("Forma de pago", props.Text{Style: fontstyle.Bold, Size: 7, Top: y + 1, Left: 2}),
			text.New("Valor", props.Text{Style: fontstyle.Bold, Size: 7, Top: y + 1, Align: align.Right, Right: 2}))
		y += 6
		for _, p := range paymentRows(pays) {
			pr := props.Text{Size: 7, Left: 2, Right: 2 + paymentValueSize}
			left = append(left, text.New(p[1], props.Text{Size: 7, Top: y, Align: align.Right, Right: 2}))
			var comps []core.Component
			comps, y = wrapped(m, paymentLabel(p), colWidth(bottomLeftSpan, pr.Left, pr.Right), pr, y, 4, 5)
			left = append(left, comps...)
		}
	}
	return left, dividers, y + 2
}

// paymentLabel is the text of a payment line: the method and, when it has
// one, its term.
func paymentLabel(p [3]string) string {
	if p[2] == "" {
		return p[0]
	}
	return p[0] + " (plazo: " + p[2] + ")"
}

// bottomBlock is the block under the detail table, as in annex 2: on the
// left «Información adicional» (when there are fields) and under it «Forma de
// pago / Valor» (when there are payments); on the right the totals. The row
// is as tall as its taller side.
//
// The left side sits beside the totals only while its measured height is at
// most the totals' height plus sideMargin. Otherwise the totals stand alone
// (right-aligned) and the content that does not fit goes below as full-width
// rows, one per field or payment, so it can run over to the next page and
// nothing is cut: first both blocks together; if they do not fit, the
// payments beside the totals when they alone do, and the fields below.
func bottomBlock(m *metrics, fields []sri.AdditionalField, pays []sri.Payment, totals [][2]string) []core.Row {
	budget := float64(len(totals))*6 + sideMargin
	sideFields, sidePays := fields, pays
	var belowFields []sri.AdditionalField
	var belowPays []sri.Payment
	if _, _, h := bottomLeft(m, fields, pays); h > budget {
		sideFields, belowFields = nil, fields
		if _, _, h := bottomLeft(m, nil, pays); h > budget {
			sidePays, belowPays = nil, pays
		}
	}
	rows := []core.Row{sideRow(m, sideFields, sidePays, totals)}
	if below := additionalInfoRows(m, belowFields); len(below) > 0 {
		rows = append(rows, row.New(2))
		rows = append(rows, below...)
	}
	if below := paymentsTable(m, belowPays); len(below) > 0 {
		rows = append(rows, row.New(2))
		rows = append(rows, below...)
	}
	return rows
}

// sideRow is the row with the left side (fields and payments, either may be
// empty) beside the totals.
func sideRow(m *metrics, fields []sri.AdditionalField, pays []sri.Payment, totals [][2]string) core.Row {
	left, dividers, h := bottomLeft(m, fields, pays)
	height := max(float64(len(totals))*6, h)
	for _, d := range dividers {
		left = append(left, line.New(props.Line{OffsetPercent: d / height * 100, SizePercent: 100, Thickness: 0.1}))
	}
	out := row.New(height)
	if len(left) > 0 {
		out.Add(col.New(bottomLeftSpan).WithStyle(cellBorder).Add(left...))
	} else {
		out.Add(col.New(bottomLeftSpan))
	}
	labels, values := totalsColumns(totals)
	return out.Add(col.New(totalsLabelSpan).Add(labels...), col.New(totalsValueSpan).WithStyle(cellBorder).Add(values...))
}

// paymentsTable is «Forma de pago / Valor» as full-width rows, one per
// payment, for when the payments do not fit beside the totals.
func paymentsTable(m *metrics, pays []sri.Payment) []core.Row {
	if len(pays) == 0 {
		return nil
	}
	head := []tableCol{{span: 10, align: align.Left, style: fontstyle.Bold}, {span: 2, align: align.Right, style: fontstyle.Bold}}
	body := []tableCol{{span: 10, align: align.Left}, {span: 2, align: align.Right}}
	rows := []core.Row{tableRow(m, head, [][]string{{"Forma de pago"}, {"Valor"}}, 7)}
	for _, p := range paymentRows(pays) {
		rows = append(rows, tableRow(m, body, [][]string{{paymentLabel(p)}, {p[1]}}, 7))
	}
	return rows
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

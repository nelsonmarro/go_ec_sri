package sri

import (
	"encoding/xml"
	"reflect"
	"strconv"
	"strings"

	"github.com/shopspring/decimal"
)

// What Parsed….Unmodeled says, as a contract. The slice holds two kinds of
// strings, both stable so that callers can match them, and it is nil when
// there is nothing to report.
//
// Element paths: the elements of the receipt that its XSD defines (or any
// other system writes) and that the library does not model. A path is the
// local names of the elements (the namespace prefix is dropped) from the
// root's children down, joined with "/"; the document root itself is omitted
// and there is no leading "/". For example "infoFactura/totalSubsidio",
// "detalles/detalle/precioSinSubsidio" or
// "docsSustento/docSustento/retenciones/retencion/dividendos". The paths come
// in document order of their first occurrence, one entry per distinct path
// (repetitions collapse), and only the outermost unknown element of a subtree
// is listed, not its children. A root-level Signature in the XML-DSig
// namespace (http://www.w3.org/2000/09/xmldsig#), with everything under it,
// is skipped; a Signature in another or no namespace is reported. The set a
// reader knows is derived from the same XML structures the writers use, so
// what the library issues never appears here. An empty reembolsos block is
// listed as "reembolsos", and the compensations of a reimbursement voucher as
// "reembolsos/reembolsoDetalle/compensacionesReembolso".
//
// Both Unmodeled and Reproducible assume an input that is valid against the
// SRI schema, as every authorized receipt is. A document that breaks the
// schema is not judged in general: only the cheap case of a single-value
// element repeated under one parent with different values (the reader keeps
// the last one) is flagged, as UnmodeledNoteValueNotKept.
//
// A reproducible re-issue is the same content, not the same bytes. These
// differences are accepted and do not make Reproducible false: the spelling of
// a number (1.5 and 1.50), spaces around a value, the id attribute, an empty
// optional element and an absent one, the order of sibling elements, a 1.0.0
// guide that is issued as 1.1.0, and values the library always derives and
// prints: propina and the export charges as 0.00 when absent, and codDocReemb
// 41 with the three reimbursement totals when there are reimbursements.
//
// Notes come after the paths, for what is read but would not be issued again
// as it was. They are the Unmodeled… constants below. The "note:" prefix is
// reserved for them: no element path can contain ":" (a name with a colon is
// never listed as such), so a note cannot be mistaken for a path.
const (
	// UnmodeledNoteExportWithoutComercioExterior marks an invoice that has
	// elements of the export block (incoTermFactura, lugarIncoTerm, paisOrigen,
	// puertoEmbarque, puertoDestino, paisDestino, paisAdquisicion,
	// incoTermTotalSinImpuestos, fleteInternacional, seguroInternacional,
	// gastosAduaneros or gastosTransporteOtros) but no comercioExterior, so
	// Invoice.Export is nil and those elements are dropped.
	UnmodeledNoteExportWithoutComercioExterior = "note:export-elements-without-comercioExterior"
	// UnmodeledNoteCreditNoteVATNotKept marks a credit note whose printed VAT is
	// not the one re-issuing prints, because it is not in ExactVAT (it is more
	// than one cent away from the computed one, or over a different base).
	UnmodeledNoteCreditNoteVATNotKept = "note:credit-note-printed-vat-not-kept"
	// UnmodeledNoteCreditNoteLineVATSpread marks a credit note whose printed VAT
	// on the lines is not the spread the library makes of the VAT of each rate.
	UnmodeledNoteCreditNoteLineVATSpread = "note:credit-note-line-vat-spread-differs"
	// UnmodeledNoteDebitNoteVATDiffers marks a debit note whose printed VAT is
	// not base × rate, which is what re-issuing prints.
	UnmodeledNoteDebitNoteVATDiffers = "note:debit-note-printed-vat-differs"
	// UnmodeledNoteWithholdingSupportSubtotal marks a withholding whose printed
	// totalSinImpuestos of a support document is not SupportDocument.Subtotal()
	// (for example an ICE inside the VAT base without an entry of its own), or is
	// not a number.
	UnmodeledNoteWithholdingSupportSubtotal = "note:withholding-support-subtotal-differs"
	// UnmodeledNoteTotalsDiffer marks an invoice, credit note, debit note or
	// purchase settlement whose printed totals (subtotal, discount, VAT, ICE and
	// IRBPNR entries, tip, export charges or total) or the totals of one of its
	// lines (including its VAT) are not what the parsed value computes, so
	// re-issuing prints other amounts; a cause that a more specific note above
	// reports is not repeated here.
	UnmodeledNoteTotalsDiffer = "note:printed-totals-differ"
	// UnmodeledNoteValueNotKept marks a receipt with a value that is read but
	// that re-issuing prints differently: a moneda other than DOLAR, a
	// contribuyenteRimpe legend that is not one of annex 22, a tipoEmision,
	// SI/NO flag, comercioExterior or pagoLocExt that is not the one the library
	// writes, a payment term that is not in days, foreign-payment fields beside
	// a local payment, a printed VAT tarifa that is not the rate of its code
	// (re-issuing prints the catalog rate, also for code 8), an empty item code
	// (re-issuing prints GEN), a delivery guide support without codDocSustento
	// (re-issuing prints 01), a single-value element repeated with another value
	// (the reader keeps the last) or text with irregular whitespace (the writers
	// collapse it).
	UnmodeledNoteValueNotKept = "note:value-not-kept-on-reissue"
	// UnmodeledNoteWithholdingImpuestosBesideDocsSustento marks a withholding
	// with an impuestos block next to docsSustento: only the docsSustento are
	// read.
	UnmodeledNoteWithholdingImpuestosBesideDocsSustento = "note:withholding-impuestos-beside-docsSustento"
)

const xmlDSigNamespace = "http://www.w3.org/2000/09/xmldsig#"

// Reproducible reports that issuing the parsed value again reproduces what was
// read: Unmodeled is empty and the value passes Validate (so a receipt the
// writers refuse, such as a 1.0.0 or ISD withholding, is not reproducible). A
// zero value is not reproducible: it does not validate. It assumes input that
// is valid against the SRI schema (an authorized receipt always is) and
// accepts the differences listed with the Unmodeled notes above: number
// spelling, surrounding spaces, the id attribute, empty or absent optional
// elements, sibling order, 1.0.0 guide issued as 1.1.0 and the derived values
// (propina and export charges 0.00, codDocReemb 41 and the reimbursement
// totals).
func (p ParsedInvoice) Reproducible() bool {
	return len(p.Unmodeled) == 0 && p.Invoice.Validate() == nil
}

// Reproducible reports that issuing the parsed value again reproduces what was
// read: Unmodeled is empty and the value passes Validate. A zero value is not
// reproducible: it does not validate.
func (p ParsedCreditNote) Reproducible() bool {
	return len(p.Unmodeled) == 0 && p.CreditNote.Validate() == nil
}

// Reproducible reports that issuing the parsed value again reproduces what was
// read: Unmodeled is empty and the value passes Validate. A zero value is not
// reproducible: it does not validate.
func (p ParsedDebitNote) Reproducible() bool {
	return len(p.Unmodeled) == 0 && p.DebitNote.Validate() == nil
}

// Reproducible reports that issuing the parsed value again reproduces what was
// read: Unmodeled is empty and the value passes Validate. A zero value is not
// reproducible: it does not validate.
func (p ParsedPurchaseSettlement) Reproducible() bool {
	return len(p.Unmodeled) == 0 && p.PurchaseSettlement.Validate() == nil
}

// Reproducible reports that issuing the parsed value again reproduces what was
// read: Unmodeled is empty and the value passes Validate. A zero value is not
// reproducible: it does not validate.
func (p ParsedDeliveryGuide) Reproducible() bool {
	return len(p.Unmodeled) == 0 && p.DeliveryGuide.Validate() == nil
}

// Reproducible reports that issuing the parsed value again reproduces what was
// read: Unmodeled is empty and the value passes Validate (so a 1.0.0 or ISD
// withholding, which the writer refuses, is not reproducible). A zero value is
// not reproducible: it does not validate.
func (p ParsedWithholding) Reproducible() bool {
	return len(p.Unmodeled) == 0 && p.Withholding.Validate() == nil
}

// knownElements is the set of paths a reader knows, with the paths of the
// wrappers on the way to them.
type knownElements map[string]bool // "*path" says that path is read as a list

// knownPaths derives the paths from the xml tags of a reading structure
// (attributes and character data are not elements).
func knownPaths(root reflect.Type, notModelled ...string) knownElements {
	k := knownElements{}
	k.collect(root, "")
	for _, p := range notModelled {
		delete(k, p)
	}
	return k
}

func (k knownElements) collect(t reflect.Type, prefix string) {
	for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return
	}
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		tag, ok := f.Tag.Lookup("xml")
		if !ok {
			if f.Anonymous { // an embedded structure flattens into its parent
				k.collect(f.Type, prefix)
			}
			continue
		}
		name, opts, _ := strings.Cut(tag, ",")
		if name == "" || name == "-" || strings.Contains(opts, "attr") || strings.Contains(opts, "chardata") ||
			strings.Contains(opts, "innerxml") || strings.Contains(opts, "comment") {
			continue
		}
		path := prefix
		segs := strings.Split(name, ">")
		for n, seg := range segs {
			if path != "" {
				path += "/"
			}
			path += seg
			k[path] = true
			// "*" marks a path the reader keeps as a list: it may repeat.
			if n == len(segs)-1 && f.Type.Kind() == reflect.Slice {
				k["*"+path] = true
			}
		}
		k.collect(f.Type, path)
	}
}

// The known elements of each reader. compensacionesReembolso is in the shared
// reimbursement structure (the readers used to refuse it) but is not modelled.
var (
	notModelledPaths = []string{"reembolsos/reembolsoDetalle/compensacionesReembolso"}

	knownInvoice            = knownPaths(reflect.TypeOf(readInvoice{}), notModelledPaths...)
	knownCreditNote         = knownPaths(reflect.TypeOf(readCreditNote{}))
	knownDebitNote          = knownPaths(reflect.TypeOf(readDebitNote{}))
	knownPurchaseSettlement = knownPaths(reflect.TypeOf(readPurchaseSettlement{}), notModelledPaths...)
	knownDeliveryGuide      = knownPaths(reflect.TypeOf(readDeliveryGuide{}))
	knownWithholding        = knownPaths(reflect.TypeOf(readWithholding{}))
)

// unmodeledElements walks the receipt (without its envelope) once and returns
// the paths of the elements outside known, in document order and without
// repeats; then it appends the notes, also without repeats.
func unmodeledElements(env envelope, known knownElements, notes ...string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(s string) {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	type frame struct {
		path     string
		children int
		text     strings.Builder
		leaves   map[string]string // text of the single-value children seen
	}
	var stack []*frame
	skip := 0 // depth inside an unknown or signature subtree
	irregular, repeated := false, false
	dec := newDecoder(env.body, env.convert)
	for {
		tok, err := dec.Token()
		if err != nil {
			break // io.EOF, or a receipt that already decoded: nothing more to say
		}
		switch tok := tok.(type) {
		case xml.StartElement:
			if skip > 0 {
				skip++
				continue
			}
			if len(stack) == 0 { // the root element does not count
				stack = append(stack, &frame{})
				continue
			}
			path := tok.Name.Local
			if parent := stack[len(stack)-1].path; parent != "" {
				path = parent + "/" + path
			}
			if tok.Name.Local == "Signature" && tok.Name.Space == xmlDSigNamespace && len(stack) == 1 {
				skip = 1
				continue
			}
			if !known[path] {
				add(path)
				skip = 1
				continue
			}
			stack[len(stack)-1].children++
			stack = append(stack, &frame{path: path})
		case xml.CharData:
			if t := trim(string(tok)); skip == 0 && len(stack) > 0 && t != normalizeText(t) {
				irregular = true
			}
			if skip == 0 && len(stack) > 0 {
				stack[len(stack)-1].text.Write(tok)
			}
		case xml.EndElement:
			if skip > 0 {
				skip--
				continue
			}
			top := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if top.path == "reembolsos" && top.children == 0 {
				add(top.path)
			}
			// A single-value element that repeats under one parent with another
			// value: the reader keeps the last, so the first one is lost.
			if top.children == 0 && !known["*"+top.path] && len(stack) > 0 {
				parent := stack[len(stack)-1]
				name := top.path[strings.LastIndex(top.path, "/")+1:]
				text := trim(top.text.String())
				if prev, ok := parent.leaves[name]; ok && prev != text {
					repeated = true
				} else if !ok {
					if parent.leaves == nil {
						parent.leaves = map[string]string{}
					}
					parent.leaves[name] = text
				}
			}
		}
	}
	for _, n := range notes {
		add(n)
	}
	if irregular || repeated { // the writers collapse the whitespace of a text; a repeated value keeps one
		add(UnmodeledNoteValueNotKept)
	}
	return out
}

// exportElementsWithoutBlock reports whether the invoice info carries an
// element of the export block without comercioExterior.
func exportElementsWithoutBlock(fi *xmlInvoiceInfo) bool {
	if trim(fi.ComercioExterior) != "" {
		return false
	}
	for _, s := range []string{fi.IncoTermFactura, fi.LugarIncoTerm, fi.PaisOrigen, fi.PuertoEmbarque, fi.PuertoDestino,
		fi.PaisDestino, fi.PaisAdquisicion, fi.IncoTermTotalSinImpuestos, fi.FleteInternacional, fi.SeguroInternacional,
		fi.GastosAduaneros, fi.GastosTransporteOtros} {
		if trim(s) != "" {
			return true
		}
	}
	return false
}

// creditNoteDiffers compares what the credit note prints with what its
// re-issue prints (cn must have ExactVAT already): the VAT of each rate, and
// the base and VAT of each line.
func creditNoteDiffers(cn CreditNote, printed Totals) (vat, spread bool) {
	computed := cn.Totals()
	codes := map[VATCode]bool{}
	for _, v := range printed.VAT {
		codes[v.Code] = true
	}
	for _, v := range computed.VAT {
		codes[v.Code] = true
	}
	for c := range codes {
		if !printed.VATBase(c).Equal(computed.VATBase(c)) || !printed.VATOf(c).Equal(computed.VATOf(c)) {
			vat = true
		}
	}
	if len(printed.Lines) != len(computed.Lines) {
		return vat, true
	}
	for i, l := range printed.Lines {
		if !l.IVA.Equal(computed.Lines[i].IVA) || !l.VATBase.Equal(computed.Lines[i].VATBase) {
			spread = true
		}
	}
	return vat, spread
}

// debitNoteVATDiffers reports a printed VAT that is not base × rate.
func debitNoteVATDiffers(n DebitNote, printed Totals) bool {
	computed := n.Totals()
	for _, v := range printed.VAT {
		if !v.Amount.Equal(computed.VATOf(v.Code)) {
			return true
		}
	}
	return false
}

// supportSubtotalDiffers reports a printed totalSinImpuestos of a support
// document that is not its Subtotal(); text that is not a number counts.
func supportSubtotalDiffers(printed string, s SupportDocument) bool {
	d, err := decimal.NewFromString(trim(printed))
	return err != nil || !d.Equal(s.Subtotal())
}

// totalsScope says what totalsDiffer compares beyond the amounts every
// document prints.
type totalsScope struct {
	discount bool // the document prints the total discount
	vat      bool // compare base and amount of each VAT entry (a specific note covers them otherwise)
	lineVAT  bool // compare the VAT base and the VAT of each line (idem)
	total    bool // compare the whole total; otherwise the total without the VAT
}

// vatMerged reports that readTaxTotals summed several printed entries of one
// VAT code into one: re-issuing prints a single entry.
func vatMerged(taxes []taxTotal, t Totals) bool {
	n := 0
	for _, tax := range taxes {
		if kind, _ := classifyTax(tax.Codigo, tax.CodigoPorcentaje); kind == TaxVAT {
			n++
		}
	}
	return n != len(t.VAT)
}

// totalsDiffer reports that the printed totals are not what the computed ones
// (those a re-issue prints) are, entry by entry.
func totalsDiffer(printed, computed Totals, merged bool, s totalsScope) bool {
	if merged || !printed.Subtotal.Equal(computed.Subtotal) || !printed.Tip.Equal(computed.Tip) ||
		!printed.ExportCharges.Equal(computed.ExportCharges) || len(printed.VAT) != len(computed.VAT) ||
		len(printed.OtherTaxes) != len(computed.OtherTaxes) || len(printed.Lines) != len(computed.Lines) {
		return true
	}
	if s.discount && !printed.Discount.Equal(computed.Discount) {
		return true
	}
	// Without s.total a specific note covers the VAT, so the total is only
	// judged by what it adds to it: either the whole total or the total
	// without the VAT must agree (like with like).
	if !printed.Total.Equal(computed.Total) &&
		(s.total || !printed.Total.Sub(printed.IVA).Equal(computed.Total.Sub(computed.IVA))) {
		return true
	}
	if s.vat {
		if !printed.IVA.Equal(computed.IVA) {
			return true
		}
		for i, v := range printed.VAT {
			if c := computed.VAT[i]; v.Code != c.Code || !v.Base.Equal(c.Base) || !v.Amount.Equal(c.Amount) {
				return true
			}
		}
	}
	for i, o := range printed.OtherTaxes {
		if c := computed.OtherTaxes[i]; o.Kind != c.Kind || o.Code != c.Code || !o.Base.Equal(c.Base) || !o.Amount.Equal(c.Amount) {
			return true
		}
	}
	for i, l := range printed.Lines {
		c := computed.Lines[i]
		if !l.Subtotal.Equal(c.Subtotal) || s.lineVAT && (!l.VATBase.Equal(c.VATBase) || !l.IVA.Equal(c.IVA)) {
			return true
		}
	}
	return false
}

// vatTarifaNotKept reports a printed VAT tarifa that is not the rate of its
// code: re-issuing prints the catalog rate (code 8 included). An absent tarifa
// is not a difference. taxes are the totals' entries and lines the taxes of
// each line.
func vatTarifaNotKept(taxes []taxTotal, lines ...[]xmlLineTax) bool {
	differs := func(codigo, pct, tarifa string) bool {
		if kind, _ := classifyTax(codigo, pct); kind != TaxVAT || trim(tarifa) == "" {
			return false
		}
		rate, _ := VATCode(trim(pct)).Rate()
		d, err := decimal.NewFromString(trim(tarifa))
		return err != nil || !d.Equal(rate)
	}
	for _, t := range taxes {
		if differs(t.Codigo, t.CodigoPorcentaje, t.Tarifa) {
			return true
		}
	}
	for _, ts := range lines {
		for _, t := range ts {
			if differs(t.Codigo, t.CodigoPorcentaje, t.Tarifa) {
				return true
			}
		}
	}
	return false
}

// tributariaNotKept reports an infoTributaria value that re-issuing prints
// differently: a tipoEmision other than the one the library writes and a
// contribuyenteRimpe legend that is not exactly one of annex 22.
func tributariaNotKept(it *xmlInfoTributaria) bool {
	if it == nil {
		return false
	}
	if trim(it.TipoEmision) != emissionTypeCode {
		return true
	}
	legend := trim(it.ContribuyenteRimpe)
	switch readRimpe(legend) {
	case RimpeEntrepreneur:
		return legend != rimpeLegend
	case RimpePopularBusiness:
		return legend != rimpePopularLegend
	}
	return legend != ""
}

// notYesNo reports a flag that is neither SI nor NO (the writers print one of
// the two, so any other text does not come back).
func notYesNo(flags ...string) bool {
	for _, f := range flags {
		if f = trim(f); f != "SI" && f != "NO" {
			return true
		}
	}
	return false
}

// paymentsNotKept reports a payment term that re-issuing prints differently:
// it prints plazo and unidadTiempo only for a positive number of days, as
// "dias".
func paymentsNotKept(xs []xmlInvoicePayment, ps []Payment) bool {
	for i, x := range xs {
		plazo, unit := "", ""
		if ps[i].TermDays > 0 {
			plazo, unit = strconv.Itoa(ps[i].TermDays), termUnitDays
		}
		if trim(x.Plazo) != plazo || trim(x.UnidadTiempo) != unit {
			return true
		}
	}
	return false
}

// emptyItemCode reports a line without code: re-issuing prints GEN for it.
func emptyItemCode(lines []Line) bool {
	for _, l := range lines {
		if l.Code == "" {
			return true
		}
	}
	return false
}

// lineTaxes lists the taxes of n lines, as read.
func lineTaxes[D any](ds []D, taxes func(D) []xmlLineTax) [][]xmlLineTax {
	out := make([][]xmlLineTax, len(ds))
	for i, d := range ds {
		out[i] = taxes(d)
	}
	return out
}

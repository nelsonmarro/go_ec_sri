package sri

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func settlementPayAll(p *PurchaseSettlement) {
	p.Payments = []Payment{{Method: "20", Amount: p.Totals().Total}}
}

func TestPurchaseSettlementXMLGolden(t *testing.T) {
	got, err := PurchaseSettlementXML(goldenSettlement())
	require.NoError(t, err)
	assert.Equal(t, string(readGolden(t, "purchase_settlement_03.golden.xml")), string(got.XML))
	assert.Equal(t, settlementKey, got.AccessKey)
}

// settlementReimbursementKey is the hand-built access key of
// goldenSettlementReimbursement: date 20112026, type 03, RUC 1790000002001,
// environment 1, series 001001, sequential 4, code 12345678, emission 1 and
// its check digit.
const settlementReimbursementKey = "2011202603179000000200110010010000000041234567811"

// goldenSettlementReimbursement is the settlement golden with the voucher of
// the ficha técnica example (VAT 15 % on 100.00 is 15.00).
func goldenSettlementReimbursement() PurchaseSettlement {
	p := goldenSettlement()
	p.Header.Sequential = "000000004"
	p.Header.AccessKey = settlementReimbursementKey
	p.Reimbursements = []Reimbursement{validReimbursement()}
	return p
}

func TestPurchaseSettlementXMLReimbursementGolden(t *testing.T) {
	got, err := PurchaseSettlementXML(goldenSettlementReimbursement())
	require.NoError(t, err)
	assert.Equal(t, string(readGolden(t, "purchase_settlement_03_reimbursement.golden.xml")), string(got.XML))
	assert.Equal(t, settlementReimbursementKey, got.AccessKey)
	validateXSD(t, purchaseSettlementXSD, got.XML)
	x := string(got.XML)
	assert.Contains(t, x, "<totalDescuento>0.00</totalDescuento><codDocReembolso>41</codDocReembolso><totalComprobantesReembolso>115.00</totalComprobantesReembolso><totalBaseImponibleReembolso>100.00</totalBaseImponibleReembolso><totalImpuestoReembolso>15.00</totalImpuestoReembolso><totalConImpuestos>")
	assert.Contains(t, x, "</detalles><reembolsos><reembolsoDetalle>")
	assert.Contains(t, x, "<estabDocReembolso>001</estabDocReembolso><ptoEmiDocReembolso>002</ptoEmiDocReembolso><secuencialDocReembolso>000000045</secuencialDocReembolso>")
	assert.Contains(t, x, "<codPaisPagoProveedorReembolso>593</codPaisPagoProveedorReembolso><tipoProveedorReembolso>02</tipoProveedorReembolso>")
	validateXSD(t, purchaseSettlementXSD, got.XML)
}

func TestPurchaseSettlementXMLValidatesAgainstXSD(t *testing.T) {
	cases := map[string]func(*PurchaseSettlement){
		"mixed (golden)": func(*PurchaseSettlement) {},
		"two vouchers, with a country, a cedula and an ICE": func(p *PurchaseSettlement) {
			p.Reimbursements = []Reimbursement{validReimbursement(), secondReimbursement()}
			p.Reimbursements[1].Country = "593"
		},
		"only 0 %":       func(p *PurchaseSettlement) { p.Lines = p.Lines[:1]; settlementPayAll(p) },
		"only 5 %":       func(p *PurchaseSettlement) { p.Lines = []Line{line("1", "10.10", "0", VAT5)}; settlementPayAll(p) },
		"the nine rates": func(p *PurchaseSettlement) { p.Lines = goldenInvoiceRates().Lines; settlementPayAll(p) },
		"discounts":      func(p *PurchaseSettlement) { p.Lines[0].Discount = dec("12.35"); settlementPayAll(p) },
		"six decimals": func(p *PurchaseSettlement) {
			p.Lines[0].Quantity, p.Lines[0].UnitPrice = dec("0.333333"), dec("3.141593")
			settlementPayAll(p)
		},
		"RUC supplier": func(p *PurchaseSettlement) {
			p.Supplier = Party{IDType: IDRUC, ID: "1790000000001", Name: "PROVEEDOR S.A."}
		},
		"passport supplier": func(p *PurchaseSettlement) {
			p.Supplier = Party{IDType: IDPassport, ID: "AB123456", Name: "JOHN SMITH"}
		},
		"foreign supplier": func(p *PurchaseSettlement) {
			p.Supplier = Party{IDType: IDForeign, ID: "X-99887766", Name: "JOHN SMITH"}
		},
		"no address": func(p *PurchaseSettlement) { p.Supplier.Address = "" },
		"payments with a term": func(p *PurchaseSettlement) {
			p.Payments = []Payment{{Method: "01", Amount: dec("48.00")}, {Method: "19", Amount: dec("100.00"), TermDays: 60}}
		},
		"fifteen additional fields": func(p *PurchaseSettlement) { p.Additional = fifteenFields() },
		"escaping": func(p *PurchaseSettlement) {
			p.Supplier.Name = escapingName
			p.Lines[0].Description = escapingName
		},
		"generated key": func(p *PurchaseSettlement) { p.Header.AccessKey, p.Header.Sequential = "", "3" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			p := goldenSettlement()
			mutate(&p)
			got, err := PurchaseSettlementXML(p)
			require.NoError(t, err)
			validateXSD(t, purchaseSettlementXSD, got.XML)
		})
	}
}

func TestPurchaseSettlementXMLRules(t *testing.T) {
	build := func(t *testing.T, mutate func(*PurchaseSettlement)) string {
		t.Helper()
		p := goldenSettlement()
		mutate(&p)
		got, err := PurchaseSettlementXML(p)
		return xmlOf(t, got, err)
	}
	t.Run("root, version and supplier elements; no tip, no buyer", func(t *testing.T) {
		xml := build(t, func(*PurchaseSettlement) {})
		assert.Contains(t, xml, `<liquidacionCompra id="comprobante" version="1.1.0">`)
		assert.Contains(t, xml, "<codDoc>03</codDoc>")
		assert.Contains(t, xml, "<tipoIdentificacionProveedor>05</tipoIdentificacionProveedor><razonSocialProveedor>JUAN PÉREZ</razonSocialProveedor><identificacionProveedor>1700000001</identificacionProveedor><direccionProveedor>Recinto El Carmen</direccionProveedor><totalSinImpuestos>145.00</totalSinImpuestos><totalDescuento>0.00</totalDescuento>")
		assert.NotContains(t, xml, "propina")
		assert.NotContains(t, xml, "Comprador")
		assert.NotContains(t, xml, "infoFactura")
	})
	t.Run("the supplier address is omitted when empty", func(t *testing.T) {
		xml := build(t, func(p *PurchaseSettlement) { p.Supplier.Address = "  " })
		assert.NotContains(t, xml, "direccionProveedor")
	})
	t.Run("tax totals by code, then the total", func(t *testing.T) {
		xml := build(t, func(*PurchaseSettlement) {})
		zero := strings.Index(xml, "<totalImpuesto><codigo>2</codigo><codigoPorcentaje>0</codigoPorcentaje><baseImponible>125.00</baseImponible><tarifa>0</tarifa><valor>0.00</valor></totalImpuesto>")
		fifteen := strings.Index(xml, "<totalImpuesto><codigo>2</codigo><codigoPorcentaje>4</codigoPorcentaje><baseImponible>20.00</baseImponible><tarifa>15</tarifa><valor>3.00</valor></totalImpuesto>")
		assert.True(t, zero >= 0 && fifteen > zero, xml)
		assert.Contains(t, xml, "</totalConImpuestos><importeTotal>148.00</importeTotal><moneda>DOLAR</moneda><pagos><pago><formaPago>01</formaPago><total>148.00</total></pago></pagos>")
	})
	t.Run("line with six decimals and its tax", func(t *testing.T) {
		xml := build(t, func(*PurchaseSettlement) {})
		assert.Contains(t, xml, "<detalle><codigoPrincipal>C-001</codigoPrincipal><descripcion>Cacao en grano</descripcion><cantidad>10.000000</cantidad><precioUnitario>12.500000</precioUnitario><descuento>0.00</descuento><precioTotalSinImpuesto>125.00</precioTotalSinImpuesto><impuestos><impuesto><codigo>2</codigo><codigoPorcentaje>0</codigoPorcentaje><tarifa>0</tarifa><baseImponible>125.00</baseImponible><valor>0.00</valor></impuesto></impuestos></detalle>")
		assert.Contains(t, xml, "<precioTotalSinImpuesto>20.00</precioTotalSinImpuesto><impuestos><impuesto><codigo>2</codigo><codigoPorcentaje>4</codigoPorcentaje><tarifa>15</tarifa><baseImponible>20.00</baseImponible><valor>3.00</valor></impuesto>")
	})
	t.Run("payments in order, the term only when positive", func(t *testing.T) {
		xml := build(t, func(p *PurchaseSettlement) {
			p.Payments = []Payment{{Method: "01", Amount: dec("48.00")}, {Method: "19", Amount: dec("100"), TermDays: 60}}
		})
		assert.Contains(t, xml, "<pagos><pago><formaPago>01</formaPago><total>48.00</total></pago><pago><formaPago>19</formaPago><total>100.00</total><plazo>60</plazo><unidadTiempo>dias</unidadTiempo></pago></pagos>")
	})
	t.Run("special characters are escaped", func(t *testing.T) {
		xml := build(t, func(p *PurchaseSettlement) { p.Supplier.Name = escapingName })
		assert.Contains(t, xml, "<razonSocialProveedor>A &amp; B &lt;C&gt; &#34;D&#34;</razonSocialProveedor>")
	})
	t.Run("special taxpayer and accounting", func(t *testing.T) {
		xml := build(t, func(p *PurchaseSettlement) { p.Issuer.SpecialTaxpayerNumber = "123" })
		assert.Contains(t, xml, "<contribuyenteEspecial>123</contribuyenteEspecial><obligadoContabilidad>SI</obligadoContabilidad>")
	})
}

func TestPurchaseSettlementXMLInvalidInput(t *testing.T) {
	p := goldenSettlement()
	p.Payments = nil
	got, err := PurchaseSettlementXML(p)
	assert.Equal(t, []string{"payments payments_required"}, problems(t, err))
	assert.Equal(t, p.Validate(), err)
	assert.Nil(t, got.XML)
	assert.Empty(t, got.AccessKey)
}

func TestPurchaseSettlementXMLGeneratesAccessKey(t *testing.T) {
	p := goldenSettlement()
	p.Header.AccessKey, p.Header.Sequential = "", "3"
	got, err := PurchaseSettlementXML(p)
	require.NoError(t, err)
	require.True(t, ValidAccessKey(got.AccessKey), got.AccessKey)
	parts, err := ParseAccessKey(got.AccessKey)
	require.NoError(t, err)
	assert.Equal(t, DocPurchaseSettlement, parts.Doc)
	assert.Equal(t, "000000003", parts.Sequential)
	assert.Equal(t, "20112026", parts.IssueDate.Format("02012006"))
	assert.Contains(t, string(got.XML), "<claveAcceso>"+got.AccessKey+"</claveAcceso>")
}

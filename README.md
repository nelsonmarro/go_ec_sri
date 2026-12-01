# go_ec_sri

Librería Go para la facturación electrónica del SRI de Ecuador: clave de acceso, XML de seis comprobantes (factura, liquidación de compra, nota de crédito, nota de débito, guía de remisión y retención), validación con mensajes en español, firma XAdES-BES, cliente SOAP y RIDE en PDF. Sin estado y sin archivos: tú pasas los bytes y la librería devuelve bytes.

**English.** Go library for Ecuador's SRI electronic invoicing: access keys, XML (invoice 1.1.0, purchase settlement 1.1.0, credit note 1.1.0, debit note 1.0.0, delivery guide 1.1.0, withholding 2.0.0), validation with Spanish user-facing messages, XAdES-BES signing, SOAP client for the reception/authorization services, and PDF RIDE. It keeps no state, reads no files and retries nothing; only the `soap` package uses the network, through an injected `*http.Client`.

## Instalación

```
go get github.com/nelsonmarro/go_ec_sri@latest
```

## Paquetes

| Paquete | Qué hace |
|---|---|
| `github.com/nelsonmarro/go_ec_sri` (`sri`) | Clave de acceso, tipos, validación, XML de factura (01), liquidación de compra (03), nota de crédito (04), nota de débito (05), guía de remisión (06) y retención (07), lectura de esos XML, sobre `<autorizacion>`, explicación de mensajes del SRI. |
| `.../sign` | Firma XAdES-BES (SHA-1, lo que acepta el SRI) desde un `.p12` en memoria; `Inspect` lo valida. |
| `.../soap` | Cliente de recepción y autorización. Una llamada por método; sin reintentos ni sondeo. |
| `.../ride` | RIDE en PDF de los seis comprobantes autorizados. |

## Ejemplo completo

```go
import (
	"bytes"
	"context"
	"os"

	"github.com/nelsonmarro/go_ec_sri"
	"github.com/nelsonmarro/go_ec_sri/ride"
	"github.com/nelsonmarro/go_ec_sri/sign"
	"github.com/nelsonmarro/go_ec_sri/soap"
	"github.com/shopspring/decimal"
)

func emitir(ctx context.Context, p12 []byte, password string) error {
	inv := sri.Invoice{
		Header: sri.Header{
			Environment:   sri.EnvironmentTest,
			Establishment: "001",
			EmissionPoint: "001",
			Sequential:    "123",        // tú llevas el secuencial; se completa a 9 dígitos
			IssueDate:     sri.Today(), // fecha de Ecuador; ver nota abajo
			// AccessKey vacío: la librería genera la clave con crypto/rand.
		},
		Issuer: sri.Issuer{
			RUC:             "1790000002001",
			BusinessName:    "EMPRESA DE PRUEBA S.A.",
			MainAddress:     "Av. Ficticia 123 y Calle Falsa",
			KeepsAccounting: true,
		},
		Buyer: sri.Party{
			IDType: sri.IDCedula, ID: "1700000001", Name: "JUAN PEREZ",
			Email: "comprador@example.com",
		},
		Lines: []sri.Line{{
			Code: "SERV01", Description: "Servicio de consultoría",
			Quantity:  decimal.RequireFromString("2"),
			UnitPrice: decimal.RequireFromString("10.00"),
			VAT:       sri.VAT15, // código de la tabla 17; sri.VATRates() las lista
		}},
		Payments: []sri.Payment{{Method: "20", Amount: decimal.RequireFromString("23.00")}},
		// El correo y el teléfono del comprador NO se imprimen solos:
		// agrégalos como campos adicionales.
		Additional: []sri.AdditionalField{{Name: "Email", Value: "comprador@example.com"}},
	}

	built, err := sri.InvoiceXML(inv) // valida y arma el XML sin firmar
	if err != nil {
		return err // sri.ValidationErrors
	}
	signed, err := sign.Sign(sri.DocInvoice, built.XML, p12, password)
	if err != nil {
		return err
	}

	client := soap.New()
	rec, err := client.Send(ctx, sri.EnvironmentTest, signed)
	if err != nil {
		return err // soap.Retryable(err) dice si vale la pena reintentar
	}
	if rec.Status != sri.ReceptionReceived {
		return nil // DEVUELTA: sri.Explain(rec.Messages[i])
	}

	// Pregunta de nuevo más tarde si el estado es EN PROCESO o vacío.
	auth, err := client.Authorize(ctx, sri.EnvironmentTest, built.AccessKey)
	if err != nil || auth.Status != sri.StatusAuthorized {
		return err
	}
	envelope, err := sri.AuthorizedXML(*auth) // el comprobante autorizado que conservas
	if err != nil {
		return err
	}
	var pdf bytes.Buffer
	if err := ride.Invoice(&pdf, envelope, ride.Options{}); err != nil {
		return err
	}
	return os.WriteFile("factura.pdf", pdf.Bytes(), 0o644)
}
```

`go doc` y los `Example…` de cada paquete traen más casos, todos compilados por `go test`: generar clave, validar, explicar un rechazo, leer un XML, los constructores de la nota de débito, la liquidación de compra, la guía de remisión y la retención con sustentos, `sri.SettleCreditVAT`, `sri.RUCCheckDigit` y `sri.TruncateText`. El ejemplo de arriba está en `Example_emit` (`example_test.go`) y la forma nueva de la v0.2.0 en `Example_migration`.

## Errores de validación

`InvoiceXML`, `PurchaseSettlementXML`, `CreditNoteXML`, `DebitNoteXML`, `DeliveryGuideXML` y `WithholdingXML` (y los métodos `Validate`) devuelven `sri.ValidationErrors` con **todos** los problemas, no solo el primero. Cada `ValidationError` trae `Field` (`lines[0].quantity`), `Code` estable en inglés (constantes `sri.Code…`) y `Message` en español apto para el usuario final:

```go
var verrs sri.ValidationErrors
if errors.As(err, &verrs) {
	for _, e := range verrs {
		fmt.Println(e.Field, e.Code, e.Message)
	}
}
```

Para un rechazo del SRI usa `sri.ExplainFor(doc, mensaje)`: título y consejo en español, dónde corregirlo (`FixIn`) y el texto original. `sri.ReissuePlan(mensajes)` devuelve un `sri.Reissue`: dice si hay que cambiar secuencial o clave al reenviar.

Funciones de apoyo: `sri.VATRates()` (la tabla 17 de tarifas), `sri.RUCCheckDigit` (dígito verificador del RUC: **solo orientativo**, el SRI ha emitido RUC válidos que no lo pasan; avisa, nunca rechaces con él), `sri.TruncateText(s, sri.MaxTextLen)` (la librería no corta textos: si pasan de 300 es `text_too_long`; cortar es tu decisión) y `sri.SettleCreditVAT` (IVA exacto de una nota de crédito para que las notas de una factura sumen al centavo; se pone en `CreditNote.ExactVAT`).

## Documentos y versiones

| Documento | Código | Esquema | Emite | Lee |
|---|---|---|---|---|
| Factura | 01 | 1.1.0 | sí | 1.0.0 y 1.1.0 |
| Liquidación de compra | 03 | 1.1.0 | sí | 1.0.0 y 1.1.0 |
| Nota de crédito | 04 | 1.1.0 | sí | 1.0.0 y 1.1.0 |
| Nota de débito | 05 | 1.0.0 | sí | 1.0.0 |
| Guía de remisión | 06 | 1.1.0 | sí | 1.0.0 y 1.1.0 |
| Comprobante de retención | 07 | 2.0.0 | sí | 2.0.0 y 1.0.0 |

El XML de salida se valida contra los XSD oficiales en las pruebas.

## Qué no hace

La librería es un motor de documentos, no una aplicación. **No** hace:

- **Secuenciales**: tú los llevas y los entregas en `Header.Sequential`.
- **Colas, reintentos ni sondeo**: `soap` hace una llamada por método; tú decides cuándo volver a preguntar (`soap.Retryable` ayuda).
- **Almacenamiento**: no lee ni escribe archivos, certificados ni comprobantes.
- **Correo**: no envía el comprobante al cliente.
- **Plazos de negocio**: por ejemplo el límite de 12 meses de una nota de crédito lo decide quien llama.
- **Catálogo de conceptos de retención**: `WithholdingLine.Code` se valida en forma, no contra el catálogo del ATS (el ambiente de pruebas del SRI, por ejemplo, parametriza el 312 al 2 %). Tampoco liga un proveedor con identificación del exterior (08) con `ForeignPayment`: el SRI de pruebas autorizó una retención a un proveedor 08 sin pago al exterior.
- **Calendario de tarifas**: la librería acepta cualquier código de la tabla 17; elegir la tarifa vigente en la fecha del comprobante es de quien llama.
- **Campo adicional «RUC Proveedor»** (anexo 26 de la ficha técnica 2.34, para usuarios de sistemas de facturación de terceros): la librería no lo agrega; es responsabilidad de quien llama ponerlo en `Additional`.

### Límites de la v0.2.0

- `Header.IssueDate`: se imprime su fecha de calendario (año, mes y día tal como vienen, en la zona del valor) en el XML y en la clave de acceso. Debe ser la fecha de Ecuador: usa `sri.Today()` o una columna `DATE`; un instante tomado en un servidor en UTC imprimiría el día siguiente después de las 19:00 de Ecuador.
- **No emite** ICE ni IRBPNR: los lee (`Line.OtherTaxes`, `Totals.OtherTaxes`) y el RIDE los imprime. Un comprobante leído con ellos no se puede volver a emitir, `Validate` informa solo `line_other_tax_unsupported`, y no se emite una retención sobre una factura con ICE o IRBPNR.
- Sin ISD, reembolsos, dividendos, banano ni exportación.
- La retención admite varios sustentos y proveedores del exterior (08), pero el `Total` de un sustento debe ser exactamente las bases más los impuestos: una factura con propina no puede ser documento de sustento. Una base de IVA 15 % con IVA 0 se rechaza.
- `ForeignPayment.Country` se revisa solo en la forma (3 o 4 dígitos; 593 se rechaza bajo el régimen 03): no hay catálogo de países (tabla 25 del ATS).
- Propina: hasta el 10 % del subtotal sin impuestos (después de descuentos).
- `DebitReason.VAT` no se recupera al leer una nota de débito de varios códigos de IVA (los importes impresos quedan en `Totals`).
- Nota de crédito: `ExactVAT` ajusta el IVA de una tarifa a un centavo de base × tarifa. `CreditNote.Totals()` con `ExactVAT` solo tiene sentido después de `Validate`. Al leer no se rellena `CreditNote.ExactVAT`: una nota leída y reemitida imprime el IVA calculado (los importes impresos quedan en los `Totals` leídos).
- Un `totalImpuesto` leído con base cero se conserva como está impreso y el RIDE muestra su fila «Subtotal».
- Guía de remisión: el XSD no tiene `fechaEmision`; `Header.IssueDate` solo entra en la clave de acceso y una guía leída toma la fecha de la clave. Las fechas de traslado no se validan por rango de año (el XSD pide 20xx).
- RIDE: los sustentos de la retención se rotulan FACTURA, NOTA DE VENTA, LIQUIDACIÓN o EXTERIOR. Los RIDE de la liquidación de compra (03), la nota de débito (05) y la guía de remisión (06) se cotejaron con el anexo 2 de la ficha técnica 2.34 y siguen su contenido, no su trazado exacto. Diferencias que quedan: el cuadro «Información adicional» va a todo el ancho debajo de los totales (el anexo lo pone junto a ellos); no están las columnas «Detalle adicional», «Subsidio» y «Precio sin subsidio» (el modelo no las tiene); no está la columna «Cód. Auxiliar» del detalle (cabría solo quitando ancho a las demás); y la forma de pago lleva el nombre del catálogo de la librería en mayúsculas («01 - EFECTIVO»), no el texto oficial completo («01 - SIN UTILIZACION DEL SISTEMA FINANCIERO»). «Información adicional» se imprime solo cuando el comprobante trae campos adicionales. Un logo debe ser un PNG o JPEG completo; otro formato o una imagen cortada da error.
- La leyenda RIMPE es la única del XSD: emprendedor y negocio popular se imprimen igual y al leer vuelve como emprendedor.
- El correo y el teléfono del comprador no se imprimen solos; agrégalos en `Additional` (ver el ejemplo).
- Si la respuesta AUTORIZADO trae una fecha ilegible, `Authorization.Date` queda en cero; quien llama decide qué hacer.
- La fecha de un comprobante leído vuelve a medianoche de Ecuador y los importes conservan la escala escrita en el XML.

## Migrar de la v0.1.0 a la v0.2.0

La forma nueva compila y se prueba en `Example_migration` (`example_test.go`). Los fragmentos «antes» son de la v0.1.0 y ya no compilan.

**Tarifa de la línea** (`Line.TaxRate` → `Line.VAT`; el error `lines[i].tax_rate` → `lines[i].vat`):

```go
// antes
sri.Line{Code: "SERV01", Quantity: q, UnitPrice: p, TaxRate: 15}
// después: código de la tabla 17, no el porcentaje (0 → sri.VAT0, 15 → sri.VAT15)
sri.Line{Code: "SERV01", Quantity: q, UnitPrice: p, VAT: sri.VAT15}
```

Un `VAT` vacío se rechaza (`line_tax_rate_unsupported`); si tu API recibe porcentajes, tradúcelos con un mapa propio.

**Totales** (`Totals.Subtotal0/Subtotal15` → por código):

```go
// antes
t.Subtotal0, t.Subtotal15
// después
t.VATBase(sri.VAT0), t.VATBase(sri.VAT15), t.VATOf(sri.VAT15) // y t.VAT con todos los códigos
```

**Retención** (`Withholding.Support` y `Lines` → `Supports[i]` y `Supports[i].Lines`; `SupportDocument.Subtotal0/Subtotal15/IVA` → `Taxes`; rutas de error `support.…` → `supports[i].…`):

```go
// antes
sri.Withholding{Support: sri.SupportDocument{Subtotal0: s0, Subtotal15: s15, IVA: iva /* … */}, Lines: lines}
// después: una entrada de Taxes por código de IVA, cada una con su Kind
sri.Withholding{Supports: []sri.SupportDocument{{
	Taxes: []sri.SupportTax{
		{Kind: sri.TaxVAT, Code: string(sri.VAT0), Base: s0},
		{Kind: sri.TaxVAT, Code: string(sri.VAT15), Base: s15, Amount: iva},
	},
	Lines: lines, // /* … */ el resto del sustento
}}}
```

`ExampleWithholdingXML` es la retención completa que compila. Una base de IVA 15 % con IVA 0 ahora se rechaza, y una retención leída con dos `<impuesto>` del mismo código en un sustento ya no los fusiona (se lee bien, no se puede reemitir).

**Textos**: los de más de 300 caracteres ya no se cortan, dan `text_too_long`. Para cortar a la vista: `sri.TruncateText(s, sri.MaxTextLen)`. Un máximo cero o negativo da `""`.

**Nombres**: `sri.Plan` → `sri.Reissue` (`ReissuePlan` no cambia; con `:=` no hay que tocar nada).

**Contribuyente especial en la retención**: de 3 a 5 caracteres (la v0.1.0 podía armar un XML inválido con más). Valida el campo al guardar al emisor.

**Cambios de comportamiento**: `Validate` sobre un documento con ICE o IRBPNR informa solo `line_other_tax_unsupported`; los RIDE imprimen la fila «Subtotal sin impuestos» y «Información adicional» solo cuando el comprobante trae campos adicionales (una prueba que compare el texto del PDF puede necesitar ajuste), rotulan «Dirección Sucursal» y la forma de pago «01 - EFECTIVO» en una tabla «Forma de pago» / «Valor», y `ExplainFor(sri.DocWithholding, …)` con el código 52 explica el porcentaje de retención.

**Límites que ahora se validan**: el motivo de una nota de crédito de más de 300 caracteres da `text_too_long` (el motivo vacío sigue siendo `credit_note_reason_required`); las fechas deben estar entre los años 2000 y 2099; los importes y cantidades admiten hasta 12 dígitos enteros (`amount_too_many_decimals`); el plazo de pago (`TermDays`) admite hasta 14 dígitos (`payment_amount_invalid`). Antes se emitían y los rechazaba el esquema del SRI.

**Totales por código**: `Totals.VATBase(code)` y `Totals.VATOf(code)` reemplazan a `Subtotal0` y `Subtotal15`. En la guía de remisión los destinatarios son `[]sri.GuideRecipient`.

## Prueba contra el SRI real

Las pruebas normales no usan la red. La de integración llama al ambiente de pruebas del SRI y nunca al de producción (se niega a correr si una URL o una clave de acceso no es de pruebas):

```
go test -tags sriintegration -run TestSRIAcceptance ./soap/ -v
```

Sin variables se salta. Cada documento es un subtest independiente. Una falla de red salta el subtest; cualquier otro error de envío o de autorización lo hace fallar. Si la red falla después de que el SRI tomó un secuencial, el operador debe subir a mano el valor de `SRI_TEST_LAST_*` de ese tipo antes de repetir; si no, el siguiente intento repite un secuencial ya usado. Variables (nada de esto se escribe en el repositorio; la clave del certificado nunca se imprime):

| Variable | Uso |
|---|---|
| `SRI_TEST_P12_PATH`, `SRI_TEST_P12_PASSWORD` | certificado de pruebas, fuera del repo |
| `SRI_TEST_RUC`, `SRI_TEST_BUSINESS_NAME`, `SRI_TEST_MAIN_ADDRESS` | emisor |
| `SRI_TEST_ESTABLISHMENT`, `SRI_TEST_POINT` | serie; por defecto `001` y `001` |
| `SRI_TEST_KEEPS_ACCOUNTING` | `true` o `false`; por defecto `false` |
| `SRI_TEST_COUNTERPARTY_ID` | cédula o RUC del comprador y proveedor; por defecto el RUC del emisor |
| `SRI_TEST_LAST_01`, `_03`, `_04`, `_05`, `_06`, `_07` | último secuencial usado de cada tipo; la prueba usa los siguientes (si falta, ese tipo se salta) |
| `SRI_TEST_ENVIRONMENT` | si se define, debe decir pruebas (`1`, `test` o `pruebas`); con otro valor la prueba se niega a correr |
| `SRI_TEST_EXPLORE_FOREIGN_NO_PAYMENT` | `true` activa el caso exploratorio de una retención a un proveedor del exterior sin `ForeignPayment` (solo informa) |

## Licencia

MIT. Ver [LICENSE](LICENSE).

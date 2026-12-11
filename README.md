# go_ec_sri

Librería Go para la facturación electrónica del SRI de Ecuador: clave de acceso, XML de seis comprobantes (factura, liquidación de compra, nota de crédito, nota de débito, guía de remisión y retención), validación con mensajes en español, firma XAdES-BES, cliente SOAP y RIDE en PDF. Sin estado y sin archivos: tú pasas los bytes y la librería devuelve bytes.

**English.** Go library for Ecuador's SRI electronic invoicing: access keys, XML (invoice 1.1.0, purchase settlement 1.1.0, credit note 1.1.0, debit note 1.0.0, delivery guide 1.1.0, withholding 2.0.0), validation with Spanish user-facing messages, XAdES-BES signing, SOAP client for the reception/authorization services, and PDF RIDE. It keeps no state, reads no files and retries nothing; only the `soap` package uses the network, through an injected `*http.Client`.

## Instalación

```
go get github.com/nelsonmarro/go_ec_sri@latest
```

Requiere Go 1.27 o superior (la v0.1.0 pedía 1.26.1).

## Paquetes

| Paquete | Qué hace |
|---|---|
| `github.com/nelsonmarro/go_ec_sri` (`sri`) | Clave de acceso, tipos, validación, XML de factura (01), liquidación de compra (03), nota de crédito (04), nota de débito (05), guía de remisión (06) y retención (07), lectura de esos XML (con lo que no se modela en `Unmodeled`), sobre `<autorizacion>`, catálogos (tarifas de IVA, formas de pago, países) y explicación de mensajes del SRI. |
| `.../sign` | Firma XAdES-BES (SHA-1, lo que acepta el SRI) desde un `.p12` en memoria; `Inspect` valida el `.p12` y lee su vigencia, su emisor y la identificación del titular. |
| `.../soap` | Cliente de recepción y autorización. Una llamada por método; sin reintentos ni sondeo. |
| `.../ride` | RIDE en PDF de los seis comprobantes autorizados, con el texto medido con la letra real (sin que se encime) y el trazado del anexo 2 de la ficha técnica. |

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

`go doc` y los `Example…` de cada paquete traen más casos, todos compilados por `go test`: generar clave, validar, explicar un rechazo, leer un XML y revisar `Reproducible()`, la factura con ICE e IRBPNR, la de exportación y la de reembolsos, la nota de débito con desglose de IVA, la liquidación de compra, la guía de remisión y la retención con sustentos, `sri.Countries`, `sri.SettleCreditVAT`, `sri.RUCCheckDigit` y `sri.TruncateText`. El ejemplo de arriba está en `Example_emit` (`example_test.go`) y la forma nueva de la v0.2.0 en `Example_migration`.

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

| Documento | Código | Esquema | Emite | Lee | Además |
|---|---|---|---|---|---|
| Factura | 01 | 1.1.0 | sí | 1.0.0 y 1.1.0 | varias tarifas de IVA, ICE e IRBPNR, propina, unidad de medida y detalles por línea, guía de remisión, exportación, reembolsos, leyendas RIMPE |
| Liquidación de compra | 03 | 1.1.0 | sí | 1.0.0 y 1.1.0 | reembolsos; sin ICE ni IRBPNR |
| Nota de crédito | 04 | 1.1.0 | sí | 1.0.0 y 1.1.0 | ICE e IRBPNR, `ExactVAT` (IVA al centavo) |
| Nota de débito | 05 | 1.0.0 | sí | 1.0.0 | desglose de IVA del documento (`VAT []VATBase`), ICE e IRBPNR (`OtherTaxes`) |
| Guía de remisión | 06 | 1.1.0 | sí | 1.0.0 y 1.1.0 | varios destinatarios |
| Comprobante de retención | 07 | 2.0.0 | sí | 2.0.0 y 1.0.0 | varios sustentos, proveedor del exterior, sustento con ICE, IRBPNR o propina; las retenciones de ISD solo se leen |

El XML de salida se valida contra los XSD oficiales en las pruebas.

### ICE e IRBPNR

Quien llama da el tipo (`sri.TaxICE` o `sri.TaxIRBPNR`), el código, la tarifa, la base y el valor de cada uno en `Line.OtherTaxes` (factura y nota de crédito) o `DebitNote.OtherTaxes` (nota de débito). El ICE entra en la base del IVA y el IRBPNR no; la librería no calcula el valor ni lo valida contra la tabla 18. Caso base: 10 unidades a 2.00 con ICE `3054` (base 20.00, valor 2.00) e IRBPNR `5001` (`sri.IRBPNRCode`, base 10.00, valor 0.20) más una línea de 10.00, todo con IVA 15 %: subtotal 30.00, base de IVA 32.00, IVA 4.80, total 37.00 (`ExampleInvoiceXML_ice`). El subtotal por tarifa que imprime el RIDE no incluye el ICE. Una retención sobre un sustento con ICE o IRBPNR usa `SupportDocument.Subtotal()`: las bases de IVA menos el ICE.

### Exportación y reembolsos

```go
inv.Buyer = sri.Party{IDType: sri.IDForeign, ID: "EXT12345", Name: "IMPORTADORA DE PRUEBA LLC"}
inv.Export = &sri.Export{
	Incoterm: "FOB", TotalIncoterm: "FOB", IncotermPlace: "GUAYAQUIL",
	LoadingPort: "GUAYAQUIL", DestinationPort: "MIAMI",
	OriginCountry: "593", DestinationCountry: "110", AcquisitionCountry: "110",
	Freight: freight, Insurance: insurance, // flete, seguro, aduana y otros entran en el total
}
inv.Reimbursements = []sri.Reimbursement{{ // también en PurchaseSettlement
	SupplierIDType: sri.IDRUC, SupplierID: "1790000000001", SupplierKind: sri.SupplierCompany,
	Country: "593", DocType: sri.DocInvoice, Number: "001-002-000000045",
	IssueDate: date, Authorization: auth,
	Taxes: []sri.Tax{{Kind: sri.TaxVAT, Code: string(sri.VAT15), Base: base, Amount: vat}},
}}
base, tax := sri.ReimbursementTotals(inv.Reimbursements) // los tres totales del XML salen de aquí
```

Compilan y corren en `ExampleInvoiceXML_export` y `ExampleReimbursementTotals`. El incoterm es un formato (hasta 10 letras mayúsculas), no una lista oficial. El país de pago del proveedor es obligatorio en un reembolso (la ficha lo dice; el XSD lo deja opcional). `sri.Countries()` y `sri.ValidCountry` traen los 259 renglones de la tabla 25; tres nombres vienen truncados en la tabla oficial y se conservan como se imprimen.

### Lo que la lectura no modela

Cada `Parsed…` trae `Unmodeled []string` con los elementos del comprobante que la librería no modela (por ejemplo `infoFactura/totalSubsidio`: la ruta son los nombres locales de los elementos desde los hijos de la raíz, separados por `/`) y notas con prefijo `note:` (constantes `sri.UnmodeledNote…`) para lo que se lee pero no se volvería a emitir igual. Es `nil` si no hay nada. Las notas dicen, entre otras cosas, que los totales impresos no son los que se calculan (`note:printed-totals-differ`) o que un valor leído se imprimiría distinto (`note:value-not-kept-on-reissue`: otra moneda, una leyenda RIMPE desconocida, un plazo en meses, un texto con espacios irregulares, …). `Reproducible()` es verdadero solo si `Unmodeled` está vacío **y** el valor leído pasa `Validate` (por eso una retención 1.0.0 o de ISD, que no se emiten, da falso; un `Parsed…` vacío también). `Reproducible()` y `Unmodeled` suponen una entrada válida contra el esquema del SRI (un comprobante autorizado siempre lo es); de un XML que rompe el esquema solo se marca el caso barato de un elemento de valor único repetido bajo el mismo padre con valores distintos. Una reemisión reproducible es el mismo contenido, no los mismos bytes: se aceptan como diferencias la grafía de un número (1.5 y 1.50), los espacios alrededor de un valor, el atributo `id`, un elemento opcional vacío o ausente, el orden de elementos hermanos, la guía 1.0.0 que sale como 1.1.0 y los valores que la librería siempre deriva (propina y cargos de exportación en 0.00 cuando faltan; `codDocReemb` 41 y los tres totales de reembolsos). Además, una tarifa de IVA impresa distinta de la de su código, un código de ítem vacío (que se reemite como `GEN`) y un sustento de la guía sin `codDocSustento` hacen falso `Reproducible()`. **Regla para quien llama: si `!Reproducible()`, no vuelvas a emitir el valor leído**; muéstralo o conserva el XML original. Ver `ExampleParsedInvoice_Reproducible` y el contrato completo en `go doc sri.UnmodeledNoteExportWithoutComercioExterior`.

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

Solo lo que de verdad falta o difiere:

- `Header.IssueDate`: se imprime su fecha de calendario (año, mes y día tal como vienen, en la zona del valor) en el XML y en la clave de acceso. Debe ser la fecha de Ecuador: usa `sri.Today()` o una columna `DATE`; un instante tomado en un servidor en UTC imprimiría el día siguiente después de las 19:00 de Ecuador.
- **Liquidación de compra sin ICE ni IRBPNR**: su XSD solo admite IVA (`line_other_tax_unsupported`).
- **El ICE y el IRBPNR no se calculan ni se validan contra la tabla 18**: quien llama da código, tarifa, base y valor. El código del IRBPNR (`sri.IRBPNRCode`, 5001) sale de los ejemplos de la ficha y tampoco se valida.
- **`ExactVAT` solo en la nota de crédito**. `ParseCreditNote` lo llena cuando el IVA impreso está a un centavo del calculado sobre la misma base positiva; guarda el total por tarifa, no el reparto por línea (si difiere, `Unmodeled` lo dice). `CreditNote.Totals()` con `ExactVAT` solo tiene sentido después de `Validate`.
- **Países**: se validan contra el catálogo con el régimen 01 (general), en exportación y en reembolsos; con los regímenes 02 y 03 solo en forma (remiten a las tablas 16 y 17 del ATS) y 593 se rechaza bajo el 03.
- **ISD**: la retención de ISD se lee (`WithholdingISD`) y no se emite (`withholding_isd_unsupported`).
- **Notas de crédito y de débito**: solo modifican una factura (01); otro `codDocModificado` no se lee. Una nota de débito impresa con el IVA a un centavo de base × tarifa no se reemite igual (se recalcula; `Unmodeled` lo dice con `note:debit-note-printed-vat-differs`).
- **No se modelan** dividendos, banano, retención sobre reembolsos (códigos 41), subsidios, compensaciones, devolución de IVA, placa, rubros de terceros, el bloque `retenciones` de la factura, `tipoNegociable` ni máquina fiscal: si el XML los trae, aparecen en `Unmodeled`. Tampoco los detalles adicionales de la guía de remisión.
- **Reembolsos**: no se exige que el total del documento sume lo de sus comprobantes, y la tolerancia de un centavo de IVA por comprobante no se puede ajustar.
- **Retención sobre un sustento con propina**: la propina del sustento solo es de una factura (hasta el 10 % del subtotal) y, al leer, se infiere del exceso positivo del `importeTotal` sobre bases más impuestos: puede ser un descuadre de redondeo de otro sistema.
- **RIMPE negocio popular**: la librería emite su leyenda del anexo 22 (el ambiente de pruebas del SRI la autorizó), pero ese XML **no valida contra el XSD publicado en 2022**, que solo admite la de emprendedor; una prueba lo fija. Al leer, cada leyenda vuelve como lo que es.
- Propina de la factura: hasta el 10 % del subtotal sin impuestos (después de descuentos).
- La exportación no inventa reglas que la ficha no da: no se exige un tipo de comprador ni un IVA, y el incoterm es un formato, no una lista.
- Un `totalImpuesto` leído con base cero se conserva como está impreso y el RIDE muestra su fila «Subtotal».
- Guía de remisión: el XSD no tiene `fechaEmision`; `Header.IssueDate` solo entra en la clave de acceso y una guía leída toma la fecha de la clave.
- RIDE: sigue el anexo 2 de la ficha técnica 2.34 con estas diferencias: un solo cuadro con una línea divisoria donde el anexo dibuja dos; una fila más alta que lo que queda de la página pasa a la siguiente y los encabezados de las tablas no se repiten; la «Información adicional» va junto a los totales solo si cabe y, si no, en filas de ancho completo debajo (cada campo en su fila); en una nota de débito con ICE y varias tarifas se imprimen las bases («Base imponible IVA n %») en vez de «Subtotal n %»; no están las columnas de subsidio (el modelo no las tiene). Un logo debe ser un PNG o JPEG completo; otro formato o una imagen cortada da error.
- El correo y el teléfono del comprador no se imprimen solos; agrégalos en `Additional` (ver el ejemplo).
- Si la respuesta AUTORIZADO trae una fecha ilegible, `Authorization.Date` queda en cero; quien llama decide qué hacer.
- La fecha de un comprobante leído vuelve a medianoche de Ecuador y los importes conservan la escala escrita en el XML.
- Una retención admite varios sustentos y proveedores del exterior (08), pero el `Total` de un sustento debe ser exactamente bases más IVA más IRBPNR más propina. Una base de IVA 15 % con IVA 0 se rechaza.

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
	Taxes: []sri.Tax{
		{Kind: sri.TaxVAT, Code: string(sri.VAT0), Base: s0},
		{Kind: sri.TaxVAT, Code: string(sri.VAT15), Base: s15, Amount: iva},
	},
	Lines: lines, // /* … */ el resto del sustento
}}}
```

`ExampleWithholdingXML` es la retención completa que compila. Una base de IVA 15 % con IVA 0 ahora se rechaza, y una retención leída con dos `<impuesto>` del mismo código en un sustento ya no los fusiona (se lee bien, no se puede reemitir).

**Textos**: los de más de 300 caracteres ya no se cortan, dan `text_too_long`. Para cortar a la vista: `sri.TruncateText(s, sri.MaxTextLen)`. Un máximo cero o negativo da `""`.

**Nombres**: `sri.Plan` → `sri.Reissue` (`ReissuePlan` no cambia; con `:=` no hay que tocar nada). Con la retención, `Withholding.Support` → `Withholding.Supports` y `Withholding.Lines` → `Supports[i].Lines`.

**Formas de pago** (`sri.PaymentMethods()`): los nombres son los oficiales de la tabla 24 («SIN UTILIZACION DEL SISTEMA FINANCIERO», «OTROS CON UTILIZACIÓN DEL SISTEMA FINANCIERO», …); si los mostrabas tal cual, la pantalla cambia. El RIDE los imprime como «01 - SIN UTILIZACION DEL SISTEMA FINANCIERO».

**Lectura**: `Reproducible()` es un método con receptor por valor y exige también que el valor pase `Validate`. `ParseCreditNote` ahora llena `ExactVAT` cuando el IVA impreso está a un centavo del calculado, así que una nota leída y reemitida conserva ese IVA. `ParseWithholding` lee las retenciones de ISD (`WithholdingISD`); `Validate` las rechaza (`withholding_isd_unsupported`) porque no se emiten. Todos los `Parsed…` traen `Unmodeled` y `Reproducible()`: si es falso, no reemitas el valor leído.

**`LineTotals`**: ganó el campo `VATBase` (la base del IVA de la línea) en medio de la estructura: un literal sin nombres de campo deja de compilar. Usa literales con nombres de campo.

**Consumidor final**: ya no necesita nombre.

**Contribuyente especial en la retención**: de 3 a 5 caracteres (la v0.1.0 podía armar un XML inválido con más). Valida el campo al guardar al emisor.

**Cambios de comportamiento**: ICE e IRBPNR ahora se emiten (factura, nota de crédito y nota de débito) y se validan; la liquidación de compra los sigue rechazando con `line_other_tax_unsupported`. Los RIDE tienen el trazado nuevo del anexo 2 (una prueba que compare el texto del PDF puede necesitar ajuste): texto medido con la letra real, columnas «Cód. Auxiliar» y «Detalle adicional» solo cuando se usan, unidad tras la cantidad, abajo «Información adicional» y «Forma de pago» a la izquierda y los totales a la derecha (la información adicional que no cabe junto a los totales baja a filas de ancho completo), fila «Subtotal sin impuestos», «Subtotal n %» sin el ICE, «Dirección Sucursal», cuadro de exportación y de reembolsos, ambas leyendas RIMPE, «Guía Remisión» y la etiqueta ISD. `ExplainFor(sri.DocWithholding, …)` con el código 52 explica el porcentaje de retención.

**Límites que ahora se validan**: el motivo de una nota de crédito de más de 300 caracteres da `text_too_long` (el motivo vacío sigue siendo `credit_note_reason_required`); las fechas deben estar entre los años 2000 y 2099; los importes y cantidades admiten hasta 12 dígitos enteros (`amount_too_many_decimals`); el plazo de pago (`TermDays`) admite hasta 14 dígitos (`payment_amount_invalid`). Antes se emitían y los rechazaba el esquema del SRI.

**Totales por código**: `Totals.VATBase(code)` y `Totals.VATOf(code)` reemplazan a `Subtotal0` y `Subtotal15`.

**Lista de lo que desapareció de la API de la v0.1.0** (todo lo demás de `sri`, `ride`, `sign` y `soap` sigue igual): `Line.TaxRate`, `Totals.Subtotal0`, `Totals.Subtotal15`, `Withholding.Support`, `Withholding.Lines`, `SupportDocument.Subtotal0`, `SupportDocument.Subtotal15`, `SupportDocument.IVA` y el tipo `Plan` (ahora `Reissue`). Lo nuevo (comprobantes 03, 05 y 06 —la nota de débito con su desglose de IVA en `DebitNote.VAT []VATBase`—, `Tax`, ICE, exportación, reembolsos, países, `Unmodeled`) no necesita migración.

## Titular del certificado

`sign.Inspect` lee también quién es el titular del certificado con el que `Sign` firma (el que corresponde a la clave privada):

```go
cert, err := sign.Inspect(p12, password)
if err != nil {
	return err
}
if cert.Holder.Readable() {
	// cert.Holder.Kind es sign.HolderIDRUC o sign.HolderIDCedula
	if !cert.Holder.MatchesRUC("1790000002001") {
		// el certificado es de otro contribuyente
	}
}
```

`MatchesRUC` compara un RUC con un RUC y una cédula con la cédula más `001`. Un titular ilegible (`Holder.Kind == sign.HolderIDUnreadable`) no es un error: quien llama decide qué hacer.

### Entidades relevadas

| Entidad | Emisor | Dónde está la identificación | Certificados | Regla |
|---|---|---|---|---|
| Security Data | `CN=AUTORIDAD DE CERTIFICACION SUBCA-2 SECURITY DATA,O=SECURITY DATA S.A. 2,C=EC` (CN, O y país `EC` deben coincidir; es la cadena exacta de `Certificate.Issuer`) | extensión `1.3.6.1.4.1.37746.3.11`, UTF8String con el RUC de 13 dígitos | de sociedad | `security_data` (`sign.AuthoritySecurityData`) |
| Uanataca | dos autoridades emisoras: `CN=UANATACA CA2 2016,OU=TSP-UANATACA,O=UANATACA S.A.,L=Barcelona (see current address at www.uanataca.com/address),C=ES,2.5.4.97=VATES-A66721499` y `CN=UANATACA CA2 2021,OU=TSP-UANATACA,O=UANATACA S.A.,L=Barcelona,C=ES,2.5.4.97=VATES-A66721499` (el CN debe ser exactamente uno de los dos; O y país `ES` deben coincidir; son las cadenas exactas de `Certificate.Issuer`; la regla solo comprueba CN, O y país, los demás atributos del nombre del emisor son informativos; `UANATACA CA1 2021` y otros años no tienen regla específica: se les aplica la regla general del perfil nacional) | atributo del sujeto `organizationIdentifier` (OID `2.5.4.97`), una sola vez: `TINEC-` + RUC de 13 dígitos (persona natural) o `VATEC-` + RUC de 13 dígitos (miembro de empresa, representante legal y persona jurídica); el prefijo distingue mayúsculas y el RUC debe ser válido | persona natural, miembro de empresa, representante legal y persona jurídica | `uanataca` (`sign.AuthorityUanataca`) |

Fuentes de la regla de Uanataca: la Declaración de Prácticas de Certificación de la entidad, v4.0 del 2026-05-11 (§1.2.1 y §3.1.1), y sus ocho certificados de prueba públicos (https://web.uanataca.com/ec/certificados-prueba/). Las declaraciones de prácticas de certificación de la entidad enumeran UANATACA CA2 2021 como autoridad subordinada; su nombre de emisor se relevó de un certificado emitido por ella. Del certificado de Uanataca solo se lee `organizationIdentifier`: el `serialNumber` del sujeto (`IDCEC-` + la cédula del firmante) no se usa, porque en un miembro de empresa o un representante es la cédula del firmante y no el RUC del contribuyente, y las extensiones propias `1.3.6.1.4.1.47286.…` no están documentadas y tampoco se leen. Es ilegible (con `Authority` `uanataca`) un certificado sin `organizationIdentifier`, con dos, con otro prefijo (por ejemplo `VATES-`), en minúsculas, con espacios, con 10 dígitos, con un RUC inválido o que no sea texto; nunca se recurre al `serialNumber`. Un certificado con otro emisor (otro CN, otra O u otro país) no tiene regla específica: se le aplica la regla general, y es legible como `perfil_nacional` si el sujeto sigue el perfil nacional, e ilegible en caso contrario.

### Regla general: el perfil nacional

La lectura tiene dos capas. La primera son las reglas específicas de las entidades relevadas (la tabla de arriba). La segunda es una regla general para toda otra entidad, basada en el perfil de certificados que fijó la ARCOTEL para todas las entidades de certificación acreditadas: la «Norma Técnica ARCOTEL-2024-0176» (agosto de 2024, https://www.arcotel.gob.ec/wp-content/uploads/downloads/2024/08/ARCOTEL-2024-0176.pdf). En su apartado «1.6 Subject», el atributo del sujeto `Organization Identifier` (OID `2.5.4.97`) lleva el RUC: `TINEC-` + RUC (persona natural) o `VATEC-` + RUC (la persona jurídica a la que está vinculado el firmante). El `Serial Number` (`2.5.4.5`) es la cédula o el pasaporte del firmante (`IDCEC-…`, `PASEC-…`) y no se lee.

Si ninguna regla específica reconoce al emisor, se lee el `Organization Identifier` del sujeto con las mismas condiciones que la regla de Uanataca (un solo atributo, texto, prefijo exacto `TINEC-` o `VATEC-`, RUC válido) y el resultado trae `Authority` `perfil_nacional` (`sign.AuthorityNationalProfile`). Si no cumple, el titular es ilegible con `Authority` vacío, como antes. El `Organization Identifier` del emisor es el RUC de la entidad de certificación y nunca se lee como titular.

Security Data combina sus dos fuentes: la extensión `1.3.6.1.4.1.37746.3.11` y el perfil nacional. Solo una de las dos: ese RUC. Las dos y iguales: ese RUC. Una extensión presente pero mal formada, o que no es un RUC válido, vuelve ilegible al titular aunque el sujeto lleve un RUC válido del perfil. Las dos válidas y distintas, o ninguna: ilegible con `Authority` `security_data`. Nunca se lee la extensión `.3.1`.

**Advertencia.** La regla general lee lo que el certificado DECLARA, lo haya emitido quien lo haya emitido: la cadena de confianza sigue sin validarse. Que `MatchesRUC` dé verdadero significa «el certificado declara este RUC», no «una entidad acreditada lo respalda».

Cualquier otro certificado, incluida la persona natural de Security Data sin perfil nacional, se informa como ilegible: no es un error.

`HolderID.Authority` es la regla que reconoció al emisor. Hay dos estados ilegibles distintos: si ninguna regla reconoció al emisor y el certificado no sigue el perfil nacional, `Authority` queda vacío; si una regla lo reconoció pero no halló una identificación válida, `Authority` trae su nombre (por ejemplo `security_data`) y `Kind` queda vacío.

`HolderID` implementa `String`, `GoString`, `slog.LogValuer` y `json.Marshaler` sin el número. Está garantizado que `%v`, `%+v` y `%#v`, los manejadores de texto y JSON de `slog` y `encoding/json` (de un `HolderID`, de un `Certificate` o de una estructura que los contenga) muestran el tipo y la entidad (`ruc:[redacted] authority=security_data`; en JSON `{"kind":"ruc","authority":"security_data"}`), nunca la identificación. El número se lee del campo `Number`, a propósito. No hay `UnmarshalJSON`.

**Advertencias.**

- La librería no valida la cadena de confianza: la identificación se lee, no se autentica. El titular leído no prueba que el certificado sea auténtico.
- Para agregar una entidad hace falta una entrada en `sign/holder_rules.go` y sus pruebas, a partir de certificados reales cuya estructura se relevó y de la documentación que la propia entidad publica (su declaración de prácticas y sus certificados de prueba), nunca de suposiciones.

## Prueba contra el SRI real

Las pruebas normales no usan la red. La de integración llama al ambiente de pruebas del SRI y nunca al de producción (se niega a correr si una URL o una clave de acceso no es de pruebas):

```
go test -tags sriintegration -run TestSRIAcceptance ./soap/ -v
```

Sin las tres variables (ruta, clave y RUC) se salta. Cada documento es un subtest independiente. Una falla de red salta el subtest; cualquier otro error de envío o de autorización lo hace fallar. Si la red falla después de que el SRI tomó un secuencial, el operador debe subir a mano el valor de `SRI_TEST_LAST_*` de ese tipo antes de repetir; si no, el siguiente intento repite un secuencial ya usado. Variables (nada de esto se escribe en el repositorio; la clave del certificado nunca se imprime):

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
| `SRI_TEST_EXPLORE_RIMPE_POPULAR`, `SRI_TEST_EXPLORE_RIMPE_ENTREPRENEUR` | `true` activa el caso de una factura con la leyenda RIMPE de negocio popular o de emprendedor (solo informan, nunca fallan la suite) |

Con las mismas variables `SRI_TEST_P12_PATH`, `SRI_TEST_P12_PASSWORD` y `SRI_TEST_RUC`, una prueba aparte comprueba que la regla de titular lee la identificación de un certificado real:

```
go test -tags sriintegration -run TestRealCertificateHolder ./sign/ -v
```

Sin las tres variables (ruta, clave y RUC) se salta. Si el titular es legible y coincide con el RUC, pasa y registra solo el tipo y la entidad; si es legible y no coincide, falla (la regla está mal); si es ilegible, se salta indicando solo la entidad. Nunca imprime la identificación, el sujeto, la ruta ni la clave.

## Licencia

MIT. Ver [LICENSE](LICENSE).

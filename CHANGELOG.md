# Changelog

## v0.2.0 (sin publicar)

Probada contra el ambiente de pruebas del SRI el 2026-12-01: autorizó factura con varias tarifas y propina, notas de crédito con `ExactVAT` (±1 centavo), nota de débito, liquidación de compra, guía de remisión y retenciones con dos sustentos y con pago al exterior.

### Cambios incompatibles

Ver la guía de migración del README («Migrar de la v0.1.0 a la v0.2.0»).

- `Line.TaxRate int` pasa a `Line.VAT VATCode` (código de la tabla 17 del SRI). El valor vacío es inválido a propósito (`line_tax_rate_unsupported`). El campo de error `lines[i].tax_rate` pasa a `lines[i].vat`.
- `Totals.Subtotal0` y `Totals.Subtotal15` desaparecen: los totales son por código (`Totals.VATBase(code)`, `Totals.VATOf(code)` y la lista `Totals.VAT`).
- `Withholding.Support` y `Withholding.Lines` pasan a `Withholding.Supports []SupportDocument`, cada uno con sus `Lines` y sus `Taxes`. Las rutas de error `support.…` pasan a `supports[i].…`.
- `SupportDocument.Subtotal0`, `Subtotal15` e `IVA` pasan a `Taxes []SupportTax`; cada `SupportTax` lleva `Kind` (`TaxVAT` al emitir). Una base de IVA 15 % con IVA 0 en un sustento ahora se rechaza.
- Los textos de más de 300 caracteres ya no se cortan: son el error `text_too_long`. `TruncateText` y `MaxTextLen` quedan exportados para cortar a propósito (un máximo cero o negativo da `""`).
- El motivo de una nota de crédito de más de 300 caracteres da `text_too_long` (antes `credit_note_reason_required`, que queda para el motivo vacío).
- `Validate` rechaza lo que el esquema del SRI no admite: fechas de calendario fuera de 2000 a 2099 (cada una con el código de su campo), importes o cantidades de más de 12 dígitos enteros (`amount_too_many_decimals`), un plazo de pago (`TermDays`) de más de 14 dígitos (`payment_amount_invalid`), y un valor retenido negativo o distinto de cero con porcentaje 0 (`withholding_amount_mismatch`).
- `sri.Plan` pasa a `sri.Reissue` (`ReissuePlan` conserva su nombre).
- Una retención leída con dos `<impuesto>` del mismo código en un sustento ya no los fusiona: se lee tal cual y no se puede volver a emitir.
- `Validate` sobre un documento con ICE o IRBPNR informa solo `line_other_tax_unsupported`.
- Los RIDE imprimen la fila «Subtotal sin impuestos» y, cuando el comprobante trae campos adicionales, el cuadro «Información adicional» (antes no existía); además la dirección del establecimiento se rotula «Dirección Sucursal», la forma de pago se imprime como «01 - EFECTIVO» en una tabla «Forma de pago» / «Valor» y el comprador o proveedor con dirección la muestra; una prueba que compare el texto del PDF puede necesitar ajuste.
- `ExplainFor(DocWithholding, …)` con el código 52 del SRI apunta al porcentaje del código de retención (antes daba la explicación general de un error de cálculo).

### Nuevo

- Tarifas de IVA de la tabla 17 como `VATCode` (`VAT0`, `VAT12`, `VAT14`, `VAT15`, `VAT5`, `VATNotSubject`, `VATExempt`, `VATDifferentiated`, `VAT13`), `VATRates()` y `VATCode.Rate()`. La librería acepta cualquier código; elegir la tarifa vigente es de quien llama.
- Lectura de ICE e IRBPNR (solo lectura: `Line.OtherTaxes`, `Totals.OtherTaxes`); el RIDE los imprime.
- Los RIDE reparten en varias líneas los textos largos (razón social, direcciones, nombre del comprador) sin que se encimen, y rechazan un logo que no sea un PNG o JPEG completo.
- Propina en la factura (`Invoice.Tip`, hasta el 10 % del subtotal sin impuestos) en el XML, los totales y el RIDE.
- Comprobantes nuevos con constructor, validación, lectura y RIDE: liquidación de compra 03 (`PurchaseSettlementXML`), nota de débito 05 (`DebitNoteXML`) y guía de remisión 06 (`DeliveryGuideXML`).
- Retención con varios documentos de sustento y proveedores del exterior (`SupplierKind`, `ForeignPayment`).
- Nota de crédito con IVA exacto: `CreditNote.ExactVAT` y `SettleCreditVAT`, para que las notas de una factura sumen al centavo.
- `RUCCheckDigit` (dígito verificador del RUC, solo orientativo) y `TruncateText`.
- Prueba de aceptación contra el SRI de pruebas (`-tags sriintegration`).

### Corregido

- El número de contribuyente especial de una retención se limita a 5 caracteres: la v0.1.0 podía armar un XML inválido contra el XSD.

## v0.1.0 (2026-11-26)

Primera versión pública, extraída del motor de facturación de Verith.

- `sri`: clave de acceso (módulo 11), RUC y cédula, XML de factura 1.1.0, nota de crédito 1.1.0 y retención 2.0.0 validados contra el XSD oficial, validación con códigos estables y mensajes en español, lectura de los tres comprobantes (con o sin `<autorizacion>`), sobre autorizado, `Explain`/`ExplainFor` y `ReissuePlan`.
- `sign`: firma XAdES-BES desde un `.p12` en memoria e `Inspect`.
- `soap`: cliente de recepción y autorización, errores clasificados y `Retryable`; sin reintentos.
- `ride`: RIDE en PDF de factura, nota de crédito y retención.
- Límites: IVA 0 % y 15 %, un documento de sustento por retención, sin proveedores del exterior en retenciones. Ver el README.
- API: `sri.Today()` (fecha de Ecuador); `Header.IssueDate` imprime su fecha de calendario tal como viene. `FinalConsumerLimit` y `soap.DefaultURLs` son ahora funciones. `soap.Error.Error()` devuelve texto en español por tipo (la causa sigue en `Unwrap`). `soap.Client.Authorize` rechaza (`KindClient`) una clave de otro ambiente sin llamar al SRI. `ride` rechaza un comprobante sin fecha de autorización.
- Deuda de API conocida (resuelta en la v0.2.0): `sri.Plan` era un nombre genérico, `Withholding.Support` admitía un solo documento de sustento y los textos libres de más de 300 caracteres se cortaban sin avisar.

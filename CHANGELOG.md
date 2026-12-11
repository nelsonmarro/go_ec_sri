# Changelog

## v0.5.0 (2026-12-11)

### Nuevo

- Regla general de titular por el perfil nacional de certificados (Norma Técnica ARCOTEL-2024-0176, agosto de 2024, apartado «1.6 Subject»): se lee el `Organization Identifier` (`2.5.4.97`) del sujeto, `TINEC-` o `VATEC-` + RUC válido, un solo atributo, de cualquier entidad sin regla específica.
- `sign.AuthorityNationalProfile` (`perfil_nacional`).
- Security Data combina la extensión `1.3.6.1.4.1.37746.3.11` con el perfil nacional: una sola fuente o las dos iguales dan ese RUC; las dos válidas y distintas, o ninguna, son ilegibles (`security_data`).

### Cambios de comportamiento

- Los certificados de entidades sin regla específica que siguen el perfil nacional pasan de ilegibles a legibles, con `Authority` `perfil_nacional`. Esto incluye a emisores que antes no tenían regla (por ejemplo otras variantes del nombre de Uanataca).
- Los certificados de Security Data que llevan el RUC solo en el sujeto pasan a ser legibles; si la extensión y el sujeto declaran RUC distintos, son ilegibles. Una extensión privada presente pero mal formada (o que no es un RUC válido) también los vuelve ilegibles, aunque el sujeto lleve un RUC válido del perfil.
- Un certificado autofirmado o de emisor desconocido que sigue el perfil nacional ahora se lee como `perfil_nacional` (la cadena de confianza no se valida).
- La regla general lee lo que el certificado declara: la cadena de confianza sigue sin validarse.

## v0.4.1 (2026-12-10)

### Correcciones

- Los certificados emitidos por `UANATACA CA2 2021` no se podían leer en v0.4.0: la regla de Uanataca solo reconocía `UANATACA CA2 2016`. Ahora reconoce ambas autoridades, con el CN exacto (no `UANATACA CA1 2021`, otros años ni prefijos), `O=UANATACA S.A.` y país `ES`.

## v0.4.0 (2026-12-10)

### Nuevo

- Segunda regla de titular en `sign.Inspect`: Uanataca (`CN=UANATACA CA2 2016`, `O=UANATACA S.A.`, país `ES`). Lee el RUC del atributo del sujeto `organizationIdentifier` (`2.5.4.97`): `TINEC-` o `VATEC-` seguido de un RUC válido de 13 dígitos; `Kind` siempre es `HolderIDRUC`. Cualquier otro caso (falta, dos atributos, otro prefijo, minúsculas, 10 dígitos, RUC inválido) es ilegible con `Authority` `uanataca`. No se lee el `serialNumber` ni las extensiones propias.
- `sign.AuthorityUanataca` (`uanataca`).
- Fuentes: la Declaración de Prácticas de Certificación de Uanataca v4.0 (2026-05-11, §1.2.1 y §3.1.1) y sus ocho certificados de prueba públicos (https://web.uanataca.com/ec/certificados-prueba/).

### Cambios de comportamiento

- Para los certificados emitidos por `UANATACA CA2 2016`, `Holder.Authority` pasa de vacío a `uanataca` y la identificación pasa a ser legible. Quien trataba el titular ilegible de forma especial debe revisarlo.

## v0.3.0 (2026-12-10)

### Nuevo

- `sign.Certificate.Issuer` y `sign.Certificate.Holder`: `Inspect` devuelve el emisor y la identificación del titular del certificado con el que `Sign` firma.
- `sign.HolderID`, `sign.HolderIDKind` y sus constantes (`HolderIDUnreadable`, `HolderIDRUC`, `HolderIDCedula`), con `Readable` y `MatchesRUC`.
- `sign.AuthoritySecurityData` (`security_data`), el nombre de la entidad en `HolderID.Authority`.
- `HolderID` implementa `String`, `GoString`, `slog.LogValuer` y `json.Marshaler` sin el número (`ruc:[redacted]`): imprimir (`%v`, `%+v`, `%#v`), registrar (`slog` de texto y JSON) o codificar a JSON un `HolderID` o un `Certificate` no emite la identificación; el número se lee del campo `Number`. No hay `UnmarshalJSON`.
- Entidades relevadas: Security Data (certificados de sociedad, regla `security_data`; exige CN, O y país `EC` del emisor). Cualquier otro certificado se informa como ilegible, no como error. La cadena de confianza no se valida.

### Cambios incompatibles

- `sign.Certificate` gana dos campos (`Issuer` y `Holder`): un literal sin nombres de campo deja de compilar (como pasó con `LineTotals` en la v0.2.0). Nada más cambia: `Sign` y los errores son los mismos.

## v0.2.0 (2026-12-01)

Probada contra el ambiente de pruebas del SRI el 2026-12-01, todo autorizado: factura con varias tarifas y propina; factura con ICE e IRBPNR, con unidad, detalles y guía de remisión, de exportación y con reembolsos; facturas con cada leyenda RIMPE (emprendedor y negocio popular); notas de crédito con `ExactVAT` (±1 centavo) y con ICE; notas de débito con ICE y con dos tarifas de IVA; liquidación de compra, también con reembolsos; guía de remisión; y retenciones con dos sustentos, con pago al exterior, sobre un sustento con ICE e IRBPNR y sobre una factura con propina.

### Cambios incompatibles

Ver la guía de migración del README («Migrar de la v0.1.0 a la v0.2.0»).

- Go mínimo 1.27 (la v0.1.0 pedía 1.26.1).

- `Line.TaxRate int` pasa a `Line.VAT VATCode` (código de la tabla 17 del SRI). El valor vacío es inválido a propósito (`line_tax_rate_unsupported`). El campo de error `lines[i].tax_rate` pasa a `lines[i].vat`.
- `Totals.Subtotal0` y `Totals.Subtotal15` desaparecen: los totales son por código (`Totals.VATBase(code)`, `Totals.VATOf(code)` y la lista `Totals.VAT`).
- `Withholding.Support` y `Withholding.Lines` pasan a `Withholding.Supports []SupportDocument`, cada uno con sus `Lines` y sus `Taxes`. Las rutas de error `support.…` pasan a `supports[i].…`.
- `SupportDocument.Subtotal0`, `Subtotal15` e `IVA` pasan a `Taxes []Tax`; `Tax` es el único tipo de impuesto impreso (también en las líneas, los reembolsos y la nota de débito) y lleva `Kind` (`TaxVAT`, `TaxICE`, `TaxIRBPNR`). Una base de IVA 15 % con IVA 0 en un sustento ahora se rechaza.
- `sri.Plan` pasa a `sri.Reissue` (`ReissuePlan` conserva su nombre).
- `LineTotals` ganó el campo `VATBase` en medio de la estructura: los literales sin nombres de campo dejan de compilar.
- Un sustento de retención sin líneas de retención da el código nuevo `withholding_lines_required` (antes `lines_required`), y el mensaje de `text_too_long` nombra los límites.
- El número de contribuyente especial de una retención se limita a 5 caracteres: `Validate` rechaza uno más largo (`issuer_special_taxpayer_invalid`).
- `PaymentMethods()` devuelve los nombres oficiales de la tabla 24 (antes nombres propios): quien los mostraba tal cual ve otro texto.
- Los textos de más de 300 caracteres ya no se cortan: son el error `text_too_long`. `TruncateText` y `MaxTextLen` quedan exportados para cortar a propósito (un máximo cero o negativo da `""`).
- El motivo de una nota de crédito de más de 300 caracteres da `text_too_long` (antes `credit_note_reason_required`, que queda para el motivo vacío).
- `Validate` rechaza lo que el esquema del SRI no admite: fechas de calendario fuera de 2000 a 2099 (cada una con el código de su campo, también las de la guía de remisión), importes o cantidades de más de 12 dígitos enteros en cualquier comprobante (`amount_too_many_decimals`), un plazo de pago (`TermDays`) de más de 14 dígitos (`payment_amount_invalid`), y un valor retenido negativo o distinto de cero con porcentaje 0 (`withholding_amount_mismatch`). Los mensajes nombran su límite.
- Una retención leída con dos `<impuesto>` del mismo código en un sustento ya no los fusiona: se lee tal cual y no se puede volver a emitir.
- `ParseCreditNote` llena `ExactVAT` cuando el IVA impreso está a un centavo del calculado sobre la misma base positiva (solo guarda el total por tarifa, no el reparto por línea): una nota leída y reemitida conserva ese IVA.
- El consumidor final ya no necesita nombre.
- Los RIDE cambian de trazado según el anexo 2 de la ficha técnica 2.34 (una prueba que compare el texto del PDF puede necesitar ajuste): texto medido con la letra real, columnas «Cód. Auxiliar» y «Detalle adicional» solo cuando se usan, unidad tras la cantidad, bloque inferior con «Información adicional» y «Forma de pago» a la izquierda y los totales a la derecha (la información adicional que no cabe junto a los totales baja a filas de ancho completo; una fila más alta que lo que queda de la página pasa a la siguiente y los encabezados de las tablas no se repiten; la nota de débito con ICE y varias tarifas imprime «Base imponible IVA n %»), fila «Subtotal sin impuestos», «Subtotal n %» sin el ICE, «Dirección Sucursal» y el comprador o proveedor con dirección.
- `ExplainFor(DocWithholding, …)` con el código 52 del SRI apunta al porcentaje del código de retención (antes daba la explicación general de un error de cálculo).
- Dependencia directa nueva: `github.com/phpdave11/gofpdf` v1.4.3 (medida del texto del RIDE). Dependencias indirectas actualizadas: `boombuler/barcode` v1.1.1, `hhrutter/tiff` v1.0.8, `mattn/go-runewidth` v0.0.31, `pdfcpu/pdfcpu` v0.16.4, `xdg-go/stringprep` v1.0.5, `go.yaml.in/yaml/v3` v3.0.6 y `golang.org/x/image` v0.48.0.
- `ExplainFor` con los códigos 64 y 68 en una factura o liquidación de compra apunta a la guía de remisión o a los comprobantes de reembolso, y con el 52 en una factura, nota de crédito o nota de débito pide revisar primero los valores que da quien llama (ICE, IRBPNR, `ExactVAT`, desglose de IVA).
- `Reproducible()` es un método con receptor por valor: exige `Unmodeled` vacío y que el valor leído pase `Validate`.

### Nuevo

- Tarifas de IVA de la tabla 17 como `VATCode` (`VAT0`, `VAT12`, `VAT14`, `VAT15`, `VAT5`, `VATNotSubject`, `VATExempt`, `VATDifferentiated`, `VAT13`), `VATRates()` y `VATCode.Rate()`. La librería acepta cualquier código; elegir la tarifa vigente es de quien llama.
- ICE e IRBPNR en la factura, la nota de crédito y la nota de débito (`Line.OtherTaxes`, `DebitNote.OtherTaxes`; el ICE entra en la base del IVA y el IRBPNR no; constante `IRBPNRCode`), con XML, totales y lectura. No en la liquidación de compra (su XSD solo admite IVA). La retención sobre un sustento con ICE o IRBPNR (`SupportDocument.Subtotal()`: bases de IVA menos ICE) y con propina (`SupportDocument.Tip`, solo factura, hasta el 10 %; al leer se infiere del exceso del total).
- Factura: `Line.Unit` (01 y 03), `Line.Details` (hasta 3; 01, 03 y 04), `Invoice.DeliveryGuideNumber`, exportación (`Invoice.Export`: los gastos entran en el total) y reembolsos (`Reimbursements` en factura y liquidación, `ReimbursementTotals`, código de documento 41), propina (`Invoice.Tip`, hasta el 10 % del subtotal sin impuestos).
- Leyendas RIMPE de emprendedor y de negocio popular (anexo 22; el ambiente de pruebas autorizó la segunda aunque el XSD publicado en 2022 solo admite la primera: una prueba fija que el XSD empaquetado la sigue rechazando).
- Catálogo de países de la tabla 25 (`Countries()`, `ValidCountry`, 259 renglones): obligatorio con el régimen general de una retención, en exportación y en el pago de un reembolso; solo en forma con los regímenes 02 y 03.
- Lectura de las retenciones de ISD (`WithholdingISD`); no se emiten (`withholding_isd_unsupported`).
- `Unmodeled []string` y `Reproducible()` en cada tipo `Parsed…`, con las constantes `UnmodeledNote…`: lo que la lectura no modela y lo que no se volvería a emitir igual. `Reproducible()` es verdadero solo si `Unmodeled` está vacío y el valor leído pasa `Validate` (también avisa de totales impresos que no son los calculados y de valores que se imprimirían distinto). Regla: si `!Reproducible()`, no reemitas el valor leído.
- Los RIDE reparten en varias líneas los textos largos sin que se encimen, imprimen el cuadro de exportación, la tabla de reembolsos, «Guía Remisión» y la etiqueta ISD, y rechazan un logo que no sea un PNG o JPEG completo.
- Comprobantes nuevos con constructor, validación, lectura y RIDE: liquidación de compra 03 (`PurchaseSettlementXML`), nota de débito 05 (`DebitNoteXML`, con el IVA en el documento: `DebitNote.VAT []VATBase{Code, Base}`, cuyas bases suman los motivos más el ICE) y guía de remisión 06 (`DeliveryGuideXML`).
- Validación: un sustento de la guía de remisión con `DocType` vacío es una factura.
- Retención con varios documentos de sustento y proveedores del exterior (`SupplierKind`, `ForeignPayment`).
- Nota de crédito con IVA exacto: `CreditNote.ExactVAT` y `SettleCreditVAT`, para que las notas de una factura sumen al centavo.
- `RUCCheckDigit` (dígito verificador del RUC, solo orientativo) y `TruncateText`.
- Prueba de aceptación contra el SRI de pruebas (`-tags sriintegration`), con los interruptores `SRI_TEST_EXPLORE_FOREIGN_NO_PAYMENT`, `SRI_TEST_EXPLORE_RIMPE_POPULAR` y `SRI_TEST_EXPLORE_RIMPE_ENTREPRENEUR`.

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

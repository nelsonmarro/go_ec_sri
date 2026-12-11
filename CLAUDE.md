# go_ec_sri — reglas del proyecto

Librería pública (MIT) de facturación electrónica del SRI de Ecuador, extraída del motor de Verith. Módulo `github.com/nelsonmarro/go_ec_sri`, Go 1.27.

## Paquetes

- `sri` (raíz): clave de acceso, RUC y cédula (`RUCCheckDigit` es orientativo: avisa, nunca rechaza), tipos y ambientes, constructores de XML de seis comprobantes (factura 01, liquidación de compra 03, nota de crédito 04, nota de débito 05, guía de remisión 06, retención 07), tarifas de IVA como `VATCode` (tabla 17) con totales por código, un solo tipo `Tax` para los impuestos impresos (IVA, ICE e IRBPNR en factura, nota de crédito y nota de débito, no en la liquidación; `IRBPNRCode`), exportación y reembolsos en la factura y la liquidación, `Countries()`/`ValidCountry` (tabla 25), retención con varios sustentos (`Supports`), proveedores del exterior, sustento con ICE, IRBPNR o propina, `CreditNote.ExactVAT` (también al leer) y `SettleCreditVAT`, `DebitNote.VAT` (desglose de IVA del documento), validación con códigos estables, lectura de los seis comprobantes con `Unmodeled` y `Reproducible()` (si es falso, no se reemite lo leído; las retenciones de ISD se leen y no se emiten), sobre autorizado, `Explain`/`ExplainFor` y `ReissuePlan` (devuelve `Reissue`). Los textos que pasan del límite son `text_too_long`: la librería no corta; `TruncateText` corta a pedido. `sri.Today()` entrega la fecha de Ecuador para `Header.IssueDate`; la librería imprime la fecha de calendario tal como viene y no la convierte.
- `sign`: firma XAdES-BES desde un `.p12` en memoria e `Inspect` (vigencia, emisor y titular del certificado, con reglas de Security Data y Uanataca y la regla general del perfil nacional ARCOTEL-2024-0176; la cadena de confianza no se valida).
- `soap`: cliente de recepción y autorización (único con red, mediante un `*http.Client` inyectado); errores clasificados en español y `Retryable`; sin reintentos. `Authorize` rechaza una clave de otro ambiente. La prueba de aceptación contra el SRI de pruebas (`-tags sriintegration`) no corre sin variables.
- `ride`: RIDE en PDF de los seis comprobantes según el anexo 2; mide el texto con la letra real (`gofpdf`, dependencia directa); exige el sobre `<autorizacion>` con número y fecha.

`FinalConsumerLimit()` y `soap.DefaultURLs()` son funciones (solo lectura); no exponer variables globales mutables.

## Reglas

1. **TDD siempre** (RED visto fallar por la razón correcta, GREEN, refactor) y al menos una mutación manual por comportamiento clave. Cobertura >= 80 % por paquete. Los tests que protegen códigos, tarifas o importes usan literales.
2. **Dinero, cantidades y tarifas en `decimal.Decimal`**; nunca `float64`.
3. **Español** en los mensajes al usuario (`ValidationError.Message`, explicaciones); **inglés técnico** en código y comentarios. Ningún mensaje menciona a Verith ni sus pantallas.
4. Ninguna función lee ni escribe archivos ni guarda estado; solo `soap` hace red.
5. **Sin datos reales ni secretos**: RUC, cédulas, nombres, direcciones, correos y claves de acceso son ficticios. Los RUC ficticios son válidos en estructura (13 dígitos que terminan en `001`) y las cédulas pasan el módulo 10. Los RUC de sociedad o entidad pública de los fixtures generales fallan el dígito verificador a propósito (`1790000002001`, `1790000000001`); un RUC que lo pasa aparece solo donde una prueba lo necesita (las de `RUCCheckDigit`: de la provincia 30 y calculados, no consultados, y `1790000001001`, que lo pasa a propósito); la prueba que dice «falla el módulo 11» usa uno que de verdad falla. Sin `.p12` ni `.env` en el repo; la clave del certificado de prueba es la constante `testPassphrase = "prueba"`.
6. XML de salida validado con `xmllint` contra los XSD oficiales y con archivos golden; bajo CI (`CI` definida) la falta de `xmllint` hace fallar las pruebas en lugar de saltarlas.
7. **Una regla de titular se escribe solo con certificados reales relevados; los certificados de prueba se generan en memoria y los valores son ficticios.**
8. Commits convencionales, descripción en español.

## Verificación

```
go build ./... && go vet ./... && go run honnef.co/go/tools/cmd/staticcheck@latest ./... && go test -race -cover ./...
go run golang.org/x/vuln/cmd/govulncheck@latest ./...
```
(El binario local de `staticcheck` falla con go1.27: se ejecuta con `go run`. El CI fija las versiones.)

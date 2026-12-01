# testdata

Todos los datos de este directorio son ficticios: RUC y cédulas estructuralmente válidos pero inexistentes, nombres genéricos y direcciones inventadas. Nunca se agregan datos reales, certificados `.p12` ni secretos.

All data here is fictitious: structurally valid but non-existent RUC and cédulas, generic names and made-up addresses. Never add real data, `.p12` files or secrets.

- `golden/`: XML sin firmar que producen los constructores.
- `authorized/`: los mismos comprobantes dentro del sobre `<autorizacion>`, generados con `AuthorizedXML` (`go test -run TestAuthorizedSamples -update`).
- `read/`: comprobantes escritos por otros sistemas para probar la lectura: una retención 1.0.0 en ISO-8859-1 (la codificación es intencional; no la vuelvas a guardar como UTF-8), una retención 2.0.0 indentada en su sobre, otra con tres sustentos y pago al exterior (`retencion_200_tres_sustentos.xml`) y una nota de crédito con el comprobante como texto escapado.
- `read/factura_ice_irbpnr.xml`: factura con ICE e IRBPNR (códigos 3051 y 5001) para probar la lectura, el RIDE de los totales y que `Validate` los rechaza sin repetir la causa.
- `read/factura_propina.xml`: factura con propina para probar la lectura de `propina` y su impresión en el RIDE.
- `golden/` también trae `purchase_settlement_03`, `debit_note_05`, `delivery_guide_06`, `invoice_01_rates` (varias tarifas), `invoice_01_tip` (propina) y las retenciones `withholding_07_two_supports`, `withholding_07_informative` y `withholding_07_foreign` (pago al exterior).
- `authorized/` también trae, además de lo que genera `TestAuthorizedSamples`: `purchase_settlement_03.xml` (`go test -run TestAuthorizedSettlementSample -update .`), `debit_note_05.xml` (`go test -run TestDebitNoteAuthorizedSample -update .`) y `delivery_guide_06.xml` (`go test -run TestAuthorizedDeliveryGuideSample -update .`).
- `read/guia_100.xml`: guía de remisión 1.0.0 de otro sistema, dentro del sobre, con dos destinatarios (uno con sustento, otro con ruta y establecimiento de destino) y cantidades de 2 decimales.
- `read/retencion_100_dos_sustentos.xml`: retención 1.0.0 con dos sustentos.

# XSD oficiales

- `ComprobanteRetencion_V2.0.0.xsd`: SRI, «Esquemas XSD Y XML Tipo de documento Comprobante de Retención – Versión 1.0.0 – 2.0.0» (actualizado a febrero 2022), descargado de https://www.sri.gob.ec/facturacion-electronica el 2026-11-16 (zip sha256 `d365dec7ffe15199ddb1eefa8b91c12e4bdc884cbc40b4177410466148c255f8`). Vigente con la ficha técnica Off-line 2.34 (julio 2026).
- `xmldsig-core-schema.xsd`: W3C, https://www.w3.org/TR/xmldsig-core/xmldsig-core-schema.xsd, importado por el esquema del SRI.

- `factura_V1.1.0.xsd`: SRI, «Esquemas XSD Y XML Tipo de documento Factura – Versión 1.0.0 – 1.1.0 – 2.0.0 – 2.1.0» (actualizado a febrero 2022), descargado de https://www.sri.gob.ec/facturacion-electronica el 2026-11-18 (zip sha256 `ba1ff0c4e329fe759c3f88dc75f2975780b315b6eb3d0069071b77c1f26fec03`).
- `NotaCredito_V1.1.0.xsd`: SRI, «Esquemas XSD Y XML Tipo de documento Nota de Crédito – Versión 1.0.0 – 1.1.0» (actualizado a febrero 2022), descargado del mismo sitio el 2026-11-18 (zip sha256 `9b7e9c1a240ae39a858aa8fbaf91c41c761417e7bd763ccb20ffc0b81ad1bd43`).
- `NotaDebito_V1.0.0.xsd`: SRI, «Esquemas XSD y XML – Nota de Débito – Versión 1.0.0» (actualizado a febrero 2022), descargado de https://www.sri.gob.ec/facturacion-electronica el 2026-12-01 (zip sha256 `068a70165bf76974fb64ea435d66d927863569083b1a5ce5d017b4f50d21ab14`, XSD sha256 `f40323adef667a2d95de75a611272a78b73a7f82711201bd7a7a52d3bb353fd6`).
- `LiquidacionCompra_V1.1.0.xsd`: SRI, «Esquemas XSD y XML – Liquidación – Versión 1.0.0 – 1.1.0» (actualizado a febrero 2022), descargado de https://www.sri.gob.ec/facturacion-electronica el 2026-12-01 (zip sha256 `4ecd62bb9be31469a4fa80d16b891ed8e1ee1afd8b4f9a799e3818e9d96dc329`, XSD sha256 `58c9cd96edf93d92ef6692cd028e689080257c9ba2941fe04fe1d426ebc4b5b6`).
- `GuiaRemision_V1.1.0.xsd`: SRI, «Esquemas XSD y XML – Guía de Remisión – Versión 1.0.0 – 1.1.0» (actualizado a febrero 2022), descargado de https://www.sri.gob.ec/facturacion-electronica el 2026-12-01 (zip sha256 `2830d06822b7110f0dd29364320071f5389b8c4471b2c842fe965e38d6c59ba2`, XSD sha256 `4777fd94b5f7b108da3db0dd3d2c71d1539ced221cba246ebeaa40fb17f3dee1`). `xmllint` escribe el aviso «Unsupported version '1.1'» al compilarlo; es inofensivo y la prueba mira el código de salida, no el texto.

Los tests validan con `xmllint --noout --nonet --schema` (paquete libxml2).

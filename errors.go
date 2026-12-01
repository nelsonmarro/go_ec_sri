package sri

import "strings"

// ValidationError is one problem Validate found. Field is the path of the
// field (lines[2].quantity, buyer.id), Code is stable English snake_case and
// Message is clear Spanish fit for the end user.
type ValidationError struct{ Field, Code, Message string }

// ValidationErrors are all the problems Validate found, in document order.
type ValidationErrors []ValidationError

// Error joins every problem as "field: message", separated by "; ".
func (v ValidationErrors) Error() string {
	parts := make([]string, len(v))
	for i, e := range v {
		parts[i] = e.Field + ": " + e.Message
	}
	return strings.Join(parts, "; ")
}

// Validation codes: stable values of ValidationError.Code. Changing one is a
// breaking change.
const (
	CodeIssuerRUCInvalid               = "issuer_ruc_invalid"
	CodeIssuerNameRequired             = "issuer_name_required"
	CodeIssuerAddressRequired          = "issuer_address_required"
	CodeHeaderEnvironmentInvalid       = "header_environment_invalid"
	CodeHeaderEstablishmentInvalid     = "header_establishment_invalid"
	CodeHeaderEmissionPointInvalid     = "header_emission_point_invalid"
	CodeHeaderSequentialInvalid        = "header_sequential_invalid"
	CodeHeaderIssueDateRequired        = "header_issue_date_required"
	CodeAccessKeyInvalid               = "access_key_invalid"
	CodeAccessKeyMismatch              = "access_key_mismatch"
	CodePartyIDTypeInvalid             = "party_id_type_invalid"
	CodePartyRUCInvalid                = "party_ruc_invalid"
	CodePartyCedulaInvalid             = "party_cedula_invalid"
	CodePartyPassportInvalid           = "party_passport_invalid"
	CodePartyFinalConsumerID           = "party_final_consumer_id"
	CodePartyNameRequired              = "party_name_required"
	CodePartyEmailInvalid              = "party_email_invalid"
	CodeBuyerFinalConsumerLimit        = "buyer_final_consumer_limit"
	CodeLinesRequired                  = "lines_required"
	CodeLineDescriptionRequired        = "line_description_required"
	CodeLineNegativeAmount             = "line_negative_amount"
	CodeLineDiscountExceeds            = "line_discount_exceeds"
	CodeLineTaxRateUnsupported         = "line_tax_rate_unsupported"
	CodeLineOtherTaxUnsupported        = "line_other_tax_unsupported"
	CodeOtherTaxInvalid                = "other_tax_invalid"
	CodePaymentsRequired               = "payments_required"
	CodePaymentMethodInvalid           = "payment_method_invalid"
	CodePaymentsTotalMismatch          = "payments_total_mismatch"
	CodeAdditionalFieldsLimit          = "additional_fields_limit"
	CodeAdditionalFieldInvalid         = "additional_field_invalid"
	CodeCreditNoteModifiedInvalid      = "credit_note_modified_invalid"
	CodeCreditNoteReasonRequired       = "credit_note_reason_required"
	CodeCreditNoteVATInvalid           = "credit_note_vat_invalid"
	CodeCreditNoteVATOutOfRange        = "credit_note_vat_out_of_range"
	CodeWithholdingPeriodRequired      = "withholding_period_required"
	CodeSupportDocumentInvalid         = "support_document_invalid"
	CodeSupportSustentoInvalid         = "support_sustento_invalid"
	CodeWithholdingSupplierKindInvalid = "withholding_supplier_kind_invalid"
	CodeSupportForeignPaymentInvalid   = "support_foreign_payment_invalid"
	CodeSupportTotalsMismatch          = "support_totals_mismatch"
	CodeSupportTipInvalid              = "support_tip_invalid"
	CodeSupportTaxInvalid              = "support_tax_invalid"
	CodeSupportsRequired               = "supports_required"
	CodeSupportDocumentDuplicated      = "support_document_duplicated"
	CodeWithholdingLineInvalid         = "withholding_line_invalid"
	CodeWithholdingISDUnsupported      = "withholding_isd_unsupported"
	CodeWithholdingIVAPercentage       = "withholding_iva_percentage"
	CodeWithholdingAmountMismatch      = "withholding_amount_mismatch"
	CodeTextTooLong                    = "text_too_long"
	CodeWithholdingLinesRequired       = "withholding_lines_required"
	CodeIssuerWithholdingAgentInvalid  = "issuer_withholding_agent_invalid"
	CodeIssuerSpecialTaxpayerInvalid   = "issuer_special_taxpayer_invalid"
	CodeIssuerRimpeInvalid             = "issuer_rimpe_invalid"
	CodeLineDetailInvalid              = "line_detail_invalid"
	CodeAmountTooManyDecimals          = "amount_too_many_decimals"
	CodeExportInvalid                  = "export_invalid"
	CodeInvoiceDeliveryGuideInvalid    = "invoice_delivery_guide_invalid"
	CodeTipInvalid                     = "tip_invalid"
	CodeTipExceedsLimit                = "tip_exceeds_limit"
	CodePaymentAmountInvalid           = "payment_amount_invalid"
	CodeCreditNoteFinalConsumer        = "credit_note_final_consumer"
	CodeTotalZero                      = "total_zero"
	CodeDebitNoteFinalConsumer         = "debit_note_final_consumer"
	CodeDebitNoteModifiedInvalid       = "debit_note_modified_invalid"
	CodeDebitNoteReasonsRequired       = "debit_note_reasons_required"
	CodeDebitNoteReasonInvalid         = "debit_note_reason_invalid"
	CodeDebitNoteVATInvalid            = "debit_note_vat_invalid"
	CodeDebitNoteVATMismatch           = "debit_note_vat_mismatch"
	CodeSettlementFinalConsumer        = "settlement_final_consumer"
	CodeGuideOriginRequired            = "guide_origin_required"
	CodeGuidePlateInvalid              = "guide_plate_invalid"
	CodeGuideTransportDatesInvalid     = "guide_transport_dates_invalid"
	CodeGuideRecipientsRequired        = "guide_recipients_required"
	CodeGuideRecipientInvalid          = "guide_recipient_invalid"
	CodeGuideSupportInvalid            = "guide_support_invalid"
	CodeGuideItemsRequired             = "guide_items_required"
	CodeGuideItemInvalid               = "guide_item_invalid"
	CodeReimbursementInvalid           = "reimbursement_invalid"
	CodeReimbursementTaxInvalid        = "reimbursement_tax_invalid"
)

// validationMessages maps each stable code to its message. Changing a code is
// a breaking change.
var validationMessages = map[string]string{
	CodeIssuerRUCInvalid:               "El RUC del emisor no tiene el formato del SRI (13 dígitos que terminan en 001).",
	CodeIssuerNameRequired:             "Falta la razón social del emisor.",
	CodeIssuerAddressRequired:          "Falta la dirección de la matriz del emisor.",
	CodeHeaderEnvironmentInvalid:       "El ambiente debe ser 1 (pruebas) o 2 (producción).",
	CodeHeaderEstablishmentInvalid:     "El establecimiento debe tener 3 dígitos.",
	CodeHeaderEmissionPointInvalid:     "El punto de emisión debe tener 3 dígitos.",
	CodeHeaderSequentialInvalid:        "El secuencial debe tener de 1 a 9 dígitos y ser mayor que cero.",
	CodeHeaderIssueDateRequired:        "Falta la fecha de emisión o su año no está entre 2000 y 2099.",
	CodeAccessKeyInvalid:               "La clave de acceso no es válida (49 dígitos con su dígito verificador).",
	CodeAccessKeyMismatch:              "La clave de acceso no coincide con los datos del comprobante.",
	CodePartyIDTypeInvalid:             "El tipo de identificación no es válido.",
	CodePartyRUCInvalid:                "El RUC no tiene el formato del SRI (13 dígitos que terminan en 001).",
	CodePartyCedulaInvalid:             "La cédula no es válida.",
	CodePartyPassportInvalid:           "El pasaporte o la identificación del exterior no es válida.",
	CodePartyFinalConsumerID:           "El consumidor final se identifica con 9999999999999.",
	CodePartyNameRequired:              "Falta el nombre o la razón social.",
	CodePartyEmailInvalid:              "El correo no es válido.",
	CodeBuyerFinalConsumerLimit:        "Una factura de más de USD 50 no puede ir a consumidor final.",
	CodeLinesRequired:                  "El comprobante no tiene ítems.",
	CodeLineDescriptionRequired:        "Cada ítem necesita una descripción.",
	CodeLineNegativeAmount:             "La cantidad, el precio y el descuento no pueden ser negativos.",
	CodeLineDiscountExceeds:            "El descuento no puede ser mayor que el valor del ítem.",
	CodeLineTaxRateUnsupported:         "La tarifa de IVA no es válida. Use un código de la tabla de tarifas del SRI.",
	CodeLineOtherTaxUnsupported:        "La liquidación de compra no admite ICE ni IRBPNR: el esquema del SRI solo acepta IVA en ella.",
	CodeOtherTaxInvalid:                "Cada ICE o IRBPNR necesita el tipo de impuesto (3 o 5), un código de 1 a 4 dígitos que no se repita, una tarifa no negativa de hasta 4 dígitos con 2 decimales como máximo, y una base y un valor no negativos de hasta 2 decimales y 12 dígitos enteros.",
	CodePaymentsRequired:               "Falta la forma de pago.",
	CodePaymentMethodInvalid:           "La forma de pago no es válida.",
	CodePaymentsTotalMismatch:          "Los pagos no suman el total del comprobante.",
	CodeAdditionalFieldsLimit:          "Se admiten hasta 15 campos adicionales.",
	CodeAdditionalFieldInvalid:         "Cada campo adicional necesita nombre y un valor de hasta 300 caracteres.",
	CodeCreditNoteModifiedInvalid:      "La nota de crédito necesita el número (001-001-000000123) y la fecha de la factura que modifica.",
	CodeCreditNoteReasonRequired:       "La nota de crédito necesita un motivo de hasta 300 caracteres.",
	CodeCreditNoteVATInvalid:           "El IVA exacto de la nota de crédito no es válido: un valor por tarifa presente en la nota, no negativo y con 2 decimales.",
	CodeCreditNoteVATOutOfRange:        "El IVA exacto no puede alejarse más de un centavo del IVA calculado.",
	CodeWithholdingPeriodRequired:      "Falta el período fiscal de la retención o su año no está entre 2000 y 2099.",
	CodeSupportDocumentInvalid:         "El documento de sustento no es válido (tipo, número, fecha o autorización).",
	CodeSupportSustentoInvalid:         "El código de sustento no vale para ese tipo de documento.",
	CodeSupportTotalsMismatch:          "Los totales del documento de sustento no cuadran: el total debe ser las bases de IVA más el IVA, el IRBPNR y la propina.",
	CodeSupportTipInvalid:              "La propina del documento de sustento solo vale en una factura (01), no puede ser negativa ni tener más de 2 decimales, y no puede superar el 10 % del subtotal sin impuestos.",
	CodeWithholdingSupplierKindInvalid: "El tipo de sujeto retenido debe ser 01 (persona natural) o 02 (sociedad), y es obligatorio con una identificación del exterior.",
	CodeSupportForeignPaymentInvalid:   "Los datos del pago al exterior no son válidos: régimen 01, 02 o 03; país de 3 o 4 dígitos (con el régimen 01, un código de la tabla 25 de países; con el 03, no puede ser 593); y sujeto a retención solo sin convenio de doble tributación.",
	CodeSupportsRequired:               "La retención necesita al menos un documento de sustento.",
	CodeSupportDocumentDuplicated:      "El documento de sustento está repetido.",
	CodeSupportTaxInvalid:              "Cada impuesto del documento de sustento necesita su tipo (Kind: 2 IVA, 3 ICE, 5 IRBPNR), un código válido que no se repita, valores no negativos de hasta 2 decimales y 12 dígitos enteros y, solo en ICE e IRBPNR, una tarifa de hasta 3 dígitos (en el IVA la tarifa se deja en cero: sale del código).",
	CodeWithholdingLineInvalid:         "Cada retención necesita impuesto, código, base y porcentaje válidos.",
	CodeWithholdingISDUnsupported:      "Esta versión lee las retenciones de ISD pero no las emite.",
	CodeWithholdingIVAPercentage:       "El porcentaje de retención de IVA debe ser 0, 10, 20, 30, 50, 70 o 100.",
	CodeWithholdingAmountMismatch:      "El valor retenido debe ser la base por el porcentaje.",
	CodeExportInvalid:                  "Los datos de exportación no son válidos: Incoterm de 1 a 10 letras mayúsculas, lugar y puertos de hasta 300 caracteres, país de origen de la tabla 25 (destino y adquisición son opcionales) y gastos no negativos de hasta 2 decimales y 12 dígitos enteros.",
	CodeInvoiceDeliveryGuideInvalid:    "La guía de remisión de la factura debe tener la forma 001-001-000000123.",
	CodeTextTooLong:                    "El texto supera el largo que admite el SRI: 300 caracteres en los textos, 50 en la unidad de medida, 25 en los códigos y 20 en el documento aduanero único.",
	CodeWithholdingLinesRequired:       "El documento de sustento no tiene retenciones.",
	CodeIssuerWithholdingAgentInvalid:  "El número de resolución de agente de retención debe tener de 1 a 8 dígitos.",
	CodeIssuerSpecialTaxpayerInvalid:   "El número de contribuyente especial debe tener de 3 a 13 letras o dígitos (de 3 a 5 en una retención).",
	CodeIssuerRimpeInvalid:             "El régimen RIMPE no es válido.",
	CodeLineDetailInvalid:              "Cada ítem admite hasta 3 detalles adicionales, cada uno con nombre y valor de 1 a 300 caracteres.",
	CodeAmountTooManyDecimals:          "El valor tiene más decimales o más dígitos de los que admite el SRI (cantidad y precio hasta 6 decimales; montos hasta 2; hasta 12 dígitos enteros).",
	CodePaymentAmountInvalid:           "Cada pago necesita un valor mayor que cero y un plazo que no sea negativo ni tenga más de 14 dígitos.",
	CodeCreditNoteFinalConsumer:        "Una nota de crédito no puede emitirse a consumidor final.",
	CodeTipInvalid:                     "La propina no puede ser negativa ni tener más de 2 decimales o de 12 dígitos enteros.",
	CodeTipExceedsLimit:                "La propina no puede superar el 10 % del subtotal sin impuestos.",
	CodeTotalZero:                      "El comprobante debe tener un valor mayor que cero.",
	CodeDebitNoteFinalConsumer:         "Una nota de débito no puede emitirse a consumidor final.",
	CodeDebitNoteModifiedInvalid:       "La nota de débito necesita el número (001-001-000000123) y la fecha de la factura que modifica.",
	CodeDebitNoteReasonsRequired:       "La nota de débito necesita al menos un motivo.",
	CodeDebitNoteReasonInvalid:         "Cada motivo necesita un texto y un valor mayor que cero.",
	CodeDebitNoteVATInvalid:            "El desglose de IVA de la nota de débito necesita al menos una entrada, con un código de la tabla de tarifas que no se repita y una base mayor que cero de hasta 2 decimales y 12 dígitos enteros.",
	CodeDebitNoteVATMismatch:           "Las bases de IVA de la nota de débito deben sumar los motivos más el ICE.",
	CodeSettlementFinalConsumer:        "Una liquidación de compra no puede emitirse a consumidor final.",
	CodeGuideOriginRequired:            "Falta la dirección de partida.",
	CodeGuidePlateInvalid:              "La placa debe tener de 1 a 20 caracteres.",
	CodeGuideTransportDatesInvalid:     "Las fechas de transporte no son válidas: el inicio no puede ser anterior a la emisión ni el fin anterior al inicio.",
	CodeGuideRecipientsRequired:        "La guía de remisión necesita al menos un destinatario.",
	CodeGuideRecipientInvalid:          "Cada destinatario necesita identificación, nombre, dirección y motivo de traslado válidos.",
	CodeGuideSupportInvalid:            "El documento de sustento del traslado no es válido: debe ser una factura (01) con número 001-001-000000123, fecha entre 2000 y 2099 y, si se indica, autorización de 10, 37 o 49 dígitos.",
	CodeGuideItemsRequired:             "Cada destinatario necesita al menos un ítem.",
	CodeReimbursementInvalid:           "Cada comprobante de reembolso necesita la identificación y el tipo de proveedor (01 o 02), país de pago de la tabla 25 (obligatorio), tipo de documento de 2 o 3 dígitos, número 001-001-000000123, fecha entre 2000 y 2099 y autorización de 10, 37 o 49 dígitos.",
	CodeReimbursementTaxInvalid:        "Cada impuesto de un comprobante de reembolso necesita tipo (IVA, ICE o IRBPNR), código sin repetir (el del IVA de la tabla; de 1 a 4 dígitos en ICE e IRBPNR), tarifa (en ICE e IRBPNR de hasta 4 dígitos y 2 decimales; en IVA se deja en cero), base y valor no negativos de hasta 2 decimales y 12 dígitos enteros; el IVA debe ser la base por su tarifa.",
	CodeGuideItemInvalid:               "Cada ítem de la guía necesita una descripción y una cantidad mayor que cero.",
}

// validation collects problems in the order they are found.
type validation struct{ errs ValidationErrors }

func (v *validation) add(field, code string) {
	v.errs = append(v.errs, ValidationError{Field: field, Code: code, Message: validationMessages[code]})
}

// result is nil when nothing was found (an untyped nil, so err == nil holds)
// and the ValidationErrors otherwise.
func (v *validation) result() error {
	if len(v.errs) == 0 {
		return nil
	}
	return v.errs
}

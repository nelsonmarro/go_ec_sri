package sri

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidationMessages(t *testing.T) {
	want := map[string]string{
		"issuer_ruc_invalid":                "El RUC del emisor no tiene el formato del SRI (13 dígitos que terminan en 001).",
		"issuer_name_required":              "Falta la razón social del emisor.",
		"issuer_address_required":           "Falta la dirección de la matriz del emisor.",
		"header_environment_invalid":        "El ambiente debe ser 1 (pruebas) o 2 (producción).",
		"header_establishment_invalid":      "El establecimiento debe tener 3 dígitos.",
		"header_emission_point_invalid":     "El punto de emisión debe tener 3 dígitos.",
		"header_sequential_invalid":         "El secuencial debe tener de 1 a 9 dígitos y ser mayor que cero.",
		"header_issue_date_required":        "Falta la fecha de emisión o su año no está entre 2000 y 2099.",
		"access_key_invalid":                "La clave de acceso no es válida (49 dígitos con su dígito verificador).",
		"access_key_mismatch":               "La clave de acceso no coincide con los datos del comprobante.",
		"party_id_type_invalid":             "El tipo de identificación no es válido.",
		"party_ruc_invalid":                 "El RUC no tiene el formato del SRI (13 dígitos que terminan en 001).",
		"party_cedula_invalid":              "La cédula no es válida.",
		"party_passport_invalid":            "El pasaporte o la identificación del exterior no es válida.",
		"party_final_consumer_id":           "El consumidor final se identifica con 9999999999999.",
		"party_name_required":               "Falta el nombre o la razón social.",
		"party_email_invalid":               "El correo no es válido.",
		"buyer_final_consumer_limit":        "Una factura de más de USD 50 no puede ir a consumidor final.",
		"lines_required":                    "El comprobante no tiene ítems.",
		"line_description_required":         "Cada ítem necesita una descripción.",
		"line_negative_amount":              "La cantidad, el precio y el descuento no pueden ser negativos.",
		"line_discount_exceeds":             "El descuento no puede ser mayor que el valor del ítem.",
		"line_tax_rate_unsupported":         "La tarifa de IVA no es válida. Use un código de la tabla de tarifas del SRI.",
		"line_other_tax_unsupported":        "La liquidación de compra no admite ICE ni IRBPNR: el esquema del SRI solo acepta IVA en ella.",
		"other_tax_invalid":                 "Cada ICE o IRBPNR necesita el tipo de impuesto (3 o 5), un código de 1 a 4 dígitos que no se repita, una tarifa no negativa de hasta 4 dígitos con 2 decimales como máximo, y una base y un valor no negativos de hasta 2 decimales y 12 dígitos enteros.",
		"payments_required":                 "Falta la forma de pago.",
		"payment_method_invalid":            "La forma de pago no es válida.",
		"payments_total_mismatch":           "Los pagos no suman el total del comprobante.",
		"additional_fields_limit":           "Se admiten hasta 15 campos adicionales.",
		"additional_field_invalid":          "Cada campo adicional necesita nombre y un valor de hasta 300 caracteres.",
		"credit_note_modified_invalid":      "La nota de crédito necesita el número (001-001-000000123) y la fecha de la factura que modifica.",
		"credit_note_reason_required":       "La nota de crédito necesita un motivo de hasta 300 caracteres.",
		"credit_note_vat_invalid":           "El IVA exacto de la nota de crédito no es válido: un valor por tarifa presente en la nota, no negativo y con 2 decimales.",
		"credit_note_vat_out_of_range":      "El IVA exacto no puede alejarse más de un centavo del IVA calculado.",
		"withholding_period_required":       "Falta el período fiscal de la retención o su año no está entre 2000 y 2099.",
		"support_document_invalid":          "El documento de sustento no es válido (tipo, número, fecha o autorización).",
		"support_sustento_invalid":          "El código de sustento no vale para ese tipo de documento.",
		"support_totals_mismatch":           "Los totales del documento de sustento no cuadran: el total debe ser las bases de IVA más el IVA, el IRBPNR y la propina.",
		"support_tip_invalid":               "La propina del documento de sustento solo vale en una factura (01), no puede ser negativa ni tener más de 2 decimales, y no puede superar el 10 % del subtotal sin impuestos.",
		"support_tax_invalid":               "Cada impuesto del documento de sustento necesita su tipo (Kind: 2 IVA, 3 ICE, 5 IRBPNR), un código válido que no se repita, valores no negativos de hasta 2 decimales y 12 dígitos enteros y, solo en ICE e IRBPNR, una tarifa de hasta 3 dígitos (en el IVA la tarifa se deja en cero: sale del código).",
		"supports_required":                 "La retención necesita al menos un documento de sustento.",
		"support_document_duplicated":       "El documento de sustento está repetido.",
		"withholding_line_invalid":          "Cada retención necesita impuesto, código, base y porcentaje válidos.",
		"withholding_isd_unsupported":       "Esta versión lee las retenciones de ISD pero no las emite.",
		"withholding_iva_percentage":        "El porcentaje de retención de IVA debe ser 0, 10, 20, 30, 50, 70 o 100.",
		"withholding_supplier_kind_invalid": "El tipo de sujeto retenido debe ser 01 (persona natural) o 02 (sociedad), y es obligatorio con una identificación del exterior.",
		"support_foreign_payment_invalid":   "Los datos del pago al exterior no son válidos: régimen 01, 02 o 03; país de 3 o 4 dígitos (con el régimen 01, un código de la tabla 25 de países; con el 03, no puede ser 593); y sujeto a retención solo sin convenio de doble tributación.",
		"withholding_amount_mismatch":       "El valor retenido debe ser la base por el porcentaje.",
		"export_invalid":                    "Los datos de exportación no son válidos: Incoterm de 1 a 10 letras mayúsculas, lugar y puertos de hasta 300 caracteres, país de origen de la tabla 25 (destino y adquisición son opcionales) y gastos no negativos de hasta 2 decimales y 12 dígitos enteros.",
		"invoice_delivery_guide_invalid":    "La guía de remisión de la factura debe tener la forma 001-001-000000123.",
		"text_too_long":                     "El texto supera el largo que admite el SRI: 300 caracteres en los textos, 50 en la unidad de medida, 25 en los códigos y 20 en el documento aduanero único.",
		"withholding_lines_required":        "El documento de sustento no tiene retenciones.",
		"issuer_withholding_agent_invalid":  "El número de resolución de agente de retención debe tener de 1 a 8 dígitos.",
		"issuer_special_taxpayer_invalid":   "El número de contribuyente especial debe tener de 3 a 13 letras o dígitos (de 3 a 5 en una retención).",
		"issuer_rimpe_invalid":              "El régimen RIMPE no es válido.",
		"line_detail_invalid":               "Cada ítem admite hasta 3 detalles adicionales, cada uno con nombre y valor de 1 a 300 caracteres.",
		"amount_too_many_decimals":          "El valor tiene más decimales o más dígitos de los que admite el SRI (cantidad y precio hasta 6 decimales; montos hasta 2; hasta 12 dígitos enteros).",
		"payment_amount_invalid":            "Cada pago necesita un valor mayor que cero y un plazo que no sea negativo ni tenga más de 14 dígitos.",
		"credit_note_final_consumer":        "Una nota de crédito no puede emitirse a consumidor final.",
		"tip_invalid":                       "La propina no puede ser negativa ni tener más de 2 decimales o de 12 dígitos enteros.",
		"tip_exceeds_limit":                 "La propina no puede superar el 10 % del subtotal sin impuestos.",
		"total_zero":                        "El comprobante debe tener un valor mayor que cero.",
		"debit_note_final_consumer":         "Una nota de débito no puede emitirse a consumidor final.",
		"debit_note_modified_invalid":       "La nota de débito necesita el número (001-001-000000123) y la fecha de la factura que modifica.",
		"debit_note_reasons_required":       "La nota de débito necesita al menos un motivo.",
		"debit_note_reason_invalid":         "Cada motivo necesita un texto y un valor mayor que cero.",
		"debit_note_vat_invalid":            "El desglose de IVA de la nota de débito necesita al menos una entrada, con un código de la tabla de tarifas que no se repita y una base mayor que cero de hasta 2 decimales y 12 dígitos enteros.",
		"debit_note_vat_mismatch":           "Las bases de IVA de la nota de débito deben sumar los motivos más el ICE.",
		"settlement_final_consumer":         "Una liquidación de compra no puede emitirse a consumidor final.",
		"guide_origin_required":             "Falta la dirección de partida.",
		"guide_plate_invalid":               "La placa debe tener de 1 a 20 caracteres.",
		"guide_transport_dates_invalid":     "Las fechas de transporte no son válidas: el inicio no puede ser anterior a la emisión ni el fin anterior al inicio.",
		"guide_recipients_required":         "La guía de remisión necesita al menos un destinatario.",
		"guide_recipient_invalid":           "Cada destinatario necesita identificación, nombre, dirección y motivo de traslado válidos.",
		"guide_support_invalid":             "El documento de sustento del traslado no es válido: debe ser una factura (01) con número 001-001-000000123, fecha entre 2000 y 2099 y, si se indica, autorización de 10, 37 o 49 dígitos.",
		"guide_items_required":              "Cada destinatario necesita al menos un ítem.",
		"reimbursement_invalid":             "Cada comprobante de reembolso necesita la identificación y el tipo de proveedor (01 o 02), país de pago de la tabla 25 (obligatorio), tipo de documento de 2 o 3 dígitos, número 001-001-000000123, fecha entre 2000 y 2099 y autorización de 10, 37 o 49 dígitos.",
		"reimbursement_tax_invalid":         "Cada impuesto de un comprobante de reembolso necesita tipo (IVA, ICE o IRBPNR), código sin repetir (el del IVA de la tabla; de 1 a 4 dígitos en ICE e IRBPNR), tarifa (en ICE e IRBPNR de hasta 4 dígitos y 2 decimales; en IVA se deja en cero), base y valor no negativos de hasta 2 decimales y 12 dígitos enteros; el IVA debe ser la base por su tarifa.",
		"guide_item_invalid":                "Cada ítem de la guía necesita una descripción y una cantidad mayor que cero.",
	}
	assert.Equal(t, want, validationMessages)
}

func TestValidationErrorsError(t *testing.T) {
	errs := ValidationErrors{
		{Field: "buyer.id", Code: "party_cedula_invalid", Message: "La cédula no es válida."},
		{Field: "lines", Code: "lines_required", Message: "El comprobante no tiene ítems."},
	}
	assert.Equal(t, "buyer.id: La cédula no es válida.; lines: El comprobante no tiene ítems.", errs.Error())
}

func TestValidationCollector(t *testing.T) {
	var v validation
	require.NoError(t, v.result(), "no problems is a nil error, not a typed nil")
	v.add("lines[0].quantity", "line_negative_amount")
	err := v.result()
	var errs ValidationErrors
	require.True(t, errors.As(err, &errs))
	assert.Equal(t, ValidationErrors{{
		Field: "lines[0].quantity", Code: "line_negative_amount",
		Message: "La cantidad, el precio y el descuento no pueden ser negativos.",
	}}, errs)
}

func TestCodeConstants(t *testing.T) {
	tests := []struct{ got, want string }{
		{CodeIssuerRUCInvalid, "issuer_ruc_invalid"},
		{CodeIssuerNameRequired, "issuer_name_required"},
		{CodeIssuerAddressRequired, "issuer_address_required"},
		{CodeHeaderEnvironmentInvalid, "header_environment_invalid"},
		{CodeHeaderEstablishmentInvalid, "header_establishment_invalid"},
		{CodeHeaderEmissionPointInvalid, "header_emission_point_invalid"},
		{CodeHeaderSequentialInvalid, "header_sequential_invalid"},
		{CodeHeaderIssueDateRequired, "header_issue_date_required"},
		{CodeAccessKeyInvalid, "access_key_invalid"},
		{CodeAccessKeyMismatch, "access_key_mismatch"},
		{CodePartyIDTypeInvalid, "party_id_type_invalid"},
		{CodePartyRUCInvalid, "party_ruc_invalid"},
		{CodePartyCedulaInvalid, "party_cedula_invalid"},
		{CodePartyPassportInvalid, "party_passport_invalid"},
		{CodePartyFinalConsumerID, "party_final_consumer_id"},
		{CodePartyNameRequired, "party_name_required"},
		{CodePartyEmailInvalid, "party_email_invalid"},
		{CodeBuyerFinalConsumerLimit, "buyer_final_consumer_limit"},
		{CodeLinesRequired, "lines_required"},
		{CodeLineDescriptionRequired, "line_description_required"},
		{CodeLineNegativeAmount, "line_negative_amount"},
		{CodeLineDiscountExceeds, "line_discount_exceeds"},
		{CodeLineTaxRateUnsupported, "line_tax_rate_unsupported"},
		{CodeLineOtherTaxUnsupported, "line_other_tax_unsupported"},
		{CodeOtherTaxInvalid, "other_tax_invalid"},
		{CodeExportInvalid, "export_invalid"},
		{CodeReimbursementInvalid, "reimbursement_invalid"},
		{CodeReimbursementTaxInvalid, "reimbursement_tax_invalid"},
		{CodeInvoiceDeliveryGuideInvalid, "invoice_delivery_guide_invalid"},
		{CodePaymentsRequired, "payments_required"},
		{CodePaymentMethodInvalid, "payment_method_invalid"},
		{CodePaymentsTotalMismatch, "payments_total_mismatch"},
		{CodeAdditionalFieldsLimit, "additional_fields_limit"},
		{CodeAdditionalFieldInvalid, "additional_field_invalid"},
		{CodeCreditNoteModifiedInvalid, "credit_note_modified_invalid"},
		{CodeCreditNoteReasonRequired, "credit_note_reason_required"},
		{CodeCreditNoteVATInvalid, "credit_note_vat_invalid"},
		{CodeCreditNoteVATOutOfRange, "credit_note_vat_out_of_range"},
		{CodeWithholdingPeriodRequired, "withholding_period_required"},
		{CodeSupportDocumentInvalid, "support_document_invalid"},
		{CodeSupportSustentoInvalid, "support_sustento_invalid"},
		{CodeSupportTotalsMismatch, "support_totals_mismatch"},
		{CodeSupportTaxInvalid, "support_tax_invalid"},
		{CodeSupportTipInvalid, "support_tip_invalid"},
		{CodeSupportsRequired, "supports_required"},
		{CodeSupportDocumentDuplicated, "support_document_duplicated"},
		{CodeWithholdingLineInvalid, "withholding_line_invalid"},
		{CodeWithholdingISDUnsupported, "withholding_isd_unsupported"},
		{CodeWithholdingIVAPercentage, "withholding_iva_percentage"},
		{CodeWithholdingSupplierKindInvalid, "withholding_supplier_kind_invalid"},
		{CodeSupportForeignPaymentInvalid, "support_foreign_payment_invalid"},
		{CodeWithholdingAmountMismatch, "withholding_amount_mismatch"},
		{CodeTextTooLong, "text_too_long"},
		{CodeWithholdingLinesRequired, "withholding_lines_required"},
		{CodeIssuerWithholdingAgentInvalid, "issuer_withholding_agent_invalid"},
		{CodeIssuerSpecialTaxpayerInvalid, "issuer_special_taxpayer_invalid"},
		{CodeIssuerRimpeInvalid, "issuer_rimpe_invalid"},
		{CodeLineDetailInvalid, "line_detail_invalid"},
		{CodeAmountTooManyDecimals, "amount_too_many_decimals"},
		{CodeTipInvalid, "tip_invalid"},
		{CodeTipExceedsLimit, "tip_exceeds_limit"},
		{CodePaymentAmountInvalid, "payment_amount_invalid"},
		{CodeCreditNoteFinalConsumer, "credit_note_final_consumer"},
		{CodeTotalZero, "total_zero"},
		{CodeDebitNoteFinalConsumer, "debit_note_final_consumer"},
		{CodeDebitNoteModifiedInvalid, "debit_note_modified_invalid"},
		{CodeDebitNoteReasonsRequired, "debit_note_reasons_required"},
		{CodeDebitNoteReasonInvalid, "debit_note_reason_invalid"},
		{CodeDebitNoteVATInvalid, "debit_note_vat_invalid"},
		{CodeDebitNoteVATMismatch, "debit_note_vat_mismatch"},
		{CodeSettlementFinalConsumer, "settlement_final_consumer"},
		{CodeGuideOriginRequired, "guide_origin_required"},
		{CodeGuidePlateInvalid, "guide_plate_invalid"},
		{CodeGuideTransportDatesInvalid, "guide_transport_dates_invalid"},
		{CodeGuideRecipientsRequired, "guide_recipients_required"},
		{CodeGuideRecipientInvalid, "guide_recipient_invalid"},
		{CodeGuideSupportInvalid, "guide_support_invalid"},
		{CodeGuideItemsRequired, "guide_items_required"},
		{CodeGuideItemInvalid, "guide_item_invalid"},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, tt.got)
		_, ok := validationMessages[tt.got]
		assert.True(t, ok, "%s has a message", tt.got)
	}
	assert.Len(t, validationMessages, len(tests), "one constant per code")
}

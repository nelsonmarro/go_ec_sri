// Package sri implements Ecuador's SRI electronic invoicing: access keys,
// XML documents, validation and the document types and environments the SRI
// defines.
//
// It builds six documents: invoice (01), purchase settlement (03), credit note
// (04), debit note (05), delivery guide (06) and withholding (07), each with
// its XML builder (InvoiceXML, PurchaseSettlementXML, CreditNoteXML,
// DebitNoteXML, DeliveryGuideXML, WithholdingXML) and a reader (ParseInvoice
// and its siblings). Every IVA rate of the SRI table 17 is a VATCode
// (VATRates lists them); ICE and IRBPNR are given as Tax values; an invoice
// can be an export or carry reimbursement vouchers (Export, Reimbursements);
// a withholding takes several support documents, each with its own taxes and
// withholdings; a credit note can carry an exact VAT (ExactVAT,
// SettleCreditVAT) so that the notes of an invoice add up to the cent.
// Countries is the country catalog (table 25). RUCCheckDigit is an advisory
// check and TruncateText cuts a text explicitly: the library never cuts one
// by itself.
//
// Every Parsed… value lists in Unmodeled what the reader does not model;
// when Reproducible reports false, do not issue the parsed value again.
//
// The package is free of I/O and state: only the soap subpackage uses the
// network, through an injected *http.Client.
package sri

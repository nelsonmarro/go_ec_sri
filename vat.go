package sri

import "github.com/shopspring/decimal"

// TaxKind is the SRI tax code (table 16) of a tax line.
type TaxKind string

const (
	// TaxVAT is the IVA tax.
	TaxVAT TaxKind = "2"
	// TaxICE is the ICE tax.
	TaxICE TaxKind = "3"
	// TaxIRBPNR is the IRBPNR tax.
	TaxIRBPNR TaxKind = "5"
)

// VATCode is the SRI IVA rate code (table 17).
type VATCode string

const (
	// VAT0 is code 0: IVA at 0 %.
	VAT0 VATCode = "0"
	// VAT12 is code 2: IVA at 12 %.
	VAT12 VATCode = "2"
	// VAT14 is code 3: IVA at 14 %.
	VAT14 VATCode = "3"
	// VAT15 is code 4: IVA at 15 %.
	VAT15 VATCode = "4"
	// VAT5 is code 5: IVA at 5 %.
	VAT5 VATCode = "5"
	// VATNotSubject is code 6: not subject to IVA (no objeto de impuesto), at
	// 0 %.
	VATNotSubject VATCode = "6"
	// VATExempt is code 7: exempt from IVA (exento), at 0 %.
	VATExempt VATCode = "7"
	// VATDifferentiated is code 8: differentiated IVA at 8 %.
	VATDifferentiated VATCode = "8"
	// VAT13 is code 10: IVA at 13 %.
	VAT13 VATCode = "10"
)

// VATRate is one row of the IVA catalog.
type VATRate struct {
	Code VATCode
	Rate decimal.Decimal // percent
	Name string
}

// vatRates is the catalog in table order; VATRates hands out copies.
var vatRates = [...]VATRate{
	{VAT0, decimal.NewFromInt(0), "0 %"},
	{VAT12, decimal.NewFromInt(12), "12 %"},
	{VAT14, decimal.NewFromInt(14), "14 %"},
	{VAT15, decimal.NewFromInt(15), "15 %"},
	{VAT5, decimal.NewFromInt(5), "5 %"},
	{VATNotSubject, decimal.NewFromInt(0), "No objeto de impuesto"},
	{VATExempt, decimal.NewFromInt(0), "Exento de IVA"},
	{VATDifferentiated, decimal.NewFromInt(8), "IVA diferenciado"},
	{VAT13, decimal.NewFromInt(13), "13 %"},
}

// VATRates returns a copy of the IVA catalog in table order.
func VATRates() []VATRate {
	return append([]VATRate(nil), vatRates[:]...)
}

// Rate returns the percent rate of the code and whether the code is known.
// It does not allocate.
func (c VATCode) Rate() (decimal.Decimal, bool) {
	for i := range vatRates {
		if vatRates[i].Code == c {
			return vatRates[i].Rate, true
		}
	}
	return decimal.Zero, false
}

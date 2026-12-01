package sri

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCodesAreTheSRIValues(t *testing.T) {
	assert.Equal(t, IDType("04"), IDRUC)
	assert.Equal(t, IDType("05"), IDCedula)
	assert.Equal(t, IDType("06"), IDPassport)
	assert.Equal(t, IDType("07"), IDFinalConsumer)
	assert.Equal(t, IDType("08"), IDForeign)
	assert.Equal(t, "9999999999999", FinalConsumerID)
	assert.Equal(t, "50", FinalConsumerLimit().String())
	assert.Equal(t, DocType("02"), DocSalesNote)
	assert.Equal(t, RimpeRegime(""), RimpeNone)
	assert.Equal(t, RimpeRegime("emprendedor"), RimpeEntrepreneur)
	assert.Equal(t, RimpeRegime("negocio_popular"), RimpePopularBusiness)
	assert.Equal(t, WithholdingTax("renta"), WithholdingRenta)
	assert.Equal(t, WithholdingTax("iva"), WithholdingIVA)
}

func TestTaxIsTheOnlyPrintedTaxType(t *testing.T) {
	assert.Equal(t, "5001", IRBPNRCode)
	tax := Tax{Kind: TaxICE, Code: IRBPNRCode, Rate: dec("0.02"), Base: dec("10.00"), Amount: dec("0.20")}
	l := Line{OtherTaxes: []Tax{tax}}
	s := SupportDocument{Taxes: []Tax{tax}}
	assert.Equal(t, "0.02", l.OtherTaxes[0].Rate.String())
	assert.Equal(t, "0.2", s.Taxes[0].Amount.String())
}

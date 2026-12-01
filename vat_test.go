package sri

import (
	"testing"

	"github.com/shopspring/decimal"
)

func TestVATRates(t *testing.T) {
	want := []struct {
		code VATCode
		rate string
		name string
	}{
		{"0", "0", "0 %"},
		{"2", "12", "12 %"},
		{"3", "14", "14 %"},
		{"4", "15", "15 %"},
		{"5", "5", "5 %"},
		{"6", "0", "No objeto de impuesto"},
		{"7", "0", "Exento de IVA"},
		{"8", "8", "IVA diferenciado"},
		{"10", "13", "13 %"},
	}
	got := VATRates()
	if len(got) != len(want) {
		t.Fatalf("rows = %d, want %d", len(got), len(want))
	}
	for i, w := range want {
		if got[i].Code != w.code || got[i].Name != w.name {
			t.Errorf("row %d = %s/%q, want %s/%q", i, got[i].Code, got[i].Name, w.code, w.name)
		}
		assertDec(t, w.rate, got[i].Rate, w.code)
	}
}

func TestVATRatesReturnsACopy(t *testing.T) {
	first := VATRates()
	first[0].Code = "99"
	first[0].Name = "changed"
	first[1] = VATRate{}
	again := VATRates()
	if again[0].Code != "0" || again[0].Name != "0 %" || again[1].Code != "2" {
		t.Fatalf("catalog mutated: %+v %+v", again[0], again[1])
	}
}

func TestVATCodeRate(t *testing.T) {
	cases := map[VATCode]string{
		VAT0: "0", VAT12: "12", VAT14: "14", VAT15: "15", VAT5: "5",
		VATNotSubject: "0", VATExempt: "0", VATDifferentiated: "8", VAT13: "13",
	}
	for c, r := range cases {
		got, ok := c.Rate()
		if !ok {
			t.Errorf("%q not found", c)
			continue
		}
		assertDec(t, r, got, c)
	}
	for _, c := range []VATCode{"", "1", "9", " 4", "04"} {
		if _, ok := c.Rate(); ok {
			t.Errorf("%q should be unknown", c)
		}
	}
}

func TestTaxKindCodes(t *testing.T) {
	if TaxVAT != "2" || TaxICE != "3" || TaxIRBPNR != "5" {
		t.Fatalf("got %q %q %q", TaxVAT, TaxICE, TaxIRBPNR)
	}
}

func TestVATRateDoesNotAllocate(t *testing.T) {
	if n := testing.AllocsPerRun(100, func() { VAT15.Rate() }); n != 0 {
		t.Fatalf("allocs = %v, want 0", n)
	}
}

func TestVATRateIgnoresChangesToTheCopy(t *testing.T) {
	rates := VATRates()
	for i := range rates {
		rates[i].Rate = decimal.NewFromInt(99)
	}
	r, ok := VAT15.Rate()
	if !ok || !r.Equal(decimal.NewFromInt(15)) {
		t.Fatalf("VAT15.Rate() = %v, %v, want 15", r, ok)
	}
}

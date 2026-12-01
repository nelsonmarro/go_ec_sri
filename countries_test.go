package sri

import (
	"regexp"
	"testing"
)

func TestCountriesCatalog(t *testing.T) {
	c := Countries()
	if len(c) != 259 {
		t.Fatalf("len(Countries()) = %d, want 259", len(c))
	}
	want := map[string]string{
		"016": "AMERICAN SAMOA",
		"101": "ARGENTINA",
		"105": "COLOMBIA",
		"110": "ESTADOS UNIDOS",
		"120": "PERÚ",
		"211": "FRANCIA",
		"212": "FINLANDIA",
		"307": "TAIWAN (CHINA)",
		"593": "ECUADOR",
		"331": "CHINA POPULAR",
		"688": "SERBIA",
		"833": "ISLE OF MAN",
		"330": "COREA DEL SUR",
		"333": "EMIRATOS ARABES UNIDOS",
		"231": "YUGOSLAVIA",
	}
	for code, name := range want {
		if got := c[code]; got != name {
			t.Errorf("Countries()[%q] = %q, want %q", code, got, name)
		}
	}
}

func TestCountriesKeysAreThreeDigits(t *testing.T) {
	re := regexp.MustCompile(`^\d{3}$`)
	for code := range Countries() {
		if !re.MatchString(code) {
			t.Errorf("code %q is not three digits", code)
		}
	}
}

func TestValidCountry(t *testing.T) {
	if !ValidCountry("110") {
		t.Error(`ValidCountry("110") = false, want true`)
	}
	for _, code := range []string{"", "11", "1100", "999", "abc", " 110"} {
		if ValidCountry(code) {
			t.Errorf("ValidCountry(%q) = true, want false", code)
		}
	}
}

func TestCountriesReturnsCopy(t *testing.T) {
	c := Countries()
	c["110"] = "CHANGED"
	delete(c, "101")
	c["000"] = "NEW"
	if got := Countries()["110"]; got != "ESTADOS UNIDOS" {
		t.Errorf("catalog changed: 110 = %q", got)
	}
	if !ValidCountry("101") || ValidCountry("000") {
		t.Error("catalog changed through the returned map")
	}
}

package sri

import (
	"net/mail"
	"regexp"
	"strconv"
	"strings"
)

var (
	tenDigits      = regexp.MustCompile(`^\d{10}$`)
	thirteenDigits = regexp.MustCompile(`^\d{13}$`)
	foreignID      = regexp.MustCompile(`^[A-Za-z0-9-]{3,` + strconv.Itoa(MaxIDLen) + `}$`)
)

// validProvince reports whether the first two digits are a province code:
// 01 to 24, or 30 (Ecuadorians abroad).
func validProvince(id string) bool {
	p := int(id[0]-'0')*10 + int(id[1]-'0')
	return (p >= 1 && p <= 24) || p == 30
}

// ValidRUC reports whether s has the structure of a RUC: 13 digits, a valid
// province and the 001 suffix. The módulo 11 check digit is not validated on
// purpose: the SRI has issued RUCs that do not satisfy it.
func ValidRUC(s string) bool {
	return thirteenDigits.MatchString(s) && validProvince(s) && s[10:] == "001"
}

// RUCKind is the kind of taxpayer the third digit of a RUC encodes.
type RUCKind string

const (
	RUCUnknown RUCKind = ""
	RUCNatural RUCKind = "natural" // third digit 0 to 5
	RUCPublic  RUCKind = "public"  // third digit 6
	RUCPrivate RUCKind = "private" // third digit 9
)

var (
	publicWeights  = []int{3, 2, 7, 6, 5, 4, 3, 2}
	privateWeights = []int{4, 3, 2, 7, 6, 5, 4, 3, 2}
)

// mod11Matches reports whether the digit after the weighted prefix of id is
// the módulo 11 check digit. A result of 11 counts as 0; a result of 10 has
// no digit.
func mod11Matches(id string, weights []int) bool {
	sum := 0
	for i, w := range weights {
		sum += int(id[i]-'0') * w
	}
	check := 11 - sum%11
	if check == 11 {
		check = 0
	}
	return check != 10 && check == int(id[len(weights)]-'0')
}

// RUCCheckDigit reports the kind of taxpayer and whether the check digit
// matches. It is a hint: the SRI has issued valid RUCs that fail it, so a
// false result must warn, never reject. It returns RUCUnknown and false when
// ValidRUC is false.
func RUCCheckDigit(ruc string) (kind RUCKind, ok bool) {
	if !ValidRUC(ruc) {
		return RUCUnknown, false
	}
	switch third := ruc[2]; {
	case third <= '5':
		return RUCNatural, ValidCedula(ruc[:10])
	case third == '6':
		if mod11Matches(ruc, publicWeights) {
			return RUCPublic, true
		}
		if ValidCedula(ruc[:10]) {
			return RUCNatural, true
		}
		return RUCPublic, false
	case third == '9':
		return RUCPrivate, mod11Matches(ruc, privateWeights)
	}
	return RUCUnknown, false
}

// ValidCedula reports whether s is a valid cédula: 10 digits, a valid
// province and the módulo 10 check digit.
func ValidCedula(s string) bool {
	if !tenDigits.MatchString(s) || !validProvince(s) {
		return false
	}
	sum := 0
	for i := range 9 {
		d := int(s[i] - '0')
		if i%2 == 0 {
			if d *= 2; d > 9 {
				d -= 9
			}
		}
		sum += d
	}
	return (10-sum%10)%10 == int(s[9]-'0')
}

// validForeignID reports whether s is a passport or foreign identification:
// 3 to 20 letters, digits or hyphens.
func validForeignID(s string) bool { return foreignID.MatchString(s) }

// validEmail reports whether s is one plain address (no display name, no
// list) with a dotted domain.
func validEmail(s string) bool {
	addr, err := mail.ParseAddress(s)
	if err != nil || addr.Address != s {
		return false
	}
	_, domain, _ := strings.Cut(s, "@")
	return strings.Contains(domain, ".")
}

package sri

import (
	"strings"
	"unicode/utf8"
)

// Field lengths of the SRI schemas: names, addresses, descriptions, reasons
// and additional fields take up to 300 characters; item codes up to 25;
// passports and foreign identifications up to 20; the unit of
// measure of a line up to 50.
const (
	MaxTextLen = 300
	MaxUnitLen = 50
	MaxCodeLen = 25
	MaxIDLen   = 20
)

// normalizeText trims s and collapses every run of whitespace, line breaks
// included (the schemas forbid them), into one space.
func normalizeText(s string) string { return strings.Join(strings.Fields(s), " ") }

// TruncateText normalizes s and cuts it at max characters (runes), trimming a
// space the cut may leave at the end. The library never cuts texts itself: a
// text above its limit is a validation error, so callers that prefer to cut
// do it explicitly with this function.
// A max of zero or less gives an empty text.
func TruncateText(s string, max int) string {
	if max <= 0 {
		return ""
	}
	s = normalizeText(s)
	if r := []rune(s); len(r) > max {
		s = strings.TrimSpace(string(r[:max]))
	}
	return s
}

// textTooLong reports whether s, once normalized, exceeds max characters.
func textTooLong(s string, max int) bool { return utf8.RuneCountInString(normalizeText(s)) > max }

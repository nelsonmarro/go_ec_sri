package sign

import (
	"crypto/x509"
	"encoding/json"
	"fmt"
	"log/slog"

	sri "github.com/nelsonmarro/go_ec_sri"
)

// HolderIDKind says what Inspect could read about the certificate's holder.
type HolderIDKind string

const (
	HolderIDUnreadable HolderIDKind = ""       // zero value: no surveyed rule could read it
	HolderIDRUC        HolderIDKind = "ruc"    // Number is a 13-digit RUC
	HolderIDCedula     HolderIDKind = "cedula" // Number is a 10-digit cédula
)

// HolderID is the taxpayer identification read from a signing certificate.
type HolderID struct {
	Kind      HolderIDKind
	Number    string // empty when Kind is HolderIDUnreadable
	Authority string // rule that recognised the issuer ("security_data"); empty when none did
}

// String shows the kind and the authority, never Number, so that printing a
// HolderID (or a Certificate that holds one) does not emit the identification.
func (h HolderID) String() string {
	var b string
	if h.Kind == HolderIDUnreadable {
		b = "unreadable"
	} else {
		b = string(h.Kind) + ":[redacted]"
	}
	if h.Authority != "" {
		b += " authority=" + h.Authority
	}
	return b
}

// GoString is the %#v form; like String it never shows Number.
func (h HolderID) GoString() string {
	return fmt.Sprintf("sign.HolderID{Kind:%q, Number:\"[redacted]\", Authority:%q}", string(h.Kind), h.Authority)
}

// LogValue implements slog.LogValuer: kind and authority only, never Number.
func (h HolderID) LogValue() slog.Value {
	return slog.StringValue(h.String())
}

// MarshalJSON emits only the kind and the authority, never Number, so any JSON
// encoding of a HolderID, of a Certificate or of a struct holding them is
// redacted. There is deliberately no UnmarshalJSON.
func (h HolderID) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Kind      HolderIDKind `json:"kind"`
		Authority string       `json:"authority"`
	}{h.Kind, h.Authority})
}

// Readable reports whether Kind is a RUC or a cédula and Number is not empty.
func (h HolderID) Readable() bool {
	return (h.Kind == HolderIDRUC || h.Kind == HolderIDCedula) && h.Number != ""
}

// MatchesRUC reports whether the holder is the taxpayer identified by ruc.
// A RUC holder matches when the numbers are equal; a cédula holder matches
// when Number+"001" equals ruc (the RUC of a natural person). An unreadable
// holder or an empty ruc never match.
func (h HolderID) MatchesRUC(ruc string) bool {
	if !h.Readable() || ruc == "" {
		return false
	}
	switch h.Kind {
	case HolderIDRUC:
		return h.Number == ruc
	case HolderIDCedula:
		return h.Number+"001" == ruc
	}
	return false
}

// holderRule reads the holder identification from the certificates of one
// certification authority.
type holderRule struct {
	authority string
	applies   func(*x509.Certificate) bool
	read      func(*x509.Certificate) (HolderIDKind, string, bool)
}

// readHolder applies the first rule that recognises the certificate's issuer.
// A rule never falls through to the next one: if it recognises the issuer but
// cannot read a valid identification, the result is unreadable but keeps the
// authority. If no rule recognises the issuer, the national certificate
// profile is tried (Authority "perfil_nacional"); failing that the result is
// the zero HolderID.
func readHolder(c *x509.Certificate) HolderID {
	return readHolderWith(holderRules(), c)
}

// readHolderWith is readHolder over an explicit rule table, so tests can
// inject rules that production does not have.
func readHolderWith(rules []holderRule, c *x509.Certificate) HolderID {
	for _, r := range rules {
		if !r.applies(c) {
			continue
		}
		h := HolderID{Authority: r.authority}
		kind, number, ok := r.read(c)
		if !ok {
			return h
		}
		switch kind {
		case HolderIDRUC:
			if !sri.ValidRUC(number) {
				return h
			}
		case HolderIDCedula:
			if !sri.ValidCedula(number) {
				return h
			}
		default:
			return h
		}
		h.Kind, h.Number = kind, number
		return h
	}
	if ruc, ok := nationalProfileRUC(c); ok {
		return HolderID{Kind: HolderIDRUC, Number: ruc, Authority: AuthorityNationalProfile}
	}
	return HolderID{}
}

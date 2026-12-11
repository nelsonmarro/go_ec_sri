package sign

import (
	"crypto/x509"
	"encoding/asn1"
	"slices"
	"strings"

	sri "github.com/nelsonmarro/go_ec_sri"
)

// AuthorityUanataca is the HolderID.Authority of the Uanataca rule.
const AuthorityUanataca = "uanataca"

// Surveyed issuing CAs: the 2016 sub-CA and the 2021 sub-CA listed in the CA's
// practice statements. Matched exactly, never by prefix.
const (
	uanatacaIssuerCN2016 = "UANATACA CA2 2016"
	uanatacaIssuerCN2021 = "UANATACA CA2 2021"
)

// oidOrganizationIdentifier is the X.520 organizationIdentifier attribute.
// Go's pkix.Name has no field for it, so it is read from Subject.Names.
var oidOrganizationIdentifier = asn1.ObjectIdentifier{2, 5, 4, 97}

// uanatacaRule recognises the surveyed Uanataca sub-CAs (CN, O and country ES)
// and reads the RUC from the subject attribute organizationIdentifier
// (2.5.4.97): "TINEC-" (natural person) or "VATEC-" (organization) followed by
// the 13-digit RUC. The subject serialNumber (the signer's cédula) and the
// proprietary extensions under 1.3.6.1.4.1.47286 are deliberately never read.
var uanatacaRule = holderRule{
	authority: AuthorityUanataca,
	applies: func(c *x509.Certificate) bool {
		return (c.Issuer.CommonName == uanatacaIssuerCN2016 || c.Issuer.CommonName == uanatacaIssuerCN2021) &&
			slices.Equal(c.Issuer.Organization, []string{"UANATACA S.A."}) &&
			slices.Equal(c.Issuer.Country, []string{"ES"})
	},
	read: func(c *x509.Certificate) (HolderIDKind, string, bool) {
		ruc, ok := nationalProfileRUC(c)
		if !ok {
			return HolderIDUnreadable, "", false
		}
		return HolderIDRUC, ruc, true
	},
}

// nationalProfileRUC reads the RUC from the subject organizationIdentifier
// (2.5.4.97) as fixed by Ecuador's national certificate profile (Norma Técnica
// ARCOTEL-2024-0176): exactly one attribute, a string, "TINEC-" or "VATEC-"
// followed by a valid RUC. The issuer's own organizationIdentifier is the CA's
// RUC and is never read here.
func nationalProfileRUC(c *x509.Certificate) (string, bool) {
	var values []any
	for _, n := range c.Subject.Names {
		if n.Type.Equal(oidOrganizationIdentifier) {
			values = append(values, n.Value)
		}
	}
	if len(values) != 1 {
		return "", false
	}
	s, ok := values[0].(string)
	if !ok {
		return "", false
	}
	for _, prefix := range []string{"TINEC-", "VATEC-"} {
		if rest, found := strings.CutPrefix(s, prefix); found {
			if !sri.ValidRUC(rest) {
				return "", false
			}
			return rest, true
		}
	}
	return "", false
}

package sign

import (
	"crypto/x509"
	"encoding/asn1"
	"slices"

	sri "github.com/nelsonmarro/go_ec_sri"
)

// holderRules returns, in order, the per-authority rules that read the holder
// identification from a certificate.
//
// A rule is added only after surveying real certificates of that authority.
// Each entry states which issuer it recognises and where it reads the number
// from. Two layers: these specific rules, and, when none recognises the
// issuer, the general national-profile rule applied by readHolderWith.
// Without either the holder is unreadable.
// The authority name is stable (lowercase with underscores) because callers
// may store or compare it.
func holderRules() []holderRule { return []holderRule{securityDataRule, uanatacaRule} }

// AuthorityNationalProfile is the HolderID.Authority when the holder was read
// by the national certificate profile (Norma Técnica ARCOTEL-2024-0176) from a
// certificate whose issuer no specific rule recognises.
const AuthorityNationalProfile = "perfil_nacional"

// AuthoritySecurityData is the HolderID.Authority of the Security Data rule.
const AuthoritySecurityData = "security_data"

const securityDataIssuerCN = "AUTORIDAD DE CERTIFICACION SUBCA-2 SECURITY DATA"

var (
	// oidSecurityDataRUC carries the RUC of the taxpayer. The sibling
	// extension ...37746.3.1 is the signer's own cédula, not the taxpayer's,
	// so it is deliberately never read.
	oidSecurityDataRUC = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 37746, 3, 11}
)

// securityDataRule recognises the surveyed Security Data sub-CA (CN, O and
// country EC) and reads the
// RUC from its private extension 1.3.6.1.4.1.37746.3.11 (a DER UTF8String,
// universal class, primitive) and from the national profile. If both are
// present they must agree; a conflict is unreadable.
var securityDataRule = holderRule{
	authority: AuthoritySecurityData,
	applies: func(c *x509.Certificate) bool {
		return c.Issuer.CommonName == securityDataIssuerCN &&
			slices.Equal(c.Issuer.Organization, []string{"SECURITY DATA S.A. 2"}) &&
			slices.Equal(c.Issuer.Country, []string{"EC"})
	},
	read: func(c *x509.Certificate) (HolderIDKind, string, bool) {
		// x509.ParseCertificate rejects duplicate extension OIDs, so at most
		// one occurrence can reach this point.
		var value []byte
		found := false
		for _, e := range c.Extensions {
			if e.Id.Equal(oidSecurityDataRUC) {
				value, found = e.Value, true
				break
			}
		}
		profile, profileOK := nationalProfileRUC(c)
		if !found {
			if profileOK {
				return HolderIDRUC, profile, true
			}
			return HolderIDUnreadable, "", false
		}
		var raw asn1.RawValue
		rest, err := asn1.Unmarshal(value, &raw)
		if err != nil || len(rest) != 0 ||
			raw.Class != asn1.ClassUniversal || raw.Tag != asn1.TagUTF8String || raw.IsCompound {
			return HolderIDUnreadable, "", false
		}
		ext := string(raw.Bytes)
		if !sri.ValidRUC(ext) || (profileOK && profile != ext) {
			return HolderIDUnreadable, "", false
		}
		return HolderIDRUC, ext, true
	},
}

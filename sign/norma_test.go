package sign

import (
	"crypto/x509/pkix"
	"encoding/asn1"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

var unknownIssuer = pkix.Name{CommonName: "AUTORIDAD DE PRUEBA", Organization: []string{"ENTIDAD DE PRUEBA S.A."}, Country: []string{"EC"}}

func TestAuthorityNationalProfileLiteral(t *testing.T) {
	require.Equal(t, "perfil_nacional", AuthorityNationalProfile)
}

func TestNationalProfileUnknownIssuer(t *testing.T) {
	nb := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	cedula := pkix.AttributeTypeAndValue{Type: oidSerialNumber, Value: "IDCEC-1700000001"}
	two, err := asn1.Marshal(pkix.RDNSequence{{orgID("VATEC-1790000003001")}, {orgID("TINEC-1790000002001")}})
	require.NoError(t, err)
	ruc1 := HolderID{Kind: HolderIDRUC, Number: "1790000002001", Authority: "perfil_nacional"}
	ruc2 := HolderID{Kind: HolderIDRUC, Number: "1790000003001", Authority: "perfil_nacional"}
	issuerWithID := unknownIssuer
	issuerWithID.ExtraNames = []pkix.AttributeTypeAndValue{orgID("VATEC-1790000002001")}
	tests := []struct {
		name string
		spec testCertSpec
		want HolderID
	}{
		{"TINEC", testCertSpec{issuer: &unknownIssuer, subjectExtra: []pkix.AttributeTypeAndValue{cedula, orgID("TINEC-1790000002001")}}, ruc1},
		{"VATEC", testCertSpec{issuer: &unknownIssuer, subjectExtra: []pkix.AttributeTypeAndValue{orgID("VATEC-1790000003001")}}, ruc2},
		{"wrong prefix", testCertSpec{issuer: &unknownIssuer, subjectExtra: []pkix.AttributeTypeAndValue{orgID("VATES-1790000002001")}}, HolderID{}},
		{"lowercase", testCertSpec{issuer: &unknownIssuer, subjectExtra: []pkix.AttributeTypeAndValue{orgID("tinec-1790000002001")}}, HolderID{}},
		{"two attributes", testCertSpec{issuer: &unknownIssuer, rawSubject: two}, HolderID{}},
		{"invalid RUC", testCertSpec{issuer: &unknownIssuer, subjectExtra: []pkix.AttributeTypeAndValue{orgID("TINEC-1790000002002")}}, HolderID{}},
		{"10 digits", testCertSpec{issuer: &unknownIssuer, subjectExtra: []pkix.AttributeTypeAndValue{orgID("TINEC-1700000001")}}, HolderID{}},
		{"non-string", testCertSpec{issuer: &unknownIssuer, subjectExtra: []pkix.AttributeTypeAndValue{orgID(42)}}, HolderID{}},
		{"cedula serial only", testCertSpec{issuer: &unknownIssuer, subjectExtra: []pkix.AttributeTypeAndValue{cedula}}, HolderID{}},
		{"issuer identifier is never the holder", testCertSpec{issuer: &issuerWithID}, HolderID{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tc.spec.subject, tc.spec.notBefore = "TITULAR DE PRUEBA", nb
			_, cert := newTestCert(t, tc.spec)
			require.Equal(t, tc.want, readHolder(cert))
		})
	}
}

func TestSecurityDataCombinesExtensionAndProfile(t *testing.T) {
	nb := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	sd := securityDataIssuer
	ext := func(v string) []pkix.Extension { return []pkix.Extension{utf8Ext(t, oidRUC, v)} }
	prof := func(v string) []pkix.AttributeTypeAndValue { return []pkix.AttributeTypeAndValue{orgID(v)} }
	ruc1 := HolderID{Kind: HolderIDRUC, Number: "1790000002001", Authority: "security_data"}
	none := HolderID{Authority: "security_data"}
	tests := []struct {
		name string
		spec testCertSpec
		want HolderID
	}{
		{"extension only", testCertSpec{extensions: ext("1790000002001")}, ruc1},
		{"profile only", testCertSpec{subjectExtra: prof("TINEC-1790000002001")}, ruc1},
		{"both equal", testCertSpec{extensions: ext("1790000002001"), subjectExtra: prof("VATEC-1790000002001")}, ruc1},
		{"both different", testCertSpec{extensions: ext("1790000002001"), subjectExtra: prof("VATEC-1790000003001")}, none},
		{"neither", testCertSpec{}, none},
		{"invalid extension is not overridden by profile", testCertSpec{extensions: ext("1790000002002"), subjectExtra: prof("VATEC-1790000003001")}, none},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tc.spec.subject, tc.spec.notBefore, tc.spec.issuer = "TITULAR DE PRUEBA", nb, &sd
			_, cert := newTestCert(t, tc.spec)
			require.Equal(t, tc.want, readHolder(cert))
		})
	}
}

func TestNationalProfileMatchesRUCAndInspect(t *testing.T) {
	nb := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	key, cert := newTestCert(t, testCertSpec{subject: "TITULAR DE PRUEBA", issuer: &unknownIssuer, notBefore: nb,
		subjectExtra: []pkix.AttributeTypeAndValue{orgID("TINEC-1790000002001")}})
	c, err := Inspect(encodeTestP12(t, key, cert, nil), testPassphrase)
	require.NoError(t, err)
	require.Equal(t, HolderID{Kind: HolderIDRUC, Number: "1790000002001", Authority: "perfil_nacional"}, c.Holder)
	require.True(t, c.Holder.MatchesRUC("1790000002001"))
	require.False(t, c.Holder.MatchesRUC("1790000003001"))
}

func TestSecurityDataBadExtensionIsNotOverriddenByProfile(t *testing.T) {
	nb := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	sd := securityDataIssuer
	printable, err := asn1.MarshalWithParams("1790000002001", "printable")
	require.NoError(t, err)
	for name, e := range map[string]pkix.Extension{
		"bad DER":        {Id: oidRUC, Value: []byte{0x0c, 0x05, 0x31}},
		"not UTF8String": {Id: oidRUC, Value: printable},
	} {
		t.Run(name, func(t *testing.T) {
			_, cert := newTestCert(t, testCertSpec{subject: "TITULAR DE PRUEBA", issuer: &sd, notBefore: nb,
				extensions: []pkix.Extension{e}, subjectExtra: []pkix.AttributeTypeAndValue{orgID("VATEC-1790000002001")}})
			require.Equal(t, HolderID{Authority: "security_data"}, readHolder(cert))
		})
	}
}

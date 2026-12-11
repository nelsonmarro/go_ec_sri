package sign

import (
	"crypto/x509/pkix"
	"encoding/asn1"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAuthorityUanatacaLiteral(t *testing.T) {
	require.Equal(t, "uanataca", AuthorityUanataca)
}

func TestReadHolderUanataca(t *testing.T) {
	nb := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	ua := uanatacaIssuer
	withIssuer := func(mod func(*pkix.Name)) *pkix.Name {
		n := uanatacaIssuer
		mod(&n)
		return &n
	}
	otherCountry := withIssuer(func(n *pkix.Name) { n.Country = []string{"EC"} })
	otherOrg := withIssuer(func(n *pkix.Name) { n.Organization = []string{"OTRA S.A."} })
	otherCN := withIssuer(func(n *pkix.Name) { n.CommonName = "UANATACA CA1 2016" })
	twoCountries := withIssuer(func(n *pkix.Name) { n.Country = []string{"ES", "EC"} })

	unreadable := HolderID{Authority: "uanataca"}
	ruc1 := HolderID{Kind: HolderIDRUC, Number: "1790000002001", Authority: "uanataca"}
	ruc2 := HolderID{Kind: HolderIDRUC, Number: "1790000003001", Authority: "uanataca"}
	sn := pkix.AttributeTypeAndValue{Type: oidSerialNumber, Value: "IDCEC-1700000001"}

	utf8Value := func(v string) asn1.RawValue {
		return asn1.RawValue{Class: asn1.ClassUniversal, Tag: asn1.TagUTF8String, Bytes: []byte(v)}
	}
	multi := func(values ...pkix.AttributeTypeAndValue) []byte {
		der, err := asn1.Marshal(pkix.RDNSequence{
			{{Type: oidSerialNumber, Value: "IDCEC-1700000001"}},
			values,
		})
		require.NoError(t, err)
		return der
	}

	tests := []struct {
		name string
		spec testCertSpec
		want HolderID
	}{
		{"natural person TINEC", testCertSpec{issuer: &ua, subjectExtra: []pkix.AttributeTypeAndValue{sn, orgID("TINEC-1790000002001")}}, ruc1},
		{"organization VATEC", testCertSpec{issuer: &ua, subjectExtra: []pkix.AttributeTypeAndValue{sn, orgID("VATEC-1790000003001")}}, ruc2},
		{"UTF8String value", testCertSpec{issuer: &ua, subjectExtra: []pkix.AttributeTypeAndValue{orgID(utf8Value("TINEC-1790000002001"))}}, ruc1},
		{"multi-valued RDN", testCertSpec{issuer: &ua, rawSubject: multi(pkix.AttributeTypeAndValue{Type: oidCommonName, Value: "TITULAR DE PRUEBA"}, orgID("VATEC-1790000003001"))}, ruc2},
		{"multi-valued RDN with two attributes", testCertSpec{issuer: &ua, rawSubject: multi(orgID("VATEC-1790000003001"), orgID("TINEC-1790000002001"))}, unreadable},
		{"natural person without organizationIdentifier", testCertSpec{issuer: &ua, subjectExtra: []pkix.AttributeTypeAndValue{sn}}, unreadable},
		{"serial number is never a fallback", testCertSpec{issuer: &ua, subjectExtra: []pkix.AttributeTypeAndValue{{Type: oidSerialNumber, Value: "1790000002001"}}}, unreadable},
		{"wrong prefix VATES", testCertSpec{issuer: &ua, subjectExtra: []pkix.AttributeTypeAndValue{orgID("VATES-1790000002001")}}, unreadable},
		{"lowercase prefix", testCertSpec{issuer: &ua, subjectExtra: []pkix.AttributeTypeAndValue{orgID("tinec-1790000002001")}}, unreadable},
		{"no prefix", testCertSpec{issuer: &ua, subjectExtra: []pkix.AttributeTypeAndValue{orgID("1790000002001")}}, unreadable},
		{"leading space", testCertSpec{issuer: &ua, subjectExtra: []pkix.AttributeTypeAndValue{orgID(" TINEC-1790000002001")}}, unreadable},
		{"trailing space", testCertSpec{issuer: &ua, subjectExtra: []pkix.AttributeTypeAndValue{orgID("TINEC-1790000002001 ")}}, unreadable},
		{"10 digits", testCertSpec{issuer: &ua, subjectExtra: []pkix.AttributeTypeAndValue{orgID("TINEC-1700000001")}}, unreadable},
		{"invalid RUC", testCertSpec{issuer: &ua, subjectExtra: []pkix.AttributeTypeAndValue{orgID("VATEC-0000000000000")}}, unreadable},
		{"empty value", testCertSpec{issuer: &ua, subjectExtra: []pkix.AttributeTypeAndValue{orgID("")}}, unreadable},
		{"non-string value", testCertSpec{issuer: &ua, subjectExtra: []pkix.AttributeTypeAndValue{orgID(1790000002001)}}, unreadable},
		{"two attributes", testCertSpec{issuer: &ua, subjectExtra: []pkix.AttributeTypeAndValue{orgID("TINEC-1790000002001"), orgID("VATEC-1790000003001")}}, unreadable},
		{"issuer other country", testCertSpec{issuer: otherCountry, subjectExtra: []pkix.AttributeTypeAndValue{orgID("TINEC-1790000002001")}}, HolderID{}},
		{"issuer two countries", testCertSpec{issuer: twoCountries, subjectExtra: []pkix.AttributeTypeAndValue{orgID("TINEC-1790000002001")}}, HolderID{}},
		{"issuer other organization", testCertSpec{issuer: otherOrg, subjectExtra: []pkix.AttributeTypeAndValue{orgID("TINEC-1790000002001")}}, HolderID{}},
		{"issuer other common name", testCertSpec{issuer: otherCN, subjectExtra: []pkix.AttributeTypeAndValue{orgID("TINEC-1790000002001")}}, HolderID{}},
		{"self-signed with attribute", testCertSpec{subjectExtra: []pkix.AttributeTypeAndValue{orgID("TINEC-1790000002001")}}, HolderID{}},
		{
			"proprietary extension with a different RUC is ignored",
			testCertSpec{issuer: &ua, subjectExtra: []pkix.AttributeTypeAndValue{orgID("VATEC-1790000003001")}, extensions: []pkix.Extension{utf8Ext(t, oidUanatacaRUC, "1790000002001")}},
			ruc2,
		},
		{
			"proprietary extension alone is not read",
			testCertSpec{issuer: &ua, extensions: []pkix.Extension{utf8Ext(t, oidUanatacaRUC, "1790000002001")}},
			unreadable,
		},
		{
			"security data extension on an Uanataca certificate is not read",
			testCertSpec{issuer: &ua, extensions: []pkix.Extension{utf8Ext(t, oidRUC, "1790000002001")}},
			unreadable,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tc.spec.subject = "TITULAR DE PRUEBA"
			tc.spec.notBefore = nb
			_, cert := newTestCert(t, tc.spec)
			require.Equal(t, tc.want, readHolder(cert))
		})
	}
}

func TestSecurityDataUnaffectedByUanatacaSubjectAttribute(t *testing.T) {
	sd := securityDataIssuer
	_, cert := newTestCert(t, testCertSpec{
		subject:      "TITULAR DE PRUEBA",
		issuer:       &sd,
		notBefore:    time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		subjectExtra: []pkix.AttributeTypeAndValue{orgID("VATEC-1790000003001")},
		extensions:   []pkix.Extension{utf8Ext(t, oidRUC, "1790000002001")},
	})
	require.Equal(t, HolderID{Kind: HolderIDRUC, Number: "1790000002001", Authority: "security_data"}, readHolder(cert))
}

func TestUanatacaHolderMatchesRUC(t *testing.T) {
	ua := uanatacaIssuer
	_, cert := newTestCert(t, testCertSpec{
		subject: "TITULAR DE PRUEBA", issuer: &ua,
		notBefore:    time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		subjectExtra: []pkix.AttributeTypeAndValue{orgID("TINEC-1790000002001")},
	})
	h := readHolder(cert)
	assert.True(t, h.MatchesRUC("1790000002001"))
	assert.False(t, h.MatchesRUC("1790000003001"))
	assert.False(t, h.MatchesRUC(""))
}

func TestInspectUanatacaCertificate(t *testing.T) {
	ua := uanatacaIssuer
	key, cert := newTestCert(t, testCertSpec{
		subject: "TITULAR DE PRUEBA", issuer: &ua,
		notBefore:    time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC),
		subjectExtra: []pkix.AttributeTypeAndValue{{Type: oidSerialNumber, Value: "IDCEC-1700000001"}, orgID("VATEC-1790000003001")},
	})
	c, err := Inspect(encodeTestP12(t, key, cert, nil), testPassphrase)
	require.NoError(t, err)
	assert.Equal(t, HolderID{HolderIDRUC, "1790000003001", "uanataca"}, c.Holder)
	assert.Equal(t, "CN=UANATACA CA2 2016,OU=TSP-UANATACA,O=UANATACA S.A.,L=Barcelona (see current address at www.uanataca.com/address),C=ES,2.5.4.97=VATES-A66721499", c.Issuer)
}

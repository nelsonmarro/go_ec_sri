package sign

import (
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

var (
	oidRUC    = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 37746, 3, 11}
	oidCedula = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 37746, 3, 1}
)

func TestReadHolder(t *testing.T) {
	nb := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	sd := securityDataIssuer
	otherOrg := pkix.Name{CommonName: "AUTORIDAD DE CERTIFICACION SUBCA-2 SECURITY DATA", Organization: []string{"OTRA ENTIDAD"}, Country: []string{"EC"}}
	otherCountry := pkix.Name{CommonName: "AUTORIDAD DE CERTIFICACION SUBCA-2 SECURITY DATA", Organization: []string{"SECURITY DATA S.A. 2"}, Country: []string{"CO"}}
	otherCN := pkix.Name{CommonName: "OTRA SUBCA", Organization: []string{"SECURITY DATA S.A. 2"}, Country: []string{"EC"}}

	printable, err := asn1.MarshalWithParams("1790000002001", "printable")
	require.NoError(t, err)
	trailing := append(utf8Ext(t, oidRUC, "1790000002001").Value, 0x00)

	digits := []byte("1790000002001")
	contextClass := append([]byte{0x8c, byte(len(digits))}, digits...)
	constructed := append([]byte{0x2c, byte(len(digits))}, digits...)

	sdUnreadable := HolderID{Authority: "security_data"}
	ruc := HolderID{Kind: HolderIDRUC, Number: "1790000002001", Authority: "security_data"}

	tests := []struct {
		name string
		spec testCertSpec
		want HolderID
	}{
		{"ruc", testCertSpec{issuer: &sd, extensions: []pkix.Extension{utf8Ext(t, oidRUC, "1790000002001")}}, ruc},
		{"ruc plus signer cedula", testCertSpec{issuer: &sd, extensions: []pkix.Extension{utf8Ext(t, oidCedula, "1700000001"), utf8Ext(t, oidRUC, "1790000002001")}}, ruc},
		{"only signer cedula", testCertSpec{issuer: &sd, extensions: []pkix.Extension{utf8Ext(t, oidCedula, "1700000001")}}, sdUnreadable},
		{"no own extensions", testCertSpec{issuer: &sd}, sdUnreadable},
		{"self-signed with ruc", testCertSpec{extensions: []pkix.Extension{utf8Ext(t, oidRUC, "1790000002001")}}, HolderID{}},
		{"other organization", testCertSpec{issuer: &otherOrg, extensions: []pkix.Extension{utf8Ext(t, oidRUC, "1790000002001")}}, HolderID{}},
		{"other country", testCertSpec{issuer: &otherCountry, extensions: []pkix.Extension{utf8Ext(t, oidRUC, "1790000002001")}}, HolderID{}},
		{"other common name", testCertSpec{issuer: &otherCN, extensions: []pkix.Extension{utf8Ext(t, oidRUC, "1790000002001")}}, HolderID{}},
		{"12 digits", testCertSpec{issuer: &sd, extensions: []pkix.Extension{utf8Ext(t, oidRUC, "179000000200")}}, sdUnreadable},
		{"14 digits", testCertSpec{issuer: &sd, extensions: []pkix.Extension{utf8Ext(t, oidRUC, "17900000020010")}}, sdUnreadable},
		{"letters", testCertSpec{issuer: &sd, extensions: []pkix.Extension{utf8Ext(t, oidRUC, "17900000020AB")}}, sdUnreadable},
		{"trailing space", testCertSpec{issuer: &sd, extensions: []pkix.Extension{utf8Ext(t, oidRUC, "1790000002001 ")}}, sdUnreadable},
		{"empty", testCertSpec{issuer: &sd, extensions: []pkix.Extension{utf8Ext(t, oidRUC, "")}}, sdUnreadable},
		{"13 digits invalid RUC", testCertSpec{issuer: &sd, extensions: []pkix.Extension{utf8Ext(t, oidRUC, "0000000000000")}}, sdUnreadable},
		{"printable string", testCertSpec{issuer: &sd, extensions: []pkix.Extension{{Id: oidRUC, Value: printable}}}, sdUnreadable},
		{"raw bytes", testCertSpec{issuer: &sd, extensions: []pkix.Extension{{Id: oidRUC, Value: []byte("1790000002001")}}}, sdUnreadable},
		{"utf8 plus extra byte", testCertSpec{issuer: &sd, extensions: []pkix.Extension{{Id: oidRUC, Value: trailing}}}, sdUnreadable},
		{"context-specific class", testCertSpec{issuer: &sd, extensions: []pkix.Extension{{Id: oidRUC, Value: contextClass}}}, sdUnreadable},
		{"constructed utf8", testCertSpec{issuer: &sd, extensions: []pkix.Extension{{Id: oidRUC, Value: constructed}}}, sdUnreadable},
		{"self-signed no extensions", testCertSpec{}, HolderID{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tc.spec.subject = "EMISOR DE PRUEBA"
			tc.spec.notBefore = nb
			_, cert := newTestCert(t, tc.spec)
			require.Equal(t, tc.want, readHolder(cert))
		})
	}
}

func TestHolderIDReadableAndMatchesRUC(t *testing.T) {
	ruc := HolderID{Kind: HolderIDRUC, Number: "1790000002001"}
	cedula := HolderID{Kind: HolderIDCedula, Number: "1700000001"}
	unreadable := HolderID{Authority: "security_data"}
	noNumber := HolderID{Kind: HolderIDRUC}

	require.True(t, ruc.Readable())
	require.True(t, cedula.Readable())
	require.False(t, unreadable.Readable())
	require.False(t, noNumber.Readable())
	require.False(t, HolderID{Kind: HolderIDCedula}.Readable())

	require.True(t, ruc.MatchesRUC("1790000002001"))
	require.False(t, ruc.MatchesRUC("1790000003001"))
	require.True(t, cedula.MatchesRUC("1700000001001"))
	require.False(t, cedula.MatchesRUC("1700000001002"))
	require.False(t, cedula.MatchesRUC("1790000002001"))
	require.False(t, unreadable.MatchesRUC("1790000002001"))
	require.False(t, unreadable.MatchesRUC(""))
	require.False(t, noNumber.MatchesRUC(""))
	require.False(t, ruc.MatchesRUC(""))
}

func TestReadHolderWithInjectedRules(t *testing.T) {
	_, cert := newTestCert(t, testCertSpec{subject: "EMISOR DE PRUEBA", notBefore: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)})
	rule := func(kind HolderIDKind, number string) []holderRule {
		return []holderRule{{
			authority: "test_authority",
			applies:   func(*x509.Certificate) bool { return true },
			read:      func(*x509.Certificate) (HolderIDKind, string, bool) { return kind, number, true },
		}}
	}
	tests := []struct {
		name string
		kind HolderIDKind
		num  string
		want HolderID
	}{
		{"valid cedula", HolderIDCedula, "1700000001", HolderID{HolderIDCedula, "1700000001", "test_authority"}},
		{"invalid cedula", HolderIDCedula, "1700000002", HolderID{Authority: "test_authority"}},
		{"cedula with 13 digits", HolderIDCedula, "1790000002001", HolderID{Authority: "test_authority"}},
		{"unknown kind", HolderIDKind("pasaporte"), "1700000001", HolderID{Authority: "test_authority"}},
		{"unreadable kind", HolderIDUnreadable, "1700000001", HolderID{Authority: "test_authority"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, readHolderWith(rule(tc.kind, tc.num), cert))
		})
	}
}

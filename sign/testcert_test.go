package sign

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"math/big"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	pkcs12 "software.sslmate.com/src/go-pkcs12"
)

// testPassphrase protects the in-memory test certificate. No .p12 file is
// ever written to the repository.
const testPassphrase = "prueba"

// testCertSubject is the common name of the generated certificate.
const testCertSubject = "EMISOR DE PRUEBA"

// newTestP12 builds, in memory, a self-signed RSA 2048 certificate valid for
// one year from notBefore and returns it encoded as PKCS#12.
func newTestP12(t *testing.T, notBefore time.Time, passphrase string) []byte {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: testCertSubject},
		NotBefore:    notBefore,
		NotAfter:     notBefore.AddDate(1, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageContentCommitment,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	require.NoError(t, err)
	cert, err := x509.ParseCertificate(der)
	require.NoError(t, err)
	p12, err := pkcs12.Modern.Encode(key, cert, nil, passphrase)
	require.NoError(t, err)
	return p12
}

// testCertSpec describes a certificate built by newTestCert. A nil issuer
// means self-signed.
type testCertSpec struct {
	subject      string
	issuer       *pkix.Name
	extensions   []pkix.Extension
	subjectExtra []pkix.AttributeTypeAndValue // extra subject attributes (pkix.Name.ExtraNames)
	notBefore    time.Time
	rawSubject   []byte          // DER subject, overrides subject and subjectExtra when set
	key          *rsa.PrivateKey // reused when set, so two certificates can share a key
}

// securityDataIssuer is the issuer name the Security Data rule recognises.
var securityDataIssuer = pkix.Name{
	CommonName:   "AUTORIDAD DE CERTIFICACION SUBCA-2 SECURITY DATA",
	Organization: []string{"SECURITY DATA S.A. 2"},
	Country:      []string{"EC"},
}

// uanatacaIssuer is the issuer name the Uanataca rule recognises, with the
// organizationIdentifier attribute (2.5.4.97) the sampled certificates carry.
var uanatacaIssuer = pkix.Name{
	CommonName:         "UANATACA CA2 2016",
	OrganizationalUnit: []string{"TSP-UANATACA"},
	Organization:       []string{"UANATACA S.A."},
	Locality:           []string{"Barcelona (see current address at www.uanataca.com/address)"},
	Country:            []string{"ES"},
	ExtraNames:         []pkix.AttributeTypeAndValue{{Type: testOIDOrganizationIdentifier, Value: "VATES-A66721499"}},
}

// uanatacaIssuer2021 is the issuer name of the subordinate CA "UANATACA CA2 2021".
var uanatacaIssuer2021 = pkix.Name{
	CommonName:         "UANATACA CA2 2021",
	OrganizationalUnit: []string{"TSP-UANATACA"},
	Organization:       []string{"UANATACA S.A."},
	Locality:           []string{"Barcelona"},
	Country:            []string{"ES"},
	ExtraNames:         []pkix.AttributeTypeAndValue{{Type: testOIDOrganizationIdentifier, Value: "VATES-A66721499"}},
}

// orgID builds a subject organizationIdentifier attribute with the given value.
func orgID(value any) pkix.AttributeTypeAndValue {
	return pkix.AttributeTypeAndValue{Type: testOIDOrganizationIdentifier, Value: value}
}

// newTestCert builds, in memory, a leaf certificate. With an issuer it is
// signed by a throwaway CA carrying that name.
func newTestCert(t *testing.T, s testCertSpec) (*rsa.PrivateKey, *x509.Certificate) {
	t.Helper()
	key := s.key
	if key == nil {
		var err error
		key, err = rsa.GenerateKey(rand.Reader, 2048)
		require.NoError(t, err)
	}
	tpl := &x509.Certificate{
		SerialNumber:    big.NewInt(2),
		Subject:         pkix.Name{CommonName: s.subject, ExtraNames: s.subjectExtra},
		NotBefore:       s.notBefore,
		NotAfter:        s.notBefore.AddDate(1, 0, 0),
		KeyUsage:        x509.KeyUsageDigitalSignature | x509.KeyUsageContentCommitment,
		ExtraExtensions: s.extensions,
	}
	tpl.RawSubject = s.rawSubject
	parent, signer := tpl, key
	if s.issuer != nil {
		caKey, err := rsa.GenerateKey(rand.Reader, 2048)
		require.NoError(t, err)
		parent = &x509.Certificate{
			SerialNumber:          big.NewInt(1),
			Subject:               *s.issuer,
			NotBefore:             s.notBefore,
			NotAfter:              s.notBefore.AddDate(2, 0, 0),
			IsCA:                  true,
			BasicConstraintsValid: true,
			KeyUsage:              x509.KeyUsageCertSign,
		}
		signer = caKey
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, parent, &key.PublicKey, signer)
	require.NoError(t, err)
	cert, err := x509.ParseCertificate(der)
	require.NoError(t, err)
	return key, cert
}

// utf8Ext builds an extension whose value is a DER UTF8String.
func utf8Ext(t *testing.T, oid asn1.ObjectIdentifier, value string) pkix.Extension {
	t.Helper()
	der, err := asn1.MarshalWithParams(value, "utf8")
	require.NoError(t, err)
	return pkix.Extension{Id: oid, Value: der}
}

// encodeTestP12 encodes key with first as the leaf and others as the chain.
// Encode does not check that first matches key, which lets tests build a
// bag whose first certificate is a decoy.
func encodeTestP12(t *testing.T, key *rsa.PrivateKey, first *x509.Certificate, others []*x509.Certificate) []byte {
	t.Helper()
	p12, err := pkcs12.Modern.Encode(key, first, others, testPassphrase)
	require.NoError(t, err)
	return p12
}

var (
	// testOIDOrganizationIdentifier is a test-only literal, independent of the
	// production constant, so a wrong production OID fails the tests.
	testOIDOrganizationIdentifier = asn1.ObjectIdentifier{2, 5, 4, 97}
	// oidSerialNumber is the X.520 serialNumber attribute.
	oidSerialNumber = asn1.ObjectIdentifier{2, 5, 4, 5}
	// oidUanatacaRUC is one of the undocumented proprietary extensions; the
	// rule must never read it.
	oidUanatacaRUC = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 47286, 102, 3, 11}
)

// oidCommonName is the X.520 commonName attribute.
var oidCommonName = asn1.ObjectIdentifier{2, 5, 4, 3}

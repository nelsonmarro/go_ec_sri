package sign

import (
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	sri "github.com/nelsonmarro/go_ec_sri"
	"github.com/nelsonmarro/go_ec_sri_invoice_signer/pkg/signer"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var goldens = []struct {
	name   string
	doc    sri.DocType
	file   string
	schema string
}{
	{"invoice", sri.DocInvoice, "invoice_01.golden.xml", "factura_V1.1.0.xsd"},
	{"credit note", sri.DocCreditNote, "credit_note_04.golden.xml", "NotaCredito_V1.1.0.xsd"},
	{"withholding", sri.DocWithholding, "withholding_07.golden.xml", "ComprobanteRetencion_V2.0.0.xsd"},
}

func readGolden(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "testdata", "golden", name))
	require.NoError(t, err)
	return b
}

// validateXSD checks doc against an official schema with xmllint.
func validateXSD(t *testing.T, schema string, doc []byte) {
	t.Helper()
	xmllint, err := exec.LookPath("xmllint")
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("xmllint not installed (package libxml2-utils): required in CI")
		}
		t.Skip("xmllint not installed (package libxml2-utils)")
	}
	file := filepath.Join(t.TempDir(), "doc.xml")
	require.NoError(t, os.WriteFile(file, doc, 0o600))
	out, err := exec.Command(xmllint, "--noout", "--nonet", "--schema", filepath.Join("..", "testdata", "xsd", schema), file).CombinedOutput()
	assert.NoError(t, err, string(out))
}

func TestSignProducesVerifiableValidDocuments(t *testing.T) {
	p12 := newTestP12(t, time.Now().Add(-time.Hour), testPassphrase)
	for _, g := range goldens {
		t.Run(g.name, func(t *testing.T) {
			signed, err := Sign(g.doc, readGolden(t, g.file), p12, testPassphrase)
			require.NoError(t, err)
			assert.Contains(t, string(signed), "<ds:Signature")
			assert.Contains(t, string(signed), "http://www.w3.org/2000/09/xmldsig#rsa-sha1")

			require.NoError(t, signer.Verify(string(signed)))

			validateXSD(t, g.schema, signed)
		})
	}
}

func TestSignNewDocuments(t *testing.T) {
	p12 := newTestP12(t, time.Now().Add(-time.Hour), testPassphrase)
	tributaria := `<infoTributaria><ambiente>1</ambiente><tipoEmision>1</tipoEmision><razonSocial>EMISOR DE PRUEBA</razonSocial><ruc>1790000002001</ruc></infoTributaria>`
	for _, tt := range []struct {
		name string
		doc  sri.DocType
		root string
		ver  string
	}{
		{"debit note", sri.DocDebitNote, "notaDebito", "1.0.0"},
		{"delivery guide", sri.DocDeliveryGuide, "guiaRemision", "1.1.0"},
		{"purchase settlement", sri.DocPurchaseSettlement, "liquidacionCompra", "1.1.0"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			xml := `<?xml version="1.0" encoding="UTF-8"?><` + tt.root + ` id="comprobante" version="` + tt.ver + `">` + tributaria + `</` + tt.root + `>`
			signed, err := Sign(tt.doc, []byte(xml), p12, testPassphrase)
			require.NoError(t, err)
			assert.Contains(t, string(signed), "<ds:Signature")
			assert.Contains(t, string(signed), "<"+tt.root)
			require.NoError(t, signer.Verify(string(signed)))
		})
	}
}

func TestSignRejectsUnsupportedDocType(t *testing.T) {
	p12 := newTestP12(t, time.Now(), testPassphrase)
	for _, doc := range []sri.DocType{sri.DocSalesNote, sri.DocForeignVoucher, "99", ""} {
		_, err := Sign(doc, readGolden(t, "invoice_01.golden.xml"), p12, testPassphrase)
		require.Error(t, err)
		assert.Equal(t, "el comprobante tipo \""+string(doc)+"\" no se puede firmar", err.Error())
	}
}

func TestSignWrongPasswordNeverLeaksIt(t *testing.T) {
	p12 := newTestP12(t, time.Now(), testPassphrase)
	const wrong = "clave-equivocada"
	_, err := Sign(sri.DocInvoice, readGolden(t, "invoice_01.golden.xml"), p12, wrong)
	require.Error(t, err)
	assert.Equal(t, wantSignFailed, err.Error())
	assert.NotContains(t, err.Error(), wrong)
	assert.NotContains(t, err.Error(), testPassphrase)
	assert.NotNil(t, errors.Unwrap(err), "the library cause stays reachable")
	assert.NotContains(t, fmt.Sprintf("%v %+v", err, err), wrong)
}

func TestSignEmptyCertificate(t *testing.T) {
	_, err := Sign(sri.DocInvoice, readGolden(t, "invoice_01.golden.xml"), nil, testPassphrase)
	require.Error(t, err)
	assert.Equal(t, "falta el certificado de firma electrónica", err.Error())
}

func TestSignGarbageCertificate(t *testing.T) {
	_, err := Sign(sri.DocInvoice, readGolden(t, "invoice_01.golden.xml"), []byte("no es un p12"), testPassphrase)
	require.Error(t, err)
	assert.Equal(t, wantSignFailed, err.Error())
	assert.NotContains(t, err.Error(), testPassphrase)
}

func TestInspectReturnsSubjectAndValidity(t *testing.T) {
	notBefore := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	c, err := Inspect(newTestP12(t, notBefore, testPassphrase), testPassphrase)
	require.NoError(t, err)
	assert.Equal(t, "EMISOR DE PRUEBA", c.Subject)
	assert.True(t, c.NotBefore.Equal(notBefore), c.NotBefore)
	assert.True(t, c.NotAfter.Equal(time.Date(2027, 3, 1, 10, 0, 0, 0, time.UTC)), c.NotAfter)
}

func TestInspectReturnsIssuerAndHolder(t *testing.T) {
	sd := securityDataIssuer
	key, cert := newTestCert(t, testCertSpec{
		subject:    "EMISOR DE PRUEBA",
		issuer:     &sd,
		extensions: []pkix.Extension{utf8Ext(t, oidRUC, "1790000002001")},
		notBefore:  time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC),
	})
	c, err := Inspect(encodeTestP12(t, key, cert, nil), testPassphrase)
	require.NoError(t, err)
	assert.Equal(t, HolderID{HolderIDRUC, "1790000002001", "security_data"}, c.Holder)
	assert.Equal(t, "CN=AUTORIDAD DE CERTIFICACION SUBCA-2 SECURITY DATA,O=SECURITY DATA S.A. 2,C=EC", c.Issuer)
	assert.Equal(t, "EMISOR DE PRUEBA", c.Subject)
	assert.True(t, c.NotBefore.Equal(time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)), c.NotBefore)
	assert.True(t, c.NotAfter.Equal(time.Date(2027, 3, 1, 10, 0, 0, 0, time.UTC)), c.NotAfter)
}

func TestInspectUnreadableHolderIsNotAnError(t *testing.T) {
	c, err := Inspect(newTestP12(t, time.Now(), testPassphrase), testPassphrase)
	require.NoError(t, err)
	assert.Equal(t, HolderID{}, c.Holder)
	assert.False(t, c.Holder.Readable())
}

var signedCertRe = regexp.MustCompile(`<ds:X509Certificate>([^<]*)</ds:X509Certificate>`)

// signedCertificate signs the golden invoice with p12 and returns the DER
// bytes of the certificate embedded in the signature.
func signedCertificate(t *testing.T, p12 []byte) []byte {
	t.Helper()
	signed, err := Sign(sri.DocInvoice, readGolden(t, "invoice_01.golden.xml"), p12, testPassphrase)
	require.NoError(t, err)
	m := signedCertRe.FindSubmatch(signed)
	require.NotNil(t, m)
	der, err := base64.StdEncoding.DecodeString(string(m[1]))
	require.NoError(t, err)
	return der
}

func TestInspectReadsTheSigningCertificate(t *testing.T) {
	sd := securityDataIssuer
	nb := time.Now().Add(-time.Hour)
	key, leaf := newTestCert(t, testCertSpec{subject: "HOJA", issuer: &sd, notBefore: nb,
		extensions: []pkix.Extension{utf8Ext(t, oidRUC, "1790000002001")}})
	_, decoy := newTestCert(t, testCertSpec{subject: "SENUELO", issuer: &sd, notBefore: nb,
		extensions: []pkix.Extension{utf8Ext(t, oidRUC, "1790000003001")}})
	cases := map[string][]byte{
		"decoy first": encodeTestP12(t, key, decoy, []*x509.Certificate{leaf}),
		"decoy after": encodeTestP12(t, key, leaf, []*x509.Certificate{decoy}),
	}
	for name, p12 := range cases {
		t.Run(name, func(t *testing.T) {
			c, err := Inspect(p12, testPassphrase)
			require.NoError(t, err)
			assert.Equal(t, "1790000002001", c.Holder.Number)
			assert.Equal(t, "HOJA", c.Subject)
			signedCert := signedCertificate(t, p12)
			assert.Equal(t, leaf.Raw, signedCert)
			assert.NotEqual(t, decoy.Raw, signedCert)
		})
	}
}

func TestInspectAndSignAgreeWhenTwoCertificatesShareTheKey(t *testing.T) {
	sd := securityDataIssuer
	nb := time.Now().Add(-time.Hour)
	key, old := newTestCert(t, testCertSpec{subject: "ANTERIOR", issuer: &sd, notBefore: nb,
		extensions: []pkix.Extension{utf8Ext(t, oidRUC, "1790000002001")}})
	_, renewed := newTestCert(t, testCertSpec{subject: "RENOVADO", issuer: &sd, notBefore: nb, key: key,
		extensions: []pkix.Extension{utf8Ext(t, oidRUC, "1790000003001")}})
	byNumber := map[string]*x509.Certificate{"1790000002001": old, "1790000003001": renewed}
	cases := map[string][]byte{
		"old first":     encodeTestP12(t, key, old, []*x509.Certificate{renewed}),
		"renewed first": encodeTestP12(t, key, renewed, []*x509.Certificate{old}),
	}
	for name, p12 := range cases {
		t.Run(name, func(t *testing.T) {
			c, err := Inspect(p12, testPassphrase)
			require.NoError(t, err)
			want, ok := byNumber[c.Holder.Number]
			require.True(t, ok, "holder number not from any certificate in the bag")
			assert.Equal(t, want.Raw, signedCertificate(t, p12))
		})
	}
}

func TestInspectErrors(t *testing.T) {
	good := newTestP12(t, time.Now(), testPassphrase)
	c, err := Inspect(good, "otra-clave")
	require.Error(t, err)
	assert.Nil(t, c)
	assert.Equal(t, wantInspectFailed, err.Error())
	assert.NotContains(t, err.Error(), "otra-clave")
	assert.NotContains(t, err.Error(), testPassphrase)

	c, err = Inspect([]byte("basura"), testPassphrase)
	require.Error(t, err)
	assert.Nil(t, c)
	assert.Equal(t, wantInspectFailed, err.Error())

	c, err = Inspect(nil, testPassphrase)
	require.Error(t, err)
	assert.Nil(t, c)
	assert.Equal(t, "falta el certificado de firma electrónica", err.Error())
}

// Literal messages: they are user-facing and must not drift.
const (
	wantSignFailed    = "no se pudo firmar el comprobante: revisa el certificado de firma electrónica y su clave"
	wantInspectFailed = "no se pudo leer el certificado de firma electrónica: revisa el archivo y su clave"
)

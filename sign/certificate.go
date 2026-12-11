package sign

import (
	"time"

	signercrypto "github.com/nelsonmarro/go_ec_sri_invoice_signer/pkg/crypto"
)

// Certificate describes the certificate Sign signs with.
type Certificate struct {
	// Issuer is the issuer distinguished name in RFC 2253 form.
	Issuer string
	// Holder is read from the certificate Sign signs with. An unreadable
	// holder is not an error: the zero HolderID says so. The trust chain is
	// NOT validated, so Holder is not proof of authenticity; the caller
	// decides what to do with an unreadable holder.
	Holder    HolderID
	Subject   string
	NotBefore time.Time
	NotAfter  time.Time
}

// Inspect reads a PKCS#12 signing certificate with the same parser Sign uses,
// so a file accepted here is a file Sign can use. The error never includes
// the password. Issuer and Holder come from the certificate Sign signs with
// (the one matching the private key); the trust chain is not validated, so
// Holder must not be taken as proof of authenticity, and an unreadable Holder
// is not an error.
func Inspect(p12 []byte, password string) (*Certificate, error) {
	if len(p12) == 0 {
		return nil, &spanishError{msg: msgMissingCertificate}
	}
	_, cert, err := signercrypto.ParsePKCS12(p12, password)
	if err != nil {
		return nil, &spanishError{msg: msgInspectFailed, cause: err}
	}
	return &Certificate{
		Issuer:    cert.Issuer.String(),
		Holder:    readHolder(cert),
		Subject:   cert.Subject.CommonName,
		NotBefore: cert.NotBefore,
		NotAfter:  cert.NotAfter,
	}, nil
}

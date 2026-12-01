package sign

import (
	"testing"
	"time"

	sri "github.com/nelsonmarro/go_ec_sri"
	"github.com/nelsonmarro/go_ec_sri_invoice_signer/pkg/signer"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSignDeliveryGuideGolden(t *testing.T) {
	p12 := newTestP12(t, time.Now().Add(-time.Hour), testPassphrase)
	signed, err := Sign(sri.DocDeliveryGuide, readGolden(t, "delivery_guide_06.golden.xml"), p12, testPassphrase)
	require.NoError(t, err)
	assert.Contains(t, string(signed), "<ds:Signature")
	require.NoError(t, signer.Verify(string(signed)))
	validateXSD(t, "GuiaRemision_V1.1.0.xsd", signed)
}

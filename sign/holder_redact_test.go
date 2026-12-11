package sign

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAuthoritySecurityDataLiteral(t *testing.T) {
	require.Equal(t, "security_data", AuthoritySecurityData)
}

func TestHolderIDRedactsNumber(t *testing.T) {
	h := HolderID{Kind: HolderIDRUC, Number: "1790000002001", Authority: "security_data"}
	require.Equal(t, "ruc:[redacted] authority=security_data", h.String())
	require.Equal(t, "ruc:[redacted] authority=security_data", fmt.Sprintf("%v", h))
	require.Equal(t, "ruc:[redacted] authority=security_data", fmt.Sprintf("%+v", h))
	require.Equal(t, "sign.HolderID{Kind:\"ruc\", Number:\"[redacted]\", Authority:\"security_data\"}", fmt.Sprintf("%#v", h))
	require.Equal(t, "unreadable authority=security_data", HolderID{Authority: "security_data"}.String())
	require.Equal(t, "unreadable", HolderID{}.String())

	c := Certificate{Issuer: "CN=X", Holder: h}
	for _, verb := range []string{"%v", "%+v", "%#v"} {
		require.NotContains(t, fmt.Sprintf(verb, c), "1790000002001", verb)
		require.NotContains(t, fmt.Sprintf(verb, &c), "1790000002001", verb)
	}

	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, nil))
	log.Info("inspected", "holder", h, "cert", c)
	require.NotContains(t, buf.String(), "1790000002001")
	require.Contains(t, buf.String(), "ruc:[redacted]")
}

func TestHolderIDJSONRedactsNumber(t *testing.T) {
	h := HolderID{Kind: HolderIDRUC, Number: "1790000002001", Authority: "security_data"}
	want := `{"kind":"ruc","authority":"security_data"}`

	b, err := json.Marshal(h)
	require.NoError(t, err)
	require.Equal(t, want, string(b))

	b, err = json.Marshal(HolderID{})
	require.NoError(t, err)
	require.Equal(t, `{"kind":"","authority":""}`, string(b))

	c := Certificate{Holder: h}
	b, err = json.Marshal(c)
	require.NoError(t, err)
	require.NotContains(t, string(b), "1790000002001")
	require.Contains(t, string(b), `"Holder":`+want)

	b, err = json.Marshal(&c)
	require.NoError(t, err)
	require.NotContains(t, string(b), "1790000002001")

	b, err = json.Marshal(struct{ Cert Certificate }{c})
	require.NoError(t, err)
	require.NotContains(t, string(b), "1790000002001")

	var buf bytes.Buffer
	slog.New(slog.NewJSONHandler(&buf, nil)).Info("inspected", "cert", c, "holder", h)
	require.NotContains(t, buf.String(), "1790000002001")
}

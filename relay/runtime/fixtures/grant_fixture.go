package fixtures

import (
	"crypto/ed25519"
	"encoding/base64"
	"net/http"
	"strconv"
	"testing"
	"time"

	"relay/core/constants"
	"relay/core/policies"
)

func Authority(t *testing.T) *policies.GrantAuthority {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatalf("could not generate a signing key: %v", err)
	}
	return policies.NewGrantAuthority(priv)
}

func Consumer(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatalf("could not generate a consumer key: %v", err)
	}
	return pub, priv
}

func Grant(authority *policies.GrantAuthority, consumerKey ed25519.PublicKey, clan string) string {
	now := time.Now()
	return authority.Sign(policies.Grant{
		ClanName:    clan,
		ConsumerKey: consumerKey,
		IssuedAt:    now.UnixMilli(),
		ExpiresAt:   now.Add(time.Hour).UnixMilli(),
	})
}

func Sign(req *http.Request, grant string, priv ed25519.PrivateKey, timestamp int64, body string) {
	stamp := strconv.FormatInt(timestamp, 10)
	req.Header.Set(constants.HeaderGrant, grant)
	req.Header.Set(constants.HeaderTimestamp, stamp)
	req.Header.Set(constants.HeaderSignature, base64.RawURLEncoding.EncodeToString(ed25519.Sign(priv, []byte(stamp+"\n"+body))))
}

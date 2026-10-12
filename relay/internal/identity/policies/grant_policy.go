package policies

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"time"
)

type Grant struct {
	ClanName    string
	ConsumerKey ed25519.PublicKey
	IssuedAt    int64
	ExpiresAt   int64
}

type GrantAuthority struct {
	priv ed25519.PrivateKey
	pub  ed25519.PublicKey
}

func NewGrantAuthority(priv ed25519.PrivateKey) *GrantAuthority {
	return &GrantAuthority{priv: priv, pub: priv.Public().(ed25519.PublicKey)}
}

func GrantAuthorityFromSeed(seed string) (*GrantAuthority, error) {
	raw, err := base64.RawURLEncoding.Strict().DecodeString(seed)
	if err != nil || len(raw) != ed25519.SeedSize {
		return nil, errors.New("signing seed must be a base64url ed25519 seed")
	}
	return NewGrantAuthority(ed25519.NewKeyFromSeed(raw)), nil
}

func (a *GrantAuthority) PublicKey() ed25519.PublicKey {
	return a.pub
}

func (a *GrantAuthority) Sign(g Grant) string {
	payload := canonicalGrant(g)
	sig := ed25519.Sign(a.priv, payload)
	return base64.RawURLEncoding.EncodeToString(payload) + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func (a *GrantAuthority) Verify(token string, now time.Time) (Grant, bool) {
	dot := strings.IndexByte(token, '.')
	if dot < 0 {
		return Grant{}, false
	}
	payload, err := base64.RawURLEncoding.Strict().DecodeString(token[:dot])
	if err != nil {
		return Grant{}, false
	}
	sig, err := base64.RawURLEncoding.Strict().DecodeString(token[dot+1:])
	if err != nil || !ed25519.Verify(a.pub, payload, sig) {
		return Grant{}, false
	}
	g, ok := parseCanonicalGrant(payload)
	if !ok {
		return Grant{}, false
	}
	if g.ExpiresAt != 0 && now.UnixMilli() >= g.ExpiresAt {
		return Grant{}, false
	}
	return g, true
}

func GrantID(token string) string {
	sum := sha256.Sum256([]byte(token))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func VerifyPossession(consumerKey ed25519.PublicKey, nonce, sig []byte) bool {
	return len(consumerKey) == ed25519.PublicKeySize && ed25519.Verify(consumerKey, nonce, sig)
}

func canonicalGrant(g Grant) []byte {
	return []byte(strings.Join([]string{
		g.ClanName,
		base64.RawURLEncoding.EncodeToString(g.ConsumerKey),
		strconv.FormatInt(g.IssuedAt, 10),
		strconv.FormatInt(g.ExpiresAt, 10),
	}, "\n"))
}

func parseCanonicalGrant(payload []byte) (Grant, bool) {
	parts := strings.Split(string(payload), "\n")
	if len(parts) != 4 {
		return Grant{}, false
	}
	key, err := base64.RawURLEncoding.Strict().DecodeString(parts[1])
	if err != nil || len(key) != ed25519.PublicKeySize {
		return Grant{}, false
	}
	issuedAt, errIssued := strconv.ParseInt(parts[2], 10, 64)
	expiresAt, errExpires := strconv.ParseInt(parts[3], 10, 64)
	if errIssued != nil || errExpires != nil {
		return Grant{}, false
	}
	return Grant{ClanName: parts[0], ConsumerKey: key, IssuedAt: issuedAt, ExpiresAt: expiresAt}, true
}

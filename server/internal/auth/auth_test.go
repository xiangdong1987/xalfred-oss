package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestIssuerRoundTrip(t *testing.T) {
	iss := NewIssuer([]byte("0123456789abcdef0123456789abcdef"), time.Hour)
	tok, err := iss.Issue("user-1", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	uid, err := iss.Verify(tok)
	if err != nil || uid != "user-1" {
		t.Fatalf("uid=%q err=%v", uid, err)
	}
	expired, _ := iss.Issue("user-1", time.Now().Add(-2*time.Hour))
	if _, err := iss.Verify(expired); err == nil {
		t.Fatal("expired token must fail")
	}
	other := NewIssuer([]byte("ffffffffffffffffffffffffffffffff"), time.Hour)
	if _, err := other.Verify(tok); err == nil {
		t.Fatal("wrong secret must fail")
	}
}

type fakeProvider struct {
	key    *rsa.PrivateKey
	server *httptest.Server
}

func newFakeProvider(t *testing.T) *fakeProvider {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	p := &fakeProvider{key: key}
	p.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kid": "k1", "kty": "RSA", "alg": "RS256",
			"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		}}})
	}))
	t.Cleanup(p.server.Close)
	return p
}

func (p *fakeProvider) sign(t *testing.T, key *rsa.PrivateKey, iss, aud string, exp time.Time) string {
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"iss": iss, "aud": aud, "sub": "apple-sub-1", "email": "a@privaterelay.appleid.com", "exp": exp.Unix(), "iat": time.Now().Unix(),
	})
	tok.Header["kid"] = "k1"
	s, err := tok.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (p *fakeProvider) verifier() *OIDCVerifier {
	return &OIDCVerifier{Issuers: []string{AppleIssuer}, Audiences: []string{"com.xfuteam.alfred"}, JWKSURL: p.server.URL}
}

func TestVerifyAcceptsValidToken(t *testing.T) {
	p := newFakeProvider(t)
	c, err := p.verifier().Verify(context.Background(), p.sign(t, p.key, AppleIssuer, "com.xfuteam.alfred", time.Now().Add(time.Hour)))
	if err != nil || c.Subject != "apple-sub-1" || c.Email == "" {
		t.Fatalf("claims=%+v err=%v", c, err)
	}
}

func TestVerifyRejectsWrongAudience(t *testing.T) {
	p := newFakeProvider(t)
	if _, err := p.verifier().Verify(context.Background(), p.sign(t, p.key, AppleIssuer, "com.other.app", time.Now().Add(time.Hour))); err == nil {
		t.Fatal("wrong audience must fail")
	}
}

func TestVerifyRejectsExpired(t *testing.T) {
	p := newFakeProvider(t)
	if _, err := p.verifier().Verify(context.Background(), p.sign(t, p.key, AppleIssuer, "com.xfuteam.alfred", time.Now().Add(-time.Minute))); err == nil {
		t.Fatal("expired must fail")
	}
}

func TestVerifyRejectsBadSignature(t *testing.T) {
	p := newFakeProvider(t)
	other, _ := rsa.GenerateKey(rand.Reader, 2048)
	if _, err := p.verifier().Verify(context.Background(), p.sign(t, other, AppleIssuer, "com.xfuteam.alfred", time.Now().Add(time.Hour))); err == nil {
		t.Fatal("bad signature must fail")
	}
}

func TestVerifyRejectsWrongIssuer(t *testing.T) {
	p := newFakeProvider(t)
	if _, err := p.verifier().Verify(context.Background(), p.sign(t, p.key, "https://evil.example", "com.xfuteam.alfred", time.Now().Add(time.Hour))); err == nil {
		t.Fatal("wrong issuer must fail")
	}
}

package auth

import (
	"context"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	AppleJWKSURL  = "https://appleid.apple.com/auth/keys"
	AppleIssuer   = "https://appleid.apple.com"
	GoogleJWKSURL = "https://www.googleapis.com/oauth2/v3/certs"
	jwksCacheTTL  = time.Hour
)

var GoogleIssuers = []string{"accounts.google.com", "https://accounts.google.com"}

type Claims struct {
	Subject string
	Email   string
}

// OIDCVerifier 校验 Apple / Google 签发的 RS256 身份令牌：签名（JWKS）、iss、aud、exp。
type OIDCVerifier struct {
	Issuers   []string
	Audiences []string
	JWKSURL   string
	HTTP      *http.Client

	mu        sync.Mutex
	keys      map[string]*rsa.PublicKey
	fetchedAt time.Time
}

type idClaims struct {
	Email string `json:"email"`
	jwt.RegisteredClaims
}

func (v *OIDCVerifier) Verify(ctx context.Context, raw string) (Claims, error) {
	c := &idClaims{}
	_, err := jwt.ParseWithClaims(raw, c, func(t *jwt.Token) (any, error) {
		kid, _ := t.Header["kid"].(string)
		return v.key(ctx, kid)
	}, jwt.WithValidMethods([]string{"RS256"}), jwt.WithExpirationRequired())
	if err != nil {
		return Claims{}, err
	}
	if !slices.Contains(v.Issuers, c.Issuer) {
		return Claims{}, fmt.Errorf("unexpected issuer %q", c.Issuer)
	}
	if !audienceAllowed(c.Audience, v.Audiences) {
		return Claims{}, errors.New("unexpected audience")
	}
	if c.Subject == "" {
		return Claims{}, errors.New("missing subject")
	}
	return Claims{Subject: c.Subject, Email: c.Email}, nil
}

func audienceAllowed(got jwt.ClaimStrings, allowed []string) bool {
	for _, a := range got {
		if slices.Contains(allowed, a) {
			return true
		}
	}
	return false
}

// key 先查缓存；缓存过期或遇到未知 kid（提供方轮换密钥）时重新拉一次 JWKS。
func (v *OIDCVerifier) key(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if k, ok := v.keys[kid]; ok && time.Since(v.fetchedAt) < jwksCacheTTL {
		return k, nil
	}
	keys, err := v.fetch(ctx)
	if err != nil {
		return nil, err
	}
	v.keys, v.fetchedAt = keys, time.Now()
	if k, ok := keys[kid]; ok {
		return k, nil
	}
	return nil, fmt.Errorf("unknown kid %q", kid)
}

func (v *OIDCVerifier) fetch(ctx context.Context) (map[string]*rsa.PublicKey, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.JWKSURL, nil)
	if err != nil {
		return nil, err
	}
	client := v.HTTP
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("jwks status %d", resp.StatusCode)
	}
	var doc struct {
		Keys []struct{ Kid, Kty, N, E string } `json:"keys"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		return nil, err
	}
	out := map[string]*rsa.PublicKey{}
	for _, k := range doc.Keys {
		if k.Kty != "RSA" {
			continue
		}
		if pk, err := rsaKey(k.N, k.E); err == nil {
			out[k.Kid] = pk
		}
	}
	return out, nil
}

func rsaKey(n, e string) (*rsa.PublicKey, error) {
	nb, err := base64.RawURLEncoding.DecodeString(n)
	if err != nil {
		return nil, err
	}
	eb, err := base64.RawURLEncoding.DecodeString(e)
	if err != nil {
		return nil, err
	}
	return &rsa.PublicKey{N: new(big.Int).SetBytes(nb), E: int(new(big.Int).SetBytes(eb).Int64())}, nil
}

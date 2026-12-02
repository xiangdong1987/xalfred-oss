// Package appstoretest 生成一条仿 Apple 的自签证书链（根 → 中间 → 叶子，带 Apple 标记 OID），
// 用来在测试里签出和真 App Store 结构一致的 JWS。只给测试用。
package appstoretest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"time"
)

var (
	oidLeaf         = asn1.ObjectIdentifier{1, 2, 840, 113635, 100, 6, 11, 1}
	oidIntermediate = asn1.ObjectIdentifier{1, 2, 840, 113635, 100, 6, 2, 1}
)

// Chain 是一条测试用证书链。
type Chain struct {
	Roots        *x509.CertPool
	LeafKey      *ecdsa.PrivateKey
	Leaf         *x509.Certificate
	Intermediate *x509.Certificate
	Root         *x509.Certificate
}

type Options struct {
	// SkipLeafOID / SkipIntermediateOID 生成缺 Apple 标记的证书，用于负向测试。
	SkipLeafOID         bool
	SkipIntermediateOID bool
}

func mustKey() *ecdsa.PrivateKey {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		panic(err)
	}
	return k
}

func mustCert(tmpl, parent *x509.Certificate, pub *ecdsa.PublicKey, signer *ecdsa.PrivateKey) *x509.Certificate {
	der, err := x509.CreateCertificate(rand.Reader, tmpl, parent, pub, signer)
	if err != nil {
		panic(err)
	}
	c, err := x509.ParseCertificate(der)
	if err != nil {
		panic(err)
	}
	return c
}

// NewChain 生成一条有效期覆盖 [now-1年, now+1年] 的链。
func NewChain(opts Options) *Chain {
	now := time.Now()
	nb, na := now.AddDate(-1, 0, 0), now.AddDate(1, 0, 0)
	marker := func(skip bool, oid asn1.ObjectIdentifier) []pkix.Extension {
		if skip {
			return nil
		}
		return []pkix.Extension{{Id: oid, Value: []byte{5, 0}}}
	}

	rootKey := mustKey()
	rootTmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Test Root CA - G3"},
		NotBefore: nb, NotAfter: na, IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	root := mustCert(rootTmpl, rootTmpl, &rootKey.PublicKey, rootKey)

	intKey := mustKey()
	intTmpl := &x509.Certificate{SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "Test WWDR - G6"},
		NotBefore: nb, NotAfter: na, IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
		ExtraExtensions: marker(opts.SkipIntermediateOID, oidIntermediate)}
	inter := mustCert(intTmpl, root, &intKey.PublicKey, rootKey)

	leafKey := mustKey()
	leafTmpl := &x509.Certificate{SerialNumber: big.NewInt(3), Subject: pkix.Name{CommonName: "Test StoreKit Signing"},
		NotBefore: nb, NotAfter: na, KeyUsage: x509.KeyUsageDigitalSignature,
		ExtraExtensions: marker(opts.SkipLeafOID, oidLeaf)}
	leaf := mustCert(leafTmpl, inter, &leafKey.PublicKey, intKey)

	pool := x509.NewCertPool()
	pool.AddCert(root)
	return &Chain{Roots: pool, LeafKey: leafKey, Leaf: leaf, Intermediate: inter, Root: root}
}

// Sign 把 payload 序列化为 JSON 并签成带 x5c 的 ES256 JWS。
func (c *Chain) Sign(payload any) string {
	body, err := json.Marshal(payload)
	if err != nil {
		panic(err)
	}
	header, _ := json.Marshal(map[string]any{
		"alg": "ES256",
		"x5c": []string{
			base64.StdEncoding.EncodeToString(c.Leaf.Raw),
			base64.StdEncoding.EncodeToString(c.Intermediate.Raw),
			base64.StdEncoding.EncodeToString(c.Root.Raw),
		},
	})
	signingInput := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(body)
	digest := sha256.Sum256([]byte(signingInput))
	r, s, err := ecdsa.Sign(rand.Reader, c.LeafKey, digest[:])
	if err != nil {
		panic(err)
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig)
}

// Transaction 生成一份 JWSTransactionDecodedPayload。
func Transaction(bundleID, env, txID, originalTxID, productID, appAccountToken string, purchase, expires time.Time) map[string]any {
	m := map[string]any{
		"transactionId":         txID,
		"originalTransactionId": originalTxID,
		"bundleId":              bundleID,
		"productId":             productID,
		"type":                  "Auto-Renewable Subscription",
		"environment":           env,
		"purchaseDate":          purchase.UnixMilli(),
		"expiresDate":           expires.UnixMilli(),
		"signedDate":            purchase.UnixMilli(),
		"inAppOwnershipType":    "PURCHASED",
	}
	if appAccountToken != "" {
		m["appAccountToken"] = appAccountToken
	}
	return m
}

// Notification 生成 ResponseBodyV2DecodedPayload；signedTx / signedRenewal 可为空。
func Notification(bundleID, env, notificationType, subtype, signedTx, signedRenewal string) map[string]any {
	data := map[string]any{"bundleId": bundleID, "environment": env, "appAppleId": 1234567890}
	if signedTx != "" {
		data["signedTransactionInfo"] = signedTx
	}
	if signedRenewal != "" {
		data["signedRenewalInfo"] = signedRenewal
	}
	n := map[string]any{
		"notificationType": notificationType,
		"notificationUUID": "uuid-" + notificationType + "-" + subtype,
		"version":          "2.0",
		"signedDate":       time.Now().UnixMilli(),
		"data":             data,
	}
	if subtype != "" {
		n["subtype"] = subtype
	}
	return n
}

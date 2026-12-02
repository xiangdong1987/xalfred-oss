// Package appstore 校验 App Store 签名数据（StoreKit 2 交易 JWS、App Store Server Notifications V2）。
//
// Apple 的 JWS 在 header.x5c 里带完整证书链（叶子 → WWDR 中间证书 → Apple Root CA - G3），
// 签名算法固定 ES256。校验步骤：
//  1. 解析 x5c，链必须验证到内置的 Apple Root CA - G3（测试可替换根）；
//  2. 叶子 / 中间证书必须带 Apple 的标记 OID（防止拿别的 Apple 证书链签名）；
//  3. 用叶子公钥验 ES256 签名；
//  4. 业务字段：bundleId、environment。
package appstore

import (
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/x509"
	_ "embed"
	"encoding/asn1"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"
)

//go:embed AppleRootCA-G3.pem
var appleRootG3PEM []byte

// AppleRootPool 返回只含 Apple Root CA - G3 的证书池
// （https://www.apple.com/certificateauthority/AppleRootCA-G3.cer，SHA-256 63:34:3A:BF:…:91:79）。
func AppleRootPool() *x509.CertPool {
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(appleRootG3PEM) {
		panic("appstore: embedded Apple Root CA - G3 is invalid")
	}
	return pool
}

var (
	// 叶子证书：Mac App Store and iTunes Store Receipt Signing
	oidAppleLeaf = asn1.ObjectIdentifier{1, 2, 840, 113635, 100, 6, 11, 1}
	// 中间证书：Apple Worldwide Developer Relations
	oidAppleIntermediate = asn1.ObjectIdentifier{1, 2, 840, 113635, 100, 6, 2, 1}
)

// ErrInvalidSignature 表示 JWS 结构、证书链或签名不可信；ErrWrongApp 表示签名可信但不属于本 App / 环境。
var (
	ErrInvalidSignature = errors.New("appstore: invalid JWS signature")
	ErrWrongApp         = errors.New("appstore: JWS is not for this app or environment")
)

const (
	EnvProduction = "Production"
	EnvSandbox    = "Sandbox"
)

// Verifier 校验 Apple 签名数据。零值不可用，用 NewVerifier。
type Verifier struct {
	Roots    *x509.CertPool
	BundleID string
	// AppAppleID 非 0 时，Production 环境的通知必须匹配（App Store Connect 里的 Apple ID）。
	AppAppleID int64
	// AllowSandbox 为 false 时拒绝 Sandbox 数据。线上建议开启：App 审核走的是沙盒。
	AllowSandbox bool
	Now          func() time.Time
}

func NewVerifier(bundleID string) *Verifier {
	return &Verifier{Roots: AppleRootPool(), BundleID: bundleID, AllowSandbox: true, Now: time.Now}
}

// TransactionInfo 是 JWSTransactionDecodedPayload 中用到的字段；日期均为毫秒时间戳。
type TransactionInfo struct {
	TransactionID         string `json:"transactionId"`
	OriginalTransactionID string `json:"originalTransactionId"`
	BundleID              string `json:"bundleId"`
	ProductID             string `json:"productId"`
	Type                  string `json:"type"`
	AppAccountToken       string `json:"appAccountToken"`
	Environment           string `json:"environment"`
	PurchaseDate          int64  `json:"purchaseDate"`
	ExpiresDate           int64  `json:"expiresDate"`
	SignedDate            int64  `json:"signedDate"`
	RevocationDate        int64  `json:"revocationDate"`
	RevocationReason      *int   `json:"revocationReason"`
	IsUpgraded            bool   `json:"isUpgraded"`
	OfferType             int    `json:"offerType"`
}

// RenewalInfo 是 JWSRenewalInfoDecodedPayload 中用到的字段。
type RenewalInfo struct {
	OriginalTransactionID  string `json:"originalTransactionId"`
	AutoRenewProductID     string `json:"autoRenewProductId"`
	AutoRenewStatus        int    `json:"autoRenewStatus"` // 1 = 会续订
	Environment            string `json:"environment"`
	GracePeriodExpiresDate int64  `json:"gracePeriodExpiresDate"`
	IsInBillingRetryPeriod bool   `json:"isInBillingRetryPeriod"`
	SignedDate             int64  `json:"signedDate"`
}

// Notification 是 ResponseBodyV2DecodedPayload 解析并校验内嵌 JWS 后的结果。
type Notification struct {
	NotificationType string
	Subtype          string
	NotificationUUID string
	Environment      string
	SignedDate       int64
	// Transaction / Renewal 可能为空（如 TEST 通知、或 CONSUMPTION_REQUEST 之类不带交易的通知）。
	Transaction *TransactionInfo
	Renewal     *RenewalInfo
}

type notificationPayload struct {
	NotificationType string `json:"notificationType"`
	Subtype          string `json:"subtype"`
	NotificationUUID string `json:"notificationUUID"`
	Version          string `json:"version"`
	SignedDate       int64  `json:"signedDate"`
	Data             *struct {
		AppAppleID            int64  `json:"appAppleId"`
		BundleID              string `json:"bundleId"`
		Environment           string `json:"environment"`
		SignedTransactionInfo string `json:"signedTransactionInfo"`
		SignedRenewalInfo     string `json:"signedRenewalInfo"`
	} `json:"data"`
}

// VerifyTransaction 校验 StoreKit 2 的 Transaction.jwsRepresentation（或通知里的 signedTransactionInfo）。
func (v *Verifier) VerifyTransaction(jws string) (TransactionInfo, error) {
	var tx TransactionInfo
	if err := v.verifyJWS(jws, &tx); err != nil {
		return TransactionInfo{}, err
	}
	if tx.BundleID != v.BundleID {
		return TransactionInfo{}, fmt.Errorf("%w: bundleId %q", ErrWrongApp, tx.BundleID)
	}
	if err := v.checkEnv(tx.Environment); err != nil {
		return TransactionInfo{}, err
	}
	if tx.TransactionID == "" || tx.OriginalTransactionID == "" || tx.ProductID == "" {
		return TransactionInfo{}, fmt.Errorf("%w: missing transaction fields", ErrInvalidSignature)
	}
	return tx, nil
}

// VerifyRenewalInfo 校验 signedRenewalInfo（不含 bundleId，只验签名和环境）。
func (v *Verifier) VerifyRenewalInfo(jws string) (RenewalInfo, error) {
	var ri RenewalInfo
	if err := v.verifyJWS(jws, &ri); err != nil {
		return RenewalInfo{}, err
	}
	if err := v.checkEnv(ri.Environment); err != nil {
		return RenewalInfo{}, err
	}
	return ri, nil
}

// VerifyNotification 校验 App Store Server Notifications V2 的 signedPayload，以及其中的交易 / 续订 JWS。
func (v *Verifier) VerifyNotification(signedPayload string) (Notification, error) {
	var p notificationPayload
	if err := v.verifyJWS(signedPayload, &p); err != nil {
		return Notification{}, err
	}
	n := Notification{NotificationType: p.NotificationType, Subtype: p.Subtype, NotificationUUID: p.NotificationUUID, SignedDate: p.SignedDate}
	if p.NotificationType == "" {
		return Notification{}, fmt.Errorf("%w: missing notificationType", ErrInvalidSignature)
	}
	if p.Data == nil {
		// summary / externalPurchaseToken 类通知没有 data，我们不处理但也不算错。
		return n, nil
	}
	if p.Data.BundleID != v.BundleID {
		return Notification{}, fmt.Errorf("%w: bundleId %q", ErrWrongApp, p.Data.BundleID)
	}
	if err := v.checkEnv(p.Data.Environment); err != nil {
		return Notification{}, err
	}
	if v.AppAppleID != 0 && p.Data.Environment == EnvProduction && p.Data.AppAppleID != v.AppAppleID {
		return Notification{}, fmt.Errorf("%w: appAppleId %d", ErrWrongApp, p.Data.AppAppleID)
	}
	n.Environment = p.Data.Environment
	if p.Data.SignedTransactionInfo != "" {
		tx, err := v.VerifyTransaction(p.Data.SignedTransactionInfo)
		if err != nil {
			return Notification{}, err
		}
		if tx.Environment != n.Environment {
			return Notification{}, fmt.Errorf("%w: environment mismatch", ErrWrongApp)
		}
		n.Transaction = &tx
	}
	if p.Data.SignedRenewalInfo != "" {
		ri, err := v.VerifyRenewalInfo(p.Data.SignedRenewalInfo)
		if err != nil {
			return Notification{}, err
		}
		n.Renewal = &ri
	}
	return n, nil
}

func (v *Verifier) checkEnv(env string) error {
	switch env {
	case EnvProduction:
		return nil
	case EnvSandbox:
		if v.AllowSandbox {
			return nil
		}
	}
	return fmt.Errorf("%w: environment %q", ErrWrongApp, env)
}

type jwsHeader struct {
	Alg string   `json:"alg"`
	X5c []string `json:"x5c"`
}

// verifyJWS 校验紧凑序列化 JWS 的证书链和 ES256 签名，成功后把 payload 解进 out。
func (v *Verifier) verifyJWS(jws string, out any) error {
	parts := strings.Split(strings.TrimSpace(jws), ".")
	if len(parts) != 3 {
		return fmt.Errorf("%w: malformed JWS", ErrInvalidSignature)
	}
	headerJSON, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return fmt.Errorf("%w: header encoding", ErrInvalidSignature)
	}
	var h jwsHeader
	if err := json.Unmarshal(headerJSON, &h); err != nil {
		return fmt.Errorf("%w: header JSON", ErrInvalidSignature)
	}
	if h.Alg != "ES256" {
		return fmt.Errorf("%w: alg %q", ErrInvalidSignature, h.Alg)
	}
	if len(h.X5c) < 2 {
		return fmt.Errorf("%w: x5c chain too short", ErrInvalidSignature)
	}
	certs := make([]*x509.Certificate, len(h.X5c))
	for i, c := range h.X5c {
		der, err := base64.StdEncoding.DecodeString(c)
		if err != nil {
			return fmt.Errorf("%w: x5c[%d] encoding", ErrInvalidSignature, i)
		}
		if certs[i], err = x509.ParseCertificate(der); err != nil {
			return fmt.Errorf("%w: x5c[%d] parse", ErrInvalidSignature, i)
		}
	}
	leaf := certs[0]
	if !hasExtension(leaf, oidAppleLeaf) || !hasExtension(certs[1], oidAppleIntermediate) {
		return fmt.Errorf("%w: missing Apple certificate markers", ErrInvalidSignature)
	}
	intermediates := x509.NewCertPool()
	for _, c := range certs[1:] {
		intermediates.AddCert(c)
	}
	now := time.Now
	if v.Now != nil {
		now = v.Now
	}
	if _, err := leaf.Verify(x509.VerifyOptions{
		Roots:         v.Roots,
		Intermediates: intermediates,
		CurrentTime:   now(),
		KeyUsages:     []x509.ExtKeyUsage{x509.ExtKeyUsageAny},
	}); err != nil {
		return fmt.Errorf("%w: certificate chain: %v", ErrInvalidSignature, err)
	}
	pub, ok := leaf.PublicKey.(*ecdsa.PublicKey)
	if !ok {
		return fmt.Errorf("%w: leaf key is not ECDSA", ErrInvalidSignature)
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(sig) != 64 {
		return fmt.Errorf("%w: signature encoding", ErrInvalidSignature)
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	r, s := new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])
	if !ecdsa.Verify(pub, digest[:], r, s) {
		return fmt.Errorf("%w: signature mismatch", ErrInvalidSignature)
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return fmt.Errorf("%w: payload encoding", ErrInvalidSignature)
	}
	if err := json.Unmarshal(payload, out); err != nil {
		return fmt.Errorf("%w: payload JSON", ErrInvalidSignature)
	}
	return nil
}

func hasExtension(c *x509.Certificate, oid asn1.ObjectIdentifier) bool {
	for _, e := range c.Extensions {
		if e.Id.Equal(oid) {
			return true
		}
	}
	return false
}

// MillisToTime 把 Apple 的毫秒时间戳转成 UTC 时间；0 返回 nil。
func MillisToTime(ms int64) *time.Time {
	if ms == 0 {
		return nil
	}
	t := time.UnixMilli(ms).UTC()
	return &t
}

package appstore_test

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/xiangdong1987/xalfred/server/internal/appstore"
	"github.com/xiangdong1987/xalfred/server/internal/appstore/appstoretest"
)

const bundle = "com.xfuteam.alfred"

func verifierFor(c *appstoretest.Chain) *appstore.Verifier {
	v := appstore.NewVerifier(bundle)
	v.Roots = c.Roots
	return v
}

func sampleTx(env string) map[string]any {
	now := time.Now()
	return appstoretest.Transaction(bundle, env, "2000000001", "2000000000", "com.xfuteam.alfred.pro.monthly", "", now, now.Add(30*24*time.Hour))
}

func TestEmbeddedAppleRootIsG3(t *testing.T) {
	pool := appstore.AppleRootPool()
	if pool == nil {
		t.Fatal("nil pool")
	}
	// 读回嵌入的证书核对指纹，防止有人误替换成别的根。
	block := appstoreRootDER(t)
	sum := sha256.Sum256(block)
	if got := strings.ToUpper(hex.EncodeToString(sum[:])); got != "63343ABFB89A6A03EBB57E9B3F5FA7BE7C4F5C756F3017B3A8C488C3653E9179" {
		t.Fatalf("unexpected root fingerprint %s", got)
	}
}

func appstoreRootDER(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile("AppleRootCA-G3.pem")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := pem.Decode(raw)
	if b == nil {
		t.Fatal("bad pem")
	}
	return b.Bytes
}

func TestVerifyTransactionValid(t *testing.T) {
	c := appstoretest.NewChain(appstoretest.Options{})
	tx, err := verifierFor(c).VerifyTransaction(c.Sign(sampleTx(appstore.EnvSandbox)))
	if err != nil {
		t.Fatal(err)
	}
	if tx.TransactionID != "2000000001" || tx.OriginalTransactionID != "2000000000" || tx.Environment != "Sandbox" || tx.ExpiresDate == 0 {
		t.Fatalf("%+v", tx)
	}
}

func TestVerifyTransactionRejects(t *testing.T) {
	c := appstoretest.NewChain(appstoretest.Options{})
	good := c.Sign(sampleTx(appstore.EnvProduction))
	parts := strings.Split(good, ".")

	other := appstoretest.NewChain(appstoretest.Options{})
	tampered := sampleTx(appstore.EnvProduction)
	tampered["expiresDate"] = time.Now().AddDate(10, 0, 0).UnixMilli()
	tamperedBody, _ := json.Marshal(tampered)

	// 用另一把钥匙签名，但 header 仍挂着合法链（伪造签名）
	forgedSig := strings.Split(other.Sign(sampleTx(appstore.EnvProduction)), ".")[2]

	algNone, _ := json.Marshal(map[string]any{"alg": "none", "x5c": []string{}})

	wrongBundle := sampleTx(appstore.EnvProduction)
	wrongBundle["bundleId"] = "com.evil.app"

	noLeafOID := appstoretest.NewChain(appstoretest.Options{SkipLeafOID: true})
	noIntOID := appstoretest.NewChain(appstoretest.Options{SkipIntermediateOID: true})

	cases := []struct {
		name string
		jws  string
		want error
	}{
		{"payload tampered", parts[0] + "." + base64.RawURLEncoding.EncodeToString(tamperedBody) + "." + parts[2], appstore.ErrInvalidSignature},
		{"forged signature", parts[0] + "." + parts[1] + "." + forgedSig, appstore.ErrInvalidSignature},
		{"untrusted root", other.Sign(sampleTx(appstore.EnvProduction)), appstore.ErrInvalidSignature},
		{"alg none", base64.RawURLEncoding.EncodeToString(algNone) + "." + parts[1] + ".", appstore.ErrInvalidSignature},
		{"malformed", "abc.def", appstore.ErrInvalidSignature},
		{"garbage", "", appstore.ErrInvalidSignature},
		{"wrong bundle", c.Sign(wrongBundle), appstore.ErrWrongApp},
		{"leaf without Apple OID", noLeafOID.Sign(sampleTx(appstore.EnvProduction)), appstore.ErrInvalidSignature},
		{"intermediate without Apple OID", noIntOID.Sign(sampleTx(appstore.EnvProduction)), appstore.ErrInvalidSignature},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			v := verifierFor(c)
			if tc.name == "leaf without Apple OID" {
				v.Roots = noLeafOID.Roots
			}
			if tc.name == "intermediate without Apple OID" {
				v.Roots = noIntOID.Roots
			}
			_, err := v.VerifyTransaction(tc.jws)
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}
}

func TestRealAppleRootRejectsSelfSignedChain(t *testing.T) {
	c := appstoretest.NewChain(appstoretest.Options{})
	_, err := appstore.NewVerifier(bundle).VerifyTransaction(c.Sign(sampleTx(appstore.EnvProduction)))
	if !errors.Is(err, appstore.ErrInvalidSignature) {
		t.Fatalf("got %v", err)
	}
}

func TestSandboxGate(t *testing.T) {
	c := appstoretest.NewChain(appstoretest.Options{})
	v := verifierFor(c)
	v.AllowSandbox = false
	if _, err := v.VerifyTransaction(c.Sign(sampleTx(appstore.EnvSandbox))); !errors.Is(err, appstore.ErrWrongApp) {
		t.Fatalf("sandbox must be rejected: %v", err)
	}
	if _, err := v.VerifyTransaction(c.Sign(sampleTx(appstore.EnvProduction))); err != nil {
		t.Fatal(err)
	}
	bad := sampleTx("Xcode")
	if _, err := verifierFor(c).VerifyTransaction(c.Sign(bad)); !errors.Is(err, appstore.ErrWrongApp) {
		t.Fatalf("unknown env must be rejected: %v", err)
	}
}

func TestExpiredChainRejected(t *testing.T) {
	c := appstoretest.NewChain(appstoretest.Options{})
	v := verifierFor(c)
	v.Now = func() time.Time { return time.Now().AddDate(3, 0, 0) }
	if _, err := v.VerifyTransaction(c.Sign(sampleTx(appstore.EnvProduction))); !errors.Is(err, appstore.ErrInvalidSignature) {
		t.Fatalf("got %v", err)
	}
}

func TestVerifyNotification(t *testing.T) {
	c := appstoretest.NewChain(appstoretest.Options{})
	v := verifierFor(c)
	tx := c.Sign(sampleTx(appstore.EnvSandbox))
	ri := c.Sign(map[string]any{"originalTransactionId": "2000000000", "autoRenewStatus": 1, "environment": "Sandbox", "autoRenewProductId": "com.xfuteam.alfred.pro.monthly"})

	n, err := v.VerifyNotification(c.Sign(appstoretest.Notification(bundle, appstore.EnvSandbox, "DID_RENEW", "", tx, ri)))
	if err != nil {
		t.Fatal(err)
	}
	if n.NotificationType != "DID_RENEW" || n.Transaction == nil || n.Renewal == nil || n.Renewal.AutoRenewStatus != 1 {
		t.Fatalf("%+v", n)
	}

	t.Run("wrong bundle in data", func(t *testing.T) {
		_, err := v.VerifyNotification(c.Sign(appstoretest.Notification("com.evil", appstore.EnvSandbox, "DID_RENEW", "", tx, "")))
		if !errors.Is(err, appstore.ErrWrongApp) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("inner transaction signed by untrusted chain", func(t *testing.T) {
		other := appstoretest.NewChain(appstoretest.Options{})
		_, err := v.VerifyNotification(c.Sign(appstoretest.Notification(bundle, appstore.EnvSandbox, "DID_RENEW", "", other.Sign(sampleTx(appstore.EnvSandbox)), "")))
		if !errors.Is(err, appstore.ErrInvalidSignature) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("environment mismatch between envelope and transaction", func(t *testing.T) {
		_, err := v.VerifyNotification(c.Sign(appstoretest.Notification(bundle, appstore.EnvProduction, "DID_RENEW", "", tx, "")))
		if !errors.Is(err, appstore.ErrWrongApp) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("appAppleId checked in production", func(t *testing.T) {
		v2 := verifierFor(c)
		v2.AppAppleID = 42
		prodTx := c.Sign(sampleTx(appstore.EnvProduction))
		_, err := v2.VerifyNotification(c.Sign(appstoretest.Notification(bundle, appstore.EnvProduction, "DID_RENEW", "", prodTx, "")))
		if !errors.Is(err, appstore.ErrWrongApp) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("test notification without transaction", func(t *testing.T) {
		n, err := v.VerifyNotification(c.Sign(appstoretest.Notification(bundle, appstore.EnvSandbox, "TEST", "", "", "")))
		if err != nil || n.Transaction != nil || n.NotificationType != "TEST" {
			t.Fatalf("%+v %v", n, err)
		}
	})
}

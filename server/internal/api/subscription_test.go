package api

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/xiangdong1987/xalfred/server/internal/appstore"
	"github.com/xiangdong1987/xalfred/server/internal/appstore/appstoretest"
)

func withAppStore(e *env) *appstoretest.Chain {
	c := appstoretest.NewChain(appstoretest.Options{})
	v := appstore.NewVerifier("com.xfuteam.alfred")
	v.Roots = c.Roots
	e.svc.AppStore = v
	return c
}

type entResp struct {
	Plan              string `json:"plan"`
	MaxConnectors     int    `json:"maxConnectors"`
	MaxDecisionsMonth int    `json:"maxDecisionsMonth"`
	DecisionsUsed     int    `json:"decisionsUsed"`
	ConnectorsUsed    int    `json:"connectorsUsed"`
	AppAccountToken   string `json:"appAccountToken"`
}

func TestSubscriptionVerifyEndpoint(t *testing.T) {
	e := newEnv(t)
	chain := withAppStore(e)
	tok := e.login("alice")

	r := e.do("GET", "/api/v1/me/entitlement", tok, nil)
	var ent entResp
	json.Unmarshal(r.Data, &ent)
	if r.status != 200 || ent.Plan != "free" || ent.MaxConnectors != 1 || len(ent.AppAccountToken) != 36 {
		t.Fatalf("%d %s", r.status, r.Data)
	}

	now := time.Now()
	signed := chain.Sign(appstoretest.Transaction("com.xfuteam.alfred", "Sandbox", "t1", "o1", "com.xfuteam.alfred.pro.yearly", ent.AppAccountToken, now, now.AddDate(1, 0, 0)))

	if r := e.do("POST", "/api/v1/subscription/verify", "", map[string]string{"signedTransaction": signed}); r.status != 401 {
		t.Fatalf("needs login: %d", r.status)
	}
	r = e.do("POST", "/api/v1/subscription/verify", tok, map[string]string{"signedTransaction": signed})
	json.Unmarshal(r.Data, &ent)
	if r.status != 200 || ent.Plan != "pro" || ent.MaxConnectors != 0 {
		t.Fatalf("%d %+v %s", r.status, ent, r.Msg)
	}

	// 别的账号拿同一笔交易来认领 → 409
	bob := e.login("bob")
	if r := e.do("POST", "/api/v1/subscription/verify", bob, map[string]string{"signedTransaction": signed}); r.status != 409 {
		t.Fatalf("other account: %d %s", r.status, r.Msg)
	}
	// 伪造签名 → 400
	forged := appstoretest.NewChain(appstoretest.Options{}).Sign(appstoretest.Transaction("com.xfuteam.alfred", "Sandbox", "t2", "o2", "com.xfuteam.alfred.pro.yearly", "", now, now.AddDate(1, 0, 0)))
	if r := e.do("POST", "/api/v1/subscription/verify", bob, map[string]string{"signedTransaction": forged}); r.status != 400 {
		t.Fatalf("forged: %d", r.status)
	}
	if r := e.do("POST", "/api/v1/subscription/verify", bob, map[string]string{}); r.status != 400 {
		t.Fatalf("empty: %d", r.status)
	}
}

func TestAppStoreNotificationEndpoint(t *testing.T) {
	e := newEnv(t)
	chain := withAppStore(e)
	tok := e.login("alice")
	var ent entResp
	json.Unmarshal(e.do("GET", "/api/v1/me/entitlement", tok, nil).Data, &ent)

	now := time.Now()
	tx := chain.Sign(appstoretest.Transaction("com.xfuteam.alfred", "Sandbox", "t1", "o1", "com.xfuteam.alfred.pro.monthly", ent.AppAccountToken, now, now.AddDate(0, 1, 0)))
	payload := chain.Sign(appstoretest.Notification("com.xfuteam.alfred", "Sandbox", "SUBSCRIBED", "INITIAL_BUY", tx, ""))

	// 无登录态
	if r := e.do("POST", "/api/v1/appstore/notifications", "", map[string]string{"signedPayload": payload}); r.status != 200 {
		t.Fatalf("%d %s", r.status, r.Msg)
	}
	// 重投幂等
	if r := e.do("POST", "/api/v1/appstore/notifications", "", map[string]string{"signedPayload": payload}); r.status != 200 {
		t.Fatalf("replay %d %s", r.status, r.Msg)
	}
	json.Unmarshal(e.do("GET", "/api/v1/me/entitlement", tok, nil).Data, &ent)
	if ent.Plan != "pro" {
		t.Fatalf("%+v", ent)
	}

	wrong := chain.Sign(appstoretest.Notification("com.evil", "Sandbox", "SUBSCRIBED", "", tx, ""))
	if r := e.do("POST", "/api/v1/appstore/notifications", "", map[string]string{"signedPayload": wrong}); r.status != 400 {
		t.Fatalf("wrong bundle: %d", r.status)
	}
	if r := e.do("POST", "/api/v1/appstore/notifications", "", map[string]string{"signedPayload": "a.b.c"}); r.status != 400 {
		t.Fatalf("garbage: %d", r.status)
	}
	if r := e.do("POST", "/api/v1/appstore/notifications", "", map[string]string{}); r.status != 400 {
		t.Fatalf("empty: %d", r.status)
	}
}

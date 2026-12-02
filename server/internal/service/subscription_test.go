package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/xiangdong1987/xalfred/server/internal/appstore"
	"github.com/xiangdong1987/xalfred/server/internal/appstore/appstoretest"
	"github.com/xiangdong1987/xalfred/server/internal/inbox"
	"github.com/xiangdong1987/xalfred/server/internal/store"
)

const (
	testBundle  = "com.xfuteam.alfred"
	monthly     = "com.xfuteam.alfred.pro.monthly"
	yearly      = "com.xfuteam.alfred.pro.yearly"
	testSandbox = appstore.EnvSandbox
)

type subEnv struct {
	t     *testing.T
	s     *Service
	st    store.Store
	chain *appstoretest.Chain
	now   time.Time
}

func newSubEnv(t *testing.T) *subEnv {
	e := &subEnv{t: t, st: store.NewMemory(), chain: appstoretest.NewChain(appstoretest.Options{}), now: time.Now().UTC().Truncate(time.Millisecond)}
	e.s = New(e.st, nil, func() time.Time { return e.now })
	v := appstore.NewVerifier(testBundle)
	v.Roots = e.chain.Roots
	e.s.AppStore = v
	return e
}

func (e *subEnv) user(sub string) string {
	u, err := e.s.Login(context.Background(), "apple", sub, "", sub)
	if err != nil {
		e.t.Fatal(err)
	}
	return u.ID
}

func (e *subEnv) tx(userID, txID, otid, product string, purchase, expires time.Time) map[string]any {
	token := ""
	if userID != "" {
		token = AppAccountToken(userID)
	}
	return appstoretest.Transaction(testBundle, testSandbox, txID, otid, product, token, purchase, expires)
}

func (e *subEnv) notify(ntype, subtype string, tx map[string]any, renewal map[string]any) error {
	signedRenewal := ""
	if renewal != nil {
		signedRenewal = e.chain.Sign(renewal)
	}
	return e.s.HandleAppStoreNotification(context.Background(),
		e.chain.Sign(appstoretest.Notification(testBundle, testSandbox, ntype, subtype, e.chain.Sign(tx), signedRenewal)))
}

func (e *subEnv) plan(userID string) store.Plan {
	ent, err := e.s.GetEntitlement(context.Background(), userID)
	if err != nil {
		e.t.Fatal(err)
	}
	return ent.Plan
}

func (e *subEnv) sub(userID string) store.Subscription {
	sub, err := e.st.GetOrCreateSubscription(context.Background(), userID, e.now)
	if err != nil {
		e.t.Fatal(err)
	}
	return sub
}

func TestAppAccountTokenRoundTrip(t *testing.T) {
	e := newSubEnv(t)
	uid := e.user("a")
	tok := AppAccountToken(uid)
	if len(tok) != 36 {
		t.Fatalf("token %q", tok)
	}
}

// 核心目标：打开配额强制后，付费用户不被拦。
func TestPaidUserNotBlockedWhenBillingEnforced(t *testing.T) {
	e := newSubEnv(t)
	e.s.BillingEnforced = true
	ctx := context.Background()
	uid := e.user("a")

	if _, _, err := e.s.CreateConnector(ctx, uid, "c1"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.s.CreateConnector(ctx, uid, "c2"); !errors.Is(err, ErrConnectorQuota) {
		t.Fatalf("free user should be blocked: %v", err)
	}

	ent, err := e.s.VerifyAppStoreTransaction(ctx, uid, e.chain.Sign(e.tx(uid, "t1", "o1", monthly, e.now, e.now.Add(30*24*time.Hour))))
	if err != nil {
		t.Fatal(err)
	}
	if ent.Plan != store.PlanPro || ent.MaxConnectors != 0 || ent.MaxDecisionsMonth != 0 {
		t.Fatalf("%+v", ent)
	}
	_, tok, err := e.s.CreateConnector(ctx, uid, "c2")
	if err != nil {
		t.Fatalf("pro user blocked: %v", err)
	}
	c, _ := e.s.ResolveConnector(ctx, tok)
	for i := 0; i < 55; i++ {
		if _, err := e.s.CreateRequest(ctx, c, inbox.CreateInput{Kind: inbox.KindAsk, Title: "t"}); err != nil {
			t.Fatalf("decision #%d: %v", i, err)
		}
	}
	sub := e.sub(uid)
	if *sub.OriginalTransactionID != "o1" || *sub.ProductID != monthly || *sub.Environment != "sandbox" || sub.Status != store.SubStatusActive || !*sub.AutoRenewing {
		t.Fatalf("%+v", sub)
	}
}

func TestVerifyRejects(t *testing.T) {
	e := newSubEnv(t)
	ctx := context.Background()
	a, b := e.user("a"), e.user("b")
	exp := e.now.Add(time.Hour)

	t.Run("bought by another account", func(t *testing.T) {
		_, err := e.s.VerifyAppStoreTransaction(ctx, b, e.chain.Sign(e.tx(a, "t1", "o1", monthly, e.now, exp)))
		if !errors.Is(err, ErrPurchaseOwnedByOther) {
			t.Fatal(err)
		}
	})
	t.Run("legacy purchase without token claimed once", func(t *testing.T) {
		jws := e.chain.Sign(e.tx("", "t2", "o2", monthly, e.now, exp))
		if _, err := e.s.VerifyAppStoreTransaction(ctx, a, jws); err != nil {
			t.Fatal(err)
		}
		if _, err := e.s.VerifyAppStoreTransaction(ctx, a, jws); err != nil {
			t.Fatalf("same user re-sync must succeed: %v", err)
		}
		if _, err := e.s.VerifyAppStoreTransaction(ctx, b, jws); !errors.Is(err, ErrPurchaseOwnedByOther) {
			t.Fatalf("other user must not claim: %v", err)
		}
	})
	t.Run("owner deleted, new account claims", func(t *testing.T) {
		// 买完删号再用同一个 Apple ID 登录（新账号），续期交易仍带旧账号的 appAccountToken。
		old := e.user("del")
		if _, err := e.s.VerifyAppStoreTransaction(ctx, old, e.chain.Sign(e.tx(old, "t6", "o6", monthly, e.now, exp))); err != nil {
			t.Fatal(err)
		}
		if err := e.s.DeleteAccount(ctx, old); err != nil {
			t.Fatal(err)
		}
		fresh := e.user("del")
		if fresh == old {
			t.Fatal("expected a new user id after deletion")
		}
		ent, err := e.s.VerifyAppStoreTransaction(ctx, fresh, e.chain.Sign(e.tx(old, "t7", "o6", monthly, e.now, exp)))
		if err != nil {
			t.Fatalf("new account must claim purchase of deleted account: %v", err)
		}
		if ent.Plan != store.PlanPro {
			t.Fatalf("%+v", ent)
		}
		// 认领后，Apple 的续期通知（仍带旧 token）要落到新账号。
		if err := e.notify("DID_RENEW", "", e.tx(old, "t8", "o6", monthly, e.now, exp.Add(time.Hour)), nil); err != nil {
			t.Fatal(err)
		}
		if got := e.sub(fresh).ExpiresAt; got == nil || !got.Equal(exp.Add(time.Hour)) {
			t.Fatalf("renewal not applied to new account: %v", got)
		}
		// 别的在世账号仍然不能领。
		if _, err := e.s.VerifyAppStoreTransaction(ctx, b, e.chain.Sign(e.tx(old, "t9", "o6", monthly, e.now, exp))); !errors.Is(err, ErrPurchaseOwnedByOther) {
			t.Fatalf("other user must not claim: %v", err)
		}
	})
	t.Run("forged signature", func(t *testing.T) {
		other := appstoretest.NewChain(appstoretest.Options{})
		_, err := e.s.VerifyAppStoreTransaction(ctx, b, other.Sign(e.tx(b, "t3", "o3", monthly, e.now, exp)))
		if !errors.Is(err, ErrInvalidAppStoreData) {
			t.Fatal(err)
		}
		if e.plan(b) != store.PlanFree {
			t.Fatal("forged purchase granted pro")
		}
	})
	t.Run("wrong bundle", func(t *testing.T) {
		p := e.tx(b, "t4", "o4", monthly, e.now, exp)
		p["bundleId"] = "com.other.app"
		if _, err := e.s.VerifyAppStoreTransaction(ctx, b, e.chain.Sign(p)); !errors.Is(err, ErrInvalidAppStoreData) {
			t.Fatal(err)
		}
	})
	t.Run("unknown product", func(t *testing.T) {
		var ve ValidationError
		if _, err := e.s.VerifyAppStoreTransaction(ctx, b, e.chain.Sign(e.tx(b, "t5", "o5", "com.xfuteam.alfred.coins", e.now, exp))); !errors.As(err, &ve) {
			t.Fatal(err)
		}
	})
	t.Run("not configured", func(t *testing.T) {
		s := New(store.NewMemory(), nil, nil)
		if _, err := s.VerifyAppStoreTransaction(ctx, a, "x"); !errors.Is(err, ErrAppStoreNotConfigured) {
			t.Fatal(err)
		}
	})
}

func TestNotificationLifecycle(t *testing.T) {
	e := newSubEnv(t)
	uid := e.user("a")
	d := 24 * time.Hour
	p0 := e.now
	renewOn := map[string]any{"originalTransactionId": "o1", "autoRenewStatus": 1, "environment": testSandbox}

	// SUBSCRIBED（App 还没上报之前 Apple 先到）
	if err := e.notify("SUBSCRIBED", "INITIAL_BUY", e.tx(uid, "t1", "o1", monthly, p0, p0.Add(30*d)), renewOn); err != nil {
		t.Fatal(err)
	}
	if e.plan(uid) != store.PlanPro {
		t.Fatal("SUBSCRIBED should grant pro")
	}

	// DID_RENEW 延长
	renewed := e.tx(uid, "t2", "o1", monthly, p0.Add(30*d), p0.Add(60*d))
	if err := e.notify("DID_RENEW", "", renewed, renewOn); err != nil {
		t.Fatal(err)
	}
	if got := e.sub(uid).ExpiresAt; !got.Equal(p0.Add(60 * d)) {
		t.Fatalf("expires %v", got)
	}

	// 重投 / 乱序：旧的 SUBSCRIBED 再来一次不能把到期时间缩回去
	if err := e.notify("SUBSCRIBED", "INITIAL_BUY", e.tx(uid, "t1", "o1", monthly, p0, p0.Add(30*d)), renewOn); err != nil {
		t.Fatal(err)
	}
	if err := e.notify("DID_RENEW", "", renewed, renewOn); err != nil {
		t.Fatal(err)
	}
	if got := e.sub(uid).ExpiresAt; !got.Equal(p0.Add(60 * d)) {
		t.Fatalf("replay shortened expiry: %v", got)
	}

	// 关闭自动续订
	renewOff := map[string]any{"originalTransactionId": "o1", "autoRenewStatus": 0, "environment": testSandbox}
	if err := e.notify("DID_CHANGE_RENEWAL_STATUS", "AUTO_RENEW_DISABLED", renewed, renewOff); err != nil {
		t.Fatal(err)
	}
	if sub := e.sub(uid); *sub.AutoRenewing || sub.Plan != store.PlanPro {
		t.Fatalf("%+v", sub)
	}

	// 到期后：续费失败进入宽限期，仍是 Pro
	e.now = p0.Add(61 * d)
	grace := map[string]any{"originalTransactionId": "o1", "autoRenewStatus": 1, "environment": testSandbox,
		"isInBillingRetryPeriod": true, "gracePeriodExpiresDate": p0.Add(67 * d).UnixMilli()}
	if err := e.notify("DID_FAIL_TO_RENEW", "GRACE_PERIOD", renewed, grace); err != nil {
		t.Fatal(err)
	}
	if e.plan(uid) != store.PlanPro {
		t.Fatal("grace period should keep pro")
	}

	// 宽限期结束 → EXPIRED
	e.now = p0.Add(68 * d)
	if err := e.notify("EXPIRED", "VOLUNTARY", renewed, renewOff); err != nil {
		t.Fatal(err)
	}
	if sub := e.sub(uid); sub.Status != store.SubStatusExpired || e.plan(uid) != store.PlanFree {
		t.Fatalf("%+v", sub)
	}

	// 重新订阅年费
	re := e.tx(uid, "t3", "o1", yearly, e.now, e.now.Add(365*d))
	if err := e.notify("SUBSCRIBED", "RESUBSCRIBE", re, renewOn); err != nil {
		t.Fatal(err)
	}
	if sub := e.sub(uid); e.plan(uid) != store.PlanPro || *sub.ProductID != yearly || sub.Status != store.SubStatusActive {
		t.Fatalf("%+v", sub)
	}

	// 退款 → 立即收回
	refunded := e.tx(uid, "t3", "o1", yearly, e.now, e.now.Add(365*d))
	refunded["revocationDate"] = e.now.Add(time.Hour).UnixMilli()
	refunded["revocationReason"] = 0
	e.now = e.now.Add(2 * time.Hour)
	if err := e.notify("REFUND", "", refunded, nil); err != nil {
		t.Fatal(err)
	}
	if sub := e.sub(uid); sub.Status != store.SubStatusCancelled || e.plan(uid) != store.PlanFree {
		t.Fatalf("%+v", sub)
	}
}

func TestRevokeOnlyAffectsCurrentPeriod(t *testing.T) {
	e := newSubEnv(t)
	uid := e.user("a")
	d := 24 * time.Hour
	p0 := e.now
	if err := e.notify("DID_RENEW", "", e.tx(uid, "t2", "o1", monthly, p0, p0.Add(30*d)), nil); err != nil {
		t.Fatal(err)
	}
	// 上一期（已结束）的退款不应收回当前这期
	old := e.tx(uid, "t1", "o1", monthly, p0.Add(-30*d), p0)
	old["revocationDate"] = p0.UnixMilli()
	if err := e.notify("REFUND", "", old, nil); err != nil {
		t.Fatal(err)
	}
	if e.plan(uid) != store.PlanPro {
		t.Fatal("old-period refund revoked current period")
	}
	// 家庭共享撤销当前这期
	cur := e.tx(uid, "t2", "o1", monthly, p0, p0.Add(30*d))
	cur["revocationDate"] = p0.UnixMilli()
	if err := e.notify("REVOKE", "", cur, nil); err != nil {
		t.Fatal(err)
	}
	if e.plan(uid) != store.PlanFree {
		t.Fatal("REVOKE should drop to free")
	}
}

func TestNotificationUserResolution(t *testing.T) {
	e := newSubEnv(t)
	ctx := context.Background()
	uid := e.user("a")
	d := 24 * time.Hour

	// 无 token、未知原始交易：忽略且不报错（Apple 不必重投）
	if err := e.notify("DID_RENEW", "", e.tx("", "t9", "o9", monthly, e.now, e.now.Add(30*d)), nil); err != nil {
		t.Fatal(err)
	}

	// 旧版 App 上报过（无 token），之后的通知按原始交易 ID 找到用户
	if _, err := e.s.VerifyAppStoreTransaction(ctx, uid, e.chain.Sign(e.tx("", "t1", "o1", monthly, e.now, e.now.Add(30*d)))); err != nil {
		t.Fatal(err)
	}
	if err := e.notify("DID_RENEW", "", e.tx("", "t2", "o1", monthly, e.now.Add(30*d), e.now.Add(60*d)), nil); err != nil {
		t.Fatal(err)
	}
	if got := e.sub(uid).ExpiresAt; !got.Equal(e.now.Add(60 * d)) {
		t.Fatalf("expires %v", got)
	}

	// 账号已删除：token 指向不存在的用户，忽略
	gone := e.user("gone")
	if err := e.s.DeleteAccount(ctx, gone); err != nil {
		t.Fatal(err)
	}
	if err := e.notify("SUBSCRIBED", "", e.tx(gone, "t5", "o5", monthly, e.now, e.now.Add(30*d)), nil); err != nil {
		t.Fatal(err)
	}

	// 伪造的通知拒绝
	other := appstoretest.NewChain(appstoretest.Options{})
	forged := other.Sign(appstoretest.Notification(testBundle, testSandbox, "SUBSCRIBED", "", other.Sign(e.tx(uid, "t6", "o6", monthly, e.now, e.now.Add(999*d))), ""))
	if err := e.s.HandleAppStoreNotification(ctx, forged); !errors.Is(err, ErrInvalidAppStoreData) {
		t.Fatal(err)
	}

	// TEST 通知：没交易，成功
	if err := e.s.HandleAppStoreNotification(ctx, e.chain.Sign(appstoretest.Notification(testBundle, testSandbox, "TEST", "", "", ""))); err != nil {
		t.Fatal(err)
	}
}

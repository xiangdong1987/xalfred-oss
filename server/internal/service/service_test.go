package service

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/xiangdong1987/xalfred/server/internal/inbox"
	"github.com/xiangdong1987/xalfred/server/internal/store"
)

type recordingPusher struct {
	mu      sync.Mutex
	got     []string
	changed []string
}

func (p *recordingPusher) NotifyCreated(r store.Request, name string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.got = append(p.got, name+":"+r.Kind)
}

func (p *recordingPusher) NotifyChanged(userID string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.changed = append(p.changed, userID)
}

func setup(t *testing.T) (*Service, store.Connector, *recordingPusher, string) {
	p := &recordingPusher{}
	s := New(store.NewMemory(), p, nil)
	u, _ := s.Login(context.Background(), "apple", "sub", "", "A")
	_, tok, err := s.CreateConnector(context.Background(), u.ID, "Claude code")
	if err != nil {
		t.Fatal(err)
	}
	c, err := s.ResolveConnector(context.Background(), tok)
	if err != nil {
		t.Fatal(err)
	}
	return s, c, p, u.ID
}

func TestRateLimit60PerHour(t *testing.T) {
	s, c, p, _ := setup(t)
	for i := 0; i < 60; i++ {
		if _, err := s.CreateRequest(context.Background(), c, inbox.CreateInput{Kind: inbox.KindNotify, Title: "t"}); err != nil {
			t.Fatalf("#%d: %v", i, err)
		}
	}
	if _, err := s.CreateRequest(context.Background(), c, inbox.CreateInput{Kind: inbox.KindNotify, Title: "t"}); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("61st: %v", err)
	}
	if len(p.got) != 60 || p.got[0] != "Claude code:notify" {
		t.Fatalf("pusher calls=%d first=%v", len(p.got), p.got[0])
	}
}

func TestGetReplyReturnsEarlyWhenAnswered(t *testing.T) {
	s, c, _, uid := setup(t)
	s.PollInterval = 20 * time.Millisecond
	r, _ := s.CreateRequest(context.Background(), c, inbox.CreateInput{Kind: inbox.KindAsk, Title: "t"})
	go func() {
		time.Sleep(60 * time.Millisecond)
		s.Answer(context.Background(), uid, r.ID, map[string]any{"text": "ok"})
	}()
	start := time.Now()
	got, err := s.GetReply(context.Background(), c, r.ID, 25)
	if err != nil || got.Status != "answered" || time.Since(start) > 2*time.Second {
		t.Fatalf("status=%s err=%v elapsed=%v", got.Status, err, time.Since(start))
	}
	pending, _ := s.CreateRequest(context.Background(), c, inbox.CreateInput{Kind: inbox.KindAsk, Title: "t2"})
	if got, _ := s.GetReply(context.Background(), c, pending.ID, 0); got.Status != "pending" {
		t.Fatalf("wait=0 should return pending immediately, got %s", got.Status)
	}
}

func TestResolveConnectorRejectsGarbage(t *testing.T) {
	s, _, _, _ := setup(t)
	for _, tok := range []string{"", "fic_abc", "xac_doesnotexist"} {
		if _, err := s.ResolveConnector(context.Background(), tok); !errors.Is(err, ErrUnauthorized) {
			t.Fatalf("%q: %v", tok, err)
		}
	}
}

func TestAnswerNotifiesChanged(t *testing.T) {
	s, c, p, uid := setup(t)
	r, _ := s.CreateRequest(context.Background(), c, inbox.CreateInput{Kind: inbox.KindAsk, Title: "t"})
	if len(p.changed) != 0 {
		t.Fatalf("create must not call NotifyChanged (NotifyCreated covers it): %v", p.changed)
	}
	if _, err := s.Answer(context.Background(), uid, r.ID, map[string]any{"text": "ok"}); err != nil {
		t.Fatal(err)
	}
	if len(p.changed) != 1 || p.changed[0] != uid {
		t.Fatalf("changed=%v", p.changed)
	}
	if _, err := s.Answer(context.Background(), uid, r.ID, map[string]any{"text": "again"}); !errors.Is(err, ErrNotAnswerable) {
		t.Fatalf("second answer: %v", err)
	}
	if len(p.changed) != 1 {
		t.Fatalf("failed answer must not notify: %v", p.changed)
	}
}

func TestRegisterDeviceKind(t *testing.T) {
	s, _, _, uid := setup(t)
	ctx := context.Background()
	if err := s.RegisterDevice(ctx, uid, "a1", "production", "", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.RegisterDevice(ctx, uid, "w1", "sandbox", "widget", ""); err != nil {
		t.Fatal(err)
	}
	var verr ValidationError
	if err := s.RegisterDevice(ctx, uid, "x1", "sandbox", "live", ""); !errors.As(err, &verr) {
		t.Fatalf("bad kind: %v", err)
	}
	ds, _ := s.st.ListDevices(ctx, uid)
	kinds := map[string]string{}
	for _, d := range ds {
		kinds[d.Token] = d.Kind
	}
	if kinds["a1"] != "alert" || kinds["w1"] != "widget" || len(kinds) != 2 {
		t.Fatalf("kinds=%v", kinds)
	}
}

type recordingCallbacker struct {
	mu  sync.Mutex
	got []store.Request
}

func (c *recordingCallbacker) Deliver(r store.Request) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.got = append(c.got, r)
}

func TestAnswerDeliversCallbackOnlyWhenSet(t *testing.T) {
	s, c, _, uid := setup(t)
	cb := &recordingCallbacker{}
	s.Callbacks = cb
	url := "https://bot.example/hook"
	withCB, err := s.CreateRequest(context.Background(), c, inbox.CreateInput{Kind: inbox.KindApprove, Title: "t", Action: ptr("git push"), CallbackURL: &url})
	if err != nil {
		t.Fatal(err)
	}
	plain, _ := s.CreateRequest(context.Background(), c, inbox.CreateInput{Kind: inbox.KindAsk, Title: "t"})
	if _, err := s.Answer(context.Background(), uid, plain.ID, map[string]any{"text": "ok"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Answer(context.Background(), uid, withCB.ID, map[string]any{"approved": true}); err != nil {
		t.Fatal(err)
	}
	if len(cb.got) != 1 || cb.got[0].ID != withCB.ID || cb.got[0].Status != inbox.StatusAnswered || string(cb.got[0].Answer) != `{"approved":true}` {
		t.Fatalf("got=%+v", cb.got)
	}
}

func ptr(s string) *string { return &s }

func TestConnectorQuotaFree(t *testing.T) {
	p := &recordingPusher{}
	s := New(store.NewMemory(), p, nil)
	s.BillingEnforced = true
	u, _ := s.Login(context.Background(), "apple", "sub", "", "A")
	
	// Free tier: 1 connector allowed
	_, _, err := s.CreateConnector(context.Background(), u.ID, "Connector 1")
	if err != nil {
		t.Fatalf("first connector: %v", err)
	}
	
	// Second connector should fail
	_, _, err = s.CreateConnector(context.Background(), u.ID, "Connector 2")
	if !errors.Is(err, ErrConnectorQuota) {
		t.Fatalf("second connector should fail with quota error, got: %v", err)
	}
}

func TestDecisionQuotaFree(t *testing.T) {
	s, c, _, _ := setup(t)
	s.BillingEnforced = true
	
	// Free tier: 50 decisions per month
	for i := 0; i < 50; i++ {
		if _, err := s.CreateRequest(context.Background(), c, inbox.CreateInput{Kind: inbox.KindAsk, Title: "t"}); err != nil {
			t.Fatalf("#%d: %v", i, err)
		}
	}
	
	// 51st decision should fail
	if _, err := s.CreateRequest(context.Background(), c, inbox.CreateInput{Kind: inbox.KindAsk, Title: "t"}); !errors.Is(err, ErrDecisionQuota) {
		t.Fatalf("51st decision: %v", err)
	}
	
	// Notify should still work (not counted as decision)
	if _, err := s.CreateRequest(context.Background(), c, inbox.CreateInput{Kind: inbox.KindNotify, Title: "t"}); err != nil {
		t.Fatalf("notify after quota: %v", err)
	}
}

func TestQuotasNotEnforcedWhenDisabled(t *testing.T) {
	p := &recordingPusher{}
	s := New(store.NewMemory(), p, nil)
	s.BillingEnforced = false // 默认不强制
	u, _ := s.Login(context.Background(), "apple", "sub", "", "A")
	
	// Should allow multiple connectors
	for i := 0; i < 3; i++ {
		if _, _, err := s.CreateConnector(context.Background(), u.ID, "Connector"); err != nil {
			t.Fatalf("connector %d: %v", i, err)
		}
	}
	
	ctx := context.Background()
	_, tok, _ := s.CreateConnector(ctx, u.ID, "Test")
	c, _ := s.ResolveConnector(ctx, tok)
	
	// Should allow >50 decisions
	for i := 0; i < 60; i++ {
		if _, err := s.CreateRequest(ctx, c, inbox.CreateInput{Kind: inbox.KindAsk, Title: "t"}); err != nil {
			if errors.Is(err, ErrRateLimited) {
				break // rate limit still applies
			}
			if errors.Is(err, ErrDecisionQuota) {
				t.Fatalf("#%d failed with quota error when enforcement disabled", i)
			}
		}
	}
}

func TestGetEntitlement(t *testing.T) {
	p := &recordingPusher{}
	s := New(store.NewMemory(), p, nil)
	u, _ := s.Login(context.Background(), "apple", "sub", "", "A")
	
	ent, err := s.GetEntitlement(context.Background(), u.ID)
	if err != nil {
		t.Fatalf("get entitlement: %v", err)
	}
	
	if ent.Plan != store.PlanFree {
		t.Fatalf("expected free plan, got %s", ent.Plan)
	}
	if ent.MaxConnectors != 1 {
		t.Fatalf("expected max 1 connector, got %d", ent.MaxConnectors)
	}
	if ent.MaxDecisionsMonth != 50 {
		t.Fatalf("expected max 50 decisions, got %d", ent.MaxDecisionsMonth)
	}
	if ent.DecisionsUsed != 0 {
		t.Fatalf("expected 0 decisions used, got %d", ent.DecisionsUsed)
	}
	if ent.ConnectorsUsed != 0 {
		t.Fatalf("expected 0 connectors, got %d", ent.ConnectorsUsed)
	}
}

func TestCancelRejectsAnswerAndSkipsPushQuotaAndCallback(t *testing.T) {
	s, c, p, uid := setup(t)
	cb := &recordingCallbacker{}
	s.Callbacks = cb
	url := "https://bot.example/hook"
	r, err := s.CreateRequest(context.Background(), c, inbox.CreateInput{Kind: inbox.KindApprove, Title: "t", Action: ptr("git push"), CallbackURL: &url})
	if err != nil {
		t.Fatal(err)
	}
	entBefore, _ := s.GetEntitlement(context.Background(), uid)
	got, err := s.Cancel(context.Background(), c, r.ID, ptr("handled elsewhere"))
	if err != nil || got.Status != inbox.StatusCancelled {
		t.Fatalf("cancel: %+v %v", got, err)
	}
	if len(p.got) != 1 {
		t.Fatalf("cancel must not send alert push: %v", p.got)
	}
	if entAfter, _ := s.GetEntitlement(context.Background(), uid); entAfter.DecisionsUsed != entBefore.DecisionsUsed {
		t.Fatalf("decisions %d -> %d", entBefore.DecisionsUsed, entAfter.DecisionsUsed)
	}
	if _, err := s.Answer(context.Background(), uid, r.ID, map[string]any{"approved": true}); !errors.Is(err, ErrNotAnswerable) {
		t.Fatalf("answer cancelled: %v", err)
	}
	if len(cb.got) != 0 {
		t.Fatalf("callback must not fire: %+v", cb.got)
	}
	// App 看到的是 expired，创建方看到的是 cancelled。
	if app, _ := s.GetRequest(context.Background(), uid, r.ID); app.Status != inbox.StatusExpired {
		t.Fatalf("app status=%s", app.Status)
	}
	if mine, _ := s.GetReply(context.Background(), c, r.ID, 0); mine.Status != inbox.StatusCancelled {
		t.Fatalf("connector status=%s", mine.Status)
	}
}

func TestCancelExpiredIsConflict(t *testing.T) {
	now := time.Now().UTC()
	st := store.NewMemory()
	s := New(st, nil, func() time.Time { return now })
	u, _ := s.Login(context.Background(), "apple", "sub", "", "A")
	_, tok, _ := s.CreateConnector(context.Background(), u.ID, "c")
	c, _ := s.ResolveConnector(context.Background(), tok)
	one := 1
	r, _ := s.CreateRequest(context.Background(), c, inbox.CreateInput{Kind: inbox.KindAsk, Title: "t", ExpiresInMinutes: &one})
	now = now.Add(2 * time.Minute)
	var ce CancelConflictError
	if _, err := s.Cancel(context.Background(), c, r.ID, nil); !errors.As(err, &ce) || ce.Status != inbox.StatusExpired {
		t.Fatalf("err=%v", err)
	}
}

func TestRegisterDeviceAppName(t *testing.T) {
	s, _, _, uid := setup(t)
	ctx := context.Background()
	if err := s.RegisterDevice(ctx, uid, "t1", "production", "", "other-app"); err != nil {
		t.Fatalf("valid app name rejected: %v", err)
	}
	if err := s.RegisterDevice(ctx, uid, "t2", "production", "", ""); err != nil {
		t.Fatal(err)
	}
	var verr ValidationError
	for _, bad := range []string{"Bad App!", "UPPER", strings.Repeat("a", 17)} {
		if err := s.RegisterDevice(ctx, uid, "t3", "production", "", bad); !errors.As(err, &verr) {
			t.Fatalf("app %q: want validation error, got %v", bad, err)
		}
	}
	ds, _ := s.st.ListDevices(ctx, uid)
	apps := map[string]string{}
	for _, d := range ds {
		apps[d.Token] = d.App
	}
	if apps["t1"] != "other-app" || apps["t2"] != "alfred" || len(apps) != 2 {
		t.Fatalf("apps=%v", apps)
	}
}

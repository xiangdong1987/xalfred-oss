package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/xiangdong1987/xalfred/server/internal/auth"
	"github.com/xiangdong1987/xalfred/server/internal/inbox"
	"github.com/xiangdong1987/xalfred/server/internal/service"
	"github.com/xiangdong1987/xalfred/server/internal/store"
)

// fakeVerifier 把凭据原文当 subject，"bad" 视为无效。
type fakeVerifier struct{}

func (fakeVerifier) Verify(_ context.Context, raw string) (auth.Claims, error) {
	if raw == "bad" {
		return auth.Claims{}, errors.New("invalid")
	}
	return auth.Claims{Subject: raw, Email: raw + "@example.com"}, nil
}

type env struct {
	t   *testing.T
	srv *httptest.Server
	svc *service.Service
}

func newEnv(t *testing.T) *env {
	svc := service.New(store.NewMemory(), nil, nil)
	iss := auth.NewIssuer([]byte("0123456789abcdef0123456789abcdef"), time.Hour)
	srv := httptest.NewServer(NewRouter(svc, iss, fakeVerifier{}, nil))
	t.Cleanup(srv.Close)
	return &env{t: t, srv: srv, svc: svc}
}

type resp struct {
	status int
	Code   int             `json:"code"`
	Data   json.RawMessage `json:"data"`
	Msg    string          `json:"message"`
}

func (e *env) do(method, path, token string, body any) resp {
	return e.doLang(method, path, token, "", body)
}

// doLang 同 do，lang 非空时带 Accept-Language。
func (e *env) doLang(method, path, token, lang string, body any) resp {
	var buf bytes.Buffer
	if body != nil {
		json.NewEncoder(&buf).Encode(body)
	}
	req, _ := http.NewRequest(method, e.srv.URL+path, &buf)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if lang != "" {
		req.Header.Set("Accept-Language", lang)
	}
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer r.Body.Close()
	var out resp
	json.NewDecoder(r.Body).Decode(&out)
	out.status = r.StatusCode
	return out
}

func (e *env) login(subject string) string {
	r := e.do("POST", "/api/v1/auth/apple", "", map[string]string{"identityToken": subject, "displayName": "Alice"})
	if r.status != 200 || r.Code != 0 {
		e.t.Fatalf("login failed: %+v", r)
	}
	var d struct{ Token string }
	json.Unmarshal(r.Data, &d)
	return d.Token
}

// connector 建连接器并直接用 service 发一条请求，返回 (连接器令牌, 请求 ID)。
func (e *env) seed(token string, kind inbox.Kind) (string, string) {
	r := e.do("POST", "/api/v1/connectors", token, map[string]string{"name": "Claude code"})
	var d struct{ Token string }
	json.Unmarshal(r.Data, &d)
	conn, err := e.svc.ResolveConnector(context.Background(), d.Token)
	if err != nil {
		e.t.Fatal(err)
	}
	in := inbox.CreateInput{Kind: kind, Title: "要发布吗"}
	if kind == inbox.KindChoose {
		in.Options = []string{"A", "B"}
	}
	req, err := e.svc.CreateRequest(context.Background(), conn, in)
	if err != nil {
		e.t.Fatal(err)
	}
	return d.Token, req.ID
}

func TestLoginCreatesUserOnce(t *testing.T) {
	e := newEnv(t)
	a := e.login("apple-sub")
	b := e.login("apple-sub")
	var ua, ub struct{ ID string }
	json.Unmarshal(e.do("GET", "/api/v1/me", a, nil).Data, &ua)
	json.Unmarshal(e.do("GET", "/api/v1/me", b, nil).Data, &ub)
	if ua.ID == "" || ua.ID != ub.ID {
		t.Fatalf("ua=%v ub=%v", ua, ub)
	}
	if r := e.do("POST", "/api/v1/auth/apple", "", map[string]string{"identityToken": "bad"}); r.status != 401 || r.Code != 40100 {
		t.Fatalf("bad token: %+v", r)
	}
	if r := e.do("POST", "/api/v1/auth/google", "", map[string]string{"idToken": "x"}); r.status != 503 {
		t.Fatalf("google not configured should be 503: %+v", r)
	}
}

func TestRequiresAuth(t *testing.T) {
	e := newEnv(t)
	if r := e.do("GET", "/api/v1/inbox", "", nil); r.status != 401 {
		t.Fatalf("status=%d", r.status)
	}
	if r := e.do("GET", "/api/v1/inbox", "garbage", nil); r.status != 401 {
		t.Fatalf("status=%d", r.status)
	}
}

func TestAnswerTwiceSecondGets409(t *testing.T) {
	e := newEnv(t)
	tok := e.login("u1")
	_, rid := e.seed(tok, inbox.KindChoose)
	r1 := e.do("POST", "/api/v1/inbox/"+rid+"/answer", tok, map[string]any{"index": 1})
	if r1.status != 200 {
		t.Fatalf("first: %+v", r1)
	}
	var got struct {
		Status string
		Answer struct {
			Index  int
			Option string
		}
	}
	json.Unmarshal(r1.Data, &got)
	if got.Status != "answered" || got.Answer.Option != "B" {
		t.Fatalf("got %+v", got)
	}
	if r2 := e.do("POST", "/api/v1/inbox/"+rid+"/answer", tok, map[string]any{"index": 0}); r2.status != 409 || r2.Code != 40900 {
		t.Fatalf("second: %+v", r2)
	}
	if r3 := e.do("POST", "/api/v1/inbox/"+rid+"/answer", tok, map[string]any{"index": 9}); r3.status != 409 {
		t.Fatalf("after answered any body is 409: %+v", r3)
	}
}

func TestAnswerValidationAndNotify(t *testing.T) {
	e := newEnv(t)
	tok := e.login("u1")
	_, rid := e.seed(tok, inbox.KindChoose)
	if r := e.do("POST", "/api/v1/inbox/"+rid+"/answer", tok, map[string]any{"index": 5}); r.status != 400 {
		t.Fatalf("bad index: %+v", r)
	}
	_, nid := e.seed(tok, inbox.KindNotify)
	if r := e.do("POST", "/api/v1/inbox/"+nid+"/answer", tok, map[string]any{}); r.status != 409 {
		t.Fatalf("notify answer: %+v", r)
	}
}

func TestAnswerOtherUsersRequest404(t *testing.T) {
	e := newEnv(t)
	alice := e.login("alice")
	bob := e.login("bob")
	_, rid := e.seed(alice, inbox.KindAsk)
	if r := e.do("POST", "/api/v1/inbox/"+rid+"/answer", bob, map[string]any{"text": "hi"}); r.status != 404 {
		t.Fatalf("status=%d", r.status)
	}
	if r := e.do("GET", "/api/v1/inbox/"+rid, bob, nil); r.status != 404 {
		t.Fatalf("bob GET alice's request: %d", r.status)
	}
	var mine struct{ ID, Status string }
	json.Unmarshal(e.do("GET", "/api/v1/inbox/"+rid, alice, nil).Data, &mine)
	if mine.ID != rid || mine.Status != "pending" {
		t.Fatalf("alice GET own request: %+v", mine)
	}
	var page struct{ Total int }
	json.Unmarshal(e.do("GET", "/api/v1/inbox", bob, nil).Data, &page)
	if page.Total != 0 {
		t.Fatalf("bob sees alice's inbox: %d", page.Total)
	}
}

func TestInboxListingAndSummaries(t *testing.T) {
	e := newEnv(t)
	tok := e.login("u1")
	e.seed(tok, inbox.KindAsk)
	e.seed(tok, inbox.KindNotify)
	var pending, all struct{ Total int }
	json.Unmarshal(e.do("GET", "/api/v1/inbox", tok, nil).Data, &pending)
	json.Unmarshal(e.do("GET", "/api/v1/inbox?status=all&page=1&pageSize=100", tok, nil).Data, &all)
	if pending.Total != 1 || all.Total != 2 {
		t.Fatalf("pending=%d all=%d", pending.Total, all.Total)
	}
	for _, q := range []string{"?page=0", "?pageSize=101", "?status=foo"} {
		if r := e.do("GET", "/api/v1/inbox"+q, tok, nil); r.status != 400 {
			t.Fatalf("%s: status=%d", q, r.status)
		}
	}
	var sums []struct{ PendingCount int }
	json.Unmarshal(e.do("GET", "/api/v1/inbox/connectors", tok, nil).Data, &sums)
	if len(sums) != 2 || sums[0].PendingCount+sums[1].PendingCount != 1 {
		t.Fatalf("sums=%+v", sums)
	}
}

func TestRevokeConnector(t *testing.T) {
	e := newEnv(t)
	tok := e.login("u1")
	connTok, _ := e.seed(tok, inbox.KindAsk)
	var list []struct{ ID string }
	json.Unmarshal(e.do("GET", "/api/v1/connectors", tok, nil).Data, &list)
	if r := e.do("DELETE", "/api/v1/connectors/"+list[0].ID, tok, nil); r.status != 200 {
		t.Fatalf("revoke: %+v", r)
	}
	if _, err := e.svc.ResolveConnector(context.Background(), connTok); !errors.Is(err, service.ErrUnauthorized) {
		t.Fatalf("revoked token still resolves: %v", err)
	}
	if r := e.do("DELETE", "/api/v1/connectors/"+list[0].ID, tok, nil); r.status != 404 {
		t.Fatalf("revoke twice: %d", r.status)
	}
}

func TestRotateConnectorToken(t *testing.T) {
	e := newEnv(t)
	tok := e.login("u1")
	oldTok, rid := e.seed(tok, inbox.KindAsk)
	var list []struct{ ID string }
	json.Unmarshal(e.do("GET", "/api/v1/connectors", tok, nil).Data, &list)
	r := e.do("POST", "/api/v1/connectors/"+list[0].ID+"/token", tok, nil)
	if r.status != 200 {
		t.Fatalf("rotate: %+v", r)
	}
	var d struct {
		Connector struct{ ID, Name string }
		Token     string
	}
	json.Unmarshal(r.Data, &d)
	if d.Connector.ID != list[0].ID || d.Connector.Name != "Claude code" || d.Token == "" || d.Token == oldTok {
		t.Fatalf("rotate data=%+v", d)
	}
	if _, err := e.svc.ResolveConnector(context.Background(), oldTok); !errors.Is(err, service.ErrUnauthorized) {
		t.Fatalf("old token still resolves: %v", err)
	}
	conn, err := e.svc.ResolveConnector(context.Background(), d.Token)
	if err != nil || conn.ID != list[0].ID {
		t.Fatalf("new token: conn=%+v err=%v", conn, err)
	}
	if _, err := e.svc.GetReply(context.Background(), conn, rid, 0); err != nil {
		t.Fatalf("new token must see old requests: %v", err)
	}
	other := e.login("u2")
	if r := e.do("POST", "/api/v1/connectors/"+list[0].ID+"/token", other, nil); r.status != 404 {
		t.Fatalf("other user rotate: %d", r.status)
	}
	e.do("DELETE", "/api/v1/connectors/"+list[0].ID, tok, nil)
	if r := e.do("POST", "/api/v1/connectors/"+list[0].ID+"/token", tok, nil); r.status != 404 {
		t.Fatalf("rotate revoked: %d", r.status)
	}
}

func TestDeleteMeRemovesEverything(t *testing.T) {
	e := newEnv(t)
	tok := e.login("u1")
	connTok, _ := e.seed(tok, inbox.KindAsk)
	if r := e.do("POST", "/api/v1/push-devices", tok, map[string]string{"token": "abc", "environment": "production"}); r.status != 200 {
		t.Fatalf("register: %+v", r)
	}
	if r := e.do("DELETE", "/api/v1/me", tok, nil); r.status != 200 {
		t.Fatalf("delete: %+v", r)
	}
	if r := e.do("GET", "/api/v1/me", tok, nil); r.status != 401 {
		t.Fatalf("old jwt must be rejected after delete: %d", r.status)
	}
	if _, err := e.svc.ResolveConnector(context.Background(), connTok); !errors.Is(err, service.ErrUnauthorized) {
		t.Fatal("connector token must die with the account")
	}
}

func TestRegisterDeviceValidation(t *testing.T) {
	e := newEnv(t)
	tok := e.login("u1")
	if r := e.do("POST", "/api/v1/push-devices", tok, map[string]string{"token": "abc", "environment": "dev"}); r.status != 400 {
		t.Fatalf("bad env: %+v", r)
	}
	if r := e.do("POST", "/api/v1/push-devices", tok, map[string]string{"token": "abc", "environment": "sandbox", "kind": "live"}); r.status != 400 {
		t.Fatalf("bad kind: %+v", r)
	}
	if r := e.do("POST", "/api/v1/push-devices", tok, map[string]string{"token": "abc", "environment": "sandbox", "kind": "widget"}); r.status != 200 {
		t.Fatalf("widget kind: %+v", r)
	}
}

func TestHealthReportsVersion(t *testing.T) {
	t.Setenv("RELEASE_VERSION", "0.3.1")
	t.Setenv("RELEASE_SHA", "abc123")
	e := newEnv(t)
	r := e.do("GET", "/health", "", nil)
	var d map[string]string
	json.Unmarshal(r.Data, &d)
	if r.status != 200 || d["status"] != "ok" || d["version"] != "0.3.1" || d["releaseSha"] != "abc123" {
		t.Fatalf("health=%d %v", r.status, d)
	}
	t.Setenv("RELEASE_VERSION", "")
	r = e.do("GET", "/health", "", nil)
	json.Unmarshal(r.Data, &d)
	if d["version"] != "dev" {
		t.Fatalf("local version=%q", d["version"])
	}
}

func TestCancelledRequestLooksExpiredToApp(t *testing.T) {
	e := newEnv(t)
	tok := e.login("u1")
	ctok, rid := e.seed(tok, inbox.KindAsk)
	conn, _ := e.svc.ResolveConnector(context.Background(), ctok)
	if _, err := e.svc.Cancel(context.Background(), conn, rid, nil); err != nil {
		t.Fatal(err)
	}
	if r := e.do("POST", "/api/v1/inbox/"+rid+"/answer", tok, map[string]any{"text": "hi"}); r.status != 409 {
		t.Fatalf("answer cancelled: %+v", r)
	}
	var pending struct {
		Items []struct{ ID string }
		Total int
	}
	json.Unmarshal(e.do("GET", "/api/v1/inbox?status=pending", tok, nil).Data, &pending)
	if pending.Total != 0 || len(pending.Items) != 0 {
		t.Fatalf("pending=%+v", pending)
	}
	var all struct {
		Items []struct{ ID, Status string }
	}
	json.Unmarshal(e.do("GET", "/api/v1/inbox?status=all", tok, nil).Data, &all)
	if len(all.Items) != 1 || all.Items[0].Status != "expired" {
		t.Fatalf("all=%+v", all)
	}
	var one struct{ Status string }
	json.Unmarshal(e.do("GET", "/api/v1/inbox/"+rid, tok, nil).Data, &one)
	if one.Status != "expired" {
		t.Fatalf("detail=%+v", one)
	}
	var sums []struct{ PendingCount int }
	json.Unmarshal(e.do("GET", "/api/v1/inbox/connectors", tok, nil).Data, &sums)
	if len(sums) == 0 {
		t.Fatal("no summaries")
	}
	for _, s := range sums {
		if s.PendingCount != 0 {
			t.Fatalf("summary=%+v", sums)
		}
	}
}

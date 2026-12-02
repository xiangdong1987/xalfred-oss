package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/xiangdong1987/xalfred/server/internal/service"
	"github.com/xiangdong1987/xalfred/server/internal/store"
)

type fixture struct {
	t      *testing.T
	srv    *httptest.Server
	svc    *service.Service
	userID string
}

func newFixture(t *testing.T) *fixture {
	svc := service.New(store.NewMemory(), nil, nil)
	svc.PollInterval = 20 * time.Millisecond
	u, _ := svc.Login(context.Background(), "apple", "sub", "", "A")
	srv := httptest.NewServer(NewHandler(svc, "https://alfred.example"))
	t.Cleanup(srv.Close)
	return &fixture{t: t, srv: srv, svc: svc, userID: u.ID}
}

func (f *fixture) connector() (string, string) {
	c, tok, err := f.svc.CreateConnector(context.Background(), f.userID, "Claude code")
	if err != nil {
		f.t.Fatal(err)
	}
	return tok, c.ID
}

func (f *fixture) rpc(token, method string, params any) (int, map[string]any) {
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	req, _ := http.NewRequest("POST", f.srv.URL, bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		f.t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

// call 调工具，返回 (解析后的 text JSON 或原文, isError)。
func (f *fixture) call(token, name string, args map[string]any) (map[string]any, string, bool) {
	_, out := f.rpc(token, "tools/call", map[string]any{"name": name, "arguments": args})
	res, ok := out["result"].(map[string]any)
	if !ok {
		f.t.Fatalf("no result: %v", out)
	}
	text := res["content"].([]any)[0].(map[string]any)["text"].(string)
	isErr, _ := res["isError"].(bool)
	var data map[string]any
	json.Unmarshal([]byte(text), &data)
	return data, text, isErr
}

func TestInitializeRecordsClientInfo(t *testing.T) {
	f := newFixture(t)
	tok, cid := f.connector()
	client := func() (string, string) {
		cs, err := f.svc.ListConnectors(context.Background(), f.userID)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range cs {
			if c.ID == cid {
				name, ver := "", ""
				if c.ClientName != nil {
					name = *c.ClientName
				}
				if c.ClientVersion != nil {
					ver = *c.ClientVersion
				}
				return name, ver
			}
		}
		t.Fatal("connector missing")
		return "", ""
	}
	// 没带 clientInfo（如直接 HTTP 调用的自建 Bot）：不记录，握手照常成功。
	if _, out := f.rpc(tok, "initialize", map[string]any{}); out["result"] == nil {
		t.Fatalf("initialize without clientInfo failed: %v", out)
	}
	if n, _ := client(); n != "" {
		t.Fatalf("recorded client without clientInfo: %q", n)
	}
	f.rpc(tok, "initialize", map[string]any{"clientInfo": map[string]any{"name": "  claude-code ", "version": "2.4.1"}})
	if n, v := client(); n != "claude-code" || v != "2.4.1" {
		t.Fatalf("client=%q %q", n, v)
	}
	long := strings.Repeat("x", 100)
	f.rpc(tok, "initialize", map[string]any{"clientInfo": map[string]any{"name": long}})
	if n, v := client(); n != long[:64] || v != "" {
		t.Fatalf("clipped client=%q %q", n, v)
	}
}

func TestInitializeAndListTools(t *testing.T) {
	f := newFixture(t)
	tok, _ := f.connector()
	_, out := f.rpc(tok, "initialize", map[string]any{"protocolVersion": "2025-03-26"})
	res := out["result"].(map[string]any)
	if res["protocolVersion"] != "2025-03-26" || res["serverInfo"].(map[string]any)["name"] != "xalfred" {
		t.Fatalf("initialize=%v", res)
	}
	_, out = f.rpc(tok, "tools/list", nil)
	tools := out["result"].(map[string]any)["tools"].([]any)
	names := []string{}
	for _, tl := range tools {
		names = append(names, tl.(map[string]any)["name"].(string))
	}
	if strings.Join(names, ",") != "notify,ask,choose,approve,get_reply,cancel" {
		t.Fatalf("tools=%v", names)
	}
	_, out = f.rpc(tok, "nope", nil)
	if out["error"].(map[string]any)["code"].(float64) != -32601 {
		t.Fatalf("unknown method: %v", out)
	}
}

func TestNotificationGets202(t *testing.T) {
	f := newFixture(t)
	tok, _ := f.connector()
	req, _ := http.NewRequest("POST", f.srv.URL, strings.NewReader(`{"jsonrpc":"2.0","method":"notifications/initialized"}`))
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, _ := http.DefaultClient.Do(req)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}

func TestCreateToolsAndValidation(t *testing.T) {
	f := newFixture(t)
	tok, _ := f.connector()
	data, _, isErr := f.call(tok, "choose", map[string]any{"title": "选一个", "options": []string{"A", "B"}})
	if isErr || data["status"] != "pending" || data["requestId"] == "" {
		t.Fatalf("choose=%v", data)
	}
	data, _, isErr = f.call(tok, "notify", map[string]any{"title": "完成"})
	if isErr || data["requestId"] == "" || data["status"] != nil {
		t.Fatalf("notify=%v", data)
	}
	_, text, isErr := f.call(tok, "choose", map[string]any{"title": "t", "options": []string{"only"}})
	if !isErr || !strings.HasPrefix(text, "错误: ") {
		t.Fatalf("invalid choose: %s", text)
	}
	_, text, isErr = f.call(tok, "approve", map[string]any{"title": "t"})
	if !isErr {
		t.Fatalf("approve without action: %s", text)
	}
	_, out := f.rpc(tok, "tools/call", map[string]any{"name": "rm_rf", "arguments": map[string]any{}})
	if out["error"] == nil {
		t.Fatal("unknown tool must be a JSON-RPC error")
	}
}

func TestRevokedConnectorRejected(t *testing.T) {
	f := newFixture(t)
	tok, cid := f.connector()
	if err := f.svc.RevokeConnector(context.Background(), f.userID, cid); err != nil {
		t.Fatal(err)
	}
	if status, _ := f.rpc(tok, "tools/list", nil); status != http.StatusUnauthorized {
		t.Fatalf("status=%d", status)
	}
	if status, _ := f.rpc("", "tools/list", nil); status != http.StatusUnauthorized {
		t.Fatalf("no token status=%d", status)
	}
}

func TestGetReplyOtherConnector(t *testing.T) {
	f := newFixture(t)
	tokA, _ := f.connector()
	tokB, _ := f.connector()
	data, _, _ := f.call(tokA, "ask", map[string]any{"title": "q"})
	_, text, isErr := f.call(tokB, "get_reply", map[string]any{"requestId": data["requestId"]})
	if !isErr || text != "错误: 请求不存在" {
		t.Fatalf("cross-connector get_reply: %s", text)
	}
}

func TestGetReplyWaitsForAnswer(t *testing.T) {
	f := newFixture(t)
	tok, _ := f.connector()
	data, _, _ := f.call(tok, "approve", map[string]any{"title": "删分支", "action": "git push origin --delete old"})
	rid := data["requestId"].(string)
	go func() {
		time.Sleep(80 * time.Millisecond)
		f.svc.Answer(context.Background(), f.userID, rid, map[string]any{"approved": false, "comment": "先别删"})
	}()
	reply, _, isErr := f.call(tok, "get_reply", map[string]any{"requestId": rid, "waitSeconds": 5})
	ans, _ := reply["answer"].(map[string]any)
	if isErr || reply["status"] != "answered" || ans["approved"] != false || ans["comment"] != "先别删" {
		t.Fatalf("reply=%v", reply)
	}
}

func TestCancelFlow(t *testing.T) {
	f := newFixture(t)
	tok, _ := f.connector()
	other, _ := f.connector()
	created, _, _ := f.call(tok, "approve", map[string]any{"title": "发版", "action": "git push"})
	rid := created["requestId"].(string)

	// 别的连接器撤：表现为不存在，且不影响原请求。
	if _, text, isErr := f.call(other, "cancel", map[string]any{"requestId": rid}); !isErr || !strings.Contains(text, "请求不存在") {
		t.Fatalf("other connector cancel: %s", text)
	}
	got, text, isErr := f.call(tok, "cancel", map[string]any{"requestId": rid, "reason": "已在网页处理"})
	if isErr || got["status"] != "cancelled" || got["requestId"] != rid {
		t.Fatalf("cancel: %s", text)
	}
	if reply, _, _ := f.call(tok, "get_reply", map[string]any{"requestId": rid}); reply["status"] != "cancelled" || reply["answer"] != nil {
		t.Fatalf("get_reply after cancel: %v", reply)
	}
	if again, text, isErr := f.call(tok, "cancel", map[string]any{"requestId": rid}); isErr || again["status"] != "cancelled" {
		t.Fatalf("cancel twice must succeed: %s", text)
	}
	if _, text, isErr := f.call(tok, "cancel", map[string]any{"requestId": rid, "reason": strings.Repeat("长", 201)}); !isErr || !strings.Contains(text, "reason") {
		t.Fatalf("long reason: %s", text)
	}
	if _, text, isErr := f.call(tok, "cancel", map[string]any{}); !isErr || !strings.Contains(text, "requestId") {
		t.Fatalf("missing requestId: %s", text)
	}
}

func TestCancelAnsweredIsToolError(t *testing.T) {
	f := newFixture(t)
	tok, _ := f.connector()
	created, _, _ := f.call(tok, "ask", map[string]any{"title": "怎么办"})
	rid := created["requestId"].(string)
	if _, err := f.svc.Answer(context.Background(), f.userID, rid, map[string]any{"text": "先别发"}); err != nil {
		t.Fatal(err)
	}
	status, out := f.rpc(tok, "tools/call", map[string]any{"name": "cancel", "arguments": map[string]any{"requestId": rid}})
	res := out["result"].(map[string]any)
	text := res["content"].([]any)[0].(map[string]any)["text"].(string)
	if status != http.StatusOK || res["isError"] != true || !strings.Contains(text, "answered") {
		t.Fatalf("status=%d out=%v", status, out)
	}
	reply, _, _ := f.call(tok, "get_reply", map[string]any{"requestId": rid})
	if reply["status"] != "answered" || reply["answer"].(map[string]any)["text"] != "先别发" {
		t.Fatalf("answer must be unchanged: %v", reply)
	}
	// notify 恒为 done，同样不可撤。
	n, _, _ := f.call(tok, "notify", map[string]any{"title": "完成"})
	if _, text, isErr := f.call(tok, "cancel", map[string]any{"requestId": n["requestId"]}); !isErr || !strings.Contains(text, "done") {
		t.Fatalf("cancel notify: %s", text)
	}
}

func TestGetReplyLongPollReturnsOnCancel(t *testing.T) {
	f := newFixture(t)
	tok, _ := f.connector()
	created, _, _ := f.call(tok, "choose", map[string]any{"title": "选", "options": []string{"A", "B"}})
	rid := created["requestId"].(string)
	go func() {
		time.Sleep(100 * time.Millisecond)
		f.call(tok, "cancel", map[string]any{"requestId": rid})
	}()
	start := time.Now()
	reply, _, isErr := f.call(tok, "get_reply", map[string]any{"requestId": rid, "waitSeconds": 10})
	if isErr || reply["status"] != "cancelled" || time.Since(start) > 3*time.Second {
		t.Fatalf("reply=%v elapsed=%v", reply, time.Since(start))
	}
}

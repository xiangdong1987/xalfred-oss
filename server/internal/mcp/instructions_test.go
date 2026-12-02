package mcp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestInitializeReturnsInstructions(t *testing.T) {
	f := newFixture(t)
	tok, _ := f.connector()
	_, out := f.rpc(tok, "initialize", map[string]any{})
	got, _ := out["result"].(map[string]any)["instructions"].(string)
	for _, want := range []string{"approve", "xalfred-wait <requestId>", "https://alfred.example/install/xalfred-wait", "expired"} {
		if !strings.Contains(got, want) {
			t.Fatalf("instructions missing %q:\n%s", want, got)
		}
	}
}

func TestWaitScriptHandlerFillsURL(t *testing.T) {
	rec := httptest.NewRecorder()
	WaitScriptHandler("https://alfred.example").ServeHTTP(rec, httptest.NewRequest("GET", "/install/xalfred-wait", nil))
	body := rec.Body.String()
	if !strings.HasPrefix(body, "#!/bin/sh") || !strings.Contains(body, `"${XALFRED_URL:-https://alfred.example/mcp}"`) || strings.Contains(body, mcpURLPlaceholder) {
		t.Fatalf("unexpected script:\n%s", body)
	}
	if strings.Contains(body, "xac_0") {
		t.Fatal("script must not embed tokens")
	}
}

// 用真实 sh + curl 跑脚本：查不到的令牌被跳过、等到回答后退出 0 并打印结果；查不到请求退出 1。
func TestWaitScriptEndToEnd(t *testing.T) {
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("curl not installed")
	}
	f := newFixture(t)
	tok, _ := f.connector()
	otherTok, _ := f.connector() // 另一个连接器：查不到这条请求，脚本应换下一个令牌
	data, _, _ := f.call(tok, "approve", map[string]any{"title": "push?", "action": "git push"})
	rid := data["requestId"].(string)

	script := filepath.Join(t.TempDir(), "xalfred-wait")
	rec := httptest.NewRecorder()
	WaitScriptHandler("https://unused.example").ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if err := os.WriteFile(script, rec.Body.Bytes(), 0o755); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	os.WriteFile(filepath.Join(home, ".claude.json"), []byte(`{"mcpServers":{"a":{"headers":{"Authorization":"Bearer `+otherTok+`"}},"xalfred":{"headers":{"Authorization":"Bearer `+tok+`"}}}}`), 0o600)

	run := func(id string) (string, int) {
		cmd := exec.Command("sh", script, id)
		cmd.Dir = t.TempDir()
		cmd.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH"), "XALFRED_URL=" + f.srv.URL}
		out, _ := cmd.Output()
		return string(out), cmd.ProcessState.ExitCode()
	}

	go func() {
		time.Sleep(300 * time.Millisecond)
		if _, err := f.svc.Answer(context.Background(), f.userID, rid, map[string]any{"approved": true}); err != nil {
			t.Error(err)
		}
	}()
	out, code := run(rid)
	if code != 0 || !strings.Contains(out, "answered") || !strings.Contains(out, "approved") {
		t.Fatalf("code=%d out=%s", code, out)
	}
	// macOS 的 /bin/sh 里 echo 会把 \n 转义成换行，输出必须原样保持合法 JSON。
	var rpc map[string]any
	if err := json.Unmarshal([]byte(out), &rpc); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, out)
	}

	if _, code := run("no-such-id"); code != 1 {
		t.Fatalf("unknown request should exit 1, got %d", code)
	}
}

func TestWaitScriptServedOverHTTP(t *testing.T) {
	srv := httptest.NewServer(WaitScriptHandler("https://alfred.example"))
	defer srv.Close()
	resp, err := http.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/x-shellscript") || len(b) == 0 {
		t.Fatalf("status=%d ct=%s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
}

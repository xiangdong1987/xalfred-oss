package push

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/xiangdong1987/xalfred/server/internal/store"
)

func strp(s string) *string { return &s }

func TestBuildPayload(t *testing.T) {
	choose := BuildPayload(store.Request{ID: "r1", ConnectorID: "c1", Kind: "choose", Title: "选一个", Body: strp("说明"), Options: []string{"A", "B"}}, "Claude code")
	aps := choose["aps"].(map[string]any)
	if aps["category"] != "XALFRED_CHOOSE" || aps["interruption-level"] != "time-sensitive" || aps["sound"] != "default" || aps["mutable-content"] != 1 {
		t.Fatalf("choose aps=%v", aps)
	}
	if aps["alert"].(map[string]string)["title"] != "Claude code · 选一个" || choose["inboxRequestId"] != "r1" || len(choose["options"].([]string)) != 2 {
		t.Fatalf("choose payload=%v", choose)
	}
	long := strings.Repeat("删", 150)
	approve := BuildPayload(store.Request{Kind: "approve", Title: "t", Action: &long}, "c")
	if approve["action"] != strings.Repeat("删", 100) || approve["aps"].(map[string]any)["alert"].(map[string]string)["body"] != strings.Repeat("删", 100) {
		t.Fatal("approve action/preview must be truncated to 100 runes")
	}
	notify := BuildPayload(store.Request{Kind: "notify", Title: "done"}, "c")["aps"].(map[string]any)
	if notify["interruption-level"] != "passive" || notify["sound"] != nil || notify["category"] != nil || notify["mutable-content"] != nil {
		t.Fatalf("notify must be passive & silent: %v", notify)
	}
}

func testKeyPEM(t *testing.T) string {
	k, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
}

type fakeDevices struct {
	mu      sync.Mutex
	devices []store.Device
	pruned  []string
}

func (f *fakeDevices) ListDevices(context.Context, string) ([]store.Device, error) {
	return f.devices, nil
}
func (f *fakeDevices) DeleteDevicesByToken(_ context.Context, tokens []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pruned = append(f.pruned, tokens...)
	return nil
}

func TestDeliverPrunesDeadTokensAndSetsTopic(t *testing.T) {
	var mu sync.Mutex
	seen := map[string]string{}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok := strings.TrimPrefix(r.URL.Path, "/3/device/")
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		seen[tok] = r.Header.Get("apns-topic") + "|" + r.Proto + "|" + string(body)
		mu.Unlock()
		switch tok {
		case "good":
			w.WriteHeader(200)
		case "bad":
			w.WriteHeader(400)
			w.Write([]byte(`{"reason":"BadDeviceToken"}`))
		case "gone":
			w.WriteHeader(410)
			w.Write([]byte(`{"reason":"Unregistered"}`))
		default:
			w.WriteHeader(500)
		}
	}))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()

	ds := &fakeDevices{devices: []store.Device{
		{Token: "good", Environment: "production"}, {Token: "bad", Environment: "sandbox"},
		{Token: "gone", Environment: "production"}, {Token: "flaky", Environment: "production"},
	}}
	a, err := NewAPNs(Config{KeyID: "K", TeamID: "T", KeyP8: testKeyPEM(t), BundleID: "com.xfuteam.alfred", ProductionHost: srv.URL, SandboxHost: srv.URL}, ds)
	if err != nil || a == nil {
		t.Fatalf("NewAPNs: %v", err)
	}
	a.Client = srv.Client()
	a.NotifyCreated(store.Request{ID: "r1", UserID: "u1", Kind: "ask", Title: "t"}, "c")
	a.Wait()

	if len(ds.pruned) != 2 || !contains(ds.pruned, "bad") || !contains(ds.pruned, "gone") {
		t.Fatalf("pruned=%v", ds.pruned)
	}
	parts := strings.SplitN(seen["good"], "|", 3)
	if parts[0] != "com.xfuteam.alfred" || parts[1] != "HTTP/2.0" {
		t.Fatalf("topic/proto=%v", parts[:2])
	}
	var payload map[string]any
	json.Unmarshal([]byte(parts[2]), &payload)
	if payload["inboxRequestId"] != "r1" {
		t.Fatalf("payload=%v", payload)
	}
}

func TestWidgetDevicesGetContentChangedPush(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		seen = append(seen, strings.TrimPrefix(r.URL.Path, "/3/device/")+"|"+r.Header.Get("apns-topic")+"|"+r.Header.Get("apns-push-type")+"|"+string(body))
		mu.Unlock()
		w.WriteHeader(200)
	}))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()

	ds := &fakeDevices{devices: []store.Device{
		{Token: "phone", Environment: "production", Kind: "alert"},
		{Token: "legacy", Environment: "production"},
		{Token: "watch", Environment: "production", Kind: "widget"},
	}}
	a, err := NewAPNs(Config{KeyID: "K", TeamID: "T", KeyP8: testKeyPEM(t), BundleID: "com.xfuteam.alfred", ProductionHost: srv.URL, SandboxHost: srv.URL}, ds)
	if err != nil || a == nil {
		t.Fatalf("NewAPNs: %v", err)
	}
	a.Client = srv.Client()
	take := func() map[string][]string {
		a.Wait()
		mu.Lock()
		defer mu.Unlock()
		out := map[string][]string{}
		for _, s := range seen {
			parts := strings.SplitN(s, "|", 4)
			out[parts[0]] = parts[1:]
		}
		seen = nil
		return out
	}

	a.NotifyCreated(store.Request{ID: "r1", UserID: "u1", Kind: "approve", Title: "t"}, "c")
	got := take()
	if len(got) != 3 {
		t.Fatalf("approve should reach all 3 devices: %v", got)
	}
	for _, tok := range []string{"phone", "legacy"} {
		if got[tok][0] != "com.xfuteam.alfred" || got[tok][1] != "alert" {
			t.Fatalf("%s headers=%v", tok, got[tok])
		}
	}
	w := got["watch"]
	if w[0] != "com.xfuteam.alfred.watchkitapp.push-type.widgets" || w[1] != "widgets" {
		t.Fatalf("widget headers=%v", w)
	}
	var payload map[string]map[string]any
	json.Unmarshal([]byte(w[2]), &payload)
	if payload["aps"]["content-changed"] != true || len(payload["aps"]) != 1 {
		t.Fatalf("widget payload=%s", w[2])
	}

	a.NotifyCreated(store.Request{ID: "r2", UserID: "u1", Kind: "notify", Title: "t"}, "c")
	if got := take(); len(got) != 3 || got["watch"] == nil {
		t.Fatalf("notify must refresh widgets to ensure sync: %v", got)
	}

	a.NotifyChanged("u1")
	if got := take(); len(got) != 1 || got["watch"] == nil {
		t.Fatalf("NotifyChanged must hit widgets only: %v", got)
	}
}

func TestNewAPNsDisabledWhenUnconfigured(t *testing.T) {
	a, err := NewAPNs(Config{KeyID: "K"}, &fakeDevices{})
	if a != nil || err != nil {
		t.Fatalf("a=%v err=%v", a, err)
	}
	if _, err := NewAPNs(Config{KeyID: "K", TeamID: "T", KeyP8: "not pem"}, &fakeDevices{}); err == nil {
		t.Fatal("bad key must error")
	}
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

func TestNotifyCreatedSkipsOtherApps(t *testing.T) {
	var mu sync.Mutex
	seen := map[string]bool{}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen[strings.TrimPrefix(r.URL.Path, "/3/device/")] = true
		mu.Unlock()
		w.WriteHeader(200)
	}))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()

	ds := &fakeDevices{devices: []store.Device{
		{Token: "legacy", Environment: "production"},
		{Token: "alfred", Environment: "production", App: "alfred"},
		{Token: "other", Environment: "production", App: "other"},
	}}
	a, err := NewAPNs(Config{KeyID: "K", TeamID: "T", KeyP8: testKeyPEM(t), BundleID: "com.xfuteam.alfred", ProductionHost: srv.URL, SandboxHost: srv.URL}, ds)
	if err != nil || a == nil {
		t.Fatalf("NewAPNs: %v", err)
	}
	a.Client = srv.Client()
	a.NotifyCreated(store.Request{ID: "r1", UserID: "u1", Kind: "ask", Title: "t"}, "c")
	a.Wait()
	mu.Lock()
	defer mu.Unlock()
	if len(seen) != 2 || !seen["legacy"] || !seen["alfred"] || seen["other"] {
		t.Fatalf("seen=%v", seen)
	}
}

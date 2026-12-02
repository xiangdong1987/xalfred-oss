package webhook

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/xiangdong1987/xalfred/server/internal/store"
)

func req(url string) store.Request {
	now := time.Now().UTC()
	return store.Request{ID: "r1", Kind: "approve", Status: "answered", Answer: json.RawMessage(`{"approved":true}`), AnsweredAt: &now, CallbackURL: &url}
}

// testSender 用 httptest 自带的 client（允许连 127.0.0.1），重试间隔缩短。
func testSender(srv *httptest.Server) *Sender {
	return &Sender{Client: srv.Client(), Backoff: []time.Duration{10 * time.Millisecond, 10 * time.Millisecond}}
}

func TestDeliverPostsPayloadAndRetries5xx(t *testing.T) {
	var calls atomic.Int32
	got := make(chan Payload, 1)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		if r.Header.Get("X-XAlfred-Request-Id") != "r1" {
			t.Errorf("missing request id header")
		}
		b, _ := io.ReadAll(r.Body)
		var p Payload
		json.Unmarshal(b, &p)
		got <- p
	}))
	defer srv.Close()
	testSender(srv).Deliver(req(srv.URL + "/hook"))
	select {
	case p := <-got:
		if p.RequestID != "r1" || p.Status != "answered" || string(p.Answer) != `{"approved":true}` || p.AnsweredAt == nil {
			t.Fatalf("payload=%+v", p)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("callback not delivered")
	}
	if calls.Load() != 2 {
		t.Fatalf("calls=%d, want 2 (one 502 then success)", calls.Load())
	}
}

func TestDeliverDoesNotRetry4xx(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	testSender(srv).Deliver(req(srv.URL))
	time.Sleep(200 * time.Millisecond)
	if calls.Load() != 1 {
		t.Fatalf("calls=%d, want 1", calls.Load())
	}
}

// 生产用的 Sender 拒绝连内网 / 回环地址。
func TestNewBlocksLoopback(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls.Add(1) }))
	defer srv.Close()
	s := New()
	if err := s.post(srv.URL, "r1", []byte("{}")); err == nil {
		t.Fatal("loopback callback must be refused")
	}
	if calls.Load() != 0 {
		t.Fatal("request reached loopback server")
	}
}

func TestPublicIP(t *testing.T) {
	for ip, want := range map[string]bool{"8.8.8.8": true, "127.0.0.1": false, "10.1.2.3": false, "192.168.1.1": false, "169.254.169.254": false, "::1": false, "fd00::1": false, "2606:4700::1111": true} {
		if got := publicIP(parse(t, ip)); got != want {
			t.Errorf("%s: got %v want %v", ip, got, want)
		}
	}
}

func parse(t *testing.T, s string) net.IP {
	ip := net.ParseIP(s)
	if ip == nil {
		t.Fatalf("bad ip %s", s)
	}
	return ip
}

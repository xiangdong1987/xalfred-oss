package store

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"github.com/xiangdong1987/xalfred/server/internal/id"
)

// 同一套契约同时跑内存实现和 MySQL 实现（XALFRED_TEST_DSN 未设置时跳过 MySQL）。
func implementations(t *testing.T) map[string]Store {
	out := map[string]Store{"memory": NewMemory()}
	dsn := os.Getenv("XALFRED_TEST_DSN")
	if dsn == "" {
		return out
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	if err := Migrate(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	out["mysql"] = NewMySQL(db)
	return out
}

var t0 = time.Date(2026, 11, 8, 10, 0, 0, 0, time.UTC)

func newUser(t *testing.T, s Store) User {
	u, err := s.UpsertIdentityUser(context.Background(), "apple", "sub-"+id.New(), "a@b.c", "Alice", t0)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func newConnector(t *testing.T, s Store, userID string, created time.Time) Connector {
	c := Connector{ID: id.New(), UserID: userID, Name: "Claude code", TokenHash: id.New() + id.New()[:12], CreatedAt: created}
	if err := s.CreateConnector(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	return c
}

func newRequest(t *testing.T, s Store, userID, connID, kind, status string, created, expires time.Time) Request {
	r := Request{ID: id.New(), UserID: userID, ConnectorID: connID, Kind: kind, Title: "t-" + kind, Status: status, CreatedAt: created, ExpiresAt: expires}
	if kind == "choose" {
		r.Options = []string{"A", "B"}
	}
	if err := s.CreateRequest(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestStoreContract(t *testing.T) {
	for name, s := range implementations(t) {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			t.Run("identity upsert is idempotent", func(t *testing.T) {
				sub := "sub-" + id.New()
				a, _ := s.UpsertIdentityUser(ctx, "google", sub, "", "Bob", t0)
				b, _ := s.UpsertIdentityUser(ctx, "google", sub, "", "Bob", t0.Add(time.Hour))
				if a.ID != b.ID || !b.LastLoginAt.Equal(t0.Add(time.Hour)) {
					t.Fatalf("a=%+v b=%+v", a, b)
				}
				c, _ := s.UpsertIdentityUser(ctx, "apple", sub, "", "Bob", t0)
				if c.ID == a.ID {
					t.Fatal("different provider must be a different user")
				}
			})
			t.Run("answer succeeds once and respects expiry", func(t *testing.T) {
				u := newUser(t, s)
				c := newConnector(t, s, u.ID, t0)
				r := newRequest(t, s, u.ID, c.ID, "ask", "pending", t0, t0.Add(time.Hour))
				ok1, _ := s.AnswerRequest(ctx, r.ID, u.ID, []byte(`{"text":"a"}`), t0.Add(time.Minute))
				ok2, _ := s.AnswerRequest(ctx, r.ID, u.ID, []byte(`{"text":"b"}`), t0.Add(time.Minute))
				if !ok1 || ok2 {
					t.Fatalf("ok1=%v ok2=%v", ok1, ok2)
				}
				got, _ := s.GetRequestForUser(ctx, r.ID, u.ID)
				if got.Status != "answered" || string(got.Answer) != `{"text":"a"}` {
					t.Fatalf("got %+v", got)
				}
				old := newRequest(t, s, u.ID, c.ID, "ask", "pending", t0, t0.Add(time.Minute))
				if ok, _ := s.AnswerRequest(ctx, old.ID, u.ID, []byte(`{}`), t0.Add(2*time.Minute)); ok {
					t.Fatal("expired request must not be answerable")
				}
				other := newUser(t, s)
				r2 := newRequest(t, s, u.ID, c.ID, "ask", "pending", t0, t0.Add(time.Hour))
				if ok, _ := s.AnswerRequest(ctx, r2.ID, other.ID, []byte(`{}`), t0); ok {
					t.Fatal("other user must not answer")
				}
				if _, err := s.GetRequestForUser(ctx, r2.ID, other.ID); err != ErrNotFound {
					t.Fatalf("want ErrNotFound, got %v", err)
				}
			})
			t.Run("cancel only by owner connector while pending", func(t *testing.T) {
				u := newUser(t, s)
				c := newConnector(t, s, u.ID, t0)
				other := newConnector(t, s, u.ID, t0)
				r := newRequest(t, s, u.ID, c.ID, "approve", "pending", t0, t0.Add(time.Hour))
				reason := "handled elsewhere"
				if ok, _ := s.CancelRequest(ctx, r.ID, other.ID, nil, t0); ok {
					t.Fatal("other connector must not cancel")
				}
				ok1, err := s.CancelRequest(ctx, r.ID, c.ID, &reason, t0.Add(time.Minute))
				ok2, _ := s.CancelRequest(ctx, r.ID, c.ID, nil, t0.Add(time.Minute))
				if err != nil || !ok1 || ok2 {
					t.Fatalf("ok1=%v ok2=%v err=%v", ok1, ok2, err)
				}
				if got, _ := s.GetRequestForConnector(ctx, r.ID, c.ID); got.Status != "cancelled" {
					t.Fatalf("got %+v", got)
				}
				if ok, _ := s.AnswerRequest(ctx, r.ID, u.ID, []byte(`{"approved":true}`), t0.Add(time.Minute)); ok {
					t.Fatal("cancelled must not be answerable")
				}
				old := newRequest(t, s, u.ID, c.ID, "ask", "pending", t0, t0.Add(time.Minute))
				if ok, _ := s.CancelRequest(ctx, old.ID, c.ID, nil, t0.Add(2*time.Minute)); ok {
					t.Fatal("expired request must not be cancellable")
				}
			})
			t.Run("summaries and listing", func(t *testing.T) {
				u := newUser(t, s)
				c1 := newConnector(t, s, u.ID, t0)
				c2 := newConnector(t, s, u.ID, t0.Add(time.Second))
				revokedEmpty := newConnector(t, s, u.ID, t0)
				s.RevokeConnector(ctx, u.ID, revokedEmpty.ID, t0)
				newRequest(t, s, u.ID, c1.ID, "ask", "pending", t0.Add(time.Minute), t0.Add(time.Hour))
				newRequest(t, s, u.ID, c1.ID, "ask", "pending", t0.Add(2*time.Minute), t0.Add(3*time.Minute)) // 稍后过期
				newRequest(t, s, u.ID, c1.ID, "choose", "pending", t0.Add(3*time.Minute), t0.Add(time.Hour))
				now := t0.Add(5 * time.Minute)
				sums, err := s.ConnectorSummaries(ctx, u.ID, now)
				if err != nil {
					t.Fatal(err)
				}
				if len(sums) != 2 || sums[0].ConnectorID != c1.ID || sums[0].PendingCount != 2 || sums[0].LastRequest.Kind != "choose" || sums[1].ConnectorID != c2.ID {
					t.Fatalf("sums=%+v", sums)
				}
				items, total, _ := s.ListRequests(ctx, u.ID, ListFilter{Status: "pending", Page: 1, PageSize: 1, Now: now})
				if total != 2 || len(items) != 1 || items[0].Kind != "choose" || len(items[0].Options) != 2 {
					t.Fatalf("total=%d items=%+v", total, items)
				}
				all, total, _ := s.ListRequests(ctx, u.ID, ListFilter{Status: "all", ConnectorID: c1.ID, Page: 1, PageSize: 20, Now: now})
				if total != 3 || len(all) != 3 {
					t.Fatalf("all total=%d", total)
				}
				if n, _ := s.CountConnectorRequestsSince(ctx, c1.ID, t0.Add(2*time.Minute)); n != 2 {
					t.Fatalf("count since=%d", n)
				}
			})
			t.Run("rotate connector token", func(t *testing.T) {
				u := newUser(t, s)
				other := newUser(t, s)
				c := newConnector(t, s, u.ID, t0)
				newRequest(t, s, u.ID, c.ID, "notify", "done", t0, t0.Add(time.Hour))
				newHash := id.New() + id.New()[:12]
				if ok, _ := s.RotateConnectorToken(ctx, other.ID, c.ID, newHash); ok {
					t.Fatal("other user must not rotate")
				}
				ok, err := s.RotateConnectorToken(ctx, u.ID, c.ID, newHash)
				if err != nil || !ok {
					t.Fatalf("rotate ok=%v err=%v", ok, err)
				}
				if _, err := s.ConnectorByTokenHash(ctx, c.TokenHash); err != ErrNotFound {
					t.Fatalf("old hash must be gone, got %v", err)
				}
				got, err := s.ConnectorByTokenHash(ctx, newHash)
				if err != nil || got.ID != c.ID || got.Name != c.Name {
					t.Fatalf("new hash got=%+v err=%v", got, err)
				}
				if n, _ := s.CountConnectorRequestsSince(ctx, c.ID, t0.Add(-time.Hour)); n != 1 {
					t.Fatalf("history must survive rotation, count=%d", n)
				}
				s.RevokeConnector(ctx, u.ID, c.ID, t0)
				if ok, _ := s.RotateConnectorToken(ctx, u.ID, c.ID, id.New()+id.New()[:12]); ok {
					t.Fatal("revoked connector must not rotate")
				}
			})
			t.Run("connector client", func(t *testing.T) {
				u := newUser(t, s)
				c := newConnector(t, s, u.ID, t0)
				newRequest(t, s, u.ID, c.ID, "notify", "done", t0, t0.Add(time.Hour))
				got, _ := s.ConnectorByTokenHash(ctx, c.TokenHash)
				if got.ClientName != nil || got.ClientVersion != nil {
					t.Fatalf("fresh connector has client: %+v", got)
				}
				if err := s.SetConnectorClient(ctx, c.ID, "claude-code", "2.4.1"); err != nil {
					t.Fatal(err)
				}
				got, _ = s.ConnectorByTokenHash(ctx, c.TokenHash)
				if got.ClientName == nil || *got.ClientName != "claude-code" || got.ClientVersion == nil || *got.ClientVersion != "2.4.1" {
					t.Fatalf("client=%+v", got)
				}
				sums, _ := s.ConnectorSummaries(ctx, u.ID, t0)
				if len(sums) != 1 || sums[0].ClientName == nil || *sums[0].ClientName != "claude-code" {
					t.Fatalf("summaries=%+v", sums)
				}
				if err := s.SetConnectorClient(ctx, c.ID, "cursor", ""); err != nil {
					t.Fatal(err)
				}
				got, _ = s.ConnectorByTokenHash(ctx, c.TokenHash)
				if *got.ClientName != "cursor" || got.ClientVersion != nil {
					t.Fatalf("client after switch=%+v", got)
				}
			})
			t.Run("callback url round trip", func(t *testing.T) {
				u := newUser(t, s)
				c := newConnector(t, s, u.ID, t0)
				url := "https://bot.example/hook"
				r := Request{ID: id.New(), UserID: u.ID, ConnectorID: c.ID, Kind: "ask", Title: "t", Status: "pending", CreatedAt: t0, ExpiresAt: t0.Add(time.Hour), CallbackURL: &url}
				if err := s.CreateRequest(ctx, r); err != nil {
					t.Fatal(err)
				}
				got, err := s.GetRequestForConnector(ctx, r.ID, c.ID)
				if err != nil || got.CallbackURL == nil || *got.CallbackURL != url {
					t.Fatalf("got=%+v err=%v", got.CallbackURL, err)
				}
				plain := newRequest(t, s, u.ID, c.ID, "ask", "pending", t0, t0.Add(time.Hour))
				if got, _ := s.GetRequestForConnector(ctx, plain.ID, c.ID); got.CallbackURL != nil {
					t.Fatalf("plain request callback=%v", *got.CallbackURL)
				}
			})
			t.Run("delete cascade", func(t *testing.T) {
				u := newUser(t, s)
				c := newConnector(t, s, u.ID, t0)
				newRequest(t, s, u.ID, c.ID, "notify", "done", t0, t0.Add(time.Hour))
				s.UpsertDevice(ctx, Device{ID: id.New(), UserID: u.ID, Token: "tok-" + id.New(), Environment: "production", CreatedAt: t0, LastSeenAt: t0})
				if err := s.DeleteUserCascade(ctx, u.ID); err != nil {
					t.Fatal(err)
				}
				if _, err := s.GetUser(ctx, u.ID); err != ErrNotFound {
					t.Fatalf("user still there: %v", err)
				}
				if _, err := s.ConnectorByTokenHash(ctx, c.TokenHash); err != ErrNotFound {
					t.Fatal("connector still there")
				}
				if d, _ := s.ListDevices(ctx, u.ID); len(d) != 0 {
					t.Fatal("devices still there")
				}
			})
			t.Run("devices upsert and prune", func(t *testing.T) {
				u := newUser(t, s)
				tok := "tok-" + id.New()
				s.UpsertDevice(ctx, Device{ID: id.New(), UserID: u.ID, Token: tok, Environment: "sandbox", CreatedAt: t0, LastSeenAt: t0})
				s.UpsertDevice(ctx, Device{ID: id.New(), UserID: u.ID, Token: tok, Environment: "production", CreatedAt: t0, LastSeenAt: t0.Add(time.Hour)})
				d, _ := s.ListDevices(ctx, u.ID)
				if len(d) != 1 || d[0].Environment != "production" || d[0].Kind != "alert" {
					t.Fatalf("devices=%+v", d)
				}
				wt := "wtok-" + id.New()
				s.UpsertDevice(ctx, Device{ID: id.New(), UserID: u.ID, Token: wt, Environment: "production", Kind: "widget", CreatedAt: t0, LastSeenAt: t0})
				d, _ = s.ListDevices(ctx, u.ID)
				for _, x := range d {
					if x.Token == wt && x.Kind != "widget" {
						t.Fatalf("widget kind lost: %+v", x)
					}
				}
				s.DeleteDevicesByToken(ctx, []string{wt})
				s.DeleteDevicesByToken(ctx, []string{tok})
				if d, _ := s.ListDevices(ctx, u.ID); len(d) != 0 {
					t.Fatal("not pruned")
				}
			})
		})
	}
}

package store

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/xiangdong1987/xalfred/server/internal/id"
)

func TestSubscriptionContract(t *testing.T) {
	for name, s := range implementations(t) {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()

			t.Run("mutate creates free row then upgrades to pro", func(t *testing.T) {
				u := newUser(t, s)
				otid := "otid-" + id.New()
				exp := t0.Add(30 * 24 * time.Hour)
				pid, env, renew := "com.xfuteam.alfred.pro.monthly", "Sandbox", true
				sub, err := s.MutateSubscription(ctx, u.ID, t0, func(sub *Subscription) error {
					if sub.Plan != PlanFree {
						t.Fatalf("new row should be free: %+v", sub)
					}
					sub.Plan, sub.Status = PlanPro, SubStatusActive
					sub.OriginalTransactionID, sub.ProductID, sub.Environment, sub.AutoRenewing = &otid, &pid, &env, &renew
					sub.ExpiresAt = &exp
					sub.UpdatedAt = t0
					return nil
				})
				if err != nil || sub.Plan != PlanPro {
					t.Fatalf("%+v %v", sub, err)
				}
				got, err := s.FindSubscriptionByOriginalTransactionID(ctx, otid)
				if err != nil || got.UserID != u.ID || got.ExpiresAt == nil || !got.ExpiresAt.Equal(exp) || got.AutoRenewing == nil || !*got.AutoRenewing || *got.Environment != "Sandbox" {
					t.Fatalf("find: %+v %v", got, err)
				}
				ent, _ := s.GetEntitlement(ctx, u.ID, t0.Add(time.Hour))
				if ent.Plan != PlanPro || ent.MaxConnectors != 0 || ent.MaxDecisionsMonth != 0 {
					t.Fatalf("entitlement %+v", ent)
				}
				ent, _ = s.GetEntitlement(ctx, u.ID, exp.Add(time.Second))
				if ent.Plan != PlanFree {
					t.Fatalf("expired pro must count as free: %+v", ent)
				}
			})

			t.Run("mutate error leaves row untouched", func(t *testing.T) {
				u := newUser(t, s)
				boom := errors.New("boom")
				if _, err := s.MutateSubscription(ctx, u.ID, t0, func(sub *Subscription) error {
					sub.Plan = PlanPro
					return boom
				}); !errors.Is(err, boom) {
					t.Fatal(err)
				}
				if ent, _ := s.GetEntitlement(ctx, u.ID, t0); ent.Plan != PlanFree {
					t.Fatalf("%+v", ent)
				}
			})

			t.Run("mutate serializes concurrent updates", func(t *testing.T) {
				u := newUser(t, s)
				var wg sync.WaitGroup
				for i := 1; i <= 8; i++ {
					wg.Add(1)
					go func(i int) {
						defer wg.Done()
						_, err := s.MutateSubscription(ctx, u.ID, t0, func(sub *Subscription) error {
							exp := t0.Add(time.Duration(i) * time.Hour)
							if sub.ExpiresAt == nil || exp.After(*sub.ExpiresAt) {
								sub.ExpiresAt = &exp
							}
							sub.UpdatedAt = t0
							return nil
						})
						if err != nil {
							t.Error(err)
						}
					}(i)
				}
				wg.Wait()
				sub, _ := s.GetOrCreateSubscription(ctx, u.ID, t0)
				if sub.ExpiresAt == nil || !sub.ExpiresAt.Equal(t0.Add(8*time.Hour)) {
					t.Fatalf("lost update: %+v", sub.ExpiresAt)
				}
			})

			t.Run("decision counter feeds entitlement", func(t *testing.T) {
				// year_month 是 MySQL 保留字，曾导致 MySQL 上 GetEntitlement 直接报错。
				u := newUser(t, s)
				ym := t0.Year()*100 + int(t0.Month())
				for i := 0; i < 3; i++ {
					if err := s.IncrementDecisionCount(ctx, u.ID, ym, t0); err != nil {
						t.Fatal(err)
					}
				}
				ent, err := s.GetEntitlement(ctx, u.ID, t0)
				if err != nil || ent.DecisionsUsed != 3 || ent.Plan != PlanFree || ent.MaxDecisionsMonth != 50 {
					t.Fatalf("%+v %v", ent, err)
				}
			})

			t.Run("find by unknown original transaction", func(t *testing.T) {
				if _, err := s.FindSubscriptionByOriginalTransactionID(ctx, "nope-"+id.New()); !errors.Is(err, ErrNotFound) {
					t.Fatal(err)
				}
			})

			t.Run("record transaction is idempotent by transaction id", func(t *testing.T) {
				u := newUser(t, s)
				txid := "tx-" + id.New()
				exp := t0.Add(time.Hour)
				nt := "SUBSCRIBED"
				tx := AppStoreTransaction{ID: id.New(), UserID: u.ID, OriginalTransactionID: "o-" + txid, TransactionID: txid,
					ProductID: "com.xfuteam.alfred.pro.monthly", PurchaseDate: t0, ExpiresDate: &exp, Environment: "Sandbox", NotificationType: &nt, ReceivedAt: t0}
				if err := s.RecordAppStoreTransaction(ctx, tx); err != nil {
					t.Fatal(err)
				}
				tx.ID = id.New() // 同一笔交易再次到达（通知重投 / App 重复上报）
				if err := s.RecordAppStoreTransaction(ctx, tx); err != nil {
					t.Fatalf("duplicate transaction must not fail: %v", err)
				}
			})
		})
	}
}

package service

import (
	"context"
	"errors"
	"log"
	"strings"

	"github.com/xiangdong1987/xalfred/server/internal/appstore"
	"github.com/xiangdong1987/xalfred/server/internal/id"
	"github.com/xiangdong1987/xalfred/server/internal/store"
)

// ProProductIDs 是 App Store Connect 里 Pro 订阅的产品 ID。
var ProProductIDs = map[string]bool{
	"com.xfuteam.alfred.pro.monthly": true,
	"com.xfuteam.alfred.pro.yearly":  true,
}

var (
	ErrAppStoreNotConfigured = errors.New("App Store 校验未配置")
	ErrPurchaseOwnedByOther  = errors.New("这笔订阅已绑定到另一个 XAlfred 账号，请用购买时的账号登录")
	// ErrInvalidAppStoreData 表示签名不可信或不属于本 App（HTTP 400）。
	ErrInvalidAppStoreData = errors.New("App Store 签名数据无效")
)

// AppStoreVerifier 由 *appstore.Verifier 实现；测试里可替换证书根。
type AppStoreVerifier interface {
	VerifyTransaction(jws string) (appstore.TransactionInfo, error)
	VerifyNotification(signedPayload string) (appstore.Notification, error)
}

// AppAccountToken 由用户 ID 无损派生的 UUID；App 购买时作为 appAccountToken 传给 StoreKit，
// 之后 Apple 的交易与通知都会带回它，服务端据此找到用户。
func AppAccountToken(userID string) string {
	u, _ := id.ToUUID(userID)
	return u
}

// VerifyAppStoreTransaction 处理 App 上报的 Transaction.jwsRepresentation（购买、恢复、启动同步）。
func (s *Service) VerifyAppStoreTransaction(ctx context.Context, userID, signedTransaction string) (store.Entitlement, error) {
	if s.AppStore == nil {
		return store.Entitlement{}, ErrAppStoreNotConfigured
	}
	if strings.TrimSpace(signedTransaction) == "" {
		return store.Entitlement{}, ValidationError{"缺少 signedTransaction"}
	}
	tx, err := s.AppStore.VerifyTransaction(signedTransaction)
	if err != nil {
		log.Printf("[appstore] verify transaction for user %s: %v", userID, err)
		return store.Entitlement{}, ErrInvalidAppStoreData
	}
	if !ProProductIDs[tx.ProductID] {
		return store.Entitlement{}, ValidationError{"未知的订阅产品：" + tx.ProductID}
	}
	// 首个上报的账号认领：旧版本 App 买的没有 appAccountToken，或购买账号已删除
	//（删号后用同一 Apple ID 重新登录得到新账号，续期交易仍带旧 token；订阅属于这个 Apple ID）。
	claimable := tx.AppAccountToken == ""
	if !claimable {
		owner, ok := id.FromUUID(tx.AppAccountToken)
		if !ok {
			return store.Entitlement{}, ErrPurchaseOwnedByOther
		}
		if owner != userID {
			if _, err := s.st.GetUser(ctx, owner); err == nil {
				return store.Entitlement{}, ErrPurchaseOwnedByOther
			} else if !errors.Is(err, store.ErrNotFound) {
				return store.Entitlement{}, err
			}
			claimable = true
		}
	}
	if claimable {
		// 已被别的账号认领过就不允许再领；之后的通知按原始交易 ID 反查到认领的账号。
		existing, err := s.st.FindSubscriptionByOriginalTransactionID(ctx, tx.OriginalTransactionID)
		if err == nil && existing.UserID != userID {
			return store.Entitlement{}, ErrPurchaseOwnedByOther
		} else if err != nil && !errors.Is(err, store.ErrNotFound) {
			return store.Entitlement{}, err
		}
	}
	if err := s.applyAppStoreTransaction(ctx, userID, tx, nil, "", ""); err != nil {
		return store.Entitlement{}, err
	}
	return s.st.GetEntitlement(ctx, userID, s.now())
}

// HandleAppStoreNotification 处理 App Store Server Notifications V2 的 signedPayload。
// 无法归属到用户的通知（如账号已删除）记日志后视为成功，免得 Apple 一直重投。
func (s *Service) HandleAppStoreNotification(ctx context.Context, signedPayload string) error {
	if s.AppStore == nil {
		return ErrAppStoreNotConfigured
	}
	n, err := s.AppStore.VerifyNotification(signedPayload)
	if err != nil {
		log.Printf("[appstore] reject notification: %v", err)
		return ErrInvalidAppStoreData
	}
	if n.Transaction == nil {
		log.Printf("[appstore] notification %s/%s %s has no transaction, ignored", n.NotificationType, n.Subtype, n.NotificationUUID)
		return nil
	}
	tx := *n.Transaction
	if !ProProductIDs[tx.ProductID] {
		log.Printf("[appstore] notification %s for unknown product %s, ignored", n.NotificationType, tx.ProductID)
		return nil
	}
	userID, err := s.resolveAppStoreUser(ctx, tx)
	if err != nil {
		return err
	}
	if userID == "" {
		log.Printf("[appstore] notification %s %s: no user for originalTransactionId %s, ignored", n.NotificationType, n.NotificationUUID, tx.OriginalTransactionID)
		return nil
	}
	return s.applyAppStoreTransaction(ctx, userID, tx, n.Renewal, n.NotificationType, n.Subtype)
}

// resolveAppStoreUser 先认 appAccountToken，再按原始交易 ID 反查；都找不到返回空串。
func (s *Service) resolveAppStoreUser(ctx context.Context, tx appstore.TransactionInfo) (string, error) {
	if uid, ok := id.FromUUID(tx.AppAccountToken); ok {
		if _, err := s.st.GetUser(ctx, uid); err == nil {
			return uid, nil
		} else if !errors.Is(err, store.ErrNotFound) {
			return "", err
		}
	}
	sub, err := s.st.FindSubscriptionByOriginalTransactionID(ctx, tx.OriginalTransactionID)
	if errors.Is(err, store.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return sub.UserID, nil
}

// applyAppStoreTransaction 记录交易并更新订阅。规则：
//   - 以交易的 expiresDate（宽限期内取 gracePeriodExpiresDate）为准，订阅到期时间只延长不缩短，
//     这样乱序 / 重复到达的旧交易、通知都无副作用（幂等）；
//   - 被退款 / 撤销（revocationDate 非空）且就是当前这期订阅时，立即降为 free；
//   - EXPIRED / GRACE_PERIOD_EXPIRED 只在当前这份订阅确实已过期时标记 expired（权益本身按到期时间计算）。
func (s *Service) applyAppStoreTransaction(ctx context.Context, userID string, tx appstore.TransactionInfo, renewal *appstore.RenewalInfo, notificationType, subtype string) error {
	now := s.now()
	env := strings.ToLower(tx.Environment)
	rec := store.AppStoreTransaction{
		ID: id.New(), UserID: userID, OriginalTransactionID: tx.OriginalTransactionID, TransactionID: tx.TransactionID,
		ProductID: tx.ProductID, ExpiresDate: appstore.MillisToTime(tx.ExpiresDate), Environment: env, ReceivedAt: now,
	}
	if p := appstore.MillisToTime(tx.PurchaseDate); p != nil {
		rec.PurchaseDate = *p
	} else {
		rec.PurchaseDate = now
	}
	if notificationType != "" {
		rec.NotificationType = &notificationType
	}
	if subtype != "" {
		rec.Subtype = &subtype
	}
	if err := s.st.RecordAppStoreTransaction(ctx, rec); err != nil {
		return err
	}

	_, err := s.st.MutateSubscription(ctx, userID, now, func(sub *store.Subscription) error {
		txExp := appstore.MillisToTime(tx.ExpiresDate)
		sameSub := sub.OriginalTransactionID != nil && *sub.OriginalTransactionID == tx.OriginalTransactionID

		if tx.RevocationDate != 0 {
			// 只有撤销的正是当前在用的这一期才收回权益；更早一期的退款不影响已续上的新一期。
			if !sameSub || (sub.ExpiresAt != nil && txExp != nil && txExp.Before(*sub.ExpiresAt)) {
				return nil
			}
			off := false
			sub.Plan, sub.Status = store.PlanFree, store.SubStatusCancelled
			sub.ExpiresAt = appstore.MillisToTime(tx.RevocationDate)
			sub.AutoRenewing = &off
			sub.UpdatedAt = now
			return nil
		}

		if notificationType == "EXPIRED" || notificationType == "GRACE_PERIOD_EXPIRED" {
			// 到期通知只作用于当前这份订阅，且我们记录的到期（可能是宽限期截止）确实已过；
			// 晚到的旧 EXPIRED 不能覆盖之后重新订阅的新一期。
			if !sameSub || (sub.ExpiresAt != nil && sub.ExpiresAt.After(now)) {
				return nil
			}
			off := false
			sub.Status, sub.AutoRenewing = store.SubStatusExpired, &off
			sub.UpdatedAt = now
			return nil
		}

		effective := txExp
		if renewal != nil && renewal.GracePeriodExpiresDate != 0 {
			if g := appstore.MillisToTime(renewal.GracePeriodExpiresDate); effective == nil || g.After(*effective) {
				effective = g
			}
		}
		if sub.Plan == store.PlanPro && sub.ExpiresAt != nil && effective != nil && effective.Before(*sub.ExpiresAt) {
			// 旧交易 / 乱序通知：不缩短到期时间，只同步续订开关。
			if sameSub && renewal != nil {
				ar := renewal.AutoRenewStatus == 1
				sub.AutoRenewing = &ar
				sub.UpdatedAt = now
			}
			return nil
		}

		otid, pid := tx.OriginalTransactionID, tx.ProductID
		sub.Plan = store.PlanPro
		sub.OriginalTransactionID, sub.ProductID, sub.Environment = &otid, &pid, &env
		sub.ExpiresAt = effective
		if effective != nil && effective.After(now) {
			sub.Status = store.SubStatusActive
		} else {
			sub.Status = store.SubStatusExpired
		}
		switch {
		case renewal != nil:
			ar := renewal.AutoRenewStatus == 1
			sub.AutoRenewing = &ar
		case sub.AutoRenewing == nil || !sameSub:
			on := true
			sub.AutoRenewing = &on
		}
		sub.UpdatedAt = now
		return nil
	})
	return err
}

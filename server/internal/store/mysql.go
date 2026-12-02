package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/xiangdong1987/xalfred/server/internal/id"
)

// MySQL 要求 DSN 带 parseTime=true&loc=UTC。
type MySQL struct{ DB *sql.DB }

func NewMySQL(db *sql.DB) *MySQL { return &MySQL{DB: db} }

func nullStr(p *string) sql.NullString {
	if p == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: *p, Valid: true}
}

func strPtr(n sql.NullString) *string {
	if !n.Valid {
		return nil
	}
	s := n.String
	return &s
}

func timePtr(n sql.NullTime) *time.Time {
	if !n.Valid {
		return nil
	}
	t := n.Time.UTC()
	return &t
}

func (m *MySQL) UpsertIdentityUser(ctx context.Context, provider, subject, email, displayName string, now time.Time) (User, error) {
	tx, err := m.DB.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback()
	var userID string
	err = tx.QueryRowContext(ctx, "SELECT user_id FROM xalfred_identities WHERE provider=? AND subject=? FOR UPDATE", provider, subject).Scan(&userID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		userID, err = insertIdentityUser(ctx, tx, provider, subject, email, displayName, now)
	case err == nil:
		_, err = tx.ExecContext(ctx, "UPDATE xalfred_users SET last_login_at=? WHERE id=?", now, userID)
	}
	if err != nil {
		return User{}, err
	}
	if err := tx.Commit(); err != nil {
		return User{}, err
	}
	return m.GetUser(ctx, userID)
}

func insertIdentityUser(ctx context.Context, tx *sql.Tx, provider, subject, email, displayName string, now time.Time) (string, error) {
	userID := id.New()
	var emailVal sql.NullString
	if email != "" {
		emailVal = sql.NullString{String: email, Valid: true}
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO xalfred_users (id, display_name, email, created_at, last_login_at) VALUES (?,?,?,?,?)",
		userID, displayName, emailVal, now, now); err != nil {
		return "", err
	}
	_, err := tx.ExecContext(ctx, "INSERT INTO xalfred_identities (id, user_id, provider, subject, email, created_at) VALUES (?,?,?,?,?,?)",
		id.New(), userID, provider, subject, emailVal, now)
	return userID, err
}

func (m *MySQL) GetUser(ctx context.Context, userID string) (User, error) {
	var u User
	var email sql.NullString
	err := m.DB.QueryRowContext(ctx, "SELECT id, display_name, email, created_at, last_login_at FROM xalfred_users WHERE id=?", userID).
		Scan(&u.ID, &u.DisplayName, &email, &u.CreatedAt, &u.LastLoginAt)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	u.Email = strPtr(email)
	return u, err
}

func (m *MySQL) DeleteUserCascade(ctx context.Context, userID string) error {
	tx, err := m.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, table := range []string{"xalfred_inbox_requests", "xalfred_push_devices", "xalfred_connectors", "xalfred_identities", "xalfred_subscriptions", "xalfred_appstore_transactions", "xalfred_monthly_usage"} {
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE user_id=?", userID); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM xalfred_users WHERE id=?", userID); err != nil {
		return err
	}
	return tx.Commit()
}

func (m *MySQL) CreateConnector(ctx context.Context, c Connector) error {
	_, err := m.DB.ExecContext(ctx, "INSERT INTO xalfred_connectors (id, user_id, name, token_hash, created_at) VALUES (?,?,?,?,?)",
		c.ID, c.UserID, c.Name, c.TokenHash, c.CreatedAt)
	return err
}

const connectorCols = "id, user_id, name, token_hash, created_at, last_used_at, revoked_at, client_name, client_version"

func scanConnector(row interface{ Scan(...any) error }) (Connector, error) {
	var c Connector
	var used, revoked sql.NullTime
	var clientName, clientVersion sql.NullString
	if err := row.Scan(&c.ID, &c.UserID, &c.Name, &c.TokenHash, &c.CreatedAt, &used, &revoked, &clientName, &clientVersion); err != nil {
		return Connector{}, err
	}
	c.LastUsedAt, c.RevokedAt = timePtr(used), timePtr(revoked)
	c.ClientName, c.ClientVersion = strPtr(clientName), strPtr(clientVersion)
	return c, nil
}

func (m *MySQL) SetConnectorClient(ctx context.Context, cid, name, version string) error {
	var v *string
	if version != "" {
		v = &version
	}
	_, err := m.DB.ExecContext(ctx, "UPDATE xalfred_connectors SET client_name=?, client_version=? WHERE id=?", name, nullStr(v), cid)
	return err
}

func (m *MySQL) ListConnectors(ctx context.Context, userID string) ([]Connector, error) {
	rows, err := m.DB.QueryContext(ctx, "SELECT "+connectorCols+" FROM xalfred_connectors WHERE user_id=? ORDER BY created_at DESC", userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Connector{}
	for rows.Next() {
		c, err := scanConnector(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (m *MySQL) RevokeConnector(ctx context.Context, userID, cid string, now time.Time) (bool, error) {
	res, err := m.DB.ExecContext(ctx, "UPDATE xalfred_connectors SET revoked_at=? WHERE id=? AND user_id=? AND revoked_at IS NULL", now, cid, userID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func (m *MySQL) RotateConnectorToken(ctx context.Context, userID, cid, tokenHash string) (bool, error) {
	res, err := m.DB.ExecContext(ctx, "UPDATE xalfred_connectors SET token_hash=? WHERE id=? AND user_id=? AND revoked_at IS NULL", tokenHash, cid, userID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func (m *MySQL) ConnectorByTokenHash(ctx context.Context, hash string) (Connector, error) {
	c, err := scanConnector(m.DB.QueryRowContext(ctx, "SELECT "+connectorCols+" FROM xalfred_connectors WHERE token_hash=?", hash))
	if errors.Is(err, sql.ErrNoRows) {
		return Connector{}, ErrNotFound
	}
	return c, err
}

func (m *MySQL) TouchConnector(ctx context.Context, cid string, now time.Time) error {
	_, err := m.DB.ExecContext(ctx, "UPDATE xalfred_connectors SET last_used_at=? WHERE id=?", now, cid)
	return err
}

func (m *MySQL) CreateRequest(ctx context.Context, r Request) error {
	var opts sql.NullString
	if r.Options != nil {
		b, _ := json.Marshal(r.Options)
		opts = sql.NullString{String: string(b), Valid: true}
	}
	_, err := m.DB.ExecContext(ctx, "INSERT INTO xalfred_inbox_requests (id, user_id, connector_id, kind, title, body, options, action, status, created_at, expires_at, callback_url) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)",
		r.ID, r.UserID, r.ConnectorID, r.Kind, r.Title, nullStr(r.Body), opts, nullStr(r.Action), r.Status, r.CreatedAt, r.ExpiresAt, nullStr(r.CallbackURL))
	return err
}

func (m *MySQL) CountConnectorRequestsSince(ctx context.Context, connectorID string, since time.Time) (int, error) {
	var n int
	err := m.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM xalfred_inbox_requests WHERE connector_id=? AND created_at>=?", connectorID, since).Scan(&n)
	return n, err
}

const requestCols = "id, user_id, connector_id, kind, title, body, options, action, status, answer, created_at, answered_at, expires_at, callback_url"

func scanRequest(row interface{ Scan(...any) error }) (Request, error) {
	var r Request
	var body, opts, action, answer, callback sql.NullString
	var answeredAt sql.NullTime
	if err := row.Scan(&r.ID, &r.UserID, &r.ConnectorID, &r.Kind, &r.Title, &body, &opts, &action, &r.Status, &answer, &r.CreatedAt, &answeredAt, &r.ExpiresAt, &callback); err != nil {
		return Request{}, err
	}
	r.Body, r.Action, r.AnsweredAt, r.CallbackURL = strPtr(body), strPtr(action), timePtr(answeredAt), strPtr(callback)
	if opts.Valid {
		if err := json.Unmarshal([]byte(opts.String), &r.Options); err != nil {
			return Request{}, err
		}
	}
	if answer.Valid {
		r.Answer = json.RawMessage(answer.String)
	}
	return r, nil
}

func (m *MySQL) ListRequests(ctx context.Context, userID string, f ListFilter) ([]Request, int, error) {
	where := []string{"user_id=?"}
	args := []any{userID}
	if f.Status == "pending" {
		where = append(where, "status='pending'", "expires_at>=?")
		args = append(args, f.Now)
	}
	if f.ConnectorID != "" {
		where = append(where, "connector_id=?")
		args = append(args, f.ConnectorID)
	}
	cond := strings.Join(where, " AND ")
	var total int
	if err := m.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM xalfred_inbox_requests WHERE "+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := m.DB.QueryContext(ctx, "SELECT "+requestCols+" FROM xalfred_inbox_requests WHERE "+cond+" ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?",
		append(args, f.PageSize, (f.Page-1)*f.PageSize)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Request{}
	for rows.Next() {
		r, err := scanRequest(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, r)
	}
	return out, total, rows.Err()
}

// ConnectorSummaries 三次批量查询（连接器、待处理计数、每连接器最新一条），不按连接器循环查库。
func (m *MySQL) ConnectorSummaries(ctx context.Context, userID string, now time.Time) ([]ConnectorSummary, error) {
	conns, err := m.ListConnectors(ctx, userID)
	if err != nil {
		return nil, err
	}
	pending, err := m.pendingCounts(ctx, userID, now)
	if err != nil {
		return nil, err
	}
	last, err := m.lastRequests(ctx, userID)
	if err != nil {
		return nil, err
	}
	return buildSummaries(conns, pending, last), nil
}

func (m *MySQL) pendingCounts(ctx context.Context, userID string, now time.Time) (map[string]int, error) {
	rows, err := m.DB.QueryContext(ctx, "SELECT connector_id, COUNT(*) FROM xalfred_inbox_requests WHERE user_id=? AND status='pending' AND expires_at>=? GROUP BY connector_id", userID, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var cid string
		var n int
		if err := rows.Scan(&cid, &n); err != nil {
			return nil, err
		}
		out[cid] = n
	}
	return out, rows.Err()
}

func (m *MySQL) lastRequests(ctx context.Context, userID string) (map[string]LastRequest, error) {
	rows, err := m.DB.QueryContext(ctx, `SELECT r.connector_id, r.title, r.kind, r.created_at FROM xalfred_inbox_requests r
		JOIN (SELECT connector_id, MAX(created_at) AS mx FROM xalfred_inbox_requests WHERE user_id=? GROUP BY connector_id) t
		ON r.connector_id=t.connector_id AND r.created_at=t.mx WHERE r.user_id=?`, userID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]LastRequest{}
	for rows.Next() {
		var cid string
		var lr LastRequest
		if err := rows.Scan(&cid, &lr.Title, &lr.Kind, &lr.CreatedAt); err != nil {
			return nil, err
		}
		out[cid] = lr
	}
	return out, rows.Err()
}

func (m *MySQL) GetRequestForUser(ctx context.Context, rid, userID string) (Request, error) {
	return m.getRequest(ctx, "id=? AND user_id=?", rid, userID)
}

func (m *MySQL) GetRequestForConnector(ctx context.Context, rid, connectorID string) (Request, error) {
	return m.getRequest(ctx, "id=? AND connector_id=?", rid, connectorID)
}

func (m *MySQL) getRequest(ctx context.Context, cond string, args ...any) (Request, error) {
	r, err := scanRequest(m.DB.QueryRowContext(ctx, "SELECT "+requestCols+" FROM xalfred_inbox_requests WHERE "+cond, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return Request{}, ErrNotFound
	}
	return r, err
}

func (m *MySQL) AnswerRequest(ctx context.Context, rid, userID string, answer []byte, now time.Time) (bool, error) {
	res, err := m.DB.ExecContext(ctx, "UPDATE xalfred_inbox_requests SET status='answered', answer=?, answered_at=? WHERE id=? AND user_id=? AND status='pending' AND expires_at>=?",
		string(answer), now, rid, userID, now)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func (m *MySQL) CancelRequest(ctx context.Context, rid, connectorID string, reason *string, now time.Time) (bool, error) {
	res, err := m.DB.ExecContext(ctx, "UPDATE xalfred_inbox_requests SET status='cancelled', cancelled_at=?, cancel_reason=? WHERE id=? AND connector_id=? AND status='pending' AND expires_at>=?",
		now, nullStr(reason), rid, connectorID, now)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func (m *MySQL) UpsertDevice(ctx context.Context, d Device) error {
	_, err := m.DB.ExecContext(ctx, `INSERT INTO xalfred_push_devices (id, user_id, token, environment, kind, app, created_at, last_seen_at) VALUES (?,?,?,?,?,?,?,?)
		ON DUPLICATE KEY UPDATE user_id=VALUES(user_id), environment=VALUES(environment), kind=VALUES(kind), app=VALUES(app), last_seen_at=VALUES(last_seen_at)`,
		d.ID, d.UserID, d.Token, d.Environment, deviceKind(d.Kind), deviceApp(d.App), d.CreatedAt, d.LastSeenAt)
	return err
}

func (m *MySQL) DeleteDevice(ctx context.Context, userID, token string) error {
	_, err := m.DB.ExecContext(ctx, "DELETE FROM xalfred_push_devices WHERE user_id=? AND token=?", userID, token)
	return err
}

func (m *MySQL) ListDevices(ctx context.Context, userID string) ([]Device, error) {
	rows, err := m.DB.QueryContext(ctx, "SELECT id, user_id, token, environment, kind, app, created_at, last_seen_at FROM xalfred_push_devices WHERE user_id=?", userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Device{}
	for rows.Next() {
		var d Device
		if err := rows.Scan(&d.ID, &d.UserID, &d.Token, &d.Environment, &d.Kind, &d.App, &d.CreatedAt, &d.LastSeenAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (m *MySQL) DeleteDevicesByToken(ctx context.Context, tokens []string) error {
	if len(tokens) == 0 {
		return nil
	}
	args := make([]any, len(tokens))
	for i, t := range tokens {
		args[i] = t
	}
	_, err := m.DB.ExecContext(ctx, "DELETE FROM xalfred_push_devices WHERE token IN (?"+strings.Repeat(",?", len(tokens)-1)+")", args...)
	return err
}

// GetOrCreateSubscription 获取或创建用户订阅记录（默认 free plan）
func (m *MySQL) GetOrCreateSubscription(ctx context.Context, userID string, now time.Time) (Subscription, error) {
	var sub Subscription
	var expiresAt sql.NullTime
	var autoRenewing sql.NullBool
	var originalTxID, productID, environment sql.NullString

	err := m.DB.QueryRowContext(ctx, `SELECT id, user_id, plan, status, original_transaction_id, product_id, expires_at, auto_renewing, environment, created_at, updated_at 
		FROM xalfred_subscriptions WHERE user_id=?`, userID).
		Scan(&sub.ID, &sub.UserID, &sub.Plan, &sub.Status, &originalTxID, &productID, &expiresAt, &autoRenewing, &environment, &sub.CreatedAt, &sub.UpdatedAt)

	if errors.Is(err, sql.ErrNoRows) {
		// 创建默认的 free plan 订阅
		sub = Subscription{
			ID:        id.New(),
			UserID:    userID,
			Plan:      PlanFree,
			Status:    SubStatusActive,
			CreatedAt: now,
			UpdatedAt: now,
		}
		_, err := m.DB.ExecContext(ctx, `INSERT INTO xalfred_subscriptions (id, user_id, plan, status, created_at, updated_at) VALUES (?,?,?,?,?,?)`,
			sub.ID, sub.UserID, sub.Plan, sub.Status, sub.CreatedAt, sub.UpdatedAt)
		if err != nil {
			return Subscription{}, err
		}
		return sub, nil
	}

	if err != nil {
		return Subscription{}, err
	}

	sub.OriginalTransactionID = strPtr(originalTxID)
	sub.ProductID = strPtr(productID)
	sub.ExpiresAt = timePtr(expiresAt)
	if autoRenewing.Valid {
		b := autoRenewing.Bool
		sub.AutoRenewing = &b
	}
	sub.Environment = strPtr(environment)

	return sub, nil
}

// UpdateSubscription 更新订阅信息
func (m *MySQL) UpdateSubscription(ctx context.Context, sub Subscription) error {
	_, err := m.DB.ExecContext(ctx, `UPDATE xalfred_subscriptions 
		SET plan=?, status=?, original_transaction_id=?, product_id=?, expires_at=?, auto_renewing=?, environment=?, updated_at=?
		WHERE id=?`,
		sub.Plan, sub.Status, nullStr(sub.OriginalTransactionID), nullStr(sub.ProductID),
		nullTime(sub.ExpiresAt), nullBool(sub.AutoRenewing), nullStr(sub.Environment), sub.UpdatedAt, sub.ID)
	return err
}

func nullTime(p *time.Time) sql.NullTime {
	if p == nil {
		return sql.NullTime{}
	}
	return sql.NullTime{Time: *p, Valid: true}
}

func nullBool(p *bool) sql.NullBool {
	if p == nil {
		return sql.NullBool{}
	}
	return sql.NullBool{Bool: *p, Valid: true}
}

const subscriptionCols = "id, user_id, plan, status, original_transaction_id, product_id, expires_at, auto_renewing, environment, created_at, updated_at"

func scanSubscription(row interface{ Scan(...any) error }) (Subscription, error) {
	var sub Subscription
	var expiresAt sql.NullTime
	var autoRenewing sql.NullBool
	var originalTxID, productID, environment sql.NullString
	if err := row.Scan(&sub.ID, &sub.UserID, &sub.Plan, &sub.Status, &originalTxID, &productID, &expiresAt, &autoRenewing, &environment, &sub.CreatedAt, &sub.UpdatedAt); err != nil {
		return Subscription{}, err
	}
	sub.OriginalTransactionID = strPtr(originalTxID)
	sub.ProductID = strPtr(productID)
	sub.ExpiresAt = timePtr(expiresAt)
	if autoRenewing.Valid {
		b := autoRenewing.Bool
		sub.AutoRenewing = &b
	}
	sub.Environment = strPtr(environment)
	return sub, nil
}

// MutateSubscription 用 SELECT … FOR UPDATE 串行化同一用户的订阅更新。
func (m *MySQL) MutateSubscription(ctx context.Context, userID string, now time.Time, fn func(*Subscription) error) (Subscription, error) {
	tx, err := m.DB.BeginTx(ctx, nil)
	if err != nil {
		return Subscription{}, err
	}
	defer tx.Rollback()
	// 没有就先建 free 行；已存在时 id=id 是空操作（user_id 唯一）。
	if _, err := tx.ExecContext(ctx, `INSERT INTO xalfred_subscriptions (id, user_id, plan, status, created_at, updated_at) VALUES (?,?,?,?,?,?)
		ON DUPLICATE KEY UPDATE id=id`, id.New(), userID, PlanFree, SubStatusActive, now, now); err != nil {
		return Subscription{}, err
	}
	sub, err := scanSubscription(tx.QueryRowContext(ctx, "SELECT "+subscriptionCols+" FROM xalfred_subscriptions WHERE user_id=? FOR UPDATE", userID))
	if err != nil {
		return Subscription{}, err
	}
	if err := fn(&sub); err != nil {
		return Subscription{}, err
	}
	sub.UserID = userID
	if _, err := tx.ExecContext(ctx, `UPDATE xalfred_subscriptions
		SET plan=?, status=?, original_transaction_id=?, product_id=?, expires_at=?, auto_renewing=?, environment=?, updated_at=?
		WHERE id=?`,
		sub.Plan, sub.Status, nullStr(sub.OriginalTransactionID), nullStr(sub.ProductID),
		nullTime(sub.ExpiresAt), nullBool(sub.AutoRenewing), nullStr(sub.Environment), sub.UpdatedAt, sub.ID); err != nil {
		return Subscription{}, err
	}
	return sub, tx.Commit()
}

func (m *MySQL) FindSubscriptionByOriginalTransactionID(ctx context.Context, originalTransactionID string) (Subscription, error) {
	sub, err := scanSubscription(m.DB.QueryRowContext(ctx, "SELECT "+subscriptionCols+" FROM xalfred_subscriptions WHERE original_transaction_id=? ORDER BY updated_at DESC LIMIT 1", originalTransactionID))
	if errors.Is(err, sql.ErrNoRows) {
		return Subscription{}, ErrNotFound
	}
	return sub, err
}

// RecordAppStoreTransaction 记录 App Store 交易
func (m *MySQL) RecordAppStoreTransaction(ctx context.Context, tx AppStoreTransaction) error {
	_, err := m.DB.ExecContext(ctx, `INSERT INTO xalfred_appstore_transactions 
		(id, user_id, original_transaction_id, transaction_id, product_id, purchase_date, expires_date, environment, notification_type, subtype, received_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?)
		ON DUPLICATE KEY UPDATE user_id=VALUES(user_id), expires_date=VALUES(expires_date), notification_type=VALUES(notification_type), subtype=VALUES(subtype), received_at=VALUES(received_at)`,
		tx.ID, tx.UserID, tx.OriginalTransactionID, tx.TransactionID, tx.ProductID, tx.PurchaseDate,
		nullTime(tx.ExpiresDate), tx.Environment, nullStr(tx.NotificationType), nullStr(tx.Subtype), tx.ReceivedAt)
	return err
}

// GetEntitlement 计算用户当前权益
func (m *MySQL) GetEntitlement(ctx context.Context, userID string, now time.Time) (Entitlement, error) {
	sub, err := m.GetOrCreateSubscription(ctx, userID, now)
	if err != nil {
		return Entitlement{}, err
	}

	// 检查 Pro 订阅是否过期
	effectivePlan := sub.Plan
	if sub.Plan == PlanPro && sub.ExpiresAt != nil && sub.ExpiresAt.Before(now) {
		effectivePlan = PlanFree
	}

	// 计算本月使用量
	yearMonth := now.Year()*100 + int(now.Month())
	var decisionCount int
	// year_month 是 MySQL 保留字（INTERVAL 单位），必须加反引号，否则 MySQL 8 直接语法错误。
	err = m.DB.QueryRowContext(ctx, "SELECT decision_count FROM xalfred_monthly_usage WHERE user_id=? AND `year_month`=?",
		userID, yearMonth).Scan(&decisionCount)
	if errors.Is(err, sql.ErrNoRows) {
		decisionCount = 0
	} else if err != nil {
		return Entitlement{}, err
	}

	// 统计活跃连接器数量
	connectorCount, err := m.CountActiveConnectors(ctx, userID)
	if err != nil {
		return Entitlement{}, err
	}

	ent := Entitlement{
		Plan:              Plan(effectivePlan),
		DecisionsUsed:     decisionCount,
		ConnectorsUsed:    connectorCount,
		MaxConnectors:     1,           // free 默认 1
		MaxDecisionsMonth: 50,          // free 默认 50
	}

	if effectivePlan == PlanPro {
		ent.MaxConnectors = 0     // 0 = 无限
		ent.MaxDecisionsMonth = 0 // 0 = 无限（但仍受每小时 60 条限制）
	}

	return ent, nil
}

// IncrementDecisionCount 增加决策计数（仅 ask/choose/approve）
func (m *MySQL) IncrementDecisionCount(ctx context.Context, userID string, yearMonth int, now time.Time) error {
	_, err := m.DB.ExecContext(ctx, "INSERT INTO xalfred_monthly_usage (id, user_id, `year_month`, decision_count, created_at, updated_at) "+
		"VALUES (?,?,?,1,?,?) "+
		"ON DUPLICATE KEY UPDATE decision_count=decision_count+1, updated_at=VALUES(updated_at)",
		id.New(), userID, yearMonth, now, now)
	return err
}

// CountActiveConnectors 统计活跃（未吊销）的连接器数量
func (m *MySQL) CountActiveConnectors(ctx context.Context, userID string) (int, error) {
	var count int
	err := m.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM xalfred_connectors WHERE user_id=? AND revoked_at IS NULL`, userID).Scan(&count)
	return count, err
}

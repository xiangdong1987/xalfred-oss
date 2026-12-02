package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

func (m *MySQL) GetAdminByUsername(ctx context.Context, username string) (AdminAccount, error) {
	var a AdminAccount
	var lastLogin sql.NullTime
	err := m.DB.QueryRowContext(ctx, "SELECT id, username, password_hash, created_at, last_login_at, enabled FROM xalfred_admin_accounts WHERE username=?", username).
		Scan(&a.ID, &a.Username, &a.PasswordHash, &a.CreatedAt, &lastLogin, &a.Enabled)
	if errors.Is(err, sql.ErrNoRows) {
		return AdminAccount{}, ErrNotFound
	}
	a.LastLoginAt = timePtr(lastLogin)
	return a, err
}

func (m *MySQL) UpdateAdminLastLogin(ctx context.Context, adminID string, now time.Time) error {
	_, err := m.DB.ExecContext(ctx, "UPDATE xalfred_admin_accounts SET last_login_at=? WHERE id=?", now, adminID)
	return err
}

func (m *MySQL) CreateAdminSession(ctx context.Context, s AdminSession) error {
	_, err := m.DB.ExecContext(ctx, "INSERT INTO xalfred_admin_sessions (id, admin_id, token_hash, created_at, expires_at) VALUES (?,?,?,?,?)",
		s.ID, s.AdminID, s.TokenHash, s.CreatedAt, s.ExpiresAt)
	return err
}

func (m *MySQL) GetAdminSession(ctx context.Context, tokenHash string) (AdminSession, error) {
	var s AdminSession
	var revokedAt sql.NullTime
	err := m.DB.QueryRowContext(ctx, "SELECT id, admin_id, token_hash, created_at, expires_at, revoked_at FROM xalfred_admin_sessions WHERE token_hash=?", tokenHash).
		Scan(&s.ID, &s.AdminID, &s.TokenHash, &s.CreatedAt, &s.ExpiresAt, &revokedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return AdminSession{}, ErrNotFound
	}
	s.RevokedAt = timePtr(revokedAt)
	return s, err
}

func (m *MySQL) RevokeAdminSession(ctx context.Context, tokenHash string, now time.Time) error {
	_, err := m.DB.ExecContext(ctx, "UPDATE xalfred_admin_sessions SET revoked_at=? WHERE token_hash=?", now, tokenHash)
	return err
}

func (m *MySQL) CreateAdminLog(ctx context.Context, log AdminLog) error {
	_, err := m.DB.ExecContext(ctx, "INSERT INTO xalfred_admin_logs (id, admin_id, action, target_type, target_id, details, ip_address, created_at) VALUES (?,?,?,?,?,?,?,?)",
		log.ID, log.AdminID, log.Action, nullStr(log.TargetType), nullStr(log.TargetID), nullStr(log.Details), nullStr(log.IPAddress), log.CreatedAt)
	return err
}

func (m *MySQL) ListUsers(ctx context.Context, filter AdminUserFilter) ([]UserWithPlan, int, error) {
	where := []string{}
	args := []any{}
	if filter.Search != "" {
		where = append(where, "(u.display_name LIKE ? OR u.email LIKE ?)")
		searchPat := "%" + filter.Search + "%"
		args = append(args, searchPat, searchPat)
	}
	cond := "1=1"
	if len(where) > 0 {
		cond = strings.Join(where, " AND ")
	}
	var total int
	if err := m.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM xalfred_users u WHERE "+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	query := fmt.Sprintf(`SELECT u.id, u.display_name, u.email, u.created_at, u.last_login_at, 
		COALESCE(p.plan_type, 'free') AS plan_type, p.expires_at 
		FROM xalfred_users u 
		LEFT JOIN (
			SELECT user_id, plan_type, expires_at FROM xalfred_user_plans WHERE id IN (
				SELECT MAX(id) FROM xalfred_user_plans GROUP BY user_id
			)
		) p ON u.id = p.user_id 
		WHERE %s 
		ORDER BY u.created_at DESC LIMIT ? OFFSET ?`, cond)
	rows, err := m.DB.QueryContext(ctx, query, append(args, filter.PageSize, (filter.Page-1)*filter.PageSize)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []UserWithPlan{}
	for rows.Next() {
		var u UserWithPlan
		var email sql.NullString
		var expires sql.NullTime
		if err := rows.Scan(&u.ID, &u.DisplayName, &email, &u.CreatedAt, &u.LastLoginAt, &u.PlanType, &expires); err != nil {
			return nil, 0, err
		}
		u.Email = strPtr(email)
		u.PlanExpires = timePtr(expires)
		out = append(out, u)
	}
	return out, total, rows.Err()
}

func (m *MySQL) GetUserWithPlan(ctx context.Context, userID string) (UserWithPlan, error) {
	var u UserWithPlan
	var email sql.NullString
	var expires sql.NullTime
	query := `SELECT u.id, u.display_name, u.email, u.created_at, u.last_login_at, 
		COALESCE(p.plan_type, 'free') AS plan_type, p.expires_at 
		FROM xalfred_users u 
		LEFT JOIN (
			SELECT user_id, plan_type, expires_at FROM xalfred_user_plans WHERE id IN (
				SELECT MAX(id) FROM xalfred_user_plans GROUP BY user_id
			)
		) p ON u.id = p.user_id 
		WHERE u.id = ?`
	err := m.DB.QueryRowContext(ctx, query, userID).Scan(&u.ID, &u.DisplayName, &email, &u.CreatedAt, &u.LastLoginAt, &u.PlanType, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return UserWithPlan{}, ErrNotFound
	}
	u.Email = strPtr(email)
	u.PlanExpires = timePtr(expires)
	return u, err
}

func (m *MySQL) SetUserEnabled(ctx context.Context, userID string, enabled bool) error {
	return fmt.Errorf("user enable/disable not implemented (use connector revocation)")
}

func (m *MySQL) SetConnectorEnabled(ctx context.Context, connectorID string, enabled bool, now time.Time) error {
	if enabled {
		_, err := m.DB.ExecContext(ctx, "UPDATE xalfred_connectors SET revoked_at=NULL WHERE id=?", connectorID)
		return err
	}
	_, err := m.DB.ExecContext(ctx, "UPDATE xalfred_connectors SET revoked_at=? WHERE id=?", now, connectorID)
	return err
}

func (m *MySQL) UpsertUserPlan(ctx context.Context, plan UserPlan) error {
	var expiresAt sql.NullTime
	if plan.ExpiresAt != nil {
		expiresAt = sql.NullTime{Time: *plan.ExpiresAt, Valid: true}
	}
	_, err := m.DB.ExecContext(ctx, `INSERT INTO xalfred_user_plans (id, user_id, plan_type, granted_by, granted_at, expires_at, storekit_transaction_id, storekit_original_transaction_id, notes) 
		VALUES (?,?,?,?,?,?,?,?,?)`,
		plan.ID, plan.UserID, plan.PlanType, nullStr(plan.GrantedBy), plan.GrantedAt, expiresAt, nullStr(plan.StoreKitTransactionID), nullStr(plan.StoreKitOriginalTransactionID), nullStr(plan.Notes))
	return err
}

func (m *MySQL) GetUserPlan(ctx context.Context, userID string) (UserPlan, error) {
	var p UserPlan
	var grantedBy, txID, origTxID, notes sql.NullString
	var expiresAt sql.NullTime
	err := m.DB.QueryRowContext(ctx, `SELECT id, user_id, plan_type, granted_by, granted_at, expires_at, storekit_transaction_id, storekit_original_transaction_id, notes 
		FROM xalfred_user_plans WHERE user_id=? ORDER BY granted_at DESC LIMIT 1`, userID).
		Scan(&p.ID, &p.UserID, &p.PlanType, &grantedBy, &p.GrantedAt, &expiresAt, &txID, &origTxID, &notes)
	if errors.Is(err, sql.ErrNoRows) {
		return UserPlan{}, ErrNotFound
	}
	p.GrantedBy = strPtr(grantedBy)
	p.ExpiresAt = timePtr(expiresAt)
	p.StoreKitTransactionID = strPtr(txID)
	p.StoreKitOriginalTransactionID = strPtr(origTxID)
	p.Notes = strPtr(notes)
	return p, err
}

func (m *MySQL) DeleteUserPlan(ctx context.Context, userID string) error {
	_, err := m.DB.ExecContext(ctx, "DELETE FROM xalfred_user_plans WHERE user_id=?", userID)
	return err
}

func (m *MySQL) GetUserQuota(ctx context.Context, userID string) (UserQuota, error) {
	var q UserQuota
	var maxConn, monthlyReq sql.NullInt32
	var notes sql.NullString
	err := m.DB.QueryRowContext(ctx, "SELECT user_id, max_connectors, monthly_requests, notes, updated_at FROM xalfred_user_quotas WHERE user_id=?", userID).
		Scan(&q.UserID, &maxConn, &monthlyReq, &notes, &q.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return UserQuota{}, ErrNotFound
	}
	if maxConn.Valid {
		val := int(maxConn.Int32)
		q.MaxConnectors = &val
	}
	if monthlyReq.Valid {
		val := int(monthlyReq.Int32)
		q.MonthlyRequests = &val
	}
	q.Notes = strPtr(notes)
	return q, err
}

func (m *MySQL) UpsertUserQuota(ctx context.Context, quota UserQuota) error {
	var maxConn, monthlyReq sql.NullInt32
	if quota.MaxConnectors != nil {
		maxConn = sql.NullInt32{Int32: int32(*quota.MaxConnectors), Valid: true}
	}
	if quota.MonthlyRequests != nil {
		monthlyReq = sql.NullInt32{Int32: int32(*quota.MonthlyRequests), Valid: true}
	}
	_, err := m.DB.ExecContext(ctx, `INSERT INTO xalfred_user_quotas (user_id, max_connectors, monthly_requests, notes, updated_at) 
		VALUES (?,?,?,?,?) ON DUPLICATE KEY UPDATE max_connectors=VALUES(max_connectors), monthly_requests=VALUES(monthly_requests), notes=VALUES(notes), updated_at=VALUES(updated_at)`,
		quota.UserID, maxConn, monthlyReq, nullStr(quota.Notes), quota.UpdatedAt)
	return err
}

func (m *MySQL) DeleteUserQuota(ctx context.Context, userID string) error {
	_, err := m.DB.ExecContext(ctx, "DELETE FROM xalfred_user_quotas WHERE user_id=?", userID)
	return err
}

func (m *MySQL) GetGlobalConfig(ctx context.Context, key string) (string, error) {
	var value string
	err := m.DB.QueryRowContext(ctx, "SELECT value FROM xalfred_global_config WHERE `key`=?", key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return value, err
}

func (m *MySQL) SetGlobalConfig(ctx context.Context, key, value string, now time.Time) error {
	_, err := m.DB.ExecContext(ctx, "INSERT INTO xalfred_global_config (`key`, value, updated_at) VALUES (?,?,?) ON DUPLICATE KEY UPDATE value=VALUES(value), updated_at=VALUES(updated_at)",
		key, value, now)
	return err
}

func (m *MySQL) GetUsageStats(ctx context.Context, filter UsageStatsFilter) ([]UsageStatRow, error) {
	var query string
	var args []any
	
	switch filter.GroupBy {
	case "day":
		query = `SELECT DATE(created_at) as date, NULL as user_id, NULL as connector_id, NULL as kind, NULL as client_name,
			COUNT(*) as request_count, 
			SUM(CASE WHEN status='answered' THEN 1 ELSE 0 END) as answered_count,
			AVG(CASE WHEN answered_at IS NOT NULL THEN TIMESTAMPDIFF(SECOND, created_at, answered_at) ELSE NULL END) as avg_latency_sec
			FROM xalfred_inbox_requests 
			WHERE created_at >= ? AND created_at < ? 
			GROUP BY DATE(created_at) 
			ORDER BY date DESC`
		args = []any{filter.StartTime, filter.EndTime}
	case "user":
		query = `SELECT NULL as date, user_id, NULL as connector_id, NULL as kind, NULL as client_name,
			COUNT(*) as request_count, 
			SUM(CASE WHEN status='answered' THEN 1 ELSE 0 END) as answered_count,
			AVG(CASE WHEN answered_at IS NOT NULL THEN TIMESTAMPDIFF(SECOND, created_at, answered_at) ELSE NULL END) as avg_latency_sec
			FROM xalfred_inbox_requests 
			WHERE created_at >= ? AND created_at < ? 
			GROUP BY user_id 
			ORDER BY request_count DESC`
		args = []any{filter.StartTime, filter.EndTime}
	case "kind":
		query = `SELECT NULL as date, NULL as user_id, NULL as connector_id, kind, NULL as client_name,
			COUNT(*) as request_count, 
			SUM(CASE WHEN status='answered' THEN 1 ELSE 0 END) as answered_count,
			AVG(CASE WHEN answered_at IS NOT NULL THEN TIMESTAMPDIFF(SECOND, created_at, answered_at) ELSE NULL END) as avg_latency_sec
			FROM xalfred_inbox_requests 
			WHERE created_at >= ? AND created_at < ? 
			GROUP BY kind 
			ORDER BY request_count DESC`
		args = []any{filter.StartTime, filter.EndTime}
	case "connector":
		query = `SELECT NULL as date, NULL as user_id, connector_id, NULL as kind, NULL as client_name,
			COUNT(*) as request_count, 
			SUM(CASE WHEN status='answered' THEN 1 ELSE 0 END) as answered_count,
			AVG(CASE WHEN answered_at IS NOT NULL THEN TIMESTAMPDIFF(SECOND, created_at, answered_at) ELSE NULL END) as avg_latency_sec
			FROM xalfred_inbox_requests 
			WHERE created_at >= ? AND created_at < ? 
			GROUP BY connector_id 
			ORDER BY request_count DESC`
		args = []any{filter.StartTime, filter.EndTime}
	case "client":
		query = `SELECT NULL as date, NULL as user_id, NULL as connector_id, NULL as kind, c.client_name,
			COUNT(*) as request_count, 
			SUM(CASE WHEN r.status='answered' THEN 1 ELSE 0 END) as answered_count,
			AVG(CASE WHEN r.answered_at IS NOT NULL THEN TIMESTAMPDIFF(SECOND, r.created_at, r.answered_at) ELSE NULL END) as avg_latency_sec
			FROM xalfred_inbox_requests r
			JOIN xalfred_connectors c ON r.connector_id = c.id
			WHERE r.created_at >= ? AND r.created_at < ? 
			GROUP BY c.client_name 
			ORDER BY request_count DESC`
		args = []any{filter.StartTime, filter.EndTime}
	default:
		return nil, fmt.Errorf("invalid groupBy: %s", filter.GroupBy)
	}

	rows, err := m.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	
	out := []UsageStatRow{}
	for rows.Next() {
		var row UsageStatRow
		var date, userID, connectorID, kind, clientName sql.NullString
		var avgLatencySec sql.NullFloat64
		if err := rows.Scan(&date, &userID, &connectorID, &kind, &clientName, &row.RequestCount, &row.AnsweredCount, &avgLatencySec); err != nil {
			return nil, err
		}
		row.Date = strPtr(date)
		row.UserID = strPtr(userID)
		row.ConnectorID = strPtr(connectorID)
		row.Kind = strPtr(kind)
		row.ClientName = strPtr(clientName)
		if avgLatencySec.Valid {
			latencyMs := avgLatencySec.Float64 * 1000
			row.AvgLatencyMs = &latencyMs
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

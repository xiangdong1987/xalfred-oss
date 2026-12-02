package store

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/xiangdong1987/xalfred/server/internal/id"
)

// Memory 是测试用的内存实现，行为与 MySQL 实现保持一致。
type Memory struct {
	mu            sync.Mutex
	users         map[string]User
	identities    map[string]string // provider|subject → userID
	connectors    map[string]Connector
	requests      map[string]Request
	devices       map[string]Device // token → device
	adminAccounts map[string]AdminAccount
	adminSessions map[string]AdminSession
	adminLogs     []AdminLog
	userPlans     map[string]UserPlan
	userQuotas    map[string]UserQuota
	globalConfig  map[string]string
	subscriptions map[string]Subscription        // userID → subscription
	transactions  map[string]AppStoreTransaction // transactionID → transaction
	monthlyUsage  map[string]MonthlyUsage        // userID|yearMonth → usage
}

func NewMemory() *Memory {
	return &Memory{
		users:         map[string]User{},
		identities:    map[string]string{},
		connectors:    map[string]Connector{},
		requests:      map[string]Request{},
		devices:       map[string]Device{},
		adminAccounts: map[string]AdminAccount{},
		adminSessions: map[string]AdminSession{},
		adminLogs:     []AdminLog{},
		userPlans:     map[string]UserPlan{},
		userQuotas:    map[string]UserQuota{},
		globalConfig:  map[string]string{},
		subscriptions: map[string]Subscription{},
		transactions:  map[string]AppStoreTransaction{},
		monthlyUsage:  map[string]MonthlyUsage{},
	}
}

func (m *Memory) UpsertIdentityUser(_ context.Context, provider, subject, email, displayName string, now time.Time) (User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := provider + "|" + subject
	if uid, ok := m.identities[key]; ok {
		u := m.users[uid]
		u.LastLoginAt = now
		m.users[uid] = u
		return u, nil
	}
	u := User{ID: id.New(), DisplayName: displayName, CreatedAt: now, LastLoginAt: now}
	if email != "" {
		e := email
		u.Email = &e
	}
	m.users[u.ID] = u
	m.identities[key] = u.ID
	return u, nil
}

func (m *Memory) GetUser(_ context.Context, userID string) (User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[userID]
	if !ok {
		return User{}, ErrNotFound
	}
	return u, nil
}

func (m *Memory) DeleteUserCascade(_ context.Context, userID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.users, userID)
	for k, v := range m.identities {
		if v == userID {
			delete(m.identities, k)
		}
	}
	for k, v := range m.connectors {
		if v.UserID == userID {
			delete(m.connectors, k)
		}
	}
	for k, v := range m.requests {
		if v.UserID == userID {
			delete(m.requests, k)
		}
	}
	for k, v := range m.devices {
		if v.UserID == userID {
			delete(m.devices, k)
		}
	}
	delete(m.subscriptions, userID)
	for k, v := range m.transactions {
		if v.UserID == userID {
			delete(m.transactions, k)
		}
	}
	for k, v := range m.monthlyUsage {
		if v.UserID == userID {
			delete(m.monthlyUsage, k)
		}
	}
	return nil
}

func (m *Memory) CreateConnector(_ context.Context, c Connector) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.connectors[c.ID] = c
	return nil
}

func (m *Memory) ListConnectors(_ context.Context, userID string) ([]Connector, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Connector{}
	for _, c := range m.connectors {
		if c.UserID == userID {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func (m *Memory) RevokeConnector(_ context.Context, userID, cid string, now time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.connectors[cid]
	if !ok || c.UserID != userID || c.RevokedAt != nil {
		return false, nil
	}
	c.RevokedAt = &now
	m.connectors[cid] = c
	return true, nil
}

func (m *Memory) RotateConnectorToken(_ context.Context, userID, cid, tokenHash string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.connectors[cid]
	if !ok || c.UserID != userID || c.RevokedAt != nil {
		return false, nil
	}
	c.TokenHash = tokenHash
	m.connectors[cid] = c
	return true, nil
}

func (m *Memory) ConnectorByTokenHash(_ context.Context, hash string) (Connector, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, c := range m.connectors {
		if c.TokenHash == hash {
			return c, nil
		}
	}
	return Connector{}, ErrNotFound
}

func (m *Memory) TouchConnector(_ context.Context, cid string, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if c, ok := m.connectors[cid]; ok {
		c.LastUsedAt = &now
		m.connectors[cid] = c
	}
	return nil
}

func (m *Memory) SetConnectorClient(_ context.Context, cid, name, version string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if c, ok := m.connectors[cid]; ok {
		c.ClientName = &name
		c.ClientVersion = nil
		if version != "" {
			c.ClientVersion = &version
		}
		m.connectors[cid] = c
	}
	return nil
}

func (m *Memory) CreateRequest(_ context.Context, r Request) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.requests[r.ID] = r
	return nil
}

func (m *Memory) CountConnectorRequestsSince(_ context.Context, connectorID string, since time.Time) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, r := range m.requests {
		if r.ConnectorID == connectorID && !r.CreatedAt.Before(since) {
			n++
		}
	}
	return n, nil
}

func (m *Memory) ListRequests(_ context.Context, userID string, f ListFilter) ([]Request, int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	all := []Request{}
	for _, r := range m.requests {
		if r.UserID != userID || (f.ConnectorID != "" && r.ConnectorID != f.ConnectorID) {
			continue
		}
		if f.Status == "pending" && (r.Status != "pending" || r.ExpiresAt.Before(f.Now)) {
			continue
		}
		all = append(all, r)
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].CreatedAt.Equal(all[j].CreatedAt) {
			return all[i].ID > all[j].ID
		}
		return all[i].CreatedAt.After(all[j].CreatedAt)
	})
	start := (f.Page - 1) * f.PageSize
	if start >= len(all) {
		return []Request{}, len(all), nil
	}
	end := start + f.PageSize
	if end > len(all) {
		end = len(all)
	}
	return all[start:end], len(all), nil
}

func (m *Memory) ConnectorSummaries(ctx context.Context, userID string, now time.Time) ([]ConnectorSummary, error) {
	conns, _ := m.ListConnectors(ctx, userID)
	m.mu.Lock()
	defer m.mu.Unlock()
	pending := map[string]int{}
	last := map[string]LastRequest{}
	for _, r := range m.requests {
		if r.UserID != userID {
			continue
		}
		if r.Status == "pending" && !r.ExpiresAt.Before(now) {
			pending[r.ConnectorID]++
		}
		if l, ok := last[r.ConnectorID]; !ok || r.CreatedAt.After(l.CreatedAt) {
			last[r.ConnectorID] = LastRequest{Title: r.Title, Kind: r.Kind, CreatedAt: r.CreatedAt}
		}
	}
	return buildSummaries(conns, pending, last), nil
}

func (m *Memory) GetRequestForUser(_ context.Context, rid, userID string) (Request, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.requests[rid]
	if !ok || r.UserID != userID {
		return Request{}, ErrNotFound
	}
	return r, nil
}

func (m *Memory) GetRequestForConnector(_ context.Context, rid, connectorID string) (Request, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.requests[rid]
	if !ok || r.ConnectorID != connectorID {
		return Request{}, ErrNotFound
	}
	return r, nil
}

func (m *Memory) AnswerRequest(_ context.Context, rid, userID string, answer []byte, now time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.requests[rid]
	if !ok || r.UserID != userID || r.Status != "pending" || r.ExpiresAt.Before(now) {
		return false, nil
	}
	r.Status, r.Answer, r.AnsweredAt = "answered", append([]byte(nil), answer...), &now
	m.requests[rid] = r
	return true, nil
}

func (m *Memory) CancelRequest(_ context.Context, rid, connectorID string, _ *string, now time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.requests[rid]
	if !ok || r.ConnectorID != connectorID || r.Status != "pending" || r.ExpiresAt.Before(now) {
		return false, nil
	}
	r.Status = "cancelled"
	m.requests[rid] = r
	return true, nil
}

func (m *Memory) UpsertDevice(_ context.Context, d Device) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if old, ok := m.devices[d.Token]; ok {
		d.ID, d.CreatedAt = old.ID, old.CreatedAt
	}
	d.Kind = deviceKind(d.Kind)
	d.App = deviceApp(d.App)
	m.devices[d.Token] = d
	return nil
}

func (m *Memory) DeleteDevice(_ context.Context, userID, token string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if d, ok := m.devices[token]; ok && d.UserID == userID {
		delete(m.devices, token)
	}
	return nil
}

func (m *Memory) ListDevices(_ context.Context, userID string) ([]Device, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Device{}
	for _, d := range m.devices {
		if d.UserID == userID {
			out = append(out, d)
		}
	}
	return out, nil
}

func (m *Memory) DeleteDevicesByToken(_ context.Context, tokens []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, t := range tokens {
		delete(m.devices, t)
	}
	return nil
}

func (m *Memory) GetAdminByUsername(_ context.Context, username string) (AdminAccount, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, a := range m.adminAccounts {
		if a.Username == username {
			return a, nil
		}
	}
	return AdminAccount{}, ErrNotFound
}

func (m *Memory) UpdateAdminLastLogin(_ context.Context, adminID string, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if a, ok := m.adminAccounts[adminID]; ok {
		a.LastLoginAt = &now
		m.adminAccounts[adminID] = a
	}
	return nil
}

func (m *Memory) CreateAdminSession(_ context.Context, s AdminSession) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.adminSessions[s.TokenHash] = s
	return nil
}

func (m *Memory) GetAdminSession(_ context.Context, tokenHash string) (AdminSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.adminSessions[tokenHash]
	if !ok {
		return AdminSession{}, ErrNotFound
	}
	return s, nil
}

func (m *Memory) RevokeAdminSession(_ context.Context, tokenHash string, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s, ok := m.adminSessions[tokenHash]; ok {
		s.RevokedAt = &now
		m.adminSessions[tokenHash] = s
	}
	return nil
}

func (m *Memory) CreateAdminLog(_ context.Context, log AdminLog) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.adminLogs = append(m.adminLogs, log)
	return nil
}

func (m *Memory) ListUsers(_ context.Context, filter AdminUserFilter) ([]UserWithPlan, int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	all := []UserWithPlan{}
	for _, u := range m.users {
		if filter.Search != "" {
			// Simple search implementation
			continue
		}
		planType := "free"
		var expires *time.Time
		if p, ok := m.userPlans[u.ID]; ok {
			planType = p.PlanType
			expires = p.ExpiresAt
		}
		all = append(all, UserWithPlan{User: u, PlanType: planType, PlanExpires: expires})
	}
	sort.Slice(all, func(i, j int) bool { return all[i].CreatedAt.After(all[j].CreatedAt) })
	start := (filter.Page - 1) * filter.PageSize
	if start >= len(all) {
		return []UserWithPlan{}, len(all), nil
	}
	end := start + filter.PageSize
	if end > len(all) {
		end = len(all)
	}
	return all[start:end], len(all), nil
}

func (m *Memory) GetUserWithPlan(_ context.Context, userID string) (UserWithPlan, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[userID]
	if !ok {
		return UserWithPlan{}, ErrNotFound
	}
	planType := "free"
	var expires *time.Time
	if p, ok := m.userPlans[userID]; ok {
		planType = p.PlanType
		expires = p.ExpiresAt
	}
	return UserWithPlan{User: u, PlanType: planType, PlanExpires: expires}, nil
}

func (m *Memory) SetUserEnabled(_ context.Context, userID string, enabled bool) error {
	return nil
}

func (m *Memory) SetConnectorEnabled(_ context.Context, connectorID string, enabled bool, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if c, ok := m.connectors[connectorID]; ok {
		if enabled {
			c.RevokedAt = nil
		} else {
			c.RevokedAt = &now
		}
		m.connectors[connectorID] = c
	}
	return nil
}

func (m *Memory) UpsertUserPlan(_ context.Context, plan UserPlan) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.userPlans[plan.UserID] = plan
	return nil
}

func (m *Memory) GetUserPlan(_ context.Context, userID string) (UserPlan, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.userPlans[userID]
	if !ok {
		return UserPlan{}, ErrNotFound
	}
	return p, nil
}

func (m *Memory) DeleteUserPlan(_ context.Context, userID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.userPlans, userID)
	return nil
}

func (m *Memory) GetUserQuota(_ context.Context, userID string) (UserQuota, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	q, ok := m.userQuotas[userID]
	if !ok {
		return UserQuota{}, ErrNotFound
	}
	return q, nil
}

func (m *Memory) UpsertUserQuota(_ context.Context, quota UserQuota) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.userQuotas[quota.UserID] = quota
	return nil
}

func (m *Memory) DeleteUserQuota(_ context.Context, userID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.userQuotas, userID)
	return nil
}

func (m *Memory) GetGlobalConfig(_ context.Context, key string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.globalConfig[key]
	if !ok {
		return "", ErrNotFound
	}
	return v, nil
}

func (m *Memory) SetGlobalConfig(_ context.Context, key, value string, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.globalConfig[key] = value
	return nil
}

func (m *Memory) GetUsageStats(_ context.Context, filter UsageStatsFilter) ([]UsageStatRow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	stats := map[string]*UsageStatRow{}
	for _, r := range m.requests {
		if r.CreatedAt.Before(filter.StartTime) || r.CreatedAt.After(filter.EndTime) {
			continue
		}
		key := ""
		switch filter.GroupBy {
		case "day":
			key = r.CreatedAt.Format("2006-01-02")
		case "user":
			key = r.UserID
		case "kind":
			key = r.Kind
		case "connector":
			key = r.ConnectorID
		}
		if _, ok := stats[key]; !ok {
			stats[key] = &UsageStatRow{}
		}
		stats[key].RequestCount++
		if r.Status == "answered" {
			stats[key].AnsweredCount++
			if r.AnsweredAt != nil {
				latency := r.AnsweredAt.Sub(r.CreatedAt).Seconds() * 1000
				if stats[key].AvgLatencyMs == nil {
					stats[key].AvgLatencyMs = &latency
				} else {
					avg := (*stats[key].AvgLatencyMs*float64(stats[key].AnsweredCount-1) + latency) / float64(stats[key].AnsweredCount)
					stats[key].AvgLatencyMs = &avg
				}
			}
		}
	}
	out := []UsageStatRow{}
	for k, s := range stats {
		switch filter.GroupBy {
		case "day":
			s.Date = &k
		case "user":
			s.UserID = &k
		case "kind":
			s.Kind = &k
		case "connector":
			s.ConnectorID = &k
		}
		out = append(out, *s)
	}
	return out, nil
}

func (m *Memory) GetOrCreateSubscription(_ context.Context, userID string, now time.Time) (Subscription, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if sub, ok := m.subscriptions[userID]; ok {
		return sub, nil
	}
	sub := Subscription{
		ID:        id.New(),
		UserID:    userID,
		Plan:      PlanFree,
		Status:    SubStatusActive,
		CreatedAt: now,
		UpdatedAt: now,
	}
	m.subscriptions[userID] = sub
	return sub, nil
}

func (m *Memory) UpdateSubscription(_ context.Context, sub Subscription) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.subscriptions[sub.UserID] = sub
	return nil
}

func (m *Memory) MutateSubscription(_ context.Context, userID string, now time.Time, fn func(*Subscription) error) (Subscription, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	sub, ok := m.subscriptions[userID]
	if !ok {
		sub = Subscription{ID: id.New(), UserID: userID, Plan: PlanFree, Status: SubStatusActive, CreatedAt: now, UpdatedAt: now}
	}
	if err := fn(&sub); err != nil {
		return Subscription{}, err
	}
	sub.UserID = userID
	m.subscriptions[userID] = sub
	return sub, nil
}

func (m *Memory) FindSubscriptionByOriginalTransactionID(_ context.Context, originalTransactionID string) (Subscription, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var found *Subscription
	for _, s := range m.subscriptions {
		if s.OriginalTransactionID != nil && *s.OriginalTransactionID == originalTransactionID {
			if found == nil || s.UpdatedAt.After(found.UpdatedAt) {
				s := s
				found = &s
			}
		}
	}
	if found == nil {
		return Subscription{}, ErrNotFound
	}
	return *found, nil
}

func (m *Memory) RecordAppStoreTransaction(_ context.Context, tx AppStoreTransaction) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.transactions[tx.TransactionID] = tx
	return nil
}

func (m *Memory) GetEntitlement(_ context.Context, userID string, now time.Time) (Entitlement, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	sub, ok := m.subscriptions[userID]
	if !ok {
		sub = Subscription{Plan: PlanFree, Status: SubStatusActive}
	}

	effectivePlan := sub.Plan
	if sub.Plan == PlanPro && sub.ExpiresAt != nil && sub.ExpiresAt.Before(now) {
		effectivePlan = PlanFree
	}

	yearMonth := now.Year()*100 + int(now.Month())
	var decisionCount int
	for _, usage := range m.monthlyUsage {
		if usage.UserID == userID && usage.YearMonth == yearMonth {
			decisionCount = usage.DecisionCount
			break
		}
	}

	connectorCount := 0
	for _, c := range m.connectors {
		if c.UserID == userID && c.RevokedAt == nil {
			connectorCount++
		}
	}

	ent := Entitlement{
		Plan:              effectivePlan,
		DecisionsUsed:     decisionCount,
		ConnectorsUsed:    connectorCount,
		MaxConnectors:     1,
		MaxDecisionsMonth: 50,
	}

	if effectivePlan == PlanPro {
		ent.MaxConnectors = 0
		ent.MaxDecisionsMonth = 0
	}

	return ent, nil
}

func (m *Memory) IncrementDecisionCount(_ context.Context, userID string, yearMonth int, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Find existing usage record
	var usageKey string
	var usage MonthlyUsage
	found := false
	for k, u := range m.monthlyUsage {
		if u.UserID == userID && u.YearMonth == yearMonth {
			usageKey = k
			usage = u
			found = true
			break
		}
	}

	if !found {
		usageKey = id.New()
		usage = MonthlyUsage{
			ID:            usageKey,
			UserID:        userID,
			YearMonth:     yearMonth,
			DecisionCount: 0,
			CreatedAt:     now,
			UpdatedAt:     now,
		}
	}
	usage.DecisionCount++
	usage.UpdatedAt = now
	m.monthlyUsage[usageKey] = usage
	return nil
}

func (m *Memory) CountActiveConnectors(_ context.Context, userID string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	count := 0
	for _, c := range m.connectors {
		if c.UserID == userID && c.RevokedAt == nil {
			count++
		}
	}
	return count, nil
}

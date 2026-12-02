// Package service 编排 XAlfred 的业务：登录建号、连接器、收件箱、推送设备。HTTP API 与 MCP 共用。
package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/xiangdong1987/xalfred/server/internal/id"
	"github.com/xiangdong1987/xalfred/server/internal/inbox"
	"github.com/xiangdong1987/xalfred/server/internal/store"
)

const (
	ConnectorTokenPrefix = "xac_"
	rateLimitPerHour     = 60
	maxWaitSeconds       = 25
	defaultPollInterval  = 2 * time.Second
	connectorNameMax     = 60
)

var (
	ErrRateLimited        = errors.New("频率超限：每个连接器每小时最多 60 条请求")
	ErrNotAnswerable      = errors.New("该请求不可回答（通知、已处理、已过期或已撤回）")
	ErrUnauthorized       = errors.New("连接器令牌无效或已吊销")
	ErrConnectorQuota     = errors.New("连接器数量已达上限。免费版限 1 个连接器，升级 Pro 版可创建无限连接器")
	ErrDecisionQuota      = errors.New("本月决策配额已用完。免费版每月限 50 次决策（ask/choose/approve），升级 Pro 版可无限使用")
)

const (
	freeMaxConnectors     = 1
	freeMaxDecisionsMonth = 50
)

// ValidationError 表示入参不合法，HTTP 转 400、MCP 转 isError。
type ValidationError struct{ Msg string }

func (e ValidationError) Error() string { return e.Msg }

// Pusher 在请求创建后发推送、在待处理数变化后刷新手表复杂功能；实现必须自己处理异步与失败，不得阻塞或返回错误。
type Pusher interface {
	NotifyCreated(req store.Request, connectorName string)
	NotifyChanged(userID string)
}

// Callbacker 在请求被回答后通知创建方留下的 callbackUrl；同样必须异步、不返回错误。
type Callbacker interface {
	Deliver(req store.Request)
}

type nopCallbacker struct{}

func (nopCallbacker) Deliver(store.Request) {}

type NopPusher struct{}

func (NopPusher) NotifyCreated(store.Request, string) {}
func (NopPusher) NotifyChanged(string)                {}

type Service struct {
	st              store.Store
	pusher          Pusher
	now             func() time.Time
	PollInterval    time.Duration
	BillingEnforced bool // 是否强制执行配额限制
	// Callbacks 默认不投递；main 里换成 webhook.Sender。
	Callbacks Callbacker
	// AppStore 校验 StoreKit 交易与 Apple 通知；为 nil 时订阅接口返回 503。
	AppStore AppStoreVerifier
}

func New(st store.Store, pusher Pusher, now func() time.Time) *Service {
	if pusher == nil {
		pusher = NopPusher{}
	}
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	return &Service{st: st, pusher: pusher, now: now, PollInterval: defaultPollInterval, Callbacks: nopCallbacker{}, BillingEnforced: false}
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// withDisplay 给创建方（MCP）看的状态：含 expired、cancelled。
func withDisplay(r store.Request, now time.Time) store.Request {
	r.Status = inbox.DisplayStatus(r.Status, r.ExpiresAt, now)
	return r
}

// forApp 给 App 接口看的状态：cancelled 先按 expired 返回，兼容不认识新状态的老版本 App。
func forApp(r store.Request, now time.Time) store.Request {
	r = withDisplay(r, now)
	r.Status = inbox.AppStatus(r.Status)
	return r
}

// CancelConflictError 请求已不在待回答状态，无法撤回；Status 为当前展示状态。
type CancelConflictError struct{ Status string }

func (e CancelConflictError) Error() string {
	return "只能撤回待回答的请求，当前状态: " + e.Status
}

func (s *Service) Login(ctx context.Context, provider, subject, email, displayName string) (store.User, error) {
	return s.st.UpsertIdentityUser(ctx, provider, subject, email, strings.TrimSpace(displayName), s.now())
}

func (s *Service) GetUser(ctx context.Context, userID string) (store.User, error) {
	return s.st.GetUser(ctx, userID)
}

func (s *Service) DeleteAccount(ctx context.Context, userID string) error {
	return s.st.DeleteUserCascade(ctx, userID)
}

// CreateConnector 返回连接器与一次性明文令牌（库里只存 sha256）。
func (s *Service) CreateConnector(ctx context.Context, userID, name string) (store.Connector, string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > connectorNameMax {
		return store.Connector{}, "", ValidationError{"name 必须是 1~60 字"}
	}
	
	// 检查连接器配额
	if s.BillingEnforced {
		ent, err := s.st.GetEntitlement(ctx, userID, s.now())
		if err != nil {
			return store.Connector{}, "", err
		}
		if ent.MaxConnectors > 0 && ent.ConnectorsUsed >= ent.MaxConnectors {
			return store.Connector{}, "", ErrConnectorQuota
		}
	}
	
	token, err := newConnectorToken()
	if err != nil {
		return store.Connector{}, "", err
	}
	c := store.Connector{ID: id.New(), UserID: userID, Name: name, TokenHash: hashToken(token), CreatedAt: s.now()}
	if err := s.st.CreateConnector(ctx, c); err != nil {
		return store.Connector{}, "", err
	}
	return c, token, nil
}

func newConnectorToken() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return ConnectorTokenPrefix + hex.EncodeToString(raw), nil
}

// RotateConnectorToken 为未吊销的连接器重新生成令牌：连接器 ID、名字、客户端识别和历史记录都保留，
// 旧令牌立即失效。返回更新后的连接器与一次性明文令牌；不存在、非本人或已吊销返回 store.ErrNotFound。
func (s *Service) RotateConnectorToken(ctx context.Context, userID, connectorID string) (store.Connector, string, error) {
	token, err := newConnectorToken()
	if err != nil {
		return store.Connector{}, "", err
	}
	hash := hashToken(token)
	ok, err := s.st.RotateConnectorToken(ctx, userID, connectorID, hash)
	if err != nil {
		return store.Connector{}, "", err
	}
	if !ok {
		return store.Connector{}, "", store.ErrNotFound
	}
	c, err := s.st.ConnectorByTokenHash(ctx, hash)
	if err != nil {
		return store.Connector{}, "", err
	}
	return c, token, nil
}

func (s *Service) ListConnectors(ctx context.Context, userID string) ([]store.Connector, error) {
	return s.st.ListConnectors(ctx, userID)
}

func (s *Service) RevokeConnector(ctx context.Context, userID, connectorID string) error {
	ok, err := s.st.RevokeConnector(ctx, userID, connectorID, s.now())
	if err != nil {
		return err
	}
	if !ok {
		return store.ErrNotFound
	}
	return nil
}

func (s *Service) ResolveConnector(ctx context.Context, token string) (store.Connector, error) {
	if !strings.HasPrefix(token, ConnectorTokenPrefix) {
		return store.Connector{}, ErrUnauthorized
	}
	c, err := s.st.ConnectorByTokenHash(ctx, hashToken(token))
	if errors.Is(err, store.ErrNotFound) || (err == nil && c.RevokedAt != nil) {
		return store.Connector{}, ErrUnauthorized
	}
	if err != nil {
		return store.Connector{}, err
	}
	_ = s.st.TouchConnector(ctx, c.ID, s.now())
	return c, nil
}

// RecordConnectorClient 在 MCP initialize 时记下客户端自报的 clientInfo（如 claude-code、cursor、codex），
// 供 App 区分不同 AI 客户端。名字为空、或与已存的完全相同时不写库。
func (s *Service) RecordConnectorClient(ctx context.Context, conn store.Connector, name, version string) error {
	name = clipRunes(strings.TrimSpace(name), 64)
	version = clipRunes(strings.TrimSpace(version), 32)
	if name == "" {
		return nil
	}
	if conn.ClientName != nil && *conn.ClientName == name {
		old := ""
		if conn.ClientVersion != nil {
			old = *conn.ClientVersion
		}
		if old == version {
			return nil
		}
	}
	return s.st.SetConnectorClient(ctx, conn.ID, name, version)
}

func clipRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

func (s *Service) CreateRequest(ctx context.Context, conn store.Connector, in inbox.CreateInput) (store.Request, error) {
	n, err := inbox.ValidateCreate(in)
	if err != nil {
		return store.Request{}, ValidationError{err.Error()}
	}
	now := s.now()
	
	// 检查每小时频率限制（所有类型）
	count, err := s.st.CountConnectorRequestsSince(ctx, conn.ID, now.Add(-time.Hour))
	if err != nil {
		return store.Request{}, err
	}
	if count >= rateLimitPerHour {
		return store.Request{}, ErrRateLimited
	}
	
	// 检查决策配额（仅 ask/choose/approve，不含 notify）
	if s.BillingEnforced && n.Kind != inbox.KindNotify {
		ent, err := s.st.GetEntitlement(ctx, conn.UserID, now)
		if err != nil {
			return store.Request{}, err
		}
		if ent.MaxDecisionsMonth > 0 && ent.DecisionsUsed >= ent.MaxDecisionsMonth {
			return store.Request{}, ErrDecisionQuota
		}
	}
	
	status := inbox.StatusPending
	if n.Kind == inbox.KindNotify {
		status = inbox.StatusDone
	}
	r := store.Request{
		ID: id.New(), UserID: conn.UserID, ConnectorID: conn.ID, Kind: string(n.Kind), Title: n.Title, Body: n.Body,
		Options: n.Options, Action: n.Action, Status: status, CreatedAt: now, CallbackURL: n.CallbackURL,
		ExpiresAt: now.Add(time.Duration(n.ExpiresInMinutes) * time.Minute),
	}
	if err := s.st.CreateRequest(ctx, r); err != nil {
		return store.Request{}, err
	}
	
	// 增加决策计数（仅决策类请求）
	if n.Kind != inbox.KindNotify {
		yearMonth := now.Year()*100 + int(now.Month())
		_ = s.st.IncrementDecisionCount(ctx, conn.UserID, yearMonth, now)
	}
	
	s.pusher.NotifyCreated(r, conn.Name)
	return r, nil
}

// GetRequest 取本人的单条请求（点开推送跳详情用），status 为展示状态（含 expired）。
func (s *Service) GetRequest(ctx context.Context, userID, requestID string) (store.Request, error) {
	r, err := s.st.GetRequestForUser(ctx, requestID, userID)
	if err != nil {
		return store.Request{}, err
	}
	return forApp(r, s.now()), nil
}

// Cancel 创建方撤回自己仍待回答的请求。已撤回的再撤视为成功（幂等）；
// 其他连接器的请求按不存在处理；已回答/已过期/已完成返回 CancelConflictError。
// 撤回不发提醒推送、不占建请求限流和月度决策数，只静默刷新手表复杂功能的待处理数。
func (s *Service) Cancel(ctx context.Context, conn store.Connector, requestID string, reason *string) (store.Request, error) {
	reason, err := inbox.ValidateCancelReason(reason)
	if err != nil {
		return store.Request{}, ValidationError{err.Error()}
	}
	for attempt := 0; ; attempt++ {
		r, err := s.st.GetRequestForConnector(ctx, requestID, conn.ID)
		if err != nil {
			return store.Request{}, err
		}
		now := s.now()
		r = withDisplay(r, now)
		switch r.Status {
		case inbox.StatusCancelled:
			return r, nil
		case inbox.StatusPending:
		default:
			return store.Request{}, CancelConflictError{r.Status}
		}
		ok, err := s.st.CancelRequest(ctx, requestID, conn.ID, reason, now)
		if err != nil {
			return store.Request{}, err
		}
		if ok {
			r.Status = inbox.StatusCancelled
			s.pusher.NotifyChanged(conn.UserID)
			return r, nil
		}
		if attempt > 0 { // 条件更新连续失败：并发下状态刚变，重读一次已足够判定
			return store.Request{}, CancelConflictError{r.Status}
		}
		// 与回答/过期并发：重读一次，按最新状态给出结果。
	}
}

func (s *Service) Answer(ctx context.Context, userID, requestID string, raw map[string]any) (store.Request, error) {
	r, err := s.st.GetRequestForUser(ctx, requestID, userID)
	if err != nil {
		return store.Request{}, err
	}
	now := s.now()
	if !inbox.Answerable(inbox.Kind(r.Kind), r.Status, r.ExpiresAt, now) {
		return store.Request{}, ErrNotAnswerable
	}
	ans, err := inbox.ValidateAnswer(inbox.Kind(r.Kind), r.Options, raw)
	if err != nil {
		return store.Request{}, ValidationError{err.Error()}
	}
	b, _ := json.Marshal(ans)
	ok, err := s.st.AnswerRequest(ctx, requestID, userID, b, now)
	if err != nil {
		return store.Request{}, err
	}
	if !ok {
		return store.Request{}, ErrNotAnswerable
	}
	r.Status, r.Answer, r.AnsweredAt = inbox.StatusAnswered, b, &now
	s.pusher.NotifyChanged(userID)
	if r.CallbackURL != nil {
		s.Callbacks.Deliver(r)
	}
	return r, nil
}

// GetReply 轮询本连接器创建的请求；非 pending 立即返回，到等待上限仍 pending 就返回 pending。
func (s *Service) GetReply(ctx context.Context, conn store.Connector, requestID string, waitSeconds int) (store.Request, error) {
	waitSeconds = max(0, min(waitSeconds, maxWaitSeconds))
	deadline := time.Now().Add(time.Duration(waitSeconds) * time.Second)
	for {
		r, err := s.st.GetRequestForConnector(ctx, requestID, conn.ID)
		if err != nil {
			return store.Request{}, err
		}
		r = withDisplay(r, s.now())
		left := time.Until(deadline)
		if r.Status != inbox.StatusPending || left <= 0 {
			return r, nil
		}
		select {
		case <-ctx.Done():
			return r, nil
		case <-time.After(min(s.PollInterval, left)):
		}
	}
}

func (s *Service) List(ctx context.Context, userID string, f store.ListFilter) ([]store.Request, int, error) {
	f.Now = s.now()
	items, total, err := s.st.ListRequests(ctx, userID, f)
	for i := range items {
		items[i] = forApp(items[i], f.Now)
	}
	return items, total, err
}

func (s *Service) Summaries(ctx context.Context, userID string) ([]store.ConnectorSummary, error) {
	return s.st.ConnectorSummaries(ctx, userID, s.now())
}

// appNameRe 推送设备的 app 名：小写字母、数字、连字符，最长 16（与 push_devices.app 列宽一致）。
var appNameRe = regexp.MustCompile(`^[a-z0-9-]{1,16}$`)

// RegisterDevice kind 为空按 alert（iPhone 通知）；widget 是手表复杂功能的 WidgetKit 推送 token。
// app 为空按 alfred；XAlfred 的推送只发给 alfred 设备。
func (s *Service) RegisterDevice(ctx context.Context, userID, token, environment, kind, app string) error {
	token = strings.TrimSpace(token)
	if token == "" || len(token) > 191 {
		return ValidationError{"token 必填"}
	}
	if environment != "production" && environment != "sandbox" {
		return ValidationError{"environment 必须是 production 或 sandbox"}
	}
	if kind == "" {
		kind = store.DeviceKindAlert
	}
	if kind != store.DeviceKindAlert && kind != store.DeviceKindWidget {
		return ValidationError{"kind 必须是 alert 或 widget"}
	}
	if app == "" {
		app = store.AppAlfred
	}
	if !appNameRe.MatchString(app) {
		return ValidationError{"app 只能含小写字母、数字和连字符，长度 1-16"}
	}
	now := s.now()
	return s.st.UpsertDevice(ctx, store.Device{ID: id.New(), UserID: userID, Token: token, Environment: environment, Kind: kind, App: app, CreatedAt: now, LastSeenAt: now})
}

func (s *Service) DeleteDevice(ctx context.Context, userID, token string) error {
	return s.st.DeleteDevice(ctx, userID, token)
}

// GetEntitlement 返回用户当前权益
func (s *Service) GetEntitlement(ctx context.Context, userID string) (store.Entitlement, error) {
	return s.st.GetEntitlement(ctx, userID, s.now())
}

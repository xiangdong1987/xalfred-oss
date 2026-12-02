// Package store 定义 XAlfred 的持久化接口与模型；MySQL 实现见 mysql.go，测试用内存实现见 memory.go。
package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

var ErrNotFound = errors.New("not found")

type User struct {
	ID          string    `json:"id"`
	DisplayName string    `json:"displayName"`
	Email       *string   `json:"email"`
	CreatedAt   time.Time `json:"createdAt"`
	LastLoginAt time.Time `json:"lastLoginAt"`
}

type Connector struct {
	ID         string     `json:"id"`
	UserID     string     `json:"-"`
	Name       string     `json:"name"`
	TokenHash  string     `json:"-"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsedAt *time.Time `json:"lastUsedAt"`
	RevokedAt  *time.Time `json:"revokedAt"`
	// ClientName / ClientVersion 来自 MCP initialize 的 clientInfo；从未握手过（如直接 tools/call 的自建 Bot）为 nil。
	ClientName    *string `json:"clientName"`
	ClientVersion *string `json:"clientVersion"`
}

type Request struct {
	ID          string          `json:"id"`
	UserID      string          `json:"-"`
	ConnectorID string          `json:"connectorId"`
	Kind        string          `json:"kind"`
	Title       string          `json:"title"`
	Body        *string         `json:"body"`
	Options     []string        `json:"options"`
	Action      *string         `json:"action"`
	Status      string          `json:"status"`
	Answer      json.RawMessage `json:"answer"`
	CreatedAt   time.Time       `json:"createdAt"`
	AnsweredAt  *time.Time      `json:"answeredAt"`
	ExpiresAt   time.Time       `json:"expiresAt"`
	// CallbackURL 回答后要通知的地址（只给创建方用，不出现在 App 接口里）。
	CallbackURL *string `json:"-"`
}

type LastRequest struct {
	Title     string    `json:"title"`
	Kind      string    `json:"kind"`
	CreatedAt time.Time `json:"createdAt"`
}

type ConnectorSummary struct {
	ConnectorID  string       `json:"connectorId"`
	Name         string       `json:"name"`
	Revoked      bool         `json:"revoked"`
	ClientName   *string      `json:"clientName"`
	PendingCount int          `json:"pendingCount"`
	LastRequest  *LastRequest `json:"lastRequest"`
}

const (
	DeviceKindAlert  = "alert"
	DeviceKindWidget = "widget"
)

type Device struct {
	ID          string
	UserID      string
	Token       string
	Environment string
	Kind        string // DeviceKindAlert / DeviceKindWidget；空按 alert 处理
	App         string // 哪个 App 的设备；空按 alfred 处理
	CreatedAt   time.Time
	LastSeenAt  time.Time
}

// Plan 用户订阅计划
type Plan string

const (
	PlanFree Plan = "free"
	PlanPro  Plan = "pro"
)

// SubscriptionStatus 订阅状态
type SubscriptionStatus string

const (
	SubStatusActive    SubscriptionStatus = "active"
	SubStatusExpired   SubscriptionStatus = "expired"
	SubStatusCancelled SubscriptionStatus = "cancelled"
)

// Subscription 用户订阅记录
type Subscription struct {
	ID                    string
	UserID                string
	Plan                  Plan
	Status                SubscriptionStatus
	OriginalTransactionID *string
	ProductID             *string
	ExpiresAt             *time.Time
	AutoRenewing          *bool
	Environment           *string
	CreatedAt             time.Time
	UpdatedAt             time.Time
}

// AppStoreTransaction App Store 交易记录
type AppStoreTransaction struct {
	ID                    string
	UserID                string
	OriginalTransactionID string
	TransactionID         string
	ProductID             string
	PurchaseDate          time.Time
	ExpiresDate           *time.Time
	Environment           string
	NotificationType      *string
	Subtype               *string
	ReceivedAt            time.Time
}

// MonthlyUsage 每月配额使用记录
type MonthlyUsage struct {
	ID            string
	UserID        string
	YearMonth     int // YYYYMM
	DecisionCount int
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// Entitlement 用户权益（从 Subscription 计算得出的当前权益）
type Entitlement struct {
	Plan              Plan `json:"plan"`
	MaxConnectors     int  `json:"maxConnectors"`     // 0 = 无限
	MaxDecisionsMonth int  `json:"maxDecisionsMonth"` // 0 = 无限（但仍受每小时 60 条反刷屏限制）
	DecisionsUsed     int  `json:"decisionsUsed"`     // 本月已用决策数
	ConnectorsUsed    int  `json:"connectorsUsed"`    // 当前连接器数
}

// ListFilter Status 为 "pending"（排除已过期）或 "all"。
type ListFilter struct {
	Status      string
	ConnectorID string
	Page        int
	PageSize    int
	Now         time.Time
}

type Store interface {
	UpsertIdentityUser(ctx context.Context, provider, subject, email, displayName string, now time.Time) (User, error)
	GetUser(ctx context.Context, userID string) (User, error)
	DeleteUserCascade(ctx context.Context, userID string) error

	CreateConnector(ctx context.Context, c Connector) error
	ListConnectors(ctx context.Context, userID string) ([]Connector, error)
	RevokeConnector(ctx context.Context, userID, id string, now time.Time) (bool, error)
	ConnectorByTokenHash(ctx context.Context, hash string) (Connector, error)
	// RotateConnectorToken 给未吊销的连接器换令牌哈希（旧令牌随即失效，记录保留）；不存在/非本人/已吊销返回 false。
	RotateConnectorToken(ctx context.Context, userID, id, tokenHash string) (bool, error)
	TouchConnector(ctx context.Context, id string, now time.Time) error
	// SetConnectorClient 记录客户端身份；version 为空存 NULL。
	SetConnectorClient(ctx context.Context, id, name, version string) error

	CreateRequest(ctx context.Context, r Request) error
	CountConnectorRequestsSince(ctx context.Context, connectorID string, since time.Time) (int, error)
	ListRequests(ctx context.Context, userID string, f ListFilter) ([]Request, int, error)
	ConnectorSummaries(ctx context.Context, userID string, now time.Time) ([]ConnectorSummary, error)
	GetRequestForUser(ctx context.Context, id, userID string) (Request, error)
	GetRequestForConnector(ctx context.Context, id, connectorID string) (Request, error)
	// AnswerRequest 条件更新：仅当 status=pending 且未过期时写入，返回是否写入成功。
	AnswerRequest(ctx context.Context, id, userID string, answer []byte, now time.Time) (bool, error)
	// CancelRequest 条件更新：仅当属于该连接器、status=pending 且未过期时改为 cancelled，返回是否写入成功。
	CancelRequest(ctx context.Context, id, connectorID string, reason *string, now time.Time) (bool, error)

	UpsertDevice(ctx context.Context, d Device) error
	DeleteDevice(ctx context.Context, userID, token string) error
	ListDevices(ctx context.Context, userID string) ([]Device, error)
	DeleteDevicesByToken(ctx context.Context, tokens []string) error

	// Admin operations
	GetAdminByUsername(ctx context.Context, username string) (AdminAccount, error)
	UpdateAdminLastLogin(ctx context.Context, adminID string, now time.Time) error
	CreateAdminSession(ctx context.Context, s AdminSession) error
	GetAdminSession(ctx context.Context, tokenHash string) (AdminSession, error)
	RevokeAdminSession(ctx context.Context, tokenHash string, now time.Time) error
	CreateAdminLog(ctx context.Context, log AdminLog) error

	ListUsers(ctx context.Context, filter AdminUserFilter) ([]UserWithPlan, int, error)
	GetUserWithPlan(ctx context.Context, userID string) (UserWithPlan, error)
	SetUserEnabled(ctx context.Context, userID string, enabled bool) error
	SetConnectorEnabled(ctx context.Context, connectorID string, enabled bool, now time.Time) error

	UpsertUserPlan(ctx context.Context, plan UserPlan) error
	GetUserPlan(ctx context.Context, userID string) (UserPlan, error)
	DeleteUserPlan(ctx context.Context, userID string) error

	GetUserQuota(ctx context.Context, userID string) (UserQuota, error)
	UpsertUserQuota(ctx context.Context, quota UserQuota) error
	DeleteUserQuota(ctx context.Context, userID string) error

	GetGlobalConfig(ctx context.Context, key string) (string, error)
	SetGlobalConfig(ctx context.Context, key, value string, now time.Time) error

	GetUsageStats(ctx context.Context, filter UsageStatsFilter) ([]UsageStatRow, error)
	// Subscriptions and quotas
	GetOrCreateSubscription(ctx context.Context, userID string, now time.Time) (Subscription, error)
	UpdateSubscription(ctx context.Context, sub Subscription) error
	// MutateSubscription 在行锁内读出用户订阅（没有就建 free）、交给 fn 修改并写回；fn 返回错误则不写。
	// App 上报和 Apple 通知可能并发到达，靠它避免互相覆盖。
	MutateSubscription(ctx context.Context, userID string, now time.Time, fn func(*Subscription) error) (Subscription, error)
	// FindSubscriptionByOriginalTransactionID 按 App Store 原始交易 ID 找订阅（通知没带 appAccountToken 时反查用户）；没有返回 ErrNotFound。
	FindSubscriptionByOriginalTransactionID(ctx context.Context, originalTransactionID string) (Subscription, error)
	RecordAppStoreTransaction(ctx context.Context, tx AppStoreTransaction) error
	GetEntitlement(ctx context.Context, userID string, now time.Time) (Entitlement, error)
	IncrementDecisionCount(ctx context.Context, userID string, yearMonth int, now time.Time) error
	CountActiveConnectors(ctx context.Context, userID string) (int, error)
}

// AppAlfred 是 XAlfred 自己的设备（默认，老设备都是）；其他 App 用各自的名字。
const AppAlfred = "alfred"

// deviceApp 空按 alfred 处理（老客户端不传 app）。
func deviceApp(a string) string {
	if a == "" {
		return AppAlfred
	}
	return a
}

func deviceKind(k string) string {
	if k == "" {
		return DeviceKindAlert
	}
	return k
}

type AdminAccount struct {
	ID           string
	Username     string
	PasswordHash string
	CreatedAt    time.Time
	LastLoginAt  *time.Time
	Enabled      bool
}

type AdminSession struct {
	ID        string
	AdminID   string
	TokenHash string
	CreatedAt time.Time
	ExpiresAt time.Time
	RevokedAt *time.Time
}

type AdminLog struct {
	ID         string
	AdminID    string
	Action     string
	TargetType *string
	TargetID   *string
	Details    *string
	IPAddress  *string
	CreatedAt  time.Time
}

type UserPlan struct {
	ID                            string
	UserID                        string
	PlanType                      string
	GrantedBy                     *string
	GrantedAt                     time.Time
	ExpiresAt                     *time.Time
	StoreKitTransactionID         *string
	StoreKitOriginalTransactionID *string
	Notes                         *string
}

type UserQuota struct {
	UserID          string
	MaxConnectors   *int
	MonthlyRequests *int
	Notes           *string
	UpdatedAt       time.Time
}

type UserWithPlan struct {
	User
	PlanType    string
	PlanExpires *time.Time
}

type AdminUserFilter struct {
	Search   string
	Page     int
	PageSize int
}

type UsageStatsFilter struct {
	StartTime time.Time
	EndTime   time.Time
	GroupBy   string
}

type UsageStatRow struct {
	Date          *string
	UserID        *string
	ConnectorID   *string
	Kind          *string
	ClientName    *string
	RequestCount  int
	AnsweredCount int
	AvgLatencyMs  *float64
}

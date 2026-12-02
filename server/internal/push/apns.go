package push

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/xiangdong1987/xalfred/server/internal/store"
)

const (
	productionHost   = "https://api.push.apple.com"
	sandboxHost      = "https://api.sandbox.push.apple.com"
	providerTokenTTL = 50 * time.Minute // Apple 要求 < 1 小时
	sendTimeout      = 15 * time.Second
)

type Config struct {
	KeyID    string
	TeamID   string
	KeyP8    string // PEM，环境变量里的 \n 由调用方还原
	BundleID string
	// WidgetTopic 手表复杂功能的推送 topic；空则用 <BundleID>.watchkitapp.push-type.widgets。
	WidgetTopic string
	// 测试用：覆盖 Apple 主机。
	ProductionHost string
	SandboxHost    string
}

// DeviceStore 推送只需要的那部分存储能力。
type DeviceStore interface {
	ListDevices(ctx context.Context, userID string) ([]store.Device, error)
	DeleteDevicesByToken(ctx context.Context, tokens []string) error
}

type Result struct {
	Token       string
	Status      int
	Reason      string
	Delivered   bool
	ShouldPrune bool
}

type APNs struct {
	cfg    Config
	key    *ecdsa.PrivateKey
	ds     DeviceStore
	Client *http.Client

	mu        sync.Mutex
	token     string
	tokenExp  time.Time
	waitGroup sync.WaitGroup
}

// NewAPNs 配置不全返回 (nil, nil) 表示推送关闭；私钥解析失败返回错误。
func NewAPNs(cfg Config, ds DeviceStore) (*APNs, error) {
	if cfg.KeyID == "" || cfg.TeamID == "" || cfg.KeyP8 == "" {
		return nil, nil
	}
	key, err := parseKey(cfg.KeyP8)
	if err != nil {
		return nil, err
	}
	if cfg.ProductionHost == "" {
		cfg.ProductionHost = productionHost
	}
	if cfg.SandboxHost == "" {
		cfg.SandboxHost = sandboxHost
	}
	if cfg.WidgetTopic == "" {
		cfg.WidgetTopic = cfg.BundleID + ".watchkitapp.push-type.widgets"
	}
	return &APNs{cfg: cfg, key: key, ds: ds, Client: &http.Client{Timeout: 10 * time.Second}}, nil
}

func parseKey(p8 string) (*ecdsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(p8))
	if block == nil {
		return nil, errors.New("APNs key: invalid PEM")
	}
	k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	ec, ok := k.(*ecdsa.PrivateKey)
	if !ok {
		return nil, errors.New("APNs key: not an ECDSA key")
	}
	return ec, nil
}

// widgetPayload 让 WidgetKit 重新跑 timeline（复杂功能自己去拉待处理数）。
var widgetPayload = []byte(`{"aps":{"content-changed":true}}`)

// NotifyCreated 实现 service.Pusher：异步发送，不阻塞请求创建。
// iPhone 收可操作通知；手表复杂功能始终刷新（包括 notify），确保显示最新待处理数。
func (a *APNs) NotifyCreated(r store.Request, connectorName string) {
	body, _ := json.Marshal(BuildPayload(r, connectorName))
	a.async(r.UserID, "request="+r.ID, func(d store.Device) []byte {
		if !isAlfred(d) {
			return nil
		}
		if d.Kind == store.DeviceKindWidget {
			return widgetPayload
		}
		return body
	})
}

// NotifyChanged 实现 service.Pusher：待处理数变了（如已作答），只刷新手表复杂功能。
func (a *APNs) NotifyChanged(userID string) {
	a.async(userID, "changed", func(d store.Device) []byte {
		if !isAlfred(d) {
			return nil
		}
		if d.Kind == store.DeviceKindWidget {
			return widgetPayload
		}
		return nil
	})
}

// isAlfred XAlfred 原有推送只发给 app=alfred（含老设备的空值）。
func isAlfred(d store.Device) bool { return d.App == "" || d.App == store.AppAlfred }

func (a *APNs) async(userID, what string, payloadFor func(store.Device) []byte) {
	a.waitGroup.Add(1)
	go func() {
		defer a.waitGroup.Done()
		ctx, cancel := context.WithTimeout(context.Background(), sendTimeout)
		defer cancel()
		a.deliver(ctx, userID, what, payloadFor)
	}()
}

// Wait 等待所有在途推送完成（优雅退出与测试用）。
func (a *APNs) Wait() { a.waitGroup.Wait() }

// deliver payloadFor 返回 nil 表示这台设备这次不推。
func (a *APNs) deliver(ctx context.Context, userID, what string, payloadFor func(store.Device) []byte) {
	devices, err := a.ds.ListDevices(ctx, userID)
	if err != nil {
		log.Printf("[push] list devices failed: %s err=%v", what, err)
		return
	}
	var stale []string
	for _, d := range devices {
		body := payloadFor(d)
		if body == nil {
			continue
		}
		res := a.Send(ctx, d, body)
		if !res.Delivered {
			log.Printf("[push] apns failed: %s kind=%s status=%d reason=%s", what, d.Kind, res.Status, res.Reason)
		}
		if res.ShouldPrune {
			stale = append(stale, d.Token)
		}
	}
	if err := a.ds.DeleteDevicesByToken(ctx, stale); err != nil {
		log.Printf("[push] prune failed: %v", err)
	}
}

func (a *APNs) Send(ctx context.Context, d store.Device, payload []byte) Result {
	host := a.cfg.SandboxHost
	if d.Environment == "production" {
		host = a.cfg.ProductionHost
	}
	res := Result{Token: d.Token}
	tok, err := a.providerToken()
	if err != nil {
		res.Reason = err.Error()
		return res
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, host+"/3/device/"+d.Token, bytes.NewReader(payload))
	if err != nil {
		res.Reason = err.Error()
		return res
	}
	req.Header.Set("authorization", "bearer "+tok)
	switch {
	case d.Kind == store.DeviceKindWidget:
		req.Header.Set("apns-topic", a.cfg.WidgetTopic)
		req.Header.Set("apns-push-type", "widgets")
	default:
		req.Header.Set("apns-topic", a.cfg.BundleID)
		req.Header.Set("apns-push-type", "alert")
	}
	req.Header.Set("content-type", "application/json")
	resp, err := a.Client.Do(req)
	if err != nil {
		res.Reason = err.Error()
		return res
	}
	defer resp.Body.Close()
	res.Status = resp.StatusCode
	var body struct {
		Reason string `json:"reason"`
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	_ = json.Unmarshal(raw, &body)
	res.Reason = body.Reason
	res.Delivered = resp.StatusCode == http.StatusOK
	res.ShouldPrune = resp.StatusCode == http.StatusGone || body.Reason == "BadDeviceToken" || body.Reason == "Unregistered"
	return res
}

func (a *APNs) providerToken() (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	if a.token != "" && now.Before(a.tokenExp) {
		return a.token, nil
	}
	t := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.MapClaims{"iss": a.cfg.TeamID, "iat": now.Unix()})
	t.Header["kid"] = a.cfg.KeyID
	s, err := t.SignedString(a.key)
	if err != nil {
		return "", err
	}
	a.token, a.tokenExp = s, now.Add(providerTokenTTL)
	return s, nil
}

// NormalizeP8 把环境变量里用 \n 转义的单行私钥还原成多行 PEM。
func NormalizeP8(s string) string { return strings.ReplaceAll(s, `\n`, "\n") }

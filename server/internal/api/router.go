package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/xiangdong1987/xalfred/server/internal/auth"
	"github.com/xiangdong1987/xalfred/server/internal/buildinfo"
	"github.com/xiangdong1987/xalfred/server/internal/service"
	"github.com/xiangdong1987/xalfred/server/internal/store"
)

// TokenVerifier 校验第三方登录凭据（Apple / Google）；为 nil 表示该登录方式未配置。
type TokenVerifier interface {
	Verify(ctx context.Context, raw string) (auth.Claims, error)
}

type handlers struct {
	svc    *service.Service
	iss    *auth.Issuer
	apple  TokenVerifier
	google TokenVerifier
}

func NewRouter(svc *service.Service, iss *auth.Issuer, apple, google TokenVerifier) *http.ServeMux {
	h := &handlers{svc: svc, iss: iss, apple: apple, google: google}
	mux := http.NewServeMux()
	// version / releaseSha 供核对线上跑的是哪个版本（镜像构建时由 RELEASE_VERSION / RELEASE_SHA 写入）。
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		ok(w, map[string]string{"status": "ok", "version": buildinfo.Version(), "releaseSha": buildinfo.Sha()})
	})
	mux.HandleFunc("POST /api/v1/auth/apple", h.loginApple)
	mux.HandleFunc("POST /api/v1/auth/google", h.loginGoogle)
	mux.Handle("GET /api/v1/me", h.user(h.me))
	mux.Handle("DELETE /api/v1/me", h.user(h.deleteMe))
	mux.Handle("GET /api/v1/me/entitlement", h.user(h.entitlement))
	mux.Handle("POST /api/v1/subscription/verify", h.user(h.verifySubscription))
	// Apple 回调：无登录态，靠 JWS 签名鉴权。在 App Store Connect 填 <公网地址>/api/v1/appstore/notifications。
	mux.HandleFunc("POST /api/v1/appstore/notifications", h.appStoreNotification)
	mux.Handle("POST /api/v1/connectors", h.user(h.createConnector))
	mux.Handle("GET /api/v1/connectors", h.user(h.listConnectors))
	mux.Handle("DELETE /api/v1/connectors/{id}", h.user(h.revokeConnector))
	mux.Handle("POST /api/v1/connectors/{id}/token", h.user(h.rotateConnectorToken))
	mux.Handle("GET /api/v1/inbox", h.user(h.listInbox))
	mux.Handle("GET /api/v1/inbox/connectors", h.user(h.inboxConnectors))
	mux.Handle("GET /api/v1/inbox/{id}", h.user(h.getRequest))
	mux.Handle("POST /api/v1/inbox/{id}/answer", h.user(h.answer))
	mux.Handle("POST /api/v1/push-devices", h.user(h.registerDevice))
	mux.Handle("DELETE /api/v1/push-devices/{token}", h.user(h.deleteDevice))
	return mux
}

// user 校验 XAlfred JWT，并确认用户仍存在（删号后旧 token 立即失效）。
func (h *handlers) user(next func(http.ResponseWriter, *http.Request, string)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, found := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !found || raw == "" {
			fail(w, http.StatusUnauthorized, "未登录")
			return
		}
		uid, err := h.iss.Verify(raw)
		if err != nil {
			fail(w, http.StatusUnauthorized, "登录已失效")
			return
		}
		if _, err := h.svc.GetUser(r.Context(), uid); err != nil {
			fail(w, http.StatusUnauthorized, "登录已失效")
			return
		}
		next(w, r, uid)
	})
}

func (h *handlers) loginApple(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IdentityToken string `json:"identityToken"`
		DisplayName   string `json:"displayName"`
	}
	if decode(w, r, &body) {
		h.login(w, r, "apple", h.apple, body.IdentityToken, body.DisplayName)
	}
}

func (h *handlers) loginGoogle(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDToken string `json:"idToken"`
	}
	if decode(w, r, &body) {
		h.login(w, r, "google", h.google, body.IDToken, "")
	}
}

func (h *handlers) login(w http.ResponseWriter, r *http.Request, provider string, v TokenVerifier, raw, displayName string) {
	if v == nil {
		fail(w, http.StatusServiceUnavailable, provider+" 登录未配置")
		return
	}
	if raw == "" {
		fail(w, http.StatusBadRequest, "缺少登录凭据")
		return
	}
	claims, err := v.Verify(r.Context(), raw)
	if err != nil {
		fail(w, http.StatusUnauthorized, "登录凭据无效")
		return
	}
	u, err := h.svc.Login(r.Context(), provider, claims.Subject, claims.Email, displayName)
	if err != nil {
		failErr(w, err)
		return
	}
	token, err := h.iss.Issue(u.ID, time.Now())
	if err != nil {
		failErr(w, err)
		return
	}
	ok(w, map[string]any{"token": token, "user": u})
}

func (h *handlers) me(w http.ResponseWriter, r *http.Request, uid string) {
	u, err := h.svc.GetUser(r.Context(), uid)
	if err != nil {
		failErr(w, err)
		return
	}
	ok(w, u)
}

func (h *handlers) deleteMe(w http.ResponseWriter, r *http.Request, uid string) {
	if err := h.svc.DeleteAccount(r.Context(), uid); err != nil {
		failErr(w, err)
		return
	}
	ok(w, nil)
}

func (h *handlers) createConnector(w http.ResponseWriter, r *http.Request, uid string) {
	var body struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &body) {
		return
	}
	c, token, err := h.svc.CreateConnector(r.Context(), uid, body.Name)
	if err != nil {
		failErr(w, err)
		return
	}
	ok(w, map[string]any{"connector": c, "token": token})
}

func (h *handlers) listConnectors(w http.ResponseWriter, r *http.Request, uid string) {
	cs, err := h.svc.ListConnectors(r.Context(), uid)
	if err != nil {
		failErr(w, err)
		return
	}
	ok(w, cs)
}

// rotateConnectorToken 令牌丢了/泄露/失效时原地换新令牌，不必吊销重建；响应与创建一致。
func (h *handlers) rotateConnectorToken(w http.ResponseWriter, r *http.Request, uid string) {
	c, token, err := h.svc.RotateConnectorToken(r.Context(), uid, r.PathValue("id"))
	if err != nil {
		failErr(w, err)
		return
	}
	ok(w, map[string]any{"connector": c, "token": token})
}

func (h *handlers) revokeConnector(w http.ResponseWriter, r *http.Request, uid string) {
	if err := h.svc.RevokeConnector(r.Context(), uid, r.PathValue("id")); err != nil {
		failErr(w, err)
		return
	}
	ok(w, nil)
}

func (h *handlers) listInbox(w http.ResponseWriter, r *http.Request, uid string) {
	q := r.URL.Query()
	status := q.Get("status")
	if status == "" {
		status = "pending"
	}
	if status != "pending" && status != "all" {
		fail(w, http.StatusBadRequest, "status 必须是 pending 或 all")
		return
	}
	page, pageSize, valid := pagination(q.Get("page"), q.Get("pageSize"))
	if !valid {
		fail(w, http.StatusBadRequest, "page 从 1 开始，pageSize 为 1~100")
		return
	}
	items, total, err := h.svc.List(r.Context(), uid, store.ListFilter{Status: status, ConnectorID: q.Get("connectorId"), Page: page, PageSize: pageSize})
	if err != nil {
		failErr(w, err)
		return
	}
	ok(w, map[string]any{"items": items, "total": total, "page": page, "pageSize": pageSize})
}

func pagination(pageRaw, sizeRaw string) (int, int, bool) {
	page, size := 1, 20
	var err error
	if pageRaw != "" {
		if page, err = strconv.Atoi(pageRaw); err != nil || page < 1 {
			return 0, 0, false
		}
	}
	if sizeRaw != "" {
		if size, err = strconv.Atoi(sizeRaw); err != nil || size < 1 || size > 100 {
			return 0, 0, false
		}
	}
	return page, size, true
}

func (h *handlers) inboxConnectors(w http.ResponseWriter, r *http.Request, uid string) {
	sums, err := h.svc.Summaries(r.Context(), uid)
	if err != nil {
		failErr(w, err)
		return
	}
	ok(w, sums)
}

func (h *handlers) getRequest(w http.ResponseWriter, r *http.Request, uid string) {
	req, err := h.svc.GetRequest(r.Context(), uid, r.PathValue("id"))
	if err != nil {
		failErr(w, err)
		return
	}
	ok(w, req)
}

func (h *handlers) answer(w http.ResponseWriter, r *http.Request, uid string) {
	var body map[string]any
	if !decode(w, r, &body) {
		return
	}
	req, err := h.svc.Answer(r.Context(), uid, r.PathValue("id"), body)
	if err != nil {
		failErr(w, err)
		return
	}
	ok(w, req)
}

func (h *handlers) registerDevice(w http.ResponseWriter, r *http.Request, uid string) {
	var body struct {
		Token       string `json:"token"`
		Environment string `json:"environment"`
		Kind        string `json:"kind"`
		App         string `json:"app"`
	}
	if !decode(w, r, &body) {
		return
	}
	if err := h.svc.RegisterDevice(r.Context(), uid, body.Token, body.Environment, body.Kind, body.App); err != nil {
		failErr(w, err)
		return
	}
	ok(w, nil)
}

func (h *handlers) deleteDevice(w http.ResponseWriter, r *http.Request, uid string) {
	if err := h.svc.DeleteDevice(r.Context(), uid, r.PathValue("token")); err != nil {
		failErr(w, err)
		return
	}
	ok(w, nil)
}

func (h *handlers) entitlement(w http.ResponseWriter, r *http.Request, uid string) {
	ent, err := h.svc.GetEntitlement(r.Context(), uid)
	if err != nil {
		failErr(w, err)
		return
	}
	ok(w, entitlementResponse{Entitlement: ent, AppAccountToken: service.AppAccountToken(uid)})
}

// entitlementResponse 在权益之外带上 appAccountToken，App 购买时传给 StoreKit。
type entitlementResponse struct {
	store.Entitlement
	AppAccountToken string `json:"appAccountToken"`
}

func (h *handlers) verifySubscription(w http.ResponseWriter, r *http.Request, uid string) {
	var body struct {
		SignedTransaction string `json:"signedTransaction"`
	}
	if !decode(w, r, &body) {
		return
	}
	ent, err := h.svc.VerifyAppStoreTransaction(r.Context(), uid, body.SignedTransaction)
	if err != nil {
		failErr(w, err)
		return
	}
	ok(w, entitlementResponse{Entitlement: ent, AppAccountToken: service.AppAccountToken(uid)})
}

// appStoreNotification 接 App Store Server Notifications V2。返回非 200 时 Apple 会按退避重投，
// 所以只有暂时性错误（库挂了）才回 5xx；签名不对回 400，无法归属的通知回 200。
func (h *handlers) appStoreNotification(w http.ResponseWriter, r *http.Request) {
	var body struct {
		SignedPayload string `json:"signedPayload"`
	}
	if !decode(w, r, &body) {
		return
	}
	if body.SignedPayload == "" {
		fail(w, http.StatusBadRequest, "缺少 signedPayload")
		return
	}
	if err := h.svc.HandleAppStoreNotification(r.Context(), body.SignedPayload); err != nil {
		failErr(w, err)
		return
	}
	ok(w, nil)
}

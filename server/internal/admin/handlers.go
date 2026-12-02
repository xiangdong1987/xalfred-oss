package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/xiangdong1987/xalfred/server/internal/id"
	"github.com/xiangdong1987/xalfred/server/internal/store"
)

type Handlers struct {
	store store.Store
	auth  *Authenticator
}

func NewHandlers(st store.Store, auth *Authenticator) *Handlers {
	return &Handlers{store: st, auth: auth}
}

func NewRouter(st store.Store, auth *Authenticator) *http.ServeMux {
	h := NewHandlers(st, auth)
	mux := http.NewServeMux()
	
	mux.HandleFunc("POST /api/v1/admin/login", h.login)
	mux.HandleFunc("POST /api/v1/admin/logout", h.logout)
	
	mux.Handle("GET /api/v1/admin/users", h.adminAuth(h.listUsers))
	mux.Handle("GET /api/v1/admin/users/{id}", h.adminAuth(h.getUser))
	mux.Handle("POST /api/v1/admin/users/{id}/connectors/{connectorId}/disable", h.adminAuth(h.disableConnector))
	mux.Handle("POST /api/v1/admin/users/{id}/connectors/{connectorId}/enable", h.adminAuth(h.enableConnector))
	
	mux.Handle("GET /api/v1/admin/users/{id}/plan", h.adminAuth(h.getUserPlan))
	mux.Handle("POST /api/v1/admin/users/{id}/plan", h.adminAuth(h.setUserPlan))
	mux.Handle("DELETE /api/v1/admin/users/{id}/plan", h.adminAuth(h.deleteUserPlan))
	
	mux.Handle("GET /api/v1/admin/users/{id}/quota", h.adminAuth(h.getUserQuota))
	mux.Handle("POST /api/v1/admin/users/{id}/quota", h.adminAuth(h.setUserQuota))
	mux.Handle("DELETE /api/v1/admin/users/{id}/quota", h.adminAuth(h.deleteUserQuota))
	
	mux.Handle("GET /api/v1/admin/config", h.adminAuth(h.getConfig))
	mux.Handle("POST /api/v1/admin/config", h.adminAuth(h.setConfig))
	
	mux.Handle("GET /api/v1/admin/stats/usage", h.adminAuth(h.getUsageStats))
	
	mux.HandleFunc("GET /admin", h.serveDashboard)
	mux.HandleFunc("GET /admin/", h.serveDashboard)
	
	return mux
}

func (h *Handlers) adminAuth(next func(http.ResponseWriter, *http.Request, string)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("admin_session")
		if err != nil {
			fail(w, http.StatusUnauthorized, "未登录")
			return
		}
		
		adminID, err := h.auth.Verify(r.Context(), cookie.Value, time.Now().UTC())
		if err != nil {
			fail(w, http.StatusUnauthorized, "会话无效或已过期")
			return
		}
		
		next(w, r, adminID)
	})
}

func (h *Handlers) login(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decode(w, r, &body) {
		return
	}
	
	now := time.Now().UTC()
	token, err := h.auth.Login(r.Context(), body.Username, body.Password, now)
	if err != nil {
		if err == ErrRateLimited {
			fail(w, http.StatusTooManyRequests, "登录尝试过多，请稍后再试")
			return
		}
		if err == ErrInvalidCredentials || err == ErrAccountDisabled {
			fail(w, http.StatusUnauthorized, "用户名或密码错误")
			return
		}
		failErr(w, err)
		return
	}
	
	http.SetCookie(w, &http.Cookie{
		Name:     "admin_session",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int((8 * time.Hour).Seconds()),
	})
	
	h.logAction(r.Context(), "", "login", nil, nil, nil, clientIP(r), now)
	
	ok(w, map[string]string{"status": "ok"})
}

func (h *Handlers) logout(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie("admin_session")
	if err == nil && cookie.Value != "" {
		h.auth.Revoke(r.Context(), cookie.Value, time.Now().UTC())
	}
	
	http.SetCookie(w, &http.Cookie{
		Name:     "admin_session",
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		MaxAge:   -1,
	})
	
	ok(w, map[string]string{"status": "ok"})
}

func (h *Handlers) listUsers(w http.ResponseWriter, r *http.Request, adminID string) {
	q := r.URL.Query()
	page, pageSize := 1, 20
	if p := q.Get("page"); p != "" {
		if v, err := strconv.Atoi(p); err == nil && v > 0 {
			page = v
		}
	}
	if ps := q.Get("pageSize"); ps != "" {
		if v, err := strconv.Atoi(ps); err == nil && v > 0 && v <= 100 {
			pageSize = v
		}
	}
	
	filter := store.AdminUserFilter{
		Search:   q.Get("search"),
		Page:     page,
		PageSize: pageSize,
	}
	
	users, total, err := h.store.ListUsers(r.Context(), filter)
	if err != nil {
		failErr(w, err)
		return
	}
	
	ok(w, map[string]any{"users": users, "total": total, "page": page, "pageSize": pageSize})
}

func (h *Handlers) getUser(w http.ResponseWriter, r *http.Request, adminID string) {
	userID := r.PathValue("id")
	user, err := h.store.GetUserWithPlan(r.Context(), userID)
	if err != nil {
		failErr(w, err)
		return
	}
	
	connectors, err := h.store.ListConnectors(r.Context(), userID)
	if err != nil {
		failErr(w, err)
		return
	}
	
	ok(w, map[string]any{"user": user, "connectors": connectors})
}

func (h *Handlers) disableConnector(w http.ResponseWriter, r *http.Request, adminID string) {
	userID := r.PathValue("id")
	connectorID := r.PathValue("connectorId")
	
	now := time.Now().UTC()
	if err := h.store.SetConnectorEnabled(r.Context(), connectorID, false, now); err != nil {
		failErr(w, err)
		return
	}
	
	h.logAction(r.Context(), adminID, "disable_connector", strPtr("connector"), &connectorID, strPtr(userID), clientIP(r), now)
	
	ok(w, map[string]string{"status": "ok"})
}

func (h *Handlers) enableConnector(w http.ResponseWriter, r *http.Request, adminID string) {
	userID := r.PathValue("id")
	connectorID := r.PathValue("connectorId")
	
	now := time.Now().UTC()
	if err := h.store.SetConnectorEnabled(r.Context(), connectorID, true, now); err != nil {
		failErr(w, err)
		return
	}
	
	h.logAction(r.Context(), adminID, "enable_connector", strPtr("connector"), &connectorID, strPtr(userID), clientIP(r), now)
	
	ok(w, map[string]string{"status": "ok"})
}

func (h *Handlers) getUserPlan(w http.ResponseWriter, r *http.Request, adminID string) {
	userID := r.PathValue("id")
	plan, err := h.store.GetUserPlan(r.Context(), userID)
	if err != nil && err != store.ErrNotFound {
		failErr(w, err)
		return
	}
	
	if err == store.ErrNotFound {
		ok(w, map[string]any{"plan": nil})
		return
	}
	
	ok(w, map[string]any{"plan": plan})
}

func (h *Handlers) setUserPlan(w http.ResponseWriter, r *http.Request, adminID string) {
	userID := r.PathValue("id")
	
	var body struct {
		PlanType  string  `json:"planType"`
		ExpiresAt *string `json:"expiresAt"`
		Notes     *string `json:"notes"`
	}
	if !decode(w, r, &body) {
		return
	}
	
	now := time.Now().UTC()
	plan := store.UserPlan{
		ID:        id.New(),
		UserID:    userID,
		PlanType:  body.PlanType,
		GrantedBy: &adminID,
		GrantedAt: now,
		Notes:     body.Notes,
	}
	
	if body.ExpiresAt != nil {
		t, err := time.Parse(time.RFC3339, *body.ExpiresAt)
		if err != nil {
			fail(w, http.StatusBadRequest, "无效的过期时间格式")
			return
		}
		plan.ExpiresAt = &t
	}
	
	if err := h.store.UpsertUserPlan(r.Context(), plan); err != nil {
		failErr(w, err)
		return
	}
	
	details := fmt.Sprintf("plan_type=%s", body.PlanType)
	h.logAction(r.Context(), adminID, "set_user_plan", strPtr("user"), &userID, &details, clientIP(r), now)
	
	ok(w, map[string]any{"plan": plan})
}

func (h *Handlers) deleteUserPlan(w http.ResponseWriter, r *http.Request, adminID string) {
	userID := r.PathValue("id")
	
	now := time.Now().UTC()
	if err := h.store.DeleteUserPlan(r.Context(), userID); err != nil {
		failErr(w, err)
		return
	}
	
	h.logAction(r.Context(), adminID, "delete_user_plan", strPtr("user"), &userID, nil, clientIP(r), now)
	
	ok(w, map[string]string{"status": "ok"})
}

func (h *Handlers) getUserQuota(w http.ResponseWriter, r *http.Request, adminID string) {
	userID := r.PathValue("id")
	quota, err := h.store.GetUserQuota(r.Context(), userID)
	if err != nil && err != store.ErrNotFound {
		failErr(w, err)
		return
	}
	
	if err == store.ErrNotFound {
		ok(w, map[string]any{"quota": nil})
		return
	}
	
	ok(w, map[string]any{"quota": quota})
}

func (h *Handlers) setUserQuota(w http.ResponseWriter, r *http.Request, adminID string) {
	userID := r.PathValue("id")
	
	var body struct {
		MaxConnectors   *int    `json:"maxConnectors"`
		MonthlyRequests *int    `json:"monthlyRequests"`
		Notes           *string `json:"notes"`
	}
	if !decode(w, r, &body) {
		return
	}
	
	now := time.Now().UTC()
	quota := store.UserQuota{
		UserID:          userID,
		MaxConnectors:   body.MaxConnectors,
		MonthlyRequests: body.MonthlyRequests,
		Notes:           body.Notes,
		UpdatedAt:       now,
	}
	
	if err := h.store.UpsertUserQuota(r.Context(), quota); err != nil {
		failErr(w, err)
		return
	}
	
	h.logAction(r.Context(), adminID, "set_user_quota", strPtr("user"), &userID, nil, clientIP(r), now)
	
	ok(w, map[string]any{"quota": quota})
}

func (h *Handlers) deleteUserQuota(w http.ResponseWriter, r *http.Request, adminID string) {
	userID := r.PathValue("id")
	
	now := time.Now().UTC()
	if err := h.store.DeleteUserQuota(r.Context(), userID); err != nil {
		failErr(w, err)
		return
	}
	
	h.logAction(r.Context(), adminID, "delete_user_quota", strPtr("user"), &userID, nil, clientIP(r), now)
	
	ok(w, map[string]string{"status": "ok"})
}

func (h *Handlers) getConfig(w http.ResponseWriter, r *http.Request, adminID string) {
	keys := []string{"free_max_connectors", "free_monthly_requests", "billing_enforcement_enabled"}
	config := make(map[string]string)
	
	for _, key := range keys {
		val, err := h.store.GetGlobalConfig(r.Context(), key)
		if err != nil && err != store.ErrNotFound {
			failErr(w, err)
			return
		}
		if err == nil {
			config[key] = val
		} else {
			config[key] = getDefaultConfig(key)
		}
	}
	
	ok(w, map[string]any{"config": config})
}

func (h *Handlers) setConfig(w http.ResponseWriter, r *http.Request, adminID string) {
	var body map[string]string
	if !decode(w, r, &body) {
		return
	}
	
	now := time.Now().UTC()
	for key, value := range body {
		if err := h.store.SetGlobalConfig(r.Context(), key, value, now); err != nil {
			failErr(w, err)
			return
		}
	}
	
	details := fmt.Sprintf("keys=%v", keysOf(body))
	h.logAction(r.Context(), adminID, "update_config", strPtr("config"), nil, &details, clientIP(r), now)
	
	ok(w, map[string]string{"status": "ok"})
}

func (h *Handlers) getUsageStats(w http.ResponseWriter, r *http.Request, adminID string) {
	q := r.URL.Query()
	groupBy := q.Get("groupBy")
	if groupBy == "" {
		groupBy = "day"
	}
	
	days := 30
	if d := q.Get("days"); d != "" {
		if v, err := strconv.Atoi(d); err == nil && v > 0 && v <= 365 {
			days = v
		}
	}
	
	now := time.Now().UTC()
	startTime := now.AddDate(0, 0, -days)
	
	filter := store.UsageStatsFilter{
		StartTime: startTime,
		EndTime:   now,
		GroupBy:   groupBy,
	}
	
	stats, err := h.store.GetUsageStats(r.Context(), filter)
	if err != nil {
		failErr(w, err)
		return
	}
	
	ok(w, map[string]any{"stats": stats, "startTime": startTime, "endTime": now, "groupBy": groupBy})
}

func (h *Handlers) serveDashboard(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(dashboardHTML))
}

func (h *Handlers) logAction(ctx context.Context, adminID, action string, targetType, targetID, details, ip *string, now time.Time) {
	log := store.AdminLog{
		ID:         id.New(),
		AdminID:    adminID,
		Action:     action,
		TargetType: targetType,
		TargetID:   targetID,
		Details:    details,
		IPAddress:  ip,
		CreatedAt:  now,
	}
	h.store.CreateAdminLog(ctx, log)
}

func ok(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": data, "message": "success"})
}

func fail(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]any{"code": status * 100, "data": nil, "message": msg})
}

func failErr(w http.ResponseWriter, err error) {
	if err == store.ErrNotFound {
		fail(w, http.StatusNotFound, "未找到")
		return
	}
	fail(w, http.StatusInternalServerError, err.Error())
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		fail(w, http.StatusBadRequest, "请求格式错误")
		return false
	}
	return true
}

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func clientIP(r *http.Request) *string {
	ip := r.Header.Get("X-Forwarded-For")
	if ip == "" {
		ip = r.Header.Get("X-Real-IP")
	}
	if ip == "" {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			ip = r.RemoteAddr
		} else {
			ip = host
		}
	}
	
	if ip != "" {
		if idx := strings.Index(ip, ","); idx > 0 {
			ip = strings.TrimSpace(ip[:idx])
		}
	}
	
	return strPtr(ip)
}

func getDefaultConfig(key string) string {
	defaults := map[string]string{
		"free_max_connectors":        "1",
		"free_monthly_requests":      "50",
		"billing_enforcement_enabled": "false",
	}
	return defaults[key]
}

func keysOf(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}

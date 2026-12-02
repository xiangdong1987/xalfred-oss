// Package api 是 XAlfred 的 REST 接口（/api/v1/*），响应统一为 {code, data, message}。
package api

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"github.com/xiangdong1987/xalfred/server/internal/service"
	"github.com/xiangdong1987/xalfred/server/internal/store"
)

const maxBodyBytes = 1 << 20

type envelope struct {
	Code    int    `json:"code"`
	Data    any    `json:"data"`
	Message string `json:"message"`
}

func writeJSON(w http.ResponseWriter, status int, v envelope) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func ok(w http.ResponseWriter, data any) {
	writeJSON(w, http.StatusOK, envelope{Code: 0, Data: data, Message: "success"})
}

// fail 业务码 = HTTP 状态码 × 100（400→40000、409→40900…），前端按 code 非 0 判错。
func fail(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, envelope{Code: status * 100, Data: nil, Message: msg})
}

// failErr 把 service / store 的错误映射成 HTTP 状态；未知错误打日志、只回通用文案。
func failErr(w http.ResponseWriter, err error) {
	var ve service.ValidationError
	switch {
	case errors.As(err, &ve):
		fail(w, http.StatusBadRequest, ve.Msg)
	case errors.Is(err, store.ErrNotFound):
		fail(w, http.StatusNotFound, "not found")
	case errors.Is(err, service.ErrNotAnswerable):
		fail(w, http.StatusConflict, err.Error())
	case errors.Is(err, service.ErrRateLimited):
		fail(w, http.StatusTooManyRequests, err.Error())
	case errors.Is(err, service.ErrConnectorQuota):
		fail(w, http.StatusPaymentRequired, err.Error())
	case errors.Is(err, service.ErrDecisionQuota):
		fail(w, http.StatusPaymentRequired, err.Error())
	case errors.Is(err, service.ErrInvalidAppStoreData):
		fail(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, service.ErrPurchaseOwnedByOther):
		fail(w, http.StatusConflict, err.Error())
	case errors.Is(err, service.ErrAppStoreNotConfigured):
		fail(w, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, service.ErrUnauthorized):
		fail(w, http.StatusUnauthorized, err.Error())
	default:
		log.Printf("[api] internal error: %v", err)
		fail(w, http.StatusInternalServerError, "internal error")
	}
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		fail(w, http.StatusBadRequest, "invalid JSON body")
		return false
	}
	return true
}

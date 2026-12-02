// Package push 负责 XAlfred 的 APNs 推送：按 kind 组 payload（可操作通知的 category / options / action），
// HTTP/2 直连 Apple，失败记录 status + reason，失效 token 自动清理。
package push

import (
	"github.com/xiangdong1987/xalfred/server/internal/store"
)

const previewLength = 100

var categories = map[string]string{
	"ask":     "XALFRED_ASK",
	"choose":  "XALFRED_CHOOSE",
	"approve": "XALFRED_APPROVE",
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// BuildPayload ask/choose/approve：time-sensitive + 声音 + category；notify：passive、静音、无 category。
func BuildPayload(r store.Request, connectorName string) map[string]any {
	preview := deref(r.Body)
	if r.Kind == "approve" {
		preview = deref(r.Action)
	}
	aps := map[string]any{
		"alert":     map[string]string{"title": connectorName + " · " + r.Title, "body": truncate(preview, previewLength)},
		"thread-id": r.ConnectorID,
	}
	if cat, ok := categories[r.Kind]; ok {
		aps["category"] = cat
		aps["sound"] = "default"
		aps["interruption-level"] = "time-sensitive"
		// 让 App 的 Notification Service Extension 先处理：choose 要按真实选项动态注册按钮。
		aps["mutable-content"] = 1
	} else {
		aps["interruption-level"] = "passive"
	}
	p := map[string]any{"aps": aps, "inboxRequestId": r.ID, "kind": r.Kind, "connectorId": r.ConnectorID}
	if r.Kind == "choose" {
		p["options"] = r.Options
	}
	if r.Kind == "approve" {
		p["action"] = truncate(deref(r.Action), previewLength)
	}
	return p
}

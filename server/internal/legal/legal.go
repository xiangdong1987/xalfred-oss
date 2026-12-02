// Package legal 提供公开的服务条款与隐私政策页面（App 付费墙和 App Store Connect 都链接到这里）。
package legal

import (
	_ "embed"
	"html"
	"net/http"
	"strings"
)

//go:embed terms.html
var termsHTML string

//go:embed privacy.html
var privacyHTML string

//go:embed support.html
var supportHTML string

const contactPlaceholder = "{{CONTACT}}"

// Handler 返回渲染好的静态页面；contact 是页面上的联系邮箱。
func Handler(page, contact string) http.Handler {
	src := termsHTML
	switch page {
	case "privacy":
		src = privacyHTML
	case "support":
		src = supportHTML
	}
	body := strings.ReplaceAll(src, contactPlaceholder, html.EscapeString(contact))
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=3600")
		_, _ = w.Write([]byte(body))
	})
}

// Register 把 /terms、/privacy、/support挂到 mux 上。
func Register(mux *http.ServeMux, contact string) {
	mux.Handle("GET /terms", Handler("terms", contact))
	mux.Handle("GET /privacy", Handler("privacy", contact))
	mux.Handle("GET /support", Handler("support", contact))
}

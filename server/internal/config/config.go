// Package config 从环境变量读取 XAlfred 服务配置。
package config

import (
	"errors"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Addr      string
	AdminAddr string
	DSN       string
	JWTSecret []byte
	// AppleAudiences Sign in with Apple 接受的 aud（各 App 的 bundle id）。
	AppleAudiences  []string
	GoogleClientIDs []string
	APNsKeyID       string
	APNsTeamID      string
	APNsKeyP8       string
	APNsBundleID    string
	APNsWidgetTopic string
	AutoMigrate     bool
	// PublicURL 对外地址，写进下发给 AI 的安装命令和 xalfred-wait 脚本。
	PublicURL string
	// ContactEmail 服务条款 / 隐私政策页面上的联系邮箱。
	ContactEmail string
	// BillingEnforced 是否强制执行配额限制；TestFlight 和 App 端会自动放行，这是服务端开关。
	// 默认 false（开发/TestFlight 阶段），上线后改为 true。
	BillingEnforced bool
	// AppStoreBundleID 校验 StoreKit 交易 / Apple 通知里的 bundleId。
	AppStoreBundleID string
	// AppStoreAppAppleID App Store Connect 里的 Apple ID（数字）；非 0 时校验正式环境通知的 appAppleId。
	AppStoreAppAppleID int64
	// AppStoreAllowSandbox 是否接受沙盒交易。App 审核用沙盒购买，线上也要开着。
	AppStoreAllowSandbox bool
}

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func Load() (Config, error) {
	c := Config{
		Addr:            env("XALFRED_ADDR", ":8080"),
		AdminAddr:       env("XALFRED_ADMIN_ADDR", ""),
		DSN:             env("XALFRED_DSN", ""),
		JWTSecret:       []byte(env("XALFRED_JWT_SECRET", "")),
		APNsKeyID:       env("XALFRED_APNS_KEY_ID", ""),
		APNsTeamID:      env("XALFRED_APNS_TEAM_ID", ""),
		APNsKeyP8:       env("XALFRED_APNS_KEY_P8", ""),
		APNsBundleID:    env("XALFRED_APNS_BUNDLE_ID", "com.xfuteam.alfred"),
		APNsWidgetTopic: env("XALFRED_APNS_WIDGET_TOPIC", ""),
		AutoMigrate:     env("XALFRED_AUTO_MIGRATE", "true") != "false",
		PublicURL:       strings.TrimRight(env("XALFRED_PUBLIC_URL", "https://alfred.xfuteam.com"), "/"),
		ContactEmail:    env("XALFRED_CONTACT_EMAIL", "support@xfuteam.com"),
		BillingEnforced: env("XALFRED_BILLING_ENFORCED", "false") == "true",

		AppStoreBundleID:     env("XALFRED_APPSTORE_BUNDLE_ID", "com.xfuteam.alfred"),
		AppStoreAllowSandbox: env("XALFRED_APPSTORE_ALLOW_SANDBOX", "true") != "false",
	}
	if v := env("XALFRED_APPSTORE_APP_APPLE_ID", ""); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return c, errors.New("XALFRED_APPSTORE_APP_APPLE_ID must be a number")
		}
		c.AppStoreAppAppleID = n
	}
	c.AppleAudiences = splitList(env("XALFRED_APPLE_AUDIENCE", "com.xfuteam.alfred"))
	c.GoogleClientIDs = splitList(env("XALFRED_GOOGLE_CLIENT_IDS", ""))
	if c.DSN == "" {
		return c, errors.New("XALFRED_DSN is required")
	}
	if len(c.JWTSecret) < 32 {
		return c, errors.New("XALFRED_JWT_SECRET is required and must be at least 32 bytes")
	}
	return c, nil
}

// splitList 逗号分隔、去空白、丢空项。
func splitList(v string) []string {
	var out []string
	for _, x := range strings.Split(v, ",") {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

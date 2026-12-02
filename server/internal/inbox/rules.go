// Package inbox 是收件箱的纯领域规则：入参校验、回答校验、状态推导。
package inbox

import (
	"errors"
	"fmt"
	"math"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

type Kind string

const (
	KindNotify  Kind = "notify"
	KindAsk     Kind = "ask"
	KindChoose  Kind = "choose"
	KindApprove Kind = "approve"
)

const (
	StatusPending  = "pending"
	StatusAnswered = "answered"
	StatusDone     = "done"
	StatusExpired  = "expired"
	// StatusCancelled 创建方在本人回答前撤回；终态，不可再回答。
	StatusCancelled = "cancelled"
)

const cancelReasonMax = 200

const (
	titleMax              = 80
	bodyMax               = 2000
	optionMax             = 40
	optionsMin            = 2
	optionsMax            = 4
	actionMax             = 500
	callbackURLMax        = 500
	defaultExpiresMinutes = 1440
	maxExpiresMinutes     = 10080
	askTextMax            = 2000
	commentMax            = 2000
)

type CreateInput struct {
	Kind             Kind
	Title            string
	Body             *string
	Options          []string
	Action           *string
	ExpiresInMinutes *int
	CallbackURL      *string
}

type Normalized struct {
	Kind             Kind
	Title            string
	Body             *string
	Options          []string
	Action           *string
	ExpiresInMinutes int
	CallbackURL      *string
}

type AskAnswer struct {
	Text string `json:"text"`
}

type ChooseAnswer struct {
	Index  int    `json:"index"`
	Option string `json:"option"`
}

type ApproveAnswer struct {
	Approved bool    `json:"approved"`
	Comment  *string `json:"comment,omitempty"`
}

func runes(s string) int { return utf8.RuneCountInString(s) }

func ValidKind(k Kind) bool {
	return k == KindNotify || k == KindAsk || k == KindChoose || k == KindApprove
}

// ValidateCreate 校验并归一化发起请求的入参：非对应 kind 的 options/action 一律丢弃。
func ValidateCreate(in CreateInput) (Normalized, error) {
	if !ValidKind(in.Kind) {
		return Normalized{}, errors.New("kind must be one of notify/ask/choose/approve")
	}
	if strings.TrimSpace(in.Title) == "" || runes(in.Title) > titleMax {
		return Normalized{}, fmt.Errorf("title is required and must be <= %d chars", titleMax)
	}
	if in.Body != nil && runes(*in.Body) > bodyMax {
		return Normalized{}, fmt.Errorf("body must be <= %d chars", bodyMax)
	}
	n := Normalized{Kind: in.Kind, Title: in.Title, Body: in.Body}
	var err error
	if in.Kind == KindChoose {
		if n.Options, err = validateOptions(in.Options); err != nil {
			return Normalized{}, err
		}
	}
	if in.Kind == KindApprove {
		if in.Action == nil || strings.TrimSpace(*in.Action) == "" || runes(*in.Action) > actionMax {
			return Normalized{}, fmt.Errorf("approve 的 action 必须是非空字符串且 <= %d 字", actionMax)
		}
		n.Action = in.Action
	}
	if n.ExpiresInMinutes, err = validateExpires(in.ExpiresInMinutes); err != nil {
		return Normalized{}, err
	}
	if in.CallbackURL != nil && strings.TrimSpace(*in.CallbackURL) != "" {
		if in.Kind == KindNotify {
			return Normalized{}, errors.New("notify 不等回复，不支持 callbackUrl")
		}
		if err := validateCallbackURL(*in.CallbackURL); err != nil {
			return Normalized{}, err
		}
		n.CallbackURL = in.CallbackURL
	}
	return n, nil
}

// validateCallbackURL 只收 https 公网地址；内网 / 回环地址在投递时由 webhook 包按解析后的 IP 再拦一次。
func validateCallbackURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || runes(raw) > callbackURLMax {
		return fmt.Errorf("callbackUrl 必须是不带账号密码的 https 地址且 <= %d 字", callbackURLMax)
	}
	return nil
}

func validateOptions(options []string) ([]string, error) {
	if len(options) < optionsMin || len(options) > optionsMax {
		return nil, fmt.Errorf("choose 的 options 必须是 %d~%d 项", optionsMin, optionsMax)
	}
	for _, o := range options {
		if strings.TrimSpace(o) == "" || runes(o) > optionMax {
			return nil, fmt.Errorf("options 每项必须是非空字符串且 <= %d 字", optionMax)
		}
	}
	return options, nil
}

func validateExpires(raw *int) (int, error) {
	if raw == nil {
		return defaultExpiresMinutes, nil
	}
	if *raw <= 0 || *raw > maxExpiresMinutes {
		return 0, fmt.Errorf("expiresInMinutes must be in (0, %d]", maxExpiresMinutes)
	}
	return *raw, nil
}

// ValidateAnswer 按 kind 校验回答（raw 来自 JSON 解码，数字为 float64）。
func ValidateAnswer(kind Kind, options []string, raw map[string]any) (any, error) {
	switch kind {
	case KindAsk:
		text, ok := raw["text"].(string)
		if !ok || runes(text) < 1 || runes(text) > askTextMax {
			return nil, fmt.Errorf("text 必须是 1~%d 字的字符串", askTextMax)
		}
		return AskAnswer{Text: text}, nil
	case KindChoose:
		f, ok := raw["index"].(float64)
		if !ok || f != math.Trunc(f) || f < 0 || int(f) >= len(options) {
			return nil, errors.New("index 必须是有效的选项下标")
		}
		return ChooseAnswer{Index: int(f), Option: options[int(f)]}, nil
	case KindApprove:
		return validateApprove(raw)
	default:
		return nil, fmt.Errorf("kind %q 不接受回答", kind)
	}
}

func validateApprove(raw map[string]any) (any, error) {
	approved, ok := raw["approved"].(bool)
	if !ok {
		return nil, errors.New("approved 必须是布尔值")
	}
	ans := ApproveAnswer{Approved: approved}
	if c, present := raw["comment"]; present && c != nil {
		s, ok := c.(string)
		if !ok || runes(s) > commentMax {
			return nil, fmt.Errorf("comment 必须是 <= %d 字的字符串", commentMax)
		}
		if s != "" {
			ans.Comment = &s
		}
	}
	return ans, nil
}

// ValidateCancelReason 撤回原因可选，≤200 字；空白视为没传。
func ValidateCancelReason(reason *string) (*string, error) {
	if reason == nil || strings.TrimSpace(*reason) == "" {
		return nil, nil
	}
	if runes(*reason) > cancelReasonMax {
		return nil, fmt.Errorf("reason must be <= %d chars", cancelReasonMax)
	}
	return reason, nil
}

// AppStatus 给现有 App 看的状态：老版本 App 不认识 cancelled，先按 expired 展示。
func AppStatus(display string) string {
	if display == StatusCancelled {
		return StatusExpired
	}
	return display
}

// DisplayStatus 库里只存 pending/answered/done/cancelled，expired 读取时现算。
func DisplayStatus(stored string, expiresAt, now time.Time) string {
	if stored == StatusPending && expiresAt.Before(now) {
		return StatusExpired
	}
	return stored
}

// Answerable notify 永不可答；非 pending（含已过期）一律不可答。
func Answerable(kind Kind, stored string, expiresAt, now time.Time) bool {
	return kind != KindNotify && DisplayStatus(stored, expiresAt, now) == StatusPending
}

package mcp

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/xiangdong1987/xalfred/server/internal/inbox"
	"github.com/xiangdong1987/xalfred/server/internal/service"
	"github.com/xiangdong1987/xalfred/server/internal/store"
)

const replyHint = "人回复可能要几分钟到几小时；先拿本工具返回的 requestId，再等到 answered、expired 或 cancelled（能跑 shell 就用 xalfred-wait <requestId>，否则循环调用 get_reply），中途不要放弃，也不要假设对方已经同意或处理。"

func prop(typ, desc string) map[string]any { return map[string]any{"type": typ, "description": desc} }

var (
	titleProp    = prop("string", "标题，≤80 字")
	bodyProp     = prop("string", "补充说明，≤2000 字；不传则为空")
	callbackProp = prop("string", "可选。本人回答后服务端向这个 https 地址 POST 一次结果 JSON（{requestId, kind, status, answer, answeredAt}），适合没有 shell、不方便轮询的 Bot。只是提醒：请求体不签名，收到后仍以 get_reply 结果为准；过期不回调，网络错误/5xx 会重试几次")
	expiresProp  = prop("number", "多久后过期（分钟）；不传默认 1440（24 小时），上限 10080（7 天）。过期后不可再回答，get_reply 会返回 status=expired")
)

func schema(required []string, props map[string]any) map[string]any {
	return map[string]any{"type": "object", "properties": props, "required": required}
}

// toolDefs 是 MCP tools/list 返回的工具定义。
var toolDefs = []map[string]any{
	{"name": "notify", "description": "给本人发一条纯通知，不等待、不产生待回复项：创建即视为已处理（status 恒为 done）。适合「任务已完成/已失败」这类单向播报，不要用来问问题。",
		"inputSchema": schema([]string{"title"}, map[string]any{"title": titleProp, "body": bodyProp})},
	{"name": "ask", "description": "向本人提一个开放式问题，等待自由文本回复。" + replyHint + " get_reply 返回 answered 时 answer 形状为 {text}。",
		"inputSchema": schema([]string{"title"}, map[string]any{"title": titleProp, "body": bodyProp, "expiresInMinutes": expiresProp, "callbackUrl": callbackProp})},
	{"name": "choose", "description": "让本人从 2~4 个选项里选一个。" + replyHint + " get_reply 返回 answered 时 answer 形状为 {index, option}。",
		"inputSchema": schema([]string{"title", "options"}, map[string]any{
			"title": titleProp, "body": bodyProp, "expiresInMinutes": expiresProp, "callbackUrl": callbackProp,
			"options": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "minItems": 2, "maxItems": 4, "description": "候选项，2~4 项，每项 ≤40 字"},
		})},
	{"name": "approve", "description": "请求本人批准一项操作。action 必须写清真实要执行的命令/操作内容，会原样展示给人；本工具只是询问意见，不是安全边界、不会替你执行任何动作——执行与否仍由你在拿到 approved:true 之后自己决定。" + replyHint + " get_reply 返回 answered 时 answer 形状为 {approved, comment?}。",
		"inputSchema": schema([]string{"title", "action"}, map[string]any{
			"title": titleProp, "body": prop("string", "补充说明/风险提示，≤2000 字；不传则为空"), "expiresInMinutes": expiresProp, "callbackUrl": callbackProp,
			"action": prop("string", "真实要执行的命令/操作文本，会原样展示给人核对，≤500 字"),
		})},
	{"name": "get_reply", "description": "按 requestId 查询 notify/ask/choose/approve 的处理状态。waitSeconds=0（默认）只立即查一次；传 >0 时服务端最多等待 25 秒，一旦被回答/过期/撤回就提前返回，否则到时仍返回 pending——这时必须再次调用，直到 answered、expired 或 cancelled，不能中途放弃。只能查本连接器自己创建的请求。status 取值 pending/answered/expired/done/cancelled，answer 未回答前为 null。",
		"inputSchema": schema([]string{"requestId"}, map[string]any{
			"requestId":   prop("string", "notify/ask/choose/approve 返回的 requestId"),
			"waitSeconds": map[string]any{"type": "number", "minimum": 0, "maximum": 25, "description": "轮询等待秒数，0~25；不传默认 0"},
		})},
	{"name": "cancel", "description": "撤回本连接器创建、仍待回答的 ask/choose/approve 请求（例如这件事已在别处处理），撤回后本人不能再回答，get_reply 返回 status=cancelled。已撤回的再撤仍返回成功；已回答/已过期/已完成的会返回错误并带上当前状态，这时改用 get_reply 读结果。撤回不发推送。",
		"inputSchema": schema([]string{"requestId"}, map[string]any{
			"requestId": prop("string", "要撤回的 requestId"),
			"reason":    prop("string", "可选，撤回原因，≤200 字"),
		})},
}

type createArgs struct {
	Title            string   `json:"title"`
	Body             *string  `json:"body"`
	Options          []string `json:"options"`
	Action           *string  `json:"action"`
	ExpiresInMinutes *float64 `json:"expiresInMinutes"`
	CallbackURL      *string  `json:"callbackUrl"`
}

type cancelArgs struct {
	RequestID string  `json:"requestId"`
	Reason    *string `json:"reason"`
}

type replyArgs struct {
	RequestID   string   `json:"requestId"`
	WaitSeconds *float64 `json:"waitSeconds"`
}

var (
	errUnknownTool     = errors.New("unknown tool")
	errRequestNotFound = errors.New("请求不存在")
)

// callTool 返回工具结果数据；业务错误以 error 返回，由调用方转成 isError 结果。
func callTool(ctx context.Context, svc *service.Service, conn store.Connector, name string, raw json.RawMessage) (any, error) {
	if name == "cancel" {
		var a cancelArgs
		if err := json.Unmarshal(orEmpty(raw), &a); err != nil || a.RequestID == "" {
			return nil, errors.New("requestId 必填")
		}
		r, err := svc.Cancel(ctx, conn, a.RequestID, a.Reason)
		if errors.Is(err, store.ErrNotFound) {
			return nil, errRequestNotFound
		}
		if err != nil {
			return nil, err
		}
		return map[string]any{"requestId": r.ID, "status": r.Status}, nil
	}
	if name == "get_reply" {
		var a replyArgs
		if err := json.Unmarshal(orEmpty(raw), &a); err != nil || a.RequestID == "" {
			return nil, errors.New("requestId 必填")
		}
		wait := 0
		if a.WaitSeconds != nil {
			wait = int(*a.WaitSeconds)
		}
		r, err := svc.GetReply(ctx, conn, a.RequestID, wait)
		if errors.Is(err, store.ErrNotFound) {
			return nil, errRequestNotFound
		}
		if err != nil {
			return nil, err
		}
		return map[string]any{"status": r.Status, "answer": r.Answer, "answeredAt": r.AnsweredAt}, nil
	}
	kind := inbox.Kind(name)
	if !inbox.ValidKind(kind) {
		return nil, errUnknownTool
	}
	var a createArgs
	if err := json.Unmarshal(orEmpty(raw), &a); err != nil {
		return nil, errors.New("参数格式错误")
	}
	in := inbox.CreateInput{Kind: kind, Title: a.Title, Body: a.Body, Options: a.Options, Action: a.Action, CallbackURL: a.CallbackURL}
	if a.ExpiresInMinutes != nil {
		m := int(*a.ExpiresInMinutes)
		in.ExpiresInMinutes = &m
	}
	r, err := svc.CreateRequest(ctx, conn, in)
	if err != nil {
		return nil, err
	}
	if kind == inbox.KindNotify {
		return map[string]any{"requestId": r.ID}, nil
	}
	return map[string]any{"requestId": r.ID, "status": r.Status}, nil
}

func orEmpty(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 || string(raw) == "null" {
		return json.RawMessage("{}")
	}
	return raw
}

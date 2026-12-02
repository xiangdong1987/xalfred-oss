package mcp

import (
	_ "embed"
	"net/http"
	"strings"
)

//go:embed xalfred-wait.sh
var waitScript string

const mcpURLPlaceholder = "__XALFRED_MCP_URL__"

// instructions 随 initialize 下发给所有 MCP 客户端，作为「什么时候找人、发出后怎么等」的统一规则；
// 改这里服务端发版即对所有客户端生效，用户不用改本地配置。
func instructions(publicURL string) string {
	return strings.NewReplacer("{{URL}}", publicURL).Replace(`XAlfred 把需要人拍板的事推到本人的 iPhone / Apple Watch。

什么时候用：
- 有风险或不可逆的操作（部署、发版、删除、git push、改线上数据、花钱）：先 approve，action 写真实命令；拿到 approved:true 才执行，拒绝或过期就停下并说明。
- 有 2~4 个明确方案要选：choose。缺信息、需要本人说一句话：ask。长任务做完或失败：notify。
- 小事、可逆、本人刚在对话里说过的，直接做，不要打扰。一次只发一个请求。
- 发出后若这件事已在别处处理掉、不再需要本人判断：用 cancel 撤回，免得待处理越堆越多。

发出后怎么等（人可能几分钟到几小时才回，必须等到 answered、expired 或 cancelled，不能中途放弃，也不能自己认定对方同意）：
- 能在后台跑命令、且命令结束会自动唤醒你的客户端（如 Claude Code 的 run_in_background）：后台运行 ` + "`xalfred-wait <requestId>`" + `，然后结束本轮，等它退出再继续。等待期间不消耗对话轮次。
- 能跑 shell 但没有后台唤醒（如 Codex、Cursor）：前台运行 ` + "`xalfred-wait <requestId>`" + `，命令超时就再运行一次。
- 不能跑 shell：循环调用 get_reply（waitSeconds=25），pending 就继续调，直到 answered、expired 或 cancelled。
- xalfred-wait 退出码：0 已回答，2 已过期或已撤回，1 出错；标准输出是 get_reply 的结果。

安装 xalfred-wait（只需一次，依赖 sh + curl；令牌自动从 XALFRED_TOKEN、~/.claude.json、~/.cursor/mcp.json 读取）：
mkdir -p ~/.local/bin && curl -fsSL {{URL}}/install/xalfred-wait -o ~/.local/bin/xalfred-wait && chmod +x ~/.local/bin/xalfred-wait
找不到命令时先执行上面这行再等待。`)
}

// WaitScriptHandler 提供 xalfred-wait 脚本下载；脚本里不含任何令牌，公开访问。
func WaitScriptHandler(publicURL string) http.Handler {
	body := strings.ReplaceAll(waitScript, mcpURLPlaceholder, publicURL+"/mcp")
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/x-shellscript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write([]byte(body))
	})
}

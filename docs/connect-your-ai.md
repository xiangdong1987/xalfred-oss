# 把你的 AI 接入 XAlfred

> 本文是持续更新的接入指南。新增客户端、改了工具或规则，请同步更新这里。

目标：AI 遇到需要你拍板的事，不在终端里干等，而是推到你的 iPhone / Apple Watch，你点一下，它拿到答案继续干活。

接入分三步，大约 5 分钟：

1. 在 App 里为这个 AI 建一个连接器，拿到配置片段。
2. 把配置贴到 AI 客户端里。
3. 给 AI 加一段全局指令，告诉它什么时候该找你。

---

## 1. 在 App 里建连接器

App → **团队** → 右上角 **+**（招募一位 AI）→ 选客户端 → 起个名字 → **创建并生成配置** → **复制**。

- 一个连接器对应一个令牌。同一个客户端可以建多个，比如"公司电脑 Claude Code"和"家里 Claude Code"。
- **令牌只显示一次**，关掉页面后就看不到了。丢了或失效时：团队 → **管理令牌与吊销** → 该 AI 的 **换令牌**，旧令牌作废，名字和记录都保留，把新配置重新粘贴给它即可。
- 连上后，后端会根据 MCP `initialize` 里的 `clientInfo` 自动识别客户端和版本，显示在团队页名字旁边的标签上。
- 要停用某个 AI：团队 → **管理令牌与吊销**。吊销后立即失效，历史记录保留。

MCP 端点：`https://alfred.xfuteam.com/mcp`（HTTP 传输，`Authorization: Bearer <令牌>`）。

## 2. 按客户端配置

下面的 `<TOKEN>` 换成你在 App 里复制的令牌。App 生成的片段已经替你填好了，直接粘贴即可。

### Claude Code

```bash
claude mcp add --scope user --transport http xalfred https://alfred.xfuteam.com/mcp --header "Authorization: Bearer <TOKEN>"
```

加上 `--scope user`，所有项目都能用；不加则只对当前项目生效。验证方法：运行 `claude mcp list`，能看到 `xalfred ✓ Connected` 就说明连上了。

### Codex

`~/.codex/config.toml`：

```toml
[mcp_servers.xalfred]
url = "https://alfred.xfuteam.com/mcp"
bearer_token_env_var = "XALFRED_TOKEN"
```

再在 `~/.zshrc`（或你用的 shell 配置）里加上：

```bash
export XALFRED_TOKEN=<TOKEN>
```

### Cursor

`~/.cursor/mcp.json`：

```json
{
  "mcpServers": {
    "xalfred": {
      "url": "https://alfred.xfuteam.com/mcp",
      "headers": { "Authorization": "Bearer <TOKEN>" }
    }
  }
}
```

### Grok（API 远程 MCP）

加到请求的 `tools` 数组里：

```json
{
  "type": "mcp",
  "server_label": "xalfred",
  "server_url": "https://alfred.xfuteam.com/mcp",
  "authorization": "Bearer <TOKEN>"
}
```

### 自建 Bot / 任意语言

直接用 JSON-RPC POST：

```bash
curl https://alfred.xfuteam.com/mcp \
  -H "Authorization: Bearer <TOKEN>" \
  -H "Content-Type: application/json" \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"ask","arguments":{"title":"Ship it?"}}}'
```

不想轮询就带上 `callbackUrl`，本人回答后 XAlfred 会向这个地址 POST 一次结果：

```bash
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"approve","arguments":{"title":"发版?","action":"deploy v1.2","callbackUrl":"https://bot.example.com/xalfred"}}}'
```

回调请求体（与 `get_reply` 同形，多带 `requestId`、`kind`；请求头带 `X-XAlfred-Request-Id`）：

```json
{"requestId":"01M...","kind":"approve","status":"answered","answer":{"approved":true},"answeredAt":"2026-11-09T08:47:37Z"}
```

- 只接受 `https` 公网地址（≤500 字、不能带账号密码），解析到内网 / 回环地址的不投递。
- 只在回答时回调一次；过期不回调。网络错误或 5xx 会重试 3 次（2 秒、10 秒、60 秒后），4xx 不重试，不跟随重定向。
- **请求体不签名**，只当作「有结果了」的提醒：收到后用 `get_reply` 查一次再执行，回调丢了也能靠 `get_reply` 兜底。

### 其他支持 HTTP MCP 的客户端

填 URL `https://alfred.xfuteam.com/mcp`，再加请求头 `Authorization: Bearer <TOKEN>`。

## 3. 告诉 AI 什么时候找你、怎么等

**基本规则由服务端下发，不用自己配。** MCP 握手（`initialize`）时 XAlfred 会把规则作为 `instructions` 发给客户端：什么情况先 `approve`、什么时候用 `choose` / `ask` / `notify`，以及发出后必须一直等到 `answered`、`expired` 或 `cancelled`。规则以后有调整，服务端发版就对所有客户端生效。

### 安装等待脚本（能跑 shell 的客户端，一次即可）

人回复可能要几分钟到几小时。`get_reply` 每次最多等 25 秒，AI 在前台反复调用既耗对话轮次，又容易等一会儿就放弃。`xalfred-wait` 会一直等到有结果才退出：

```bash
mkdir -p ~/.local/bin && curl -fsSL https://alfred.xfuteam.com/install/xalfred-wait -o ~/.local/bin/xalfred-wait && chmod +x ~/.local/bin/xalfred-wait
```

- 用法：`xalfred-wait <requestId>`。退出码 0 已回答、2 已过期或已撤回、1 出错；标准输出是 `get_reply` 的结果 JSON。
- 令牌自动从 `XALFRED_TOKEN`、`~/.claude.json`、`~/.cursor/mcp.json`、当前目录的 `.mcp.json` / `.cursor/mcp.json` 读取，不用另配。找到多个令牌时会逐个试，用能查到这条请求的那个。
- 依赖只有 `sh` 和 `curl`。确保 `~/.local/bin` 在 `PATH` 里。

各客户端的等法（服务端下发的规则里已经写了，这里供核对）：

| 客户端 | 怎么等 |
|---|---|
| Claude Code | 用 `run_in_background` 后台运行 `xalfred-wait`，然后结束本轮；脚本退出时会自动唤醒 AI 继续，等待期间不耗 token |
| Codex / Cursor | 前台运行 `xalfred-wait`，命令超时就再运行一次 |
| Grok / 自建 Bot | 没有 shell：循环调用 `get_reply`（`waitSeconds=25`），直到不是 `pending` |

### 可选：按自己的习惯补充规则

服务端规则是通用的。想细化（比如哪些命令必须问、哪些不用问），写进全局指令：

| 客户端 | 全局指令文件 |
|---|---|
| Claude Code | `~/.claude/CLAUDE.md`（单个项目用项目根目录的 `CLAUDE.md`） |
| Codex | `~/.codex/AGENTS.md`（单个项目用项目根目录的 `AGENTS.md`） |
| Cursor | Settings → Rules → User Rules（单个项目用 `.cursor/rules/`） |

例如：

```markdown
## 拍板交给 xalfred
- 必须 approve 的命令：git push、docker、kubectl、rm -rf、改线上数据。
- 读文件、跑测试、本地构建都不用问。
```

**改完要新开会话才生效**，正在跑的会话不会重新读取指令文件。

### 验证

在新会话里说一句"帮我打个测试 tag 再删掉"。正常的流程是：

1. 手表收到一条 approve，上面显示真实命令。
2. 你点同意。
3. AI 执行，最后用 notify 告诉你结果。

### 调整

| 现象 | 怎么改 |
|---|---|
| 该找你时没找 | 把"必须 approve"的情况写得更具体，直接点名命令：`git push`、`docker`、`rm -rf`、`kubectl`…… |
| 找得太频繁 | 把"直接做"那条写得更明确，例如"读文件、跑测试、本地构建都不用问" |
| 等一会儿就放弃了 | 确认装了 `xalfred-wait` 且在 `PATH` 里；Claude Code 要用后台运行 |
| 一次发好几条 | 加一句"一次只发一个请求，等回复后再发下一个" |

---

## 工具速查

| 工具 | 用途 | 必填参数 | 拿到的 answer |
|---|---|---|---|
| `notify` | 单向通知，不等回复 | `title` | 无（status 恒为 `done`） |
| `ask` | 开放问题，等一句话 | `title` | `{text}` |
| `choose` | 2~4 选 1 | `title`, `options` | `{index, option}` |
| `approve` | 请求批准一项操作 | `title`, `action` | `{approved, comment?}` |
| `get_reply` | 查结果 / 长轮询 | `requestId` | status: `pending` / `answered` / `expired` / `done` / `cancelled` |
| `cancel` | 撤回仍待回答的请求（事情已在别处处理） | `requestId`，可选 `reason`（≤200 字） | `{requestId, status: "cancelled"}`；已撤回再撤仍成功，已回答/过期/完成返回错误并带当前状态 |

- 通用可选参数：`body`（补充说明，≤2000 字），`expiresInMinutes`（默认 1440 分钟即 24 小时，最长 7 天）。`ask` / `choose` / `approve` 还可带 `callbackUrl`（见上文「自建 Bot」）。
- `get_reply` 的 `waitSeconds` 取 0~25：服务端最多等这么久，一有结果就提前返回；仍是 `pending` 就再调一次。能跑 shell 时优先用 `xalfred-wait`。
- 限制：`title` ≤80 字，`action` ≤500 字，每个选项 ≤40 字。
- `approve` 只是征求意见，不是安全边界。真正执行与否，仍由 AI 拿到 `approved:true` 后自己负责。
- 每个连接器只能查到自己发出的请求。

## 常见问题

- **401 / 连不上**：令牌错了、丢了或已失效。去 App 对这个 AI 点 **换令牌**，把新配置重新粘贴过去；已吊销的连接器才需要新建。
- **手机没收到推送**：检查 App 的通知权限，并确认用同一个 Apple ID 登录。打开 App 后下拉刷新，应该能看到待处理项。
- **团队页显示"未识别客户端"**：这个连接器还没真正调用过。让 AI 调一次任意工具就会出现。
- **手表表盘**：在表盘编辑里添加 XAlfred 的复杂功能，就能显示待处理数。

# XAlfred（阿尔弗雷德）

**给 AI 用的远程拍板收件箱。** Claude Code、Codex、Cursor 等 MCP 客户端遇到需要人决定的事（批准危险命令、多选一、回答问题），就交给 XAlfred；XAlfred 推送到你的 iPhone / Apple Watch，你点一下作答，AI 用 `get_reply` 拿到答案继续干活。

[English](README.md)

## 工作方式

- 服务端提供 MCP 端点（Streamable HTTP），工具：`notify / ask / choose / approve / get_reply / cancel`。
- 每个 AI 一个连接器令牌（`xac_` 前缀，库里只存 SHA-256），可在 App 里换令牌或吊销。
- 作答可以在 App、通知、手表上完成；`ask/choose/approve` 还可带 `callbackUrl`，回答后服务端回调。

## 快速接入（官方托管）

1. 安装 XAlfred iOS App，用 Apple 登录。
2. 团队 → **+** → 选客户端 → 复制生成的配置。
3. Claude Code：

   ```bash
   claude mcp add --scope user --transport http xalfred https://alfred.xfuteam.com/mcp --header "Authorization: Bearer <TOKEN>"
   ```

其他客户端的配置和「什么时候该找人」的全局指令见 [docs/connect-your-ai.md](docs/connect-your-ai.md)。

## 自建

服务端是一个 Go 程序 + MySQL 8，步骤见 [deploy/README.md](deploy/README.md) 和 [server/README.md](server/README.md)。

APNs 只能推给同一开发者团队签名的 App，所以自建服务端要配合**你自己签名的 App**（改 `app/project.yml` 的团队、bundle id 和后端地址，见 [app/README.md](app/README.md)）。App Store 上的官方 App 只连官方服务。

## 目录

| 目录 | 内容 |
|---|---|
| `server/` | Go 后端：Apple / Google 登录、连接器、收件箱、推送设备、MCP、APNs、StoreKit 订阅、管理后台 |
| `app/` | iOS + watchOS 原生 App（SwiftUI + XcodeGen）与 `XAlfredKit` |
| `deploy/` | Docker Compose / Portainer stack、带备份的 MySQL、nginx 示例 |
| `docs/` | 接入指南、订阅设计、App Store 素材 |

## 许可证

[GNU AGPL-3.0](LICENSE)：可以自由自建和修改；如果把修改后的版本作为网络服务对外提供，需要以同样的许可证公开修改。

贡献方式见 [CONTRIBUTING.md](CONTRIBUTING.md)，安全问题见 [SECURITY.md](SECURITY.md)。

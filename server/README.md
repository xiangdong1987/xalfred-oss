# XAlfred Server

XAlfred（阿尔弗雷德）的 Go 后端：各路 AI 通过 MCP 把需要人拍板的事（ask / choose / approve / notify）交给 XAlfred，XAlfred 推送到用户的 iPhone / Apple Watch，用户作答后 AI 用 `get_reply` 拿结果。

## 数据

MySQL 8，只读写 `xalfred_*` 表（不建外键），可以放在独立库，也可以和别的应用共用一个库。启动时自动执行 `internal/store/migrations/*.sql`，执行记录在 `xalfred_schema_migrations`。迁库时整组 `xalfred_*` 表导出导入即可。

## 环境变量

| 变量 | 必填 | 说明 |
|---|---|---|
| `XALFRED_DSN` | ✅ | MySQL DSN，必须带 `parseTime=true&loc=UTC&charset=utf8mb4`，例：`user:pass@tcp(host:3306)/xalfred?parseTime=true&loc=UTC&charset=utf8mb4` |
| `XALFRED_JWT_SECRET` | ✅ | 自签用户 JWT 的密钥，≥32 字节 |
| `XALFRED_ADDR` | | 监听地址，默认 `:8080` |
| `XALFRED_ADMIN_ADDR` | | 管理后台监听地址（如 `127.0.0.1:8081`），不配则管理后台关闭；**必须绑定 127.0.0.1 或私有网段，不可对公网暴露** |
| `XALFRED_APPLE_AUDIENCE` | | Sign in with Apple 接受的 aud，逗号分隔；填所有共用账号的 App 的 bundle id，默认只有 `com.xfuteam.alfred` |
| `XALFRED_GOOGLE_CLIENT_IDS` | | Google iOS OAuth Client ID，逗号分隔；不配则 Google 登录返回 503 |
| `XALFRED_APNS_KEY_ID` / `XALFRED_APNS_TEAM_ID` / `XALFRED_APNS_KEY_P8` | | APNs Auth Key（p8 内容可用 `\n` 写成单行）；三项缺一则推送关闭 |
| `XALFRED_APNS_BUNDLE_ID` | | APNs topic，默认 `com.xfuteam.alfred` |
| `XALFRED_APNS_WIDGET_TOPIC` | | 手表复杂功能 WidgetKit 推送 topic，默认 `<BUNDLE_ID>.watchkitapp.push-type.widgets` |
| `XALFRED_AUTO_MIGRATE` | | 默认 `true`；设 `false` 跳过启动迁移 |
| `XALFRED_PUBLIC_URL` | | 对外地址，默认 `https://alfred.xfuteam.com`；写进 MCP 下发的安装命令和 `xalfred-wait` 脚本 |
| `XALFRED_CONTACT_EMAIL` | | `/terms`、`/privacy`页面上的联系邮箱，默认 `support@xfuteam.com` |
| `XALFRED_BILLING_ENFORCED` | | 默认 `false`；`true` 时按订阅强制连接器 / 决策配额 |
| `XALFRED_APPSTORE_BUNDLE_ID` | | 校验 StoreKit 交易与 Apple 通知的 bundleId，默认 `com.xfuteam.alfred` |
| `XALFRED_APPSTORE_APP_APPLE_ID` | | App Store Connect 里 App 的 Apple ID（数字）；配了则校验正式环境通知的 `appAppleId` |
| `XALFRED_APPSTORE_ALLOW_SANDBOX` | | 默认 `true`；App 审核用沙盒购买，线上也要保持开启 |

## 本地运行与测试

```bash
cd server
go test ./...
# 连本地 MySQL 跑存储层集成测试
XALFRED_TEST_DSN='xalfred:change-me@tcp(127.0.0.1:3306)/xalfred_test?parseTime=true&loc=UTC&charset=utf8mb4' go test ./internal/store/
XALFRED_DSN='...' XALFRED_JWT_SECRET='...' go run ./cmd/xalfred
```

本地联调 App 时可跳过 Apple/Google 登录：`go run ./cmd/dev-token -name mom`（同样读 `XALFRED_DSN`、`XALFRED_JWT_SECRET`）按名字建一个 `provider=dev` 的用户并打印其 JWT，用来本地调接口（`Authorization: Bearer <JWT>`）。生产环境不要运行。

## 接口

- `GET /health`：返回 `status`、`version`（发版号，本地为 `dev`）、`releaseSha`
- 登录：`POST /api/v1/auth/apple` `{identityToken, displayName?}`、`POST /api/v1/auth/google` `{idToken}` → `{token, user}`
- 用户：`GET /api/v1/me`、`DELETE /api/v1/me`（删号，物理删除全部数据）
- 连接器：`POST /api/v1/connectors` `{name}`（返回一次性 `xac_` 令牌）、`GET /api/v1/connectors`、`POST /api/v1/connectors/{id}/token`（原地换新令牌，旧令牌立即失效，记录保留；返回同创建）、`DELETE /api/v1/connectors/{id}`
- 收件箱：`GET /api/v1/inbox?status=pending|all&page&pageSize&connectorId`、`GET /api/v1/inbox/connectors`、`POST /api/v1/inbox/{id}/answer`
- 推送设备：`POST /api/v1/push-devices` `{token, environment, kind?, app?}`（`app`: 默认 `alfred`，匹配 `^[a-z0-9-]{1,16}$`；XAlfred 推送只发 alfred 设备）、`DELETE /api/v1/push-devices/{token}`
- MCP：`POST /mcp`（Bearer 连接器令牌），工具 `notify / ask / choose / approve / get_reply / cancel`；`initialize` 返回 `instructions`（何时找人、发出后怎么等，见 `internal/mcp/instructions.go`）；`ask/choose/approve` 可带 `callbackUrl`，回答后由 `internal/webhook` 异步 POST 结果（只连公网 https，不签名）
- `GET /install/xalfred-wait`：公开下载等待脚本（不含令牌），用法见 `docs/connect-your-ai.md`

响应统一 `{"code":0,"data":...,"message":"success"}`；出错时 `code` = HTTP 状态码 × 100。

## Claude Code 接入

在 XAlfred App 里新建连接器拿到 `xac_...` 令牌后：

```bash
claude mcp add --transport http xalfred https://alfred.xfuteam.com/mcp --header "Authorization: Bearer xac_..."
```

## 管理后台

### 功能

管理后台提供以下功能：

1. **使用统计**：按天/用户/类型/客户端聚合请求数、回答率、平均延迟
2. **用户管理**：查看用户列表、用户详情、禁用/启用连接器
3. **订阅管理**：查看和修改用户计划（Free/Pro）、设置过期时间
4. **配额配置**：全局默认配额（免费版连接器数、月度请求数）、per-user 配额覆盖、计费开关

### 安全要求

**管理后台必须通过以下方式之一保护，不可直接对公网暴露：**

1. **SSH 隧道**（推荐用于本地访问）：
   ```bash
   ssh -L 8081:127.0.0.1:8081 user@server
   # 访问 http://localhost:8081/admin
   ```

2. **nginx + IP 白名单**：
   ```nginx
   location /admin {
       allow 10.0.0.0/8;
       allow 172.16.0.0/12;
       deny all;
       proxy_pass http://127.0.0.1:8081;
   }
   ```

3. **Cloudflare Access / Tailscale**：在公网与管理后台间加身份验证层

### 初始化

1. 启动服务时设置 `XALFRED_ADMIN_ADDR=127.0.0.1:8081`
2. 创建管理员账号：
   ```bash
   cd server
   go run ./cmd/create-admin -username admin -password <强密码>
   ```
3. 通过 SSH 隧道或内网访问 `http://127.0.0.1:8081/admin` 登录

### 数据库连接池

管理后台使用独立的小型数据库连接池（最大 5 连接），防止统计查询阻塞 `get_reply` 长轮询。所有时间范围查询都带索引，确保全局聚合不影响业务接口。


# XAlfred 订阅付费实现文档

## 概述

实现了 XAlfred 的双层订阅计划（免费版 + Pro 版），包含：
- 服务端配额检查与 App Store 验证框架
- iOS/watchOS 客户端 StoreKit 2 集成
- TestFlight 与正式版一样走付费墙（TestFlight 内购买免费、走沙盒，用来测购买链路）

## 定价计划

### 免费版
- **连接器数量**：1 个
- **决策配额**：50 次/月（ask / choose / approve）
- **notify 通知**：不受限制（仅受每小时 60 条反刷屏限制）
- **功能**：iPhone + Apple Watch 完整功能

### Pro 版
- **价格**：
  - 月度：$9.99 / €9.99
  - 年度：$99 / €99（相当于 10 个月价格，省 2 个月）
- **试用**：14 天免费（StoreKit introductory offer）
- **连接器数量**：无限
- **决策配额**：无限（仅受每小时 60 条反刷屏限制）

## 技术实现

### 服务端（Go）

#### 数据库迁移
新增表（`0005_subscriptions_and_quotas.sql`）：
- `xalfred_subscriptions`：用户订阅状态（plan、status、expires_at 等）
- `xalfred_appstore_transactions`：App Store 交易记录
- `xalfred_monthly_usage`：每月决策使用量统计

#### 配额检查
- **连接器创建**：`CreateConnector` 检查 `MaxConnectors`
- **决策请求**：`CreateRequest` 检查 `MaxDecisionsMonth`（仅 ask/choose/approve）
- **计数逻辑**：决策请求成功创建后自动增加 `decision_count`

#### 配置开关
- 环境变量：`XALFRED_BILLING_ENFORCED`（默认 `false`）
- 开发/TestFlight 阶段保持 `false`，App Store 正式版设为 `true`
- 服务端开关是全局控制；`false` 时所有人不受配额限制

#### API 端点
- `GET /api/v1/me/entitlement`：返回用户当前权益和使用情况

```json
{
  "plan": "free",
  "maxConnectors": 1,
  "maxDecisionsMonth": 50,
  "decisionsUsed": 12,
  "connectorsUsed": 1
}
```

#### 错误处理
- 配额超限返回 HTTP 402 Payment Required
- 错误消息对 AI 友好（明确说明是配额限制）：
  - `ErrConnectorQuota`: "连接器数量已达上限。免费版限 1 个连接器，升级 Pro 版可创建无限连接器"
  - `ErrDecisionQuota`: "本月决策配额已用完。免费版每月限 50 次决策（ask/choose/approve），升级 Pro 版可无限使用"

### 客户端（Swift）

#### StoreKit Configuration
文件：`app/XAlfred/Configuration.storekit`

产品 ID（需在 App Store Connect 配置）：
- `com.xfuteam.alfred.pro.monthly`：月度订阅
- `com.xfuteam.alfred.pro.yearly`：年度订阅

订阅组：`XAlfred Pro`
- 介绍性优惠：14 天免费试用（`introductoryOffer`）

#### SubscriptionManager
文件：`app/XAlfredKit/Sources/XAlfredKit/SubscriptionManager.swift`

功能：
- 自动加载 StoreKit 2 产品
- 监听交易更新（`Transaction.updates`）
- TestFlight 不再本地赠送 Pro（1.4 (3) 起）
- 管理订阅状态：plan、expiresAt、isInTrial、autoRenewing

#### TestFlight 检测
文件：`app/XAlfredKit/Sources/XAlfredKit/TestFlightDetection.swift`

逻辑：
```swift
// TestFlight 的 receipt 路径包含 "sandboxReceipt"
Bundle.main.appStoreReceiptURL?.path.contains("sandboxReceipt")
```

环境类型：
- `.debug`：Xcode 调试
- `.testFlight`：TestFlight 安装
- `.appStore`：App Store 发布版

#### 界面集成

**PaywallView**（订阅升级页）：
- 显示 Pro 功能特点
- 产品选择（月度/年度）
- 购买按钮（显示试用信息）
- 恢复购买按钮

**UsageView**（使用情况页）：
- 当前计划显示（Free / Pro）
- 配额使用进度条（连接器、决策）
- Pro 用户显示"管理订阅"链接
- Free 用户显示"升级"按钮

**NewConnectorView 集成**：
- 创建前检查 `entitlement.canCreateConnector`
- 达到上限自动弹出 PaywallView
- API 返回 402 也会触发 paywall

**SettingsView 入口**：
- 新增"使用情况与订阅"菜单项

## App Store Connect 配置（需手动完成）

### 1. 创建订阅组
位置：App Store Connect → 我的 App → XAlfred → 订阅
- 订阅组名称：`XAlfred Pro`
- 参考名称：`xalfred_pro_group`

### 2. 创建订阅产品

#### 月度订阅
- **产品 ID**：`com.xfuteam.alfred.pro.monthly`
- **参考名称**：`XAlfred Pro Monthly`
- **订阅时长**：1 个月
- **价格**：
  - 美国：$9.99
  - 欧盟：€9.99
  - 其他区域：等价定价
- **介绍性优惠**：
  - 类型：免费试用
  - 时长：14 天
  - 资格：新订阅者

#### 年度订阅
- **产品 ID**：`com.xfuteam.alfred.pro.yearly`
- **参考名称**：`XAlfred Pro Yearly`
- **订阅时长**：1 年
- **价格**：
  - 美国：$99.00
  - 欧盟：€99.00
  - 其他区域：等价定价
- **介绍性优惠**：
  - 类型：免费试用
  - 时长：14 天
  - 资格：新订阅者

### 3. 本地化
语言：英语、简体中文

**订阅显示名称**：
- EN: "XAlfred Pro"
- ZH: "XAlfred Pro"

**订阅描述**（示例）：
- EN: "Unlimited AI connectors and unlimited decisions per month. Connect all your AI assistants and never miss a request."
- ZH: "无限连接器，无限决策。连接所有 AI 助手，随时响应请求。"

### 4. App Store Server Notifications V2（必须配置）
用于实时接收续订、过期、退款等状态变更。

配置位置：App Store Connect → App → App 信息 → App Store Server Notifications
- 正式环境 URL：`https://alfred.xfuteam.com/api/v1/appstore/notifications`
- 沙盒环境 URL：同上（服务端按 JWS 里的 environment 区分）
- 版本：Version 2

配好后可在 App Store Server API 里发 TEST 通知，服务端日志会出现 `notification TEST/ ... has no transaction, ignored` 且返回 200。

### 购买到生效的链路

1. App 登录后调 `GET /api/v1/me/entitlement`，拿到 `appAccountToken`（由用户 ID 无损派生的 UUID）。
2. 购买时 `product.purchase(options: [.appAccountToken(...)])`。
3. 购买成功、`Transaction.updates`、启动 / 登录 / 恢复购买时，App 把 `Transaction.jwsRepresentation`
   POST 到 `/api/v1/subscription/verify`（需登录）。服务端校验 x5c 证书链到 Apple Root CA - G3、
   ES256 签名、bundleId、环境，按 appAccountToken（或当前用户，兼容没带 token 的老交易）更新订阅。
4. Apple 通知（`POST /api/v1/appstore/notifications`，无登录态，靠 JWS 鉴权）处理 SUBSCRIBED / DID_RENEW /
   DID_CHANGE_RENEWAL_STATUS / DID_FAIL_TO_RENEW（宽限期）/ EXPIRED / GRACE_PERIOD_EXPIRED / REFUND / REVOKE 等。
   到期时间只延长不缩短，所以重投、乱序都是幂等的；退款 / 撤销当前这期立即降为 free。

### 沙盒测试步骤
1. App Store Connect → 用户和访问 → 沙盒测试员，新建测试 Apple ID；iPhone 设置 → App Store → 沙盒账户登录。
2. 装 TestFlight 版即可（TestFlight 内购买免费，用自己的 Apple ID，无需沙盒账号）；或用 Xcode 装到真机并登录沙盒账户。
3. 登录 XAlfred → 付费墙购买月度订阅 → 服务端日志无 `[appstore]` 报错，`GET /api/v1/me/entitlement` 返回 `plan: pro`。
4. 沙盒里月度订阅约 5 分钟续一次（共续 12 次），观察 `xalfred_appstore_transactions` 每次续订多一行 DID_RENEW。
5. 设置 → Apple ID → 订阅 里取消，等到期后收到 EXPIRED，权益回到 free。
6. 退出账号换另一个 XAlfred 账号登录、点恢复购买：应提示该订阅属于另一个账号（HTTP 409），不会被白嫖。

### 5. 测试账号
创建沙盒测试账号用于测试购买流程（非 TestFlight 用户）
位置：App Store Connect → 用户和访问 → 沙盒 → 测试员

## 运营流程

### TestFlight 阶段（当前）
- 服务端：`XALFRED_BILLING_ENFORCED=false`（不强制配额）
- 客户端：TestFlight 与正式版一致，显示免费版 / 付费墙；因服务端不强制配额，测试员照常使用
- 无需真实购买

### App Store 发布后
1. 上架前准备：
   - 确认 App Store Connect 订阅配置完成
   - 测试购买流程（沙盒账号）
   - 测试恢复购买
   - 测试订阅管理跳转

2. 上架时：
   - App 无需改动
   - 服务端设置 `XALFRED_BILLING_ENFORCED=true`（可通过环境变量热切换）

3. 上架后：
   - 新用户默认 Free tier
   - 升级需通过 App 内购买
   - TestFlight 用户转正后需购买订阅

## 未来扩展

### App Store Server API
交易 JWS 校验与 Server Notifications V2 已实现（`server/internal/appstore`、`service/subscription.go`）。
还可补充：调用 App Store Server API（需 In-App Purchase Key）主动查询订阅状态，用于通知丢失时兜底对账。

参考文档：
- [App Store Server API](https://developer.apple.com/documentation/appstoreserverapi)
- [App Store Server Notifications V2](https://developer.apple.com/documentation/appstoreservernotifications)

### 多层级计划（可选）
如需增加更多层级（如 Team 版），可扩展：
- `store.Plan` 增加新枚举值
- `Entitlement` 根据新计划调整配额
- App 端增加产品 ID 和 UI

### 企业版 / API 订阅（可选）
针对 API 直连用户（`bot` 客户端），可考虑独立定价或批量授权。

## 测试清单

### 服务端测试
- [x] 配额检查（免费版 1 连接器、50 决策）
- [x] 配额超限返回 402 错误
- [x] Pro 用户无限连接器和决策
- [x] 配额开关（`BillingEnforced`）生效
- [x] 权益查询接口正常返回

### 客户端测试
- [ ] StoreKit 产品加载（需 App Store Connect 配置）
- [ ] 购买流程（沙盒账号）
- [ ] 恢复购买
- [ ] TestFlight 内购买（免费沙盒）走通
- [ ] 配额超限触发 paywall
- [ ] 使用情况页正确显示

## 相关文件

### 服务端
- `server/internal/store/migrations/0005_subscriptions_and_quotas.sql`
- `server/internal/store/store.go`（Subscription 等类型）
- `server/internal/store/mysql.go`（订阅查询实现）
- `server/internal/store/memory.go`（测试用内存实现）
- `server/internal/service/service.go`（配额检查逻辑）
- `server/internal/config/config.go`（BillingEnforced 配置）
- `server/internal/api/router.go`（entitlement 端点）
- `server/internal/api/respond.go`（402 错误处理）

### 客户端
- `app/XAlfred/Configuration.storekit`
- `app/XAlfredKit/Sources/XAlfredKit/SubscriptionManager.swift`
- `app/XAlfredKit/Sources/XAlfredKit/TestFlightDetection.swift`
- `app/XAlfredKit/Sources/XAlfredKit/Models.swift`（Entitlement）
- `app/XAlfred/Views/PaywallView.swift`
- `app/XAlfred/Views/UsageView.swift`
- `app/XAlfred/Views/NewConnectorView.swift`（配额检查集成）
- `app/XAlfred/Views/SettingsView.swift`（使用情况入口）

## 技术注意事项

1. **价格由 App Store Connect 设置**，代码中的 `$9.99` 仅为注释和文档参考
2. **订阅验证暂未实现服务端完整逻辑**，目前依赖客户端 StoreKit 验证；生产环境建议实现 App Store Server API
3. **TestFlight 不再特殊处理**，购买走沙盒，服务端按 environment=sandbox 记录
4. **配额月度重置**：每月 1 号自动重置（按 `year_month` 分区）
5. **notify 不计入决策配额**：只统计需要人做决定的请求

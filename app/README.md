# XAlfred App（iOS + watchOS）

原生 SwiftUI。后端见 `../server`。

## 结构

| 目录 | 内容 |
|---|---|
| `XAlfredKit/` | 本地 Swift Package：模型、API 客户端、首字母头像算法（手机与手表一致）、通知 category/动作、Keychain。`swift test` 可在 macOS 上直接跑 |
| `XAlfred/` | iOS App：Sign in with Apple、连接器列表 → 消息 → 作答、连接器管理（一次性令牌 + `claude mcp add` 命令）、设置（退出 / 删号）、推送注册、通知上作答 |
| `XAlfredNotificationService/` | 通知服务扩展：choose 推送到达时按真实选项注册 `XALFRED_CHOOSE.<requestId>` category |
| `XAlfredWatch/` | watchOS App：待处理决策列表与作答（approve 按住 1 秒同意），回到前台自动刷新 |
| `project.yml` | XcodeGen 工程定义（唯一来源） |
| `l10n/strings.py` | 文案总表（中 / 英 / 意），执行后生成各 target 的 `{en,zh-Hans,it}.lproj/Localizable.strings`；开发语言为英文 |

## 开发

```bash
brew install xcodegen          # 首次
cd app
xcodegen generate              # 改了 project.yml 或增删文件后执行
(cd XAlfredKit && swift test)
xcodebuild -project XAlfred.xcodeproj -scheme XAlfred -destination 'generic/platform=iOS Simulator' CODE_SIGNING_ALLOWED=NO build
```

后端地址是 build setting `XALFRED_API_BASE`（默认 `https://alfred.xfuteam.com`）。版本号改 `project.yml` 的 `MARKETING_VERSION` / `CURRENT_PROJECT_VERSION`（build 号每次上传 +1）。只构建 iPhone（`TARGETED_DEVICE_FAMILY=1`）。

## 用自己的开发者账号构建

`project.yml` 里的 `DEVELOPMENT_TEAM` 和 bundle id（`com.xfuteam.alfred` 系列）属于官方 App。要在真机上跑或自建分发：

1. 把 `DEVELOPMENT_TEAM` 改成你的 Team ID，bundle id 前缀改成你自己的（主 App、`NotificationService`、`watchkitapp`、widget 和 App Group 要一起改），然后 `xcodegen generate`。
2. 把 build setting `XALFRED_API_BASE` 改成你自建的服务端地址；服务端的 `XALFRED_APPLE_AUDIENCE`、`XALFRED_APNS_BUNDLE_ID` 填你的 bundle id。
3. 只在模拟器里编译不需要签名，用上面的 `CODE_SIGNING_ALLOWED=NO` 即可。

## 上架

签名归档 → Xcode 账号导出并上传 App Store Connect。首次自动签名可能报「Build input file cannot be found: …mobileprovision」，是描述文件还没落盘，重跑一次即可。

### 准备项

- Apple Developer：注册主 App、`.NotificationService`、`.watchkitapp` 三个 bundle id；主 App 开 **Sign in with Apple / Push Notifications / Time Sensitive Notifications**。
- 走**签名归档**上传 TestFlight（`--no-codesign` 会丢 entitlements，推送失效且校验不报错）；上传前用 `codesign -d --entitlements - --xml` 核对主 App 含 `aps-environment`、`com.apple.developer.usernotifications.time-sensitive`、`com.apple.developer.applesignin`。
- 图标 `AppIcon-1024.png`：宝蓝渐变 + 米白蝴蝶领结，源文件 `docs/assets/app-icon.svg`（改完导出 1024×1024、不带透明通道）。

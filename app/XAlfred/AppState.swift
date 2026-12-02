import AuthenticationServices
import Foundation
import Observation
import UIKit
import UserNotifications
import XAlfredKit

/// XAlfred JWT 的 Keychain 存储（放在 MainActor 外，供 APIClient 的 token 闭包读取）。
private let tokenStore = KeychainStore(service: "com.xfuteam.alfred")
private let tokenKey = "token"

/// App 全局状态：登录态、API 客户端、推送设备、手表同步、通知深链。
@MainActor
@Observable
final class AppState {
    static let shared = AppState()

    let apiBase: URL
    let api: APIClient
    private(set) var token: String?
    private(set) var user: XUser?
    /// 点开推送后要打开的请求 ID（RootView 监听并弹出详情）。
    var openRequestId: String?
    private var deviceToken: String?

    var isLoggedIn: Bool {
        #if DEBUG
        if DemoData.isEnabled { return true }
        #endif
        return token != nil
    }

    private init() {
        let raw = Bundle.main.object(forInfoDictionaryKey: "XAlfredAPIBase") as? String ?? ""
        apiBase = URL(string: raw.isEmpty ? "https://alfred.xfuteam.com" : raw)!
        api = APIClient(baseURL: apiBase, token: { tokenStore.read(tokenKey) })
        token = tokenStore.read(tokenKey)
        WatchSync.shared.activate()
        WatchSync.shared.push(token: token, apiBase: apiBase.absoluteString)
    }

    // MARK: 登录 / 退出

    func signIn(with credential: ASAuthorizationAppleIDCredential) async throws {
        guard let data = credential.identityToken, let idToken = String(data: data, encoding: .utf8) else {
            throw APIError.server(code: 0, message: String(localized: "Apple 没有返回身份令牌"))
        }
        // Apple 只在首次授权时给姓名，之后为空。
        let name = [credential.fullName?.familyName, credential.fullName?.givenName].compactMap { $0 }.joined()
        let result = try await api.loginApple(identityToken: idToken, displayName: name)
        setToken(result.token)
        user = result.user
        registerForPush()
        Task { await configureSubscriptionSync() }
    }

    func signOut() {
        if let deviceToken {
            Task { try? await api.unregisterDevice(token: deviceToken) }
        }
        setToken(nil)
        user = nil
        UNUserNotificationCenter.current().removeAllDeliveredNotifications()
        Task { await SubscriptionManager.shared.configure(appAccountToken: nil, uploader: nil) }
    }

    func deleteAccount() async throws {
        try await api.deleteAccount()
        setToken(nil)
        user = nil
        await SubscriptionManager.shared.configure(appAccountToken: nil, uploader: nil)
    }

    func loadUser() async {
        do { user = try await api.me() } catch { _ = handle(error) }
        if user != nil { await configureSubscriptionSync() }
    }

    /// 取服务端派生的 appAccountToken，交给 SubscriptionManager：之后购买会带上它，交易 JWS 会上报到服务端。
    /// 服务端旧版本没有该字段时 token 为空，仍会上报（服务端按当前登录用户认领）。
    func configureSubscriptionSync() async {
        let api = api
        let token = try? await api.entitlement().appAccountToken
        await SubscriptionManager.shared.configure(appAccountToken: token) { jws in
            try await api.verifySubscription(signedTransaction: jws)
        }
    }

    private func setToken(_ value: String?) {
        tokenStore.write(tokenKey, value)
        token = value
        WatchSync.shared.push(token: value, apiBase: apiBase.absoluteString)
    }

    /// 统一错误处理：401 直接退回登录页并返回 nil，其余返回给界面显示的文案。
    func handle(_ error: Error) -> String? {
        if (error as? APIError) == .unauthorized {
            setToken(nil)
            user = nil
            return nil
        }
        return (error as? LocalizedError)?.errorDescription ?? error.localizedDescription
    }

    // MARK: 推送

    func registerForPush() {
        guard isLoggedIn else { return }
        Task {
            let granted = (try? await UNUserNotificationCenter.current().requestAuthorization(options: [.alert, .sound, .badge])) ?? false
            if granted { UIApplication.shared.registerForRemoteNotifications() }
        }
    }

    func didRegister(deviceToken data: Data) {
        let hex = data.map { String(format: "%02x", $0) }.joined()
        deviceToken = hex
        Task { await uploadDeviceToken() }
    }

    /// 启动与回到前台都调用，刷新服务端的 last_seen_at。
    func uploadDeviceToken() async {
        guard isLoggedIn, let deviceToken else { return }
        #if DEBUG
        let env = "sandbox"
        #else
        let env = "production"
        #endif
        do { try await api.registerDevice(token: deviceToken, environment: env) } catch { _ = handle(error) }
    }

    /// 清掉通知中心里已经不是 pending 的收件箱通知（在别处答过或过期了）。
    func cleanupDeliveredNotifications(pendingIds: Set<String>) async {
        let center = UNUserNotificationCenter.current()
        let delivered = await center.deliveredNotifications()
        let stale = delivered.filter { n in
            guard let rid = NotificationCatalog.requestId(from: n.request.content.userInfo) else { return false }
            return !pendingIds.contains(rid)
        }.map(\.request.identifier)
        if !stale.isEmpty { center.removeDeliveredNotifications(withIdentifiers: stale) }
    }

    /// 通知上直接作答；失败（含已处理/过期）用一条本地通知告诉用户，不能让人以为答上了。
    func answerFromNotification(requestId: String, body: AnswerBody, notificationId: String) async {
        let center = UNUserNotificationCenter.current()
        do {
            _ = try await api.answer(requestId: requestId, body)
            center.removeDeliveredNotifications(withIdentifiers: [notificationId])
        } catch {
            let message = handle(error) ?? String(localized: "登录已失效，请打开 XAlfred 重新登录")
            if (error as? APIError) == .alreadyHandled {
                center.removeDeliveredNotifications(withIdentifiers: [notificationId])
            }
            let content = UNMutableNotificationContent()
            content.title = String(localized: "回复没有提交")
            content.body = message
            try? await center.add(UNNotificationRequest(identifier: "xalfred.answer-failed.\(requestId)", content: content, trigger: nil))
        }
    }
}

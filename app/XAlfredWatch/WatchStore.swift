import Foundation
import Observation
import WatchConnectivity
import WidgetKit
import XAlfredKit

/// 手表侧状态：接收 iPhone 同步来的凭据，拉待处理决策，作答。
@MainActor
@Observable
final class WatchStore: NSObject {
    static let shared = WatchStore()

    private static let keychain = WatchKeychain.shared
    private(set) var token: String?
    private(set) var apiBase: String
    private(set) var items: [InboxRequest] = []
    /// 刚答完的那条（完成页显示用了多久）。
    private(set) var lastAnswered: InboxRequest?
    private(set) var names: [String: String] = [:]
    var error: String?
    var loading = false

    var isLoggedIn: Bool {
        #if DEBUG
        if DemoData.isEnabled { return true }
        #endif
        return token?.isEmpty == false
    }

    private override init() {
        Self.migrateLegacyKeychain()
        token = Self.keychain.read(WatchSyncKeys.token)
        apiBase = Self.keychain.read(WatchSyncKeys.apiBase)
            ?? (Bundle.main.object(forInfoDictionaryKey: "XAlfredAPIBase") as? String ?? "https://alfred.xfuteam.com")
        super.init()
        if WCSession.isSupported() {
            WCSession.default.delegate = self
            WCSession.default.activate()
        }
    }

    /// 1.0 (3) 及以前凭据在手表 App 自己的默认组，复杂功能读不到：挪进共享组，免得用户重新登录。
    private static func migrateLegacyKeychain() {
        guard keychain.read(WatchSyncKeys.token) == nil,
              let token = WatchKeychain.legacy.read(WatchSyncKeys.token) else { return }
        let base = WatchKeychain.legacy.read(WatchSyncKeys.apiBase)
        // legacy 不带 access group，删除会波及所有组，所以先删旧的再写共享组。
        WatchKeychain.legacy.write(WatchSyncKeys.token, nil)
        WatchKeychain.legacy.write(WatchSyncKeys.apiBase, nil)
        keychain.write(WatchSyncKeys.token, token)
        keychain.write(WatchSyncKeys.apiBase, base)
    }

    private var api: APIClient {
        let t = token
        return APIClient(baseURL: URL(string: apiBase)!, token: { t })
    }

    fileprivate func apply(context: [String: Any]) {
        let t = context[WatchSyncKeys.token] as? String
        if let base = context[WatchSyncKeys.apiBase] as? String, !base.isEmpty {
            apiBase = base
            Self.keychain.write(WatchSyncKeys.apiBase, base)
        }
        token = (t?.isEmpty == false) ? t : nil
        Self.keychain.write(WatchSyncKeys.token, token)
        if token == nil {
            items = []
            Self.keychain.write(WatchSyncKeys.pendingSnapshot, nil)
            WidgetCenter.shared.reloadAllTimelines()
        }
        widgetTokenUploaded = false
        Task { await refresh() }
    }

    /// 只列 ask/choose/approve 的待处理请求（notify 创建即 done，不会出现在 pending 里）。
    func refresh() async {
        #if DEBUG
        if DemoData.isEnabled {
            items = DemoData.pending
            names = Dictionary(uniqueKeysWithValues: DemoData.summaries.map { ($0.connectorId, $0.name) })
            return
        }
        #endif
        guard isLoggedIn else { return }
        loading = true
        defer { loading = false }
        do {
            async let page = api.inbox(status: "pending", pageSize: 50)
            async let sums = api.inboxSummaries()
            items = try await page.items
            names = Dictionary(uniqueKeysWithValues: try await sums.map { ($0.connectorId, $0.name) })
            error = nil
            WidgetCenter.shared.reloadAllTimelines()
            await uploadWidgetPushToken()
        } catch APIError.unauthorized {
            token = nil
            Self.keychain.write(WatchSyncKeys.token, nil)
            items = []
        } catch {
            // 失败保留旧列表，只提示。
            self.error = String(localized: "加载失败，下拉重试")
        }
    }

    func answer(_ request: InboxRequest, _ body: AnswerBody) async -> String? {
        do {
            lastAnswered = try await api.answer(requestId: request.id, body)
            items.removeAll { $0.id == request.id }
            WidgetCenter.shared.reloadAllTimelines()
            return nil
        } catch {
            if (error as? APIError) == .alreadyHandled { items.removeAll { $0.id == request.id } }
            return (error as? LocalizedError)?.errorDescription ?? String(localized: "提交失败")
        }
    }

    func name(for request: InboxRequest) -> String { names[request.connectorId] ?? "AI" }

    @ObservationIgnored private var widgetTokenUploaded = false

    /// 复杂功能拿到推送 token 时可能还没登录；登录后在这里补传（每次启动传一次，刷新 last_seen）。
    private func uploadWidgetPushToken() async {
        guard !widgetTokenUploaded, let hex = Self.keychain.read(WatchSyncKeys.widgetPushToken) else { return }
        #if DEBUG
        let env = "sandbox"
        #else
        let env = "production"
        #endif
        if (try? await api.registerDevice(token: hex, environment: env, kind: "widget")) != nil { widgetTokenUploaded = true }
    }
}

extension WatchStore: WCSessionDelegate {
    nonisolated func session(_ session: WCSession, activationDidCompleteWith state: WCSessionActivationState, error: Error?) {
        let context = session.receivedApplicationContext
        guard !context.isEmpty else { return }
        Task { @MainActor in WatchStore.shared.apply(context: context) }
    }

    nonisolated func session(_ session: WCSession, didReceiveApplicationContext context: [String: Any]) {
        Task { @MainActor in WatchStore.shared.apply(context: context) }
    }
}

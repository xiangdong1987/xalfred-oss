import Foundation
import Security

/// 极简 Keychain 字符串存储（XAlfred JWT 与后端地址）。
/// accessGroup 为 nil 时读能读到 App 可访问的任意组、写进默认组；指定后读写都只在该组。
public struct KeychainStore: Sendable {
    public let service: String
    public let accessGroup: String?

    public init(service: String, accessGroup: String? = nil) {
        self.service = service
        self.accessGroup = accessGroup
    }

    private func query(_ account: String) -> [String: Any] {
        var q: [String: Any] = [kSecClass as String: kSecClassGenericPassword, kSecAttrService as String: service, kSecAttrAccount as String: account]
        if let accessGroup { q[kSecAttrAccessGroup as String] = accessGroup }
        return q
    }

    public func read(_ account: String) -> String? {
        var q = query(account)
        q[kSecReturnData as String] = true
        q[kSecMatchLimit as String] = kSecMatchLimitOne
        var out: AnyObject?
        guard SecItemCopyMatching(q as CFDictionary, &out) == errSecSuccess, let data = out as? Data else { return nil }
        return String(data: data, encoding: .utf8)
    }

    public func write(_ account: String, _ value: String?) {
        SecItemDelete(query(account) as CFDictionary)
        guard let value, !value.isEmpty else { return }
        var q = query(account)
        q[kSecValueData as String] = Data(value.utf8)
        q[kSecAttrAccessible as String] = kSecAttrAccessibleAfterFirstUnlock
        SecItemAdd(q as CFDictionary, nil)
    }
}

/// iPhone ↔ 手表凭据同步的 applicationContext 键（同时是手表 keychain 的 account 名）。
public enum WatchSyncKeys {
    public static let token = "xalfred.token"
    public static let apiBase = "xalfred.apiBase"
    /// 复杂功能最近一次成功拉到的待处理快照（JSON），网络失败时继续显示它。
    public static let pendingSnapshot = "xalfred.pendingSnapshot"
    /// 复杂功能的 WidgetKit 推送 token（hex）；扩展拿到时可能还没登录，手表 App 登录后补传。
    public static let widgetPushToken = "xalfred.widgetPushToken"
}

/// 手表 App 与表盘复杂功能共用的 keychain。
public enum WatchKeychain {
    public static let service = "com.xfuteam.alfred.watch"

    /// access group 写在各自 Info.plist 的 XAlfredKeychainGroup（<团队 ID>.com.xfuteam.alfred.shared，和 entitlements 的 keychain-access-groups 一致）。
    public static var shared: KeychainStore {
        KeychainStore(service: service, accessGroup: Bundle.main.object(forInfoDictionaryKey: "XAlfredKeychainGroup") as? String)
    }

    /// 1.0 (3) 及以前没有共享组，凭据在手表 App 自己的默认组里。
    public static let legacy = KeychainStore(service: service)
}

import Foundation

public struct XUser: Codable, Identifiable, Equatable, Sendable {
    public let id: String
    public let displayName: String
    public let email: String?
    public let createdAt: Date
    public let lastLoginAt: Date
}

public struct Connector: Codable, Identifiable, Equatable, Sendable {
    public let id: String
    public let name: String
    public let createdAt: Date
    public let lastUsedAt: Date?
    public let revokedAt: Date?
    /// MCP initialize 时客户端自报的 clientInfo；从未握手过为 nil。
    public let clientName: String?
    public let clientVersion: String?

    public var isRevoked: Bool { revokedAt != nil }
    /// 给人看的客户端名，如 "Claude Code 2.4.1"；未识别为 nil。
    public var clientLabel: String? {
        guard let name = AIClient.displayName(forClientName: clientName) else { return nil }
        guard let v = clientVersion, !v.isEmpty else { return name }
        return "\(name) \(v)"
    }
}

public struct InboxAnswer: Codable, Hashable, Sendable {
    public let text: String?
    public let index: Int?
    public let option: String?
    public let approved: Bool?
    public let comment: String?

    /// 给人看的一句话摘要（详情页「已回复」用）。
    public var summary: String {
        if let text { return text }
        if let option { return option }
        if let approved {
            let base = approved ? L("同意") : L("拒绝")
            if let comment, !comment.isEmpty { return String(format: L("%@：%@"), base, comment) }
            return base
        }
        return "—"
    }
}

public enum InboxKind: String, Sendable {
    case notify, ask, choose, approve

    public var label: String {
        switch self {
        case .notify: L("通知")
        case .ask: L("提问")
        case .choose: L("选择")
        case .approve: L("审批")
        }
    }
}

public struct InboxRequest: Codable, Identifiable, Hashable, Sendable {
    public let id: String
    public let connectorId: String
    public let kind: String
    public let title: String
    public let body: String?
    public let options: [String]?
    public let action: String?
    public let status: String
    public let answer: InboxAnswer?
    public let createdAt: Date
    public let answeredAt: Date?
    public let expiresAt: Date

    public var kindValue: InboxKind? { InboxKind(rawValue: kind) }
    public var isPending: Bool { status == "pending" }
}

public struct LastRequest: Codable, Hashable, Sendable {
    public let title: String
    public let kind: String
    public let createdAt: Date
}

public struct ConnectorSummary: Codable, Identifiable, Hashable, Sendable {
    public let connectorId: String
    public let name: String
    public let revoked: Bool
    public let clientName: String?
    public let pendingCount: Int
    public let lastRequest: LastRequest?

    public var id: String { connectorId }
    public var clientLabel: String? { AIClient.displayName(forClientName: clientName) }
}

public struct Page<Item: Codable & Sendable>: Codable, Sendable {
    public let items: [Item]
    public let total: Int
    public let page: Int
    public let pageSize: Int
}

public struct LoginResult: Codable, Sendable {
    public let token: String
    public let user: XUser
}

public struct CreatedConnector: Codable, Identifiable, Sendable {
    public let connector: Connector
    public let token: String

    public var id: String { connector.id }
}

/// 回答请求体，对应后端 POST /api/v1/inbox/{id}/answer。
public enum AnswerBody: Equatable, Sendable {
    case text(String)
    case choice(Int)
    case approval(Bool, comment: String?)

    public var json: [String: Any] {
        switch self {
        case .text(let t): return ["text": t]
        case .choice(let i): return ["index": i]
        case .approval(let ok, let comment):
            var out: [String: Any] = ["approved": ok]
            if let comment, !comment.isEmpty { out["comment"] = comment }
            return out
        }
    }
}

enum XDate {
    nonisolated(unsafe) static let withFraction: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        return f
    }()

    nonisolated(unsafe) static let plain: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime]
        return f
    }()

    static func parse(_ s: String) -> Date? { withFraction.date(from: s) ?? plain.date(from: s) }
}

public struct Entitlement: Codable, Sendable {
    public let plan: String // "free" | "pro"
    public let maxConnectors: Int // 0 = 无限
    public let maxDecisionsMonth: Int // 0 = 无限
    public let decisionsUsed: Int
    public let connectorsUsed: Int
    /// 由服务端用户 ID 派生的 UUID，购买时作为 StoreKit appAccountToken，Apple 通知会带回来以便服务端认人。
    public let appAccountToken: String?

    public var isPro: Bool { plan == "pro" }
    public var isFree: Bool { plan == "free" }
    
    public var connectorQuotaText: String {
        if maxConnectors == 0 { return L("无限制") }
        return "\(connectorsUsed) / \(maxConnectors)"
    }
    
    public var decisionQuotaText: String {
        if maxDecisionsMonth == 0 { return L("无限制") }
        return "\(decisionsUsed) / \(maxDecisionsMonth)"
    }
    
    public var canCreateConnector: Bool {
        maxConnectors == 0 || connectorsUsed < maxConnectors
    }
    
    public var canMakeDecision: Bool {
        maxDecisionsMonth == 0 || decisionsUsed < maxDecisionsMonth
    }
}

public extension JSONDecoder {
    /// 后端 Go 输出 RFC3339，可能带也可能不带小数秒。
    static var xalfred: JSONDecoder {
        let d = JSONDecoder()
        d.dateDecodingStrategy = .custom { decoder in
            let c = try decoder.singleValueContainer()
            let s = try c.decode(String.self)
            guard let date = XDate.parse(s) else {
                throw DecodingError.dataCorruptedError(in: c, debugDescription: "bad date \(s)")
            }
            return date
        }
        return d
    }
}

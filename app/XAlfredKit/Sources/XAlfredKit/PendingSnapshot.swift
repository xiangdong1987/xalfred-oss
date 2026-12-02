import Foundation

/// 表盘复杂功能显示的内容：待处理总数 + 最新一条（标题与来自哪个连接器）。
public struct PendingSnapshot: Codable, Equatable, Sendable {
    public let count: Int
    public let topTitle: String?
    public let topFrom: String?
    public let fetchedAt: Date

    public init(count: Int, topTitle: String?, topFrom: String?, fetchedAt: Date) {
        self.count = count
        self.topTitle = topTitle
        self.topFrom = topFrom
        self.fetchedAt = fetchedAt
    }

    /// page 是 status=pending 的第一页（新的在前），summaries 用来把 connectorId 翻成名字。
    public static func make(page: Page<InboxRequest>, summaries: [ConnectorSummary], now: Date) -> PendingSnapshot {
        let top = page.items.first
        let from = top.flatMap { t in summaries.first { $0.connectorId == t.connectorId }?.name }
        return PendingSnapshot(count: page.total, topTitle: top?.title, topFrom: top == nil ? nil : (from ?? "AI"), fetchedAt: now)
    }

    public func encoded() -> String? {
        (try? JSONEncoder().encode(self)).flatMap { String(data: $0, encoding: .utf8) }
    }

    public static func decode(_ s: String?) -> PendingSnapshot? {
        s.flatMap { $0.data(using: .utf8) }.flatMap { try? JSONDecoder().decode(PendingSnapshot.self, from: $0) }
    }
}

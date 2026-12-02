import Foundation

/// 首页圆环与「本周战报」用的统计，全部由收件箱条目在本地算出（后端不需要额外接口）。
public enum InboxStats {
    /// 一次拍板的耗时：从 AI 发出请求到你回复。
    public static func responseTime(_ r: InboxRequest) -> TimeInterval? {
        guard r.status == "answered", let at = r.answeredAt else { return nil }
        return max(0, at.timeIntervalSince(r.createdAt))
    }

    /// 今天（按 calendar 的本地日）回复了几件。
    public static func answeredToday(_ items: [InboxRequest], now: Date = .now, calendar: Calendar = .current) -> Int {
        items.filter { r in r.answeredAt.map { calendar.isDate($0, inSameDayAs: now) } ?? false }.count
    }

    /// 战报统计区间：截至今天的最近 7 天（含今天），不受一周从周几开始影响。
    public static func weekInterval(now: Date = .now, calendar: Calendar = .current) -> DateInterval {
        let today = calendar.startOfDay(for: now)
        let start = calendar.date(byAdding: .day, value: -6, to: today) ?? today
        let end = calendar.date(byAdding: .day, value: 1, to: today) ?? now
        return DateInterval(start: start, end: end)
    }

    public static func week(_ items: [InboxRequest], now: Date = .now, calendar: Calendar = .current) -> WeekReport {
        let interval = weekInterval(now: now, calendar: calendar)
        let inWeek = items.filter { $0.createdAt >= interval.start && $0.createdAt < interval.end }
        let answered = inWeek.filter { $0.status == "answered" }
        let times = answered.compactMap(responseTime).sorted()
        let approvals = answered.compactMap { $0.answer?.approved }
        var counts: [String: Int] = [:]
        for r in inWeek { counts[r.connectorId, default: 0] += 1 }
        let top = counts.map { WeekReport.ConnectorCount(connectorId: $0.key, count: $0.value) }
            .sorted { $0.count != $1.count ? $0.count > $1.count : $0.connectorId < $1.connectorId }
        return WeekReport(
            start: interval.start,
            end: interval.end.addingTimeInterval(-1),
            requests: inWeek.count,
            answered: answered.count,
            activeConnectors: counts.count,
            fastest: times.first,
            median: times.isEmpty ? nil : times[times.count / 2],
            approvalRate: approvals.isEmpty ? nil : Double(approvals.filter { $0 }.count) / Double(approvals.count),
            top: Array(top.prefix(3))
        )
    }
}

public struct WeekReport: Equatable, Sendable {
    public struct ConnectorCount: Equatable, Sendable {
        public let connectorId: String
        public let count: Int
    }

    public let start: Date
    public let end: Date
    /// 本周 AI 发来的请求数（含通知）。
    public let requests: Int
    /// 本周你回复了几件。
    public let answered: Int
    /// 本周找过你的 AI 数。
    public let activeConnectors: Int
    public let fastest: TimeInterval?
    public let median: TimeInterval?
    /// 审批里同意的比例；本周没有审批为 nil。
    public let approvalRate: Double?
    /// 请求最多的前三个连接器。
    public let top: [ConnectorCount]

    public var persona: Persona {
        guard let median else { return .newcomer }
        if median < 60 { return .lightning }
        if median < 600 { return .steady }
        return .deliberate
    }
}

/// 战报上的「老板类型」：按本周回复耗时的中位数分档。
public enum Persona: String, Sendable {
    case lightning, steady, deliberate, newcomer

    public var title: String {
        switch self {
        case .lightning: L("闪电型老板")
        case .steady: L("稳健型老板")
        case .deliberate: L("深思型老板")
        case .newcomer: L("新上任老板")
        }
    }

    public var subtitle: String {
        switch self {
        case .lightning: L("一般 1 分钟内拍板")
        case .steady: L("一般 10 分钟内拍板")
        case .deliberate: L("想清楚了再拍板")
        case .newcomer: L("这周还没拍过板")
        }
    }
}

/// 把秒数写成「7 秒」「3 分钟」「2 小时」。
public func shortDuration(_ seconds: TimeInterval) -> String {
    let s = Int(seconds.rounded())
    if s < 60 { return String(format: L("%ld 秒"), s) }
    if s < 3600 { return String(format: L("%ld 分钟"), s / 60) }
    return String(format: L("%ld 小时"), s / 3600)
}

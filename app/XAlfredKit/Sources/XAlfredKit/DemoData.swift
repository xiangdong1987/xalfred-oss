#if DEBUG
import Foundation

/// 截图用的演示数据（仅 Debug 构建）：启动参数带 `-demo` 时，首页 / 团队 / 战报 / 手表都用这里的假数据，不请求后端。
public enum DemoData {
    public static var isEnabled: Bool { ProcessInfo.processInfo.arguments.contains("-demo") }

    private static var zh: Bool { (Locale.preferredLanguages.first ?? "en").hasPrefix("zh") }
    private static func t(_ zh: String, _ en: String) -> String { DemoData.zh ? zh : en }

    private static let iso: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime]
        return f
    }()

    private struct Connector { let id, name: String; let client: String? }
    private static let connectors = [
        Connector(id: "c-claude", name: "Claude Code", client: "claude-code"),
        Connector(id: "c-codex", name: "Codex", client: "codex"),
        Connector(id: "c-cursor", name: "Cursor", client: "cursor"),
        Connector(id: "c-ops", name: "Ops Bot", client: nil),
    ]

    private static func request(_ id: String, _ connector: String, _ kind: String, _ title: String, body: String? = nil,
                                options: [String]? = nil, action: String? = nil, created: TimeInterval,
                                answeredAfter: TimeInterval? = nil, answer: [String: Any]? = nil) -> [String: Any] {
        let now = Date()
        let createdAt = now.addingTimeInterval(-created)
        var r: [String: Any] = [
            "id": id, "connectorId": connector, "kind": kind, "title": title,
            "status": answeredAfter == nil ? "pending" : "answered",
            "createdAt": iso.string(from: createdAt),
            "expiresAt": iso.string(from: createdAt.addingTimeInterval(60 * 60 * 4)),
        ]
        if let body { r["body"] = body }
        if let options { r["options"] = options }
        if let action { r["action"] = action }
        if let answeredAfter { r["answeredAt"] = iso.string(from: createdAt.addingTimeInterval(answeredAfter)) }
        if let answer { r["answer"] = answer }
        return r
    }

    private static func decode<T: Decodable>(_ value: Any) -> T {
        let data = try! JSONSerialization.data(withJSONObject: value)
        return try! JSONDecoder.xalfred.decode(T.self, from: data)
    }

    private static var pendingRaw: [[String: Any]] {
        [
            request("d1", "c-claude", "approve", t("把 v2.3 发布到生产环境？", "Deploy v2.3 to production?"),
                    body: t("全部 412 个测试已通过。迁移 0012 会给 orders 表加索引，预计 30 秒。", "All 412 tests passed. Migration 0012 adds an index on orders (about 30 s)."),
                    action: "git push origin main && ./deploy.sh production", created: 120),
            request("d2", "c-codex", "choose", t("支付回调重试用哪种策略？", "Which retry strategy for payment webhooks?"),
                    body: t("目前失败后不重试，昨天丢了 3 笔回调。", "Failed webhooks are not retried today; 3 were lost yesterday."),
                    options: [t("指数退避，最多 5 次", "Exponential backoff, 5 tries"), t("固定 1 分钟，最多 10 次", "Every minute, 10 tries"), t("写入死信队列人工处理", "Dead-letter queue, handle manually")],
                    created: 900),
            request("d3", "c-cursor", "ask", t("新落地页的主标题怎么写？", "What should the new landing page headline say?"),
                    body: t("我起草了三个版本，你也可以直接给一句。", "I drafted three versions, or just tell me yours."),
                    created: 2400),
        ]
    }

    public static var pending: [InboxRequest] { decode(pendingRaw) }

    /// 本周已处理的记录（战报 / 今日圆环用）。
    public static var recent: [InboxRequest] {
        var raw: [[String: Any]] = pendingRaw
        let titles = [
            t("合并 PR #218：修复登录超时？", "Merge PR #218: fix login timeout?"),
            t("删除 30 天前的日志？", "Delete logs older than 30 days?"),
            t("升级依赖 react 到 19？", "Upgrade react to 19?"),
            t("重启 worker-3？", "Restart worker-3?"),
            t("发布周报给团队？", "Send the weekly report to the team?"),
            t("回滚昨天的配置改动？", "Roll back yesterday's config change?"),
        ]
        var n = 0
        for day in 0..<7 {
            let count = [5, 7, 4, 8, 6, 3, 6][day]
            for i in 0..<count {
                n += 1
                let c = connectors[n % connectors.count].id
                let created = TimeInterval(day * 86_400 + 3_600 + i * 4_000)
                let approved = n % 6 != 0
                raw.append(request("h\(n)", c, "approve", titles[n % titles.count], created: created,
                                   answeredAfter: TimeInterval(20 + (n * 37) % 300), answer: ["approved": approved]))
            }
        }
        return decode(raw)
    }

    public static var summaries: [ConnectorSummary] {
        let pend = pendingRaw
        let raw: [[String: Any]] = connectors.map { c in
            let mine = pend.filter { ($0["connectorId"] as? String) == c.id }
            var s: [String: Any] = ["connectorId": c.id, "name": c.name, "revoked": false, "pendingCount": mine.count]
            if let client = c.client { s["clientName"] = client }
            if let last = mine.first {
                s["lastRequest"] = ["title": last["title"]!, "kind": last["kind"]!, "createdAt": last["createdAt"]!]
            } else {
                s["lastRequest"] = ["title": t("重启 worker-3？", "Restart worker-3?"), "kind": "approve",
                                    "createdAt": iso.string(from: Date().addingTimeInterval(-5 * 3_600))]
            }
            return s
        }
        return decode(raw)
    }

    public static func name(for connectorId: String) -> String {
        connectors.first { $0.id == connectorId }?.name ?? "AI"
    }
}
#endif

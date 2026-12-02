import SwiftUI
import WidgetKit
import XAlfredKit

/// 表盘复杂功能：不抬手 / 常亮状态下就能看到有几件事等你拍板，点一下进 XAlfred。
@main
struct XAlfredWidgetBundle: WidgetBundle {
    var body: some Widget { PendingWidget() }
}

struct PendingWidget: Widget {
    var body: some WidgetConfiguration {
        StaticConfiguration(kind: "XAlfredPending", provider: PendingProvider()) { entry in
            PendingView(entry: entry).containerBackground(.fill.tertiary, for: .widget)
        }
        .configurationDisplayName("XAlfred")
        .description(Text("显示待你拍板的 AI 请求数"))
        .supportedFamilies([.accessoryCircular, .accessoryCorner, .accessoryInline, .accessoryRectangular])
        // 后端在新请求 / 作答后发 WidgetKit 推送，复杂功能几秒内刷新；推送不到时靠下面 timeline 的 15 分钟兜底。
        .pushHandler(PendingPushHandler.self)
    }
}

struct PendingEntry: TimelineEntry {
    let date: Date
    /// nil = 没登录。
    let snapshot: PendingSnapshot?
}

struct PendingProvider: TimelineProvider {
    private static let fallbackRefresh: TimeInterval = 15 * 60
    static let cacheMaxAge: TimeInterval = 15 * 60

    func placeholder(in context: Context) -> PendingEntry {
        PendingEntry(date: .now, snapshot: PendingSnapshot(count: 2, topTitle: "继续发布吗？", topFrom: "Claude Code", fetchedAt: .now))
    }

    func getSnapshot(in context: Context, completion: @escaping (PendingEntry) -> Void) {
        if context.isPreview { return completion(placeholder(in: context)) }
        Task { completion(await PendingLoader.load()) }
    }

    func getTimeline(in context: Context, completion: @escaping (Timeline<PendingEntry>) -> Void) {
        Task {
            let entry = await PendingLoader.load()
            completion(Timeline(entries: [entry], policy: .after(.now.addingTimeInterval(Self.fallbackRefresh))))
        }
    }
}

/// 用手表 App 存在共享 keychain 里的凭据直接拉后端；失败时显示上一次成功的快照（若未过期）。
enum PendingLoader {
    static func load() async -> PendingEntry {
        let kc = WatchKeychain.shared
        guard let token = kc.read(WatchSyncKeys.token), !token.isEmpty else {
            return PendingEntry(date: .now, snapshot: nil)
        }
        let base = kc.read(WatchSyncKeys.apiBase)
            ?? (Bundle.main.object(forInfoDictionaryKey: "XAlfredAPIBase") as? String ?? "https://alfred.xfuteam.com")
        let api = APIClient(baseURL: URL(string: base)!, token: { token })
        do {
            async let page = api.inbox(status: "pending", pageSize: 1)
            async let sums = api.inboxSummaries()
            let snap = PendingSnapshot.make(page: try await page, summaries: try await sums, now: .now)
            kc.write(WatchSyncKeys.pendingSnapshot, snap.encoded())
            return PendingEntry(date: .now, snapshot: snap)
        } catch APIError.unauthorized {
            return PendingEntry(date: .now, snapshot: nil)
        } catch {
            let cached = PendingSnapshot.decode(kc.read(WatchSyncKeys.pendingSnapshot))
            let freshEnough = cached.map { Date.now.timeIntervalSince($0.fetchedAt) < PendingProvider.cacheMaxAge } ?? false
            return PendingEntry(date: .now, snapshot: freshEnough ? cached : PendingSnapshot(count: 0, topTitle: nil, topFrom: nil, fetchedAt: .now))
        }
    }
}

/// 拿到 WidgetKit 推送 token 就存进共享 keychain 并上报；没登录时由手表 App 登录后补传。
struct PendingPushHandler: WidgetPushHandler {
    init() {}

    func pushTokenDidChange(_ pushInfo: WidgetPushInfo, widgets: [WidgetInfo]) {
        let hex = pushInfo.token.map { String(format: "%02x", $0) }.joined()
        let kc = WatchKeychain.shared
        kc.write(WatchSyncKeys.widgetPushToken, hex)
        guard let token = kc.read(WatchSyncKeys.token), !token.isEmpty else { return }
        let base = kc.read(WatchSyncKeys.apiBase) ?? "https://alfred.xfuteam.com"
        Task {
            try? await APIClient(baseURL: URL(string: base)!, token: { token })
                .registerDevice(token: hex, environment: WidgetPushEnvironment.current, kind: "widget")
        }
    }
}

enum WidgetPushEnvironment {
    #if DEBUG
    static let current = "sandbox"
    #else
    static let current = "production"
    #endif
}

struct PendingView: View {
    @Environment(\.widgetFamily) private var family
    let entry: PendingEntry

    private var count: Int { entry.snapshot?.count ?? 0 }
    private var countText: String { entry.snapshot == nil ? "–" : "\(count)" }
    private var summary: String {
        guard entry.snapshot != nil else { return String(localized: "请先登录") }
        return count == 0 ? String(localized: "无待处理") : String(format: String(localized: "%ld 条待处理"), count)
    }

    var body: some View {
        switch family {
        case .accessoryCircular:
            ZStack {
                AccessoryWidgetBackground()
                VStack(spacing: 0) {
                    Image(systemName: count > 0 ? "bell.badge.fill" : "bell").font(.system(size: 12))
                    Text(verbatim: countText).font(.system(size: 20, weight: .semibold, design: .rounded))
                }
            }
            .widgetAccentable()
        case .accessoryCorner:
            Text(verbatim: countText)
                .font(.system(size: 22, weight: .semibold, design: .rounded))
                .widgetLabel { Text(verbatim: "XAlfred") }
        case .accessoryInline:
            Text(verbatim: "XAlfred · \(summary)")
        default:
            VStack(alignment: .leading, spacing: 2) {
                HStack(spacing: 4) {
                    Image(systemName: count > 0 ? "bell.badge.fill" : "bell")
                    Text(verbatim: "XAlfred · \(summary)").lineLimit(1)
                }
                .font(.headline)
                .widgetAccentable()
                if let s = entry.snapshot, let title = s.topTitle {
                    Text(verbatim: s.topFrom ?? "AI").font(.caption2).foregroundStyle(.secondary).lineLimit(1)
                    Text(verbatim: title).font(.caption).lineLimit(2)
                } else if entry.snapshot != nil {
                    Text("没有待你拍板的事").font(.caption).foregroundStyle(.secondary)
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
        }
    }
}

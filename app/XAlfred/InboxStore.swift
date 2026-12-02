import Foundation
import Observation
import XAlfredKit

/// 首页 / 团队 / 战报共用的收件箱数据：连接器概览、待处理列表、本周记录（算今日圆环与战报）。
@MainActor
@Observable
final class InboxStore {
    static let shared = InboxStore()

    private(set) var summaries: [ConnectorSummary] = []
    private(set) var pending: [InboxRequest] = []
    /// 最近 7 天（及之前最多一页）的全部请求，时间倒序。
    private(set) var recent: [InboxRequest] = []
    private(set) var loaded = false
    var error: String?

    private var state: AppState { AppState.shared }

    func refresh() async {
        #if DEBUG
        if DemoData.isEnabled {
            summaries = DemoData.summaries; pending = DemoData.pending; recent = DemoData.recent
            loaded = true; error = nil
            return
        }
        #endif
        // 待处理和概览先到先显示；本周记录（圆环 / 战报）翻页较慢，随后补上。
        async let rec = loadRecent()
        do {
            async let sums = state.api.inboxSummaries()
            async let pend = state.api.inbox(status: "pending", pageSize: 100)
            summaries = try await sums
            pending = try await pend.items.sorted { $0.expiresAt < $1.expiresAt }
            error = nil
            loaded = true
            await state.cleanupDeliveredNotifications(pendingIds: Set(pending.map(\.id)))
        } catch {
            self.error = state.handle(error)
            loaded = true
        }
        if let r = try? await rec { recent = r }
    }

    /// 翻页拉到本周开始之前为止（最多 5 页 × 100 条）。
    private func loadRecent() async throws -> [InboxRequest] {
        let weekStart = InboxStats.weekInterval().start
        var out: [InboxRequest] = []
        for page in 1...5 {
            let res = try await state.api.inbox(status: "all", page: page, pageSize: 100)
            out += res.items
            if res.items.isEmpty || page * 100 >= res.total || (res.items.last?.createdAt ?? .now) < weekStart { break }
        }
        return out
    }

    /// 作答成功后就地更新，不必等下次刷新。
    func apply(_ updated: InboxRequest) {
        if !updated.isPending { pending.removeAll { $0.id == updated.id } }
        if let i = recent.firstIndex(where: { $0.id == updated.id }) { recent[i] = updated } else { recent.insert(updated, at: 0) }
        Task { if let s = try? await state.api.inboxSummaries() { summaries = s } }
    }

    func reset() {
        summaries = []; pending = []; recent = []; loaded = false; error = nil
    }

    func name(for connectorId: String) -> String {
        summaries.first { $0.connectorId == connectorId }?.name ?? "AI"
    }

    var answeredToday: Int { InboxStats.answeredToday(recent) }
    var week: WeekReport { InboxStats.week(recent) }
}

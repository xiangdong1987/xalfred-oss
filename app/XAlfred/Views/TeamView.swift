import SwiftUI
import XAlfredKit

/// 团队：每个 AI（连接器）一张卡，点进去看它的请求记录。
struct TeamView: View {
    @Environment(InboxStore.self) private var store
    @State private var recruiting = false

    var body: some View {
        ScrollView {
            LazyVStack(spacing: 10) {
                if let error = store.error {
                    Text(verbatim: error).font(.footnote).foregroundStyle(Theme.danger)
                }
                if store.loaded && store.summaries.isEmpty {
                    empty
                }
                ForEach(store.summaries) { s in
                    NavigationLink(value: s) { row(s) }.buttonStyle(.plain)
                }
                if !store.summaries.isEmpty {
                    NavigationLink { ConnectorsManageView() } label: {
                        Label("管理令牌与吊销", systemImage: "key")
                            .font(.system(size: 14)).foregroundStyle(Theme.muted)
                            .frame(maxWidth: .infinity, minHeight: 44)
                    }
                    .padding(.top, 8)
                }
            }
            .padding(.horizontal, 20).padding(.vertical, 12)
        }
        .screenBackground()
        .navigationTitle("团队")
        .toolbarBackground(Theme.bg, for: .navigationBar)
        .toolbar {
            Button { recruiting = true } label: { Image(systemName: "plus") }
                .accessibilityLabel(Text("招募一位 AI"))
        }
        .refreshable { await store.refresh() }
        .navigationDestination(for: ConnectorSummary.self) { ConnectorTimelineView(summary: $0) }
        .navigationDestination(for: InboxRequest.self) { RequestDetailView(request: $0) }
        .sheet(isPresented: $recruiting) { NewConnectorView() }
    }

    private var empty: some View {
        VStack(spacing: 14) {
            Image(systemName: "person.2.badge.plus").font(.system(size: 36)).foregroundStyle(Theme.accent)
            Text("还没有 AI 找过你").font(.system(size: 17, weight: .bold)).foregroundStyle(Theme.text)
            Text("招募一位：选它用的客户端，把配置贴过去就行。").font(.system(size: 13)).foregroundStyle(Theme.muted).multilineTextAlignment(.center)
            Button("招募一位 AI") { recruiting = true }.buttonStyle(PrimaryButtonStyle(height: 50))
        }
        .padding(24).card(radius: 22).padding(.top, 40)
    }

    private func row(_ s: ConnectorSummary) -> some View {
        HStack(spacing: 12) {
            ConnectorAvatar(name: s.name, size: 46, dimmed: s.revoked)
            VStack(alignment: .leading, spacing: 5) {
                HStack(spacing: 6) {
                    Text(verbatim: s.name).font(.system(size: 16, weight: .semibold))
                        .foregroundStyle(s.revoked ? Theme.muted : Theme.text).lineLimit(1)
                    if let client = s.clientLabel, client != s.name { Tag(text: client) }
                    if s.revoked { Tag(text: String(localized: "已吊销")) }
                    Spacer(minLength: 0)
                    if let last = s.lastRequest {
                        Text(verbatim: last.createdAt.relative).font(.system(size: 12)).foregroundStyle(Theme.muted)
                    }
                }
                Text(verbatim: s.lastRequest?.title ?? String(localized: "暂无消息"))
                    .font(.system(size: 13)).foregroundStyle(Theme.muted).lineLimit(1)
            }
            if s.pendingCount > 0 {
                Text(verbatim: "\(s.pendingCount)")
                    .font(Theme.number(13)).foregroundStyle(Theme.onAccent)
                    .padding(.horizontal, 8).padding(.vertical, 3)
                    .background(Capsule().fill(Theme.accent))
            }
        }
        .padding(14)
        .card(fill: s.pendingCount > 0 ? Theme.surfaceHigh : Theme.surface, stroke: s.pendingCount > 0 ? Theme.accent.opacity(0.5) : Theme.stroke)
    }
}

/// 某个 AI 的请求记录：头像 + 客户端、三格统计、状态筛选、按天分组的卡片。
struct ConnectorTimelineView: View {
    enum Filter: String, CaseIterable { case all, pending, answered, expired }

    @Environment(AppState.self) private var state
    @Environment(InboxStore.self) private var store
    let summary: ConnectorSummary
    @State private var items: [InboxRequest] = []
    @State private var page = 1
    @State private var hasMore = true
    @State private var filter: Filter = .all
    @State private var error: String?
    private let pageSize = 30

    var body: some View {
        ScrollView {
            LazyVStack(alignment: .leading, spacing: 8) {
                header
                stats.padding(.top, 10)
                chips.padding(.top, 10)
                if let error { Text(verbatim: error).font(.footnote).foregroundStyle(Theme.danger) }
                ForEach(groups, id: \.title) { g in
                    Text(verbatim: g.title).font(.system(size: 12)).foregroundStyle(Theme.muted).padding(.top, 10)
                    ForEach(g.items) { item in
                        NavigationLink(value: item) { card(item) }.buttonStyle(.plain)
                    }
                }
                if filtered.isEmpty && !items.isEmpty {
                    Text("这个分类下没有记录").font(.system(size: 13)).foregroundStyle(Theme.muted).frame(maxWidth: .infinity).padding(.top, 30)
                }
                if hasMore && !items.isEmpty {
                    Button("加载更多") { Task { await load(reset: false) } }
                        .font(.system(size: 14)).frame(maxWidth: .infinity, minHeight: 44)
                }
            }
            .padding(.horizontal, 20).padding(.bottom, 24)
        }
        .screenBackground()
        .navigationBarTitleDisplayMode(.inline)
        .toolbarBackground(Theme.bg, for: .navigationBar)
        .refreshable { await load(reset: true) }
        .task { await load(reset: true) }
        .onChange(of: store.pending) { _, _ in
            // 在详情里答完回来，同步状态。
            for r in store.recent { if let i = items.firstIndex(where: { $0.id == r.id }) { items[i] = r } }
        }
    }

    private var header: some View {
        HStack(spacing: 14) {
            ConnectorAvatar(name: summary.name, size: 60, dimmed: summary.revoked)
            VStack(alignment: .leading, spacing: 6) {
                Text(verbatim: summary.name).font(.system(size: 22, weight: .heavy)).foregroundStyle(Theme.text)
                HStack(spacing: 6) {
                    if let client = summary.clientLabel {
                        Tag(text: client)
                        Text("自动识别").font(.system(size: 12)).foregroundStyle(Theme.muted)
                    } else {
                        Text("还没连上过，连上后自动识别客户端").font(.system(size: 12)).foregroundStyle(Theme.muted)
                    }
                }
            }
        }
        .padding(.top, 4)
    }

    private var stats: some View {
        let range = InboxStats.weekInterval()
        let week = store.recent.filter { $0.connectorId == summary.connectorId && $0.createdAt >= range.start }.count
        return HStack(spacing: 8) {
            StatTile(value: "\(summary.pendingCount)", label: String(localized: "待处理"), highlight: summary.pendingCount > 0)
            StatTile(value: "\(week)", label: String(localized: "本周请求"))
            StatTile(value: summary.lastRequest?.createdAt.relative ?? "—", label: String(localized: "最近活跃"))
        }
    }

    private var chips: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 8) {
                ForEach(Filter.allCases, id: \.self) { f in
                    let on = f == filter
                    Button { withAnimation(.snappy) { filter = f } } label: {
                        Text(verbatim: chipTitle(f))
                            .font(.system(size: 13, weight: on ? .semibold : .regular))
                            .foregroundStyle(on ? Theme.onAccent : Color(hex: 0xC9CFD6))
                            .padding(.horizontal, 12).padding(.vertical, 6)
                            .background(Capsule().fill(on ? Theme.accent : Theme.surface))
                            .overlay { if !on { Capsule().stroke(Theme.stroke) } }
                    }
                    .buttonStyle(.plain)
                }
            }
        }
    }

    private func chipTitle(_ f: Filter) -> String {
        switch f {
        case .all: String(localized: "全部")
        case .pending: summary.pendingCount > 0 ? "\(statusLabel("pending")) \(summary.pendingCount)" : statusLabel("pending")
        case .answered: statusLabel("answered")
        case .expired: statusLabel("expired")
        }
    }

    private var filtered: [InboxRequest] {
        filter == .all ? items : items.filter { $0.status == filter.rawValue }
    }

    private var groups: [(title: String, items: [InboxRequest])] {
        let cal = Calendar.current
        var out: [(String, [InboxRequest])] = []
        for item in filtered {
            let title: String
            if cal.isDateInToday(item.createdAt) { title = String(localized: "今天") }
            else if cal.isDateInYesterday(item.createdAt) { title = String(localized: "昨天") }
            else { title = item.createdAt.formatted(.dateTime.month().day().weekday()) }
            if out.last?.0 == title { out[out.count - 1].1.append(item) } else { out.append((title, [item])) }
        }
        return out.map { (title: $0.0, items: $0.1) }
    }

    private func card(_ item: InboxRequest) -> some View {
        let pending = item.isPending
        let faded = item.status == "expired"
        return VStack(alignment: .leading, spacing: 8) {
            HStack {
                Text(verbatim: "\(item.kindValue?.label ?? item.kind)\(item.kind == "notify" ? "" : " · " + statusLabel(item.status))")
                    .font(.system(size: 12, weight: pending ? .semibold : .regular))
                    .foregroundStyle(pending ? Theme.accent : Theme.muted)
                Spacer()
                Text(verbatim: item.createdAt.clock).font(.system(size: 12)).foregroundStyle(Theme.muted)
            }
            Text(verbatim: item.title).font(.system(size: pending ? 16 : 15, weight: pending ? .bold : .semibold))
                .foregroundStyle(Theme.text).multilineTextAlignment(.leading).lineLimit(3)
            if pending, let exp = expiryText(item.expiresAt) {
                Text(verbatim: exp).font(.system(size: 12)).foregroundStyle(Theme.muted)
            }
            if let answer = item.answer {
                HStack(alignment: .top, spacing: 8) {
                    Image(systemName: "arrowshape.turn.up.left.fill").font(.system(size: 11)).foregroundStyle(Theme.success).padding(.top, 2)
                    Text(verbatim: String(format: String(localized: "你：%@"), answer.summary)).lineLimit(2)
                }
                .font(.system(size: 13)).foregroundStyle(Color(hex: 0xDDE3EA))
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(.horizontal, 10).padding(.vertical, 8)
                .background(RoundedRectangle(cornerRadius: 10, style: .continuous).fill(Theme.bg))
            }
        }
        .padding(14)
        .card(fill: pending ? Theme.surfaceHigh : (faded ? Color(hex: 0x12151A) : Theme.surface),
              stroke: pending ? Theme.accent : (faded ? Color(hex: 0x22272F) : Theme.stroke),
              lineWidth: pending ? 1.5 : 1)
        .opacity(faded ? 0.75 : 1)
    }

    private func load(reset: Bool) async {
        let next = reset ? 1 : page + 1
        do {
            let res = try await state.api.inbox(status: "all", connectorId: summary.connectorId, page: next, pageSize: pageSize)
            items = reset ? res.items : items + res.items
            page = next
            hasMore = next * pageSize < res.total
            error = nil
        } catch {
            self.error = state.handle(error)
        }
    }
}

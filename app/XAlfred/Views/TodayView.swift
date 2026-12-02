import SwiftUI
import XAlfredKit

/// 今日：「N 件事等你拍板」+ 今日圆环 + 待处理卡片堆（左右滑）+ AI 团队此刻。
struct TodayView: View {
    @Environment(InboxStore.self) private var store
    @State private var index = 0
    @State private var recruiting = false
    @State private var doneItem: InboxRequest?
    @State private var openNext: InboxRequest?

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 0) {
                header.padding(.horizontal, 20).padding(.top, 12)
                if let error = store.error {
                    Text(verbatim: error).font(.footnote).foregroundStyle(Theme.danger).padding(.horizontal, 20).padding(.top, 8)
                }
                if !store.loaded {
                    ProgressView().frame(maxWidth: .infinity).padding(.top, 60)
                } else if store.pending.isEmpty {
                    allClear.padding(.horizontal, 20).padding(.top, 26)
                } else {
                    stack.padding(.top, 26)
                    pager.padding(.horizontal, 20).padding(.top, 12)
                }
                team.padding(.top, 28)
            }
            .padding(.bottom, 24)
        }
        .screenBackground()
        .toolbar(.hidden, for: .navigationBar)
        .refreshable { await store.refresh() }
        .navigationDestination(for: InboxRequest.self) { RequestDetailView(request: $0) }
        .navigationDestination(for: ConnectorSummary.self) { ConnectorTimelineView(summary: $0) }
        .navigationDestination(item: $openNext) { RequestDetailView(request: $0) }
        .sheet(isPresented: $recruiting) { NewConnectorView() }
        .sheet(item: $doneItem) { r in
            DoneView(request: r, connectorName: store.name(for: r.connectorId), remaining: store.pending) { next in
                doneItem = nil
                openNext = next
            } onClose: { doneItem = nil }
            .screenBackground()
        }
        .onChange(of: store.pending.count) { _, count in index = min(index, max(0, count - 1)) }
    }

    // MARK: 抬头

    private var header: some View {
        HStack(alignment: .center) {
            VStack(alignment: .leading, spacing: 6) {
                Text(verbatim: "\(Date.now.formatted(.dateTime.month().day().weekday(.wide))) · \(greeting)")
                    .font(.system(size: 13)).foregroundStyle(Theme.muted)
                Group {
                    if store.pending.isEmpty {
                        Text(store.loaded ? "今天没有\n要你拍板的事" : "正在\n查看收件箱…")
                    } else {
                        Text(verbatim: String(format: String(localized: "%ld 件事\n等你拍板"), store.pending.count))
                    }
                }
                .font(.system(size: 28, weight: .heavy)).foregroundStyle(Theme.text).lineSpacing(2)
            }
            Spacer()
            let done = store.answeredToday
            let total = done + store.pending.count
            ZStack {
                Ring(progress: total == 0 ? 0 : Double(done) / Double(total))
                VStack(spacing: 2) {
                    Text(verbatim: "\(done)").font(Theme.number(22)).foregroundStyle(Theme.text)
                    Text("今日已拍").font(.system(size: 10)).foregroundStyle(Theme.muted)
                }
            }
            .frame(width: 84, height: 84)
            .accessibilityElement(children: .combine)
        }
    }

    private var greeting: String {
        switch Calendar.current.component(.hour, from: .now) {
        case 5..<12: String(localized: "早上好")
        case 12..<18: String(localized: "下午好")
        default: String(localized: "晚上好")
        }
    }

    // MARK: 卡片堆

    private var stack: some View {
        ZStack(alignment: .top) {
            if store.pending.count - index > 2 {
                RoundedRectangle(cornerRadius: 26, style: .continuous).fill(Color(hex: 0x14171C))
                    .overlay(RoundedRectangle(cornerRadius: 26, style: .continuous).stroke(Color(hex: 0x22272F)))
                    .padding(.horizontal, 44).frame(height: 300)
            }
            if store.pending.count - index > 1 {
                RoundedRectangle(cornerRadius: 26, style: .continuous).fill(Color(hex: 0x1A1E25))
                    .overlay(RoundedRectangle(cornerRadius: 26, style: .continuous).stroke(Color(hex: 0x262C35)))
                    .padding(.horizontal, 32).frame(height: 300).offset(y: 12)
            }
            TabView(selection: $index) {
                ForEach(Array(store.pending.enumerated()), id: \.element.id) { i, r in
                    PendingCard(request: r, name: store.name(for: r.connectorId), onOpen: { openNext = $0 }) { doneItem = $0 }
                        .padding(.horizontal, 20)
                        .tag(i)
                }
            }
            .tabViewStyle(.page(indexDisplayMode: .never))
            .frame(height: 340)
            .offset(y: 26)
        }
        .frame(height: 366, alignment: .top)
    }

    private var pager: some View {
        HStack(spacing: 6) {
            ForEach(0..<min(store.pending.count, 6), id: \.self) { i in
                Capsule().fill(i == index ? Theme.accent : Theme.strokeStrong)
                    .frame(width: i == index ? 18 : 6, height: 6)
            }
            if store.pending.indices.contains(index + 1) {
                let next = store.pending[index + 1]
                Text(verbatim: String(format: String(localized: "下一件：%@ 的%@"), store.name(for: next.connectorId), next.kindValue?.label ?? ""))
                    .font(.system(size: 12)).foregroundStyle(Theme.muted).padding(.leading, 8).lineLimit(1)
            }
        }
        .frame(maxWidth: .infinity)
        .animation(.snappy, value: index)
    }

    private var allClear: some View {
        HStack(spacing: 14) {
            Image(systemName: "checkmark").font(.system(size: 22, weight: .bold)).foregroundStyle(Theme.onSuccess)
                .frame(width: 48, height: 48).background(Circle().fill(Theme.success))
            VStack(alignment: .leading, spacing: 4) {
                Text("全部搞定").font(.system(size: 17, weight: .bold)).foregroundStyle(Theme.text)
                Text("AI 们有事会推送到你的 iPhone 和手表。").font(.system(size: 13)).foregroundStyle(Theme.muted)
            }
            Spacer(minLength: 0)
        }
        .padding(18).card(radius: 22)
    }

    // MARK: AI 团队此刻

    private var team: some View {
        let members = store.summaries.filter { !$0.revoked }
        return VStack(alignment: .leading, spacing: 12) {
            HStack(alignment: .firstTextBaseline) {
                Text("AI 团队此刻").font(.system(size: 15, weight: .bold)).foregroundStyle(Theme.text)
                Spacer()
                if !members.isEmpty {
                    Text(verbatim: String(format: String(localized: "共 %ld 位"), members.count)).font(.system(size: 13)).foregroundStyle(Theme.muted)
                }
            }
            .padding(.horizontal, 20)
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(alignment: .top, spacing: 12) {
                    ForEach(members) { s in
                        NavigationLink(value: s) { member(s) }.buttonStyle(.plain)
                    }
                    Button { recruiting = true } label: {
                        VStack(spacing: 6) {
                            Image(systemName: "plus").font(.system(size: 20, weight: .semibold)).foregroundStyle(Theme.muted)
                                .frame(width: 52, height: 52)
                                .overlay(RoundedRectangle(cornerRadius: 18, style: .continuous).stroke(Theme.strokeStrong, style: StrokeStyle(lineWidth: 1.5, dash: [4, 3])))
                            Text("招募").font(.system(size: 11)).foregroundStyle(Theme.muted)
                        }
                        .frame(width: 64)
                    }
                    .buttonStyle(.plain)
                }
                .padding(.horizontal, 20).padding(.vertical, 4)
            }
        }
    }

    private func member(_ s: ConnectorSummary) -> some View {
        VStack(spacing: 6) {
            ConnectorAvatar(name: s.name, size: 52)
                .overlay {
                    if s.pendingCount > 0 {
                        RoundedRectangle(cornerRadius: 21, style: .continuous).stroke(Theme.accent, lineWidth: 2).padding(-4)
                    }
                }
            Text(verbatim: s.name).font(.system(size: 11)).foregroundStyle(Theme.text).lineLimit(1)
            Group {
                if s.pendingCount > 0 {
                    Text(verbatim: String(format: String(localized: "等你 %ld 件"), s.pendingCount)).foregroundStyle(Theme.accent)
                } else if let last = s.lastRequest {
                    Text(verbatim: last.createdAt.relative).foregroundStyle(Theme.muted)
                } else {
                    Text("还没来过").foregroundStyle(Theme.muted)
                }
            }
            .font(.system(size: 10)).lineLimit(1).padding(.top, -4)
        }
        .frame(width: 64)
    }
}

/// 卡片堆里的一张待处理卡：顶部细条 = 剩余时间；审批直接按住同意 / 拒绝，选择和提问点进详情。
struct PendingCard: View {
    @Environment(AppState.self) private var state
    @Environment(InboxStore.self) private var store
    let request: InboxRequest
    let name: String
    /// 翻页容器里的 NavigationLink 不触发导航，所以由外层负责打开详情。
    let onOpen: (InboxRequest) -> Void
    /// 卡片上直接答完：卡片会从列表消失，所以完成页由外层弹出。
    let onDone: (InboxRequest) -> Void
    @State private var busy = false

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            TimelineView(.periodic(from: .now, by: 30)) { ctx in
                GeometryReader { g in
                    let span = request.expiresAt.timeIntervalSince(request.createdAt)
                    let left = request.expiresAt.timeIntervalSince(ctx.date)
                    ZStack(alignment: .leading) {
                        Theme.stroke
                        Theme.accent.frame(width: g.size.width * (span > 0 ? max(0, min(1, left / span)) : 0))
                    }
                }
                .frame(height: 3)
            }
            Button { onOpen(request) } label: {
                VStack(alignment: .leading, spacing: 14) {
                    HStack(spacing: 10) {
                        ConnectorAvatar(name: name, size: 36)
                        VStack(alignment: .leading, spacing: 2) {
                            Text(verbatim: name).font(.system(size: 15, weight: .semibold)).foregroundStyle(Theme.text)
                            Text(verbatim: [request.createdAt.relative, expiryText(request.expiresAt)].compactMap { $0 }.joined(separator: " · "))
                                .font(.system(size: 12)).foregroundStyle(Theme.muted)
                        }
                        Spacer()
                        Tag(text: request.kindValue?.label ?? request.kind, style: .accent)
                    }
                    Text(verbatim: request.title).font(.system(size: 21, weight: .bold)).foregroundStyle(Theme.text)
                        .lineLimit(3).multilineTextAlignment(.leading)
                    if let body = request.body, !body.isEmpty {
                        Text(verbatim: body).font(.system(size: 14)).foregroundStyle(Theme.textSecondary).lineLimit(2).multilineTextAlignment(.leading)
                    }
                    if let action = request.action { ActionBlock(action: action, compact: true) }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .padding(.horizontal, 20).padding(.top, 18)
            Spacer(minLength: 12)
            actions.padding(.horizontal, 20).padding(.bottom, 20).disabled(busy)
        }
        .frame(height: 334)
        .card(radius: 26, fill: Theme.surfaceHigh, stroke: Color(hex: 0x323946))
        .clipShape(RoundedRectangle(cornerRadius: 26, style: .continuous))
        .shadow(color: .black.opacity(0.45), radius: 24, y: 12)
    }

    @ViewBuilder
    private var actions: some View {
        switch request.kindValue {
        case .approve:
            HStack(spacing: 10) {
                Button("拒绝") { submit(.approval(false, comment: nil)) }
                    .buttonStyle(SecondaryButtonStyle(height: 50)).frame(width: 96)
                HoldToApproveButton(height: 50, radius: 16) { submit(.approval(true, comment: nil)) }
            }
        default:
            Button { onOpen(request) } label: {
                Text(request.kindValue == .choose ? String(localized: "去选择") : String(localized: "去回复"))
            }
            .buttonStyle(PrimaryButtonStyle(height: 50))
        }
    }

    private func submit(_ body: AnswerBody) {
        busy = true
        Task {
            defer { busy = false }
            do {
                let updated = try await state.api.answer(requestId: request.id, body)
                store.apply(updated)
                onDone(updated)
            } catch {
                store.error = state.handle(error)
                if (error as? APIError) == .alreadyHandled { await store.refresh() }
            }
        }
    }
}

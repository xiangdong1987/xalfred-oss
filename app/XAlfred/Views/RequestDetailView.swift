import SwiftUI
import UIKit
import XAlfredKit

/// 详情 + 作答：审批（按住同意 / 拒绝 + 备注）、选择（大卡片 + 「就选 A」）、提问（输入回复）。
/// 答完原地切到完成页，可以直接「下一件」。
struct RequestDetailView: View {
    @Environment(AppState.self) private var state
    @Environment(InboxStore.self) private var store
    @Environment(\.dismiss) private var dismiss
    @State var request: InboxRequest
    var onUpdate: (InboxRequest) -> Void = { _ in }

    @State private var text = ""
    @State private var comment = ""
    @State private var picked: Int?
    @State private var busy = false
    @State private var error: String?
    @State private var done: InboxRequest?

    private var name: String { store.name(for: request.connectorId) }

    var body: some View {
        Group {
            if let done {
                DoneView(request: done, connectorName: name, remaining: store.pending.filter { $0.id != done.id }) { next in
                    withAnimation(.snappy) { reset(to: next) }
                } onClose: {
                    dismiss()
                }
            } else {
                content
            }
        }
        .screenBackground()
        .navigationBarTitleDisplayMode(.inline)
        .toolbarBackground(Theme.bg, for: .navigationBar)
    }

    private var content: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 16) {
                header
                Text(verbatim: request.title)
                    .font(.system(size: 26, weight: .heavy))
                    .foregroundStyle(Theme.text)
                    .fixedSize(horizontal: false, vertical: true)
                tags
                if let body = request.body, !body.isEmpty {
                    Text(verbatim: body).font(.system(size: 15)).foregroundStyle(Theme.textSecondary).lineSpacing(4)
                }
                if let action = request.action { ActionBlock(action: action) }
                if request.isPending, request.kindValue == .choose { options }
                answered
                if let error { Text(verbatim: error).font(.footnote).foregroundStyle(Theme.danger) }
            }
            // 内容短（如通知）时 VStack 只有文字宽，ScrollView 跟着变窄，背景只铺中间一条：撑满宽度。
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.horizontal, 24).padding(.top, 8).padding(.bottom, 24)
        }
        .scrollDismissesKeyboard(.interactively)
        .safeAreaInset(edge: .bottom) {
            if request.isPending { controls.padding(.horizontal, 20).padding(.bottom, 12).background(Theme.bg) }
        }
        .toolbar {
            ToolbarItem(placement: .principal) {
                TimelineView(.periodic(from: .now, by: 30)) { ctx in
                    HStack(spacing: 6) {
                        Image(systemName: request.isPending ? "timer" : "checkmark.circle")
                        Text(verbatim: request.isPending ? (expiryText(request.expiresAt, now: ctx.date) ?? statusLabel("expired")) : statusLabel(request.status))
                    }
                    .font(.system(size: 13)).foregroundStyle(Theme.muted)
                }
            }
        }
        .disabled(busy)
    }

    private var header: some View {
        HStack(spacing: 10) {
            ConnectorAvatar(name: name, size: 40)
            VStack(alignment: .leading, spacing: 2) {
                Text(verbatim: request.kindValue?.headline(name) ?? name).font(.system(size: 15, weight: .semibold)).foregroundStyle(Theme.text)
                Text(verbatim: "\(request.kindValue?.label ?? request.kind) · \(request.createdAt.relative)")
                    .font(.system(size: 12)).foregroundStyle(Theme.muted)
            }
        }
    }

    @ViewBuilder
    private var tags: some View {
        let client = store.summaries.first { $0.connectorId == request.connectorId }?.clientLabel
        if client != nil || request.isPending {
            HStack(spacing: 8) {
                if let k = request.kindValue { Tag(text: k.label, style: .accent) }
                if let client, client != name { Tag(text: client) }
            }
        }
    }

    private var options: some View {
        VStack(spacing: 10) {
            ForEach(Array((request.options ?? []).enumerated()), id: \.offset) { i, option in
                let selected = picked == i
                Button {
                    UISelectionFeedbackGenerator().selectionChanged()
                    picked = i
                } label: {
                    HStack(spacing: 14) {
                        Text(verbatim: letter(i))
                            .font(Theme.number(15))
                            .foregroundStyle(selected ? Theme.accent : Color(hex: 0xC9CFD6))
                            .frame(width: 36, height: 36)
                            .card(radius: 12, fill: Theme.bg)
                        Text(verbatim: option).font(.system(size: 16, weight: .semibold)).foregroundStyle(Theme.text)
                            .multilineTextAlignment(.leading)
                        Spacer(minLength: 0)
                        if selected { Image(systemName: "checkmark").font(.system(size: 17, weight: .bold)).foregroundStyle(Theme.accent) }
                    }
                    .padding(16)
                    .card(fill: selected ? Theme.accent.opacity(0.08) : Theme.surface, stroke: selected ? Theme.accent : Theme.stroke, lineWidth: selected ? 1.5 : 1)
                }
                .buttonStyle(.plain)
            }
        }
        .padding(.top, 6)
    }

    @ViewBuilder
    private var answered: some View {
        if let answer = request.answer {
            VStack(alignment: .leading, spacing: 6) {
                Text("你的回复").font(.system(size: 12)).foregroundStyle(Theme.muted)
                Text(verbatim: answer.summary).font(.system(size: 15, weight: .semibold)).foregroundStyle(Theme.text)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(14).card(fill: Theme.success.opacity(0.08), stroke: Theme.success.opacity(0.4))
        } else if !request.isPending {
            Text(request.kind == "notify" ? String(localized: "这是一条通知，无需回复") : String(localized: "已过期，无法回复"))
                .font(.system(size: 14)).foregroundStyle(Theme.muted)
        }
    }

    @ViewBuilder
    private var controls: some View {
        switch request.kindValue {
        case .approve:
            VStack(spacing: 12) {
                TextField("给 AI 留句话（可选）", text: $comment)
                    .padding(.horizontal, 14).frame(height: 48).card(radius: 14)
                HStack(spacing: 10) {
                    Button("拒绝") { submit(.approval(false, comment: comment)) }
                        .buttonStyle(SecondaryButtonStyle(height: 64)).frame(width: 108)
                    HoldToApproveButton { submit(.approval(true, comment: comment)) }
                }
                Text("按住 1 秒确认 · 防止误触 · 手表上同样可用").font(.system(size: 12)).foregroundStyle(Theme.muted)
            }
        case .choose:
            Button {
                if let picked { submit(.choice(picked)) }
            } label: {
                Text(picked.map { String(format: String(localized: "就选 %@"), letter($0)) } ?? String(localized: "选一个"))
            }
            .buttonStyle(PrimaryButtonStyle(fill: picked == nil ? Theme.surfaceHigh : Theme.accent, foreground: picked == nil ? Theme.muted : Theme.onAccent, height: 60))
            .disabled(picked == nil)
        case .ask:
            HStack(alignment: .bottom, spacing: 8) {
                TextField("输入回复", text: $text, axis: .vertical)
                    .lineLimit(1...5)
                    .padding(.horizontal, 14).padding(.vertical, 13).card(radius: 14)
                let empty = text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
                Button { submit(.text(text)) } label: {
                    Image(systemName: "arrow.up").font(.system(size: 18, weight: .bold))
                        .foregroundStyle(empty ? Theme.muted : Theme.onAccent).frame(width: 48, height: 48)
                        .background(RoundedRectangle(cornerRadius: 14, style: .continuous).fill(empty ? Theme.surfaceHigh : Theme.accent))
                }
                .accessibilityLabel(Text("发送"))
                .disabled(empty)
            }
        default:
            EmptyView()
        }
    }

    private func letter(_ i: Int) -> String { String(UnicodeScalar(UInt8(65 + min(i, 25)))) }

    private func reset(to next: InboxRequest) {
        request = next
        text = ""; comment = ""; picked = nil; error = nil; done = nil
    }

    private func submit(_ body: AnswerBody) {
        busy = true
        Task {
            defer { busy = false }
            do {
                let updated = try await state.api.answer(requestId: request.id, body)
                request = updated
                store.apply(updated)
                onUpdate(updated)
                error = nil
                withAnimation(.snappy) { done = updated }
            } catch {
                UINotificationFeedbackGenerator().notificationOccurred(.error)
                self.error = state.handle(error)
                if (error as? APIError) == .alreadyHandled, let fresh = try? await state.api.request(id: request.id) {
                    // 在手机通知 / 手表上已经答过：直接展示那次的回复，不再报错。
                    if fresh.answer != nil { self.error = nil }
                    request = fresh
                    store.apply(fresh)
                    onUpdate(fresh)
                }
            }
        }
    }
}

/// 「将要执行」代码块，可复制。
struct ActionBlock: View {
    let action: String
    var compact = false
    @State private var copied = false

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            if !compact {
                HStack {
                    Text("将要执行")
                    Spacer()
                    Button(copied ? String(localized: "已复制") : String(localized: "复制")) {
                        UIPasteboard.general.string = action
                        copied = true
                    }
                    .foregroundStyle(copied ? Theme.success : Theme.muted)
                }
                .font(.system(size: 12)).foregroundStyle(Theme.muted)
                .padding(.horizontal, 14).padding(.vertical, 10)
                Divider().overlay(Theme.stroke)
            }
            Text(verbatim: action)
                .font(Theme.code(13)).foregroundStyle(Color(hex: 0xD8DDE3))
                .lineLimit(compact ? 1 : nil).lineSpacing(4)
                .textSelection(.enabled)
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(.horizontal, compact ? 12 : 14).padding(.vertical, compact ? 10 : 12)
        }
        .card(radius: compact ? 12 : 16, fill: compact ? Theme.bg : Color(hex: 0x14171C))
    }
}

/// 从推送点进来时只有 ID：先拉单条再展示详情。
struct RequestLoaderView: View {
    @Environment(AppState.self) private var state
    @Environment(InboxStore.self) private var store
    let requestId: String
    @State private var request: InboxRequest?
    @State private var error: String?

    var body: some View {
        Group {
            if let request {
                RequestDetailView(request: request)
            } else if let error {
                ContentUnavailableView("打不开这条消息", systemImage: "exclamationmark.triangle", description: Text(verbatim: error))
            } else {
                ProgressView()
            }
        }
        .screenBackground()
        .task {
            do {
                async let r = state.api.request(id: requestId)
                if !store.loaded { await store.refresh() }
                request = try await r
            } catch {
                self.error = state.handle(error) ?? String(localized: "请重新登录")
            }
        }
    }
}

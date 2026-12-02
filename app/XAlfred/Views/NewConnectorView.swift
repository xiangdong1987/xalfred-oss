import SwiftUI
import UIKit
import XAlfredKit

/// 招募一位 AI：选客户端 → 起名 → 创建后给出这个客户端的配置片段（令牌只显示这一次）。
struct NewConnectorView: View {
    @Environment(AppState.self) private var state
    @Environment(InboxStore.self) private var store
    @Environment(\.dismiss) private var dismiss
    @State private var client: AIClient = .claudeCode
    @State private var name = ""
    @State private var created: CreatedConnector?
    @State private var busy = false
    @State private var copied = false
    @State private var error: String?
    @State private var entitlement: Entitlement?
    @State private var showPaywall = false
    /// 由「换令牌」打开：直接进配置页，可切换客户端片段。
    private let isRegenerated: Bool

    init() { isRegenerated = false }

    /// 换完令牌直接展示新配置；按已识别的客户端预选片段（从未连上过默认 Claude Code）。
    init(regenerated: CreatedConnector) {
        isRegenerated = true
        _created = State(initialValue: regenerated)
        _client = State(initialValue: AIClient.guess(forClientName: regenerated.connector.clientName) ?? .claudeCode)
    }

    private let columns = Array(repeating: GridItem(.flexible(), spacing: 8), count: 3)

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 0) {
                    if let created { setup(created) } else { form }
                    if let error { Text(verbatim: error).font(.footnote).foregroundStyle(Theme.danger).padding(.top, 12) }
                }
                .padding(.horizontal, 20).padding(.bottom, 24)
            }
            .screenBackground()
            .navigationTitle(created == nil ? String(localized: "招募一位 AI") : created!.connector.name)
            .navigationBarTitleDisplayMode(.inline)
            .toolbarBackground(Theme.bg, for: .navigationBar)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button { dismiss() } label: { Image(systemName: "xmark") }.accessibilityLabel(Text("关闭"))
                }
            }
            .safeAreaInset(edge: .bottom) {
                Group {
                    if created == nil {
                        Button { Task { await create() } } label: {
                            if busy { ProgressView().tint(Theme.onAccent) } else { Text("创建并生成配置") }
                        }
                        .buttonStyle(PrimaryButtonStyle())
                        .disabled(busy)
                    } else {
                        Button("我已粘贴好") { dismiss() }.buttonStyle(PrimaryButtonStyle())
                    }
                }
                .padding(.horizontal, 20).padding(.bottom, 12).background(Theme.bg)
            }
        }
        .interactiveDismissDisabled(created != nil && !copied)
        .onDisappear { Task { await store.refresh() } }
        .task {
            do {
                entitlement = try await state.api.entitlement()
            } catch {
                print("Failed to load entitlement: \(error)")
            }
        }
        .sheet(isPresented: $showPaywall) {
            PaywallView()
        }
    }

    private var form: some View {
        VStack(alignment: .leading, spacing: 0) {
            Text("它用什么客户端？").font(.system(size: 13)).foregroundStyle(Theme.muted).padding(.top, 14)
            LazyVGrid(columns: columns, spacing: 8) {
                ForEach(AIClient.allCases) { c in
                    let on = c == client
                    Button {
                        UISelectionFeedbackGenerator().selectionChanged()
                        client = c
                    } label: {
                        VStack(spacing: 4) {
                            Text(verbatim: c.title).font(.system(size: 14, weight: .semibold)).foregroundStyle(Theme.text)
                                .lineLimit(1).minimumScaleFactor(0.8)
                            Text(verbatim: c.kindLabel).font(.system(size: 11)).foregroundStyle(Theme.muted).lineLimit(1)
                        }
                        .frame(maxWidth: .infinity, minHeight: 66)
                        .card(radius: 16, fill: on ? Theme.accent.opacity(0.08) : Theme.surface, stroke: on ? Theme.accent : Theme.stroke, lineWidth: on ? 1.5 : 1)
                    }
                    .buttonStyle(.plain)
                }
            }
            .padding(.top, 8)

            Text("给它起个名字（同一客户端可以有多个）").font(.system(size: 13)).foregroundStyle(Theme.muted).padding(.top, 20)
            TextField(client.defaultConnectorName, text: $name)
                .font(.system(size: 15)).padding(.horizontal, 14).frame(height: 48).card(radius: 14).padding(.top, 8)

            HStack(alignment: .top, spacing: 10) {
                Image(systemName: "sparkles").foregroundStyle(Theme.accent)
                Text("创建后会给你一段 \(client.title) 的配置，贴过去就能用。连上后会自动识别客户端和版本。")
            }
            .font(.system(size: 12)).foregroundStyle(Theme.muted).padding(.top, 16)
        }
    }

    private func setup(_ created: CreatedConnector) -> some View {
        let snippet = client.snippet(mcpURL: state.apiBase.appendingPathComponent("mcp").absoluteString, token: created.token)
        return VStack(alignment: .leading, spacing: 12) {
            HStack(spacing: 12) {
                ConnectorAvatar(name: created.connector.name, size: 44)
                VStack(alignment: .leading, spacing: 4) {
                    Text(verbatim: created.connector.name).font(.system(size: 17, weight: .bold)).foregroundStyle(Theme.text)
                    Tag(text: client.title)
                }
            }
            .padding(.top, 14)

            if isRegenerated {
                Text("它用什么客户端？").font(.system(size: 13)).foregroundStyle(Theme.muted)
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 8) {
                        ForEach(AIClient.allCases) { c in
                            let on = c == client
                            Button {
                                UISelectionFeedbackGenerator().selectionChanged()
                                client = c
                                copied = false
                            } label: {
                                Text(verbatim: c.title).font(.system(size: 13, weight: .semibold)).foregroundStyle(Theme.text)
                                    .padding(.horizontal, 12).frame(height: 32)
                                    .card(radius: 10, fill: on ? Theme.accent.opacity(0.08) : Theme.surface, stroke: on ? Theme.accent : Theme.stroke, lineWidth: on ? 1.5 : 1)
                            }
                            .buttonStyle(.plain)
                        }
                    }
                }
            }

            VStack(alignment: .leading, spacing: 0) {
                HStack {
                    Text(verbatim: client.setupHint).font(.system(size: 12)).foregroundStyle(Theme.muted)
                    Spacer()
                    Button {
                        UIPasteboard.general.string = snippet
                        UINotificationFeedbackGenerator().notificationOccurred(.success)
                        copied = true
                    } label: {
                        Text(copied ? String(localized: "已复制") : String(localized: "复制"))
                            .font(.system(size: 12, weight: .bold))
                            .foregroundStyle(copied ? Theme.onSuccess : Theme.onAccent)
                            .padding(.horizontal, 12).frame(height: 30)
                            .background(RoundedRectangle(cornerRadius: 9, style: .continuous).fill(copied ? Theme.success : Theme.accent))
                    }
                }
                .padding(.leading, 14).padding(.trailing, 8).padding(.vertical, 8)
                Divider().overlay(Theme.stroke)
                Text(verbatim: snippet)
                    .font(Theme.code(12)).foregroundStyle(Color(hex: 0xD8DDE3)).lineSpacing(3)
                    .textSelection(.enabled)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(14)
            }
            .card(radius: 16, fill: Color(hex: 0x14171C))

            HStack(alignment: .top, spacing: 10) {
                Circle().stroke(Theme.accent, lineWidth: 2).frame(width: 10, height: 10).padding(.top, 3)
                Text("令牌只显示这一次，关掉后无法再查看。连上后会自动识别客户端和版本。")
            }
            .font(.system(size: 12)).foregroundStyle(Theme.muted)

            if isRegenerated {
                HStack(alignment: .top, spacing: 10) {
                    Image(systemName: "arrow.triangle.2.circlepath").foregroundStyle(Theme.accent)
                    Text("旧令牌已失效。把上面的新配置粘贴到这个 AI 就能恢复，之前的记录都还在。")
                }
                .font(.system(size: 12)).foregroundStyle(Theme.muted)
            }
        }
    }

    private func create() async {
        // Check quota before creating
        if let ent = entitlement, !ent.canCreateConnector {
            showPaywall = true
            return
        }
        
        busy = true
        defer { busy = false }
        do {
            let typed = name.trimmingCharacters(in: .whitespaces)
            created = try await state.api.createConnector(name: typed.isEmpty ? client.defaultConnectorName : typed)
            error = nil
        } catch {
            let msg = state.handle(error)
            // If quota error, show paywall
            if let msg, msg.contains("连接器数量已达上限") || msg.contains("升级") {
                showPaywall = true
            }
            self.error = msg
        }
    }
}

extension AIClient {
    /// 客户端格子里的小字：它是什么形态。
    var kindLabel: String {
        switch self {
        case .claudeCode, .codex: String(localized: "终端")
        case .cursor: String(localized: "编辑器")
        case .grok: String(localized: "API · 远程 MCP")
        case .bot: String(localized: "HTTP 直连")
        case .other: String(localized: "通用")
        }
    }
}

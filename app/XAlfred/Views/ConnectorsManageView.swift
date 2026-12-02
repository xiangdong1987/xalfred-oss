import SwiftUI
import XAlfredKit

/// 令牌管理：每个连接器的客户端、最近使用时间，可吊销。新建走「招募一位 AI」。
struct ConnectorsManageView: View {
    @Environment(AppState.self) private var state
    @Environment(InboxStore.self) private var store
    @State private var connectors: [Connector] = []
    @State private var revoking: Connector?
    @State private var rotating: Connector?
    @State private var regenerated: CreatedConnector?
    @State private var recruiting = false
    @State private var error: String?

    var body: some View {
        ScrollView {
            LazyVStack(spacing: 10) {
                if let error { Text(verbatim: error).font(.footnote).foregroundStyle(Theme.danger) }
                ForEach(connectors) { c in row(c) }
                Text("令牌丢了或失效时点「换令牌」：旧令牌作废，名字和记录都保留，不用删了重建。")
                    .font(.system(size: 12)).foregroundStyle(Theme.muted).padding(.top, 6)
                Text("吊销后这个 AI 的令牌立即失效，它再也不能找你；记录会保留。")
                    .font(.system(size: 12)).foregroundStyle(Theme.muted)
            }
            .padding(.horizontal, 20).padding(.vertical, 12)
        }
        .screenBackground()
        .navigationTitle("管理令牌与吊销")
        .navigationBarTitleDisplayMode(.inline)
        .toolbarBackground(Theme.bg, for: .navigationBar)
        .toolbar {
            Button { recruiting = true } label: { Image(systemName: "plus") }.accessibilityLabel(Text("招募一位 AI"))
        }
        .task { await load() }
        .sheet(isPresented: $recruiting, onDismiss: { Task { await load() } }) { NewConnectorView() }
        .sheet(item: $regenerated, onDismiss: { Task { await load() } }) { NewConnectorView(regenerated: $0) }
        .confirmationDialog("旧令牌会立即失效，需要把新配置重新粘贴到这个 AI。记录会保留。", isPresented: Binding(get: { rotating != nil }, set: { if !$0 { rotating = nil } }), titleVisibility: .visible) {
            Button("生成新令牌") {
                if let c = rotating { Task { await rotate(c) } }
            }
        }
        .confirmationDialog("吊销后这个 AI 再也不能找你，确定吗？", isPresented: Binding(get: { revoking != nil }, set: { if !$0 { revoking = nil } }), titleVisibility: .visible) {
            Button("吊销", role: .destructive) {
                if let c = revoking { Task { await revoke(c) } }
            }
        }
    }

    private func row(_ c: Connector) -> some View {
        HStack(spacing: 12) {
            ConnectorAvatar(name: c.name, size: 40, dimmed: c.isRevoked)
            VStack(alignment: .leading, spacing: 4) {
                Text(verbatim: c.name).font(.system(size: 15, weight: .semibold)).foregroundStyle(c.isRevoked ? Theme.muted : Theme.text)
                Text(verbatim: c.clientLabel ?? String(localized: "未识别客户端")).font(.system(size: 12)).foregroundStyle(Theme.textSecondary)
                Text(verbatim: c.isRevoked ? String(localized: "已吊销") : (c.lastUsedAt.map { String(format: String(localized: "最近使用 %@"), $0.relative) } ?? String(localized: "从未使用")))
                    .font(.system(size: 12)).foregroundStyle(Theme.muted)
            }
            Spacer()
            if !c.isRevoked {
                Button("换令牌") { rotating = c }
                    .font(.system(size: 14, weight: .semibold)).foregroundStyle(Theme.accent)
                    .padding(.horizontal, 12).frame(height: 34)
                    .overlay(Capsule().stroke(Theme.accent.opacity(0.5)))
                    .buttonStyle(.plain)
                Button("吊销", role: .destructive) { revoking = c }
                    .font(.system(size: 14, weight: .semibold)).foregroundStyle(Theme.danger)
                    .padding(.horizontal, 12).frame(height: 34)
                    .overlay(Capsule().stroke(Theme.danger.opacity(0.5)))
                    .buttonStyle(.plain)
            }
        }
        .padding(14).card()
    }

    private func load() async {
        do { connectors = try await state.api.connectors(); error = nil } catch { self.error = state.handle(error) }
    }

    private func rotate(_ c: Connector) async {
        do {
            regenerated = try await state.api.rotateConnectorToken(id: c.id)
            error = nil
        } catch { self.error = state.handle(error) }
    }

    private func revoke(_ c: Connector) async {
        do {
            try await state.api.revokeConnector(id: c.id)
            await load()
            await store.refresh()
        } catch { self.error = state.handle(error) }
    }
}

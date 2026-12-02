import SwiftUI

struct SettingsView: View {
    @Environment(AppState.self) private var state
    @State private var confirmDelete = false
    @State private var error: String?

    var body: some View {
        Form {
            Section {
                NavigationLink { UsageView() } label: { Label("使用情况与订阅", systemImage: "chart.bar") }
                NavigationLink { ConnectorsManageView() } label: { Label("管理令牌与吊销", systemImage: "key") }
            }
            .listRowBackground(Theme.surface)
            if let user = state.user {
                Section("账号") {
                    LabeledContent("名字", value: user.displayName.isEmpty ? "—" : user.displayName)
                    LabeledContent("邮箱", value: user.email ?? "—")
                }
                .listRowBackground(Theme.surface)
            }
            Section {
                Button("退出登录") { state.signOut() }
            }
            .listRowBackground(Theme.surface)
            Section {
                Button("删除账号", role: .destructive) { confirmDelete = true }
            } footer: {
                Text("删除后，你的连接器、消息和推送设备会被永久删除，所有 AI 的令牌立即失效。")
            }
            .listRowBackground(Theme.surface)
            if let error { Section { Text(error).foregroundStyle(.red) } }
        }
        .scrollContentBackground(.hidden)
        .screenBackground()
        .navigationTitle("设置")
        .toolbarBackground(Theme.bg, for: .navigationBar)
        .confirmationDialog("永久删除账号和全部数据？", isPresented: $confirmDelete, titleVisibility: .visible) {
            Button("删除账号", role: .destructive) {
                Task {
                    do { try await state.deleteAccount() } catch { self.error = state.handle(error) }
                }
            }
        }
    }
}

import SwiftUI

struct RootView: View {
    @Environment(AppState.self) private var state

    var body: some View {
        @Bindable var state = state
        Group {
            if state.isLoggedIn {
                MainTabView()
                    .task { await state.loadUser() }
            } else {
                LoginView()
                    .onAppear { InboxStore.shared.reset() }
            }
        }
        .preferredColorScheme(.dark)
        .tint(Theme.accent)
        .sheet(item: Binding(
            get: { state.openRequestId.map(IdentifiedID.init) },
            set: { state.openRequestId = $0?.id }
        )) { item in
            NavigationStack { RequestLoaderView(requestId: item.id) }
                .environment(InboxStore.shared)
        }
    }
}

struct IdentifiedID: Identifiable {
    let id: String
}

/// 四个页签：今日（待拍板）/ 团队（各 AI 的请求记录）/ 战报（可分享）/ 我。
struct MainTabView: View {
    @State private var store = InboxStore.shared

    var body: some View {
        TabView {
            NavigationStack { TodayView() }
                .tabItem { Label("今日", systemImage: "rectangle.stack.fill") }
                .badge(store.pending.count)
            NavigationStack { TeamView() }
                .tabItem { Label("团队", systemImage: "person.2.fill") }
            NavigationStack { ReportView() }
                .tabItem { Label("战报", systemImage: "chart.bar.fill") }
            NavigationStack { SettingsView() }
                .tabItem { Label("我", systemImage: "person.crop.circle") }
        }
        .environment(store)
        .task { await store.refresh() }
    }
}

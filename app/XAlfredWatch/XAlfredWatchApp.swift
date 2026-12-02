import SwiftUI
import XAlfredKit

@main
struct XAlfredWatchApp: App {
    @Environment(\.scenePhase) private var scenePhase
    @State private var store = WatchStore.shared

    var body: some Scene {
        WindowGroup {
            WatchInboxView().environment(store)
        }
        // 抬腕 / 从通知进入都会回到 active：重新拉数据，避免看到过期列表。
        .onChange(of: scenePhase) { _, phase in
            if phase == .active { Task { await store.refresh() } }
        }
    }
}

struct WatchInboxView: View {
    @Environment(WatchStore.self) private var store

    var body: some View {
        NavigationStack {
            Group {
                if !store.isLoggedIn {
                    Text("请先在 iPhone 上登录 XAlfred").multilineTextAlignment(.center).foregroundStyle(.secondary)
                } else {
                    List {
                        if let error = store.error {
                            Text(error).font(.footnote).foregroundStyle(.orange)
                        }
                        if store.items.isEmpty && store.error == nil && !store.loading {
                            Label("全部搞定", systemImage: "checkmark.circle.fill").foregroundStyle(WatchTheme.success)
                        }
                        ForEach(store.items) { item in
                            NavigationLink { WatchDetailView(request: item) } label: { row(item) }
                        }
                    }
                    .refreshable { await store.refresh() }
                }
            }
            .navigationTitle("XAlfred")
        }
        .tint(WatchTheme.accent)
        .task { await store.refresh() }
    }

    private func row(_ item: InboxRequest) -> some View {
        HStack(alignment: .top, spacing: 6) {
            WatchAvatar(name: store.name(for: item))
            VStack(alignment: .leading, spacing: 2) {
                Text(verbatim: "\(store.name(for: item)) · \(item.kindValue?.label ?? item.kind)").font(.system(size: 11)).foregroundStyle(WatchTheme.accent).lineLimit(1)
                Text(item.title).font(.system(size: 14, weight: .semibold)).lineLimit(2)
            }
        }
    }
}

struct WatchAvatar: View {
    let name: String
    var size: CGFloat = 20

    var body: some View {
        let c = AvatarPalette.rgb(for: name)
        RoundedRectangle(cornerRadius: size * 0.32, style: .continuous)
            .fill(Color(red: c.r, green: c.g, blue: c.b))
            .frame(width: size, height: size)
            .overlay(Text(AvatarPalette.letter(for: name)).font(.system(size: size * 0.5, weight: .semibold)).foregroundStyle(.white))
    }
}

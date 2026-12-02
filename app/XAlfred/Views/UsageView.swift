import StoreKit
import SwiftUI
import XAlfredKit

struct UsageView: View {
    @Environment(AppState.self) private var appState
    @StateObject private var subscriptionManager = SubscriptionManager.shared
    @State private var entitlement: Entitlement?
    @State private var isLoading = false
    @State private var showPaywall = false
    @State private var showManageSubscriptions = false

    var body: some View {
        NavigationStack {
            List {
                // Plan Section
                Section {
                    if subscriptionManager.status.plan == .pro {
                        HStack {
                            Image(systemName: "crown.fill")
                                .foregroundStyle(Theme.accent)
                            
                            VStack(alignment: .leading, spacing: 4) {
                                Text(verbatim: "XAlfred Pro")
                                    .font(.system(size: 17, weight: .semibold))
                                
                                if subscriptionManager.status.isInTrial {
                                    Text(verbatim: String(localized: "试用中"))
                                        .font(.system(size: 14))
                                        .foregroundStyle(Theme.muted)
                                } else if let expires = subscriptionManager.status.expiresAt {
                                    Text(verbatim: String(format: String(localized: "续订至 %@"), expires.formatted(date: .abbreviated, time: .omitted)))
                                        .font(.system(size: 14))
                                        .foregroundStyle(Theme.muted)
                                }
                            }
                            
                            Spacer()
                        }
                    } else {
                        HStack {
                            VStack(alignment: .leading, spacing: 4) {
                                Text(verbatim: String(localized: "免费版"))
                                    .font(.system(size: 17, weight: .semibold))
                                
                                Text(verbatim: String(localized: "1 连接器，50 决策/月"))
                                    .font(.system(size: 14))
                                    .foregroundStyle(Theme.muted)
                            }
                            
                            Spacer()
                            
                            Button {
                                showPaywall = true
                            } label: {
                                Text(verbatim: String(localized: "升级"))
                                    .font(.system(size: 15, weight: .medium))
                                    .foregroundStyle(.white)
                                    .padding(.horizontal, 16)
                                    .padding(.vertical, 8)
                                    .background(Theme.accent)
                                    .clipShape(Capsule())
                            }
                        }
                    }
                } header: {
                    Text(verbatim: String(localized: "订阅计划"))
                }
                
                // Usage Section
                if let ent = entitlement {
                    Section {
                        UsageRow(
                            icon: "link.circle.fill",
                            title: String(localized: "连接器"),
                            current: ent.connectorsUsed,
                            max: ent.maxConnectors,
                            color: Theme.accent
                        )
                        
                        UsageRow(
                            icon: "hand.tap.fill",
                            title: String(localized: "本月决策"),
                            current: ent.decisionsUsed,
                            max: ent.maxDecisionsMonth,
                            color: Theme.accent
                        )
                    } header: {
                        Text(verbatim: String(localized: "使用情况"))
                    } footer: {
                        if !ent.isPro {
                            Text(verbatim: String(localized: "升级 Pro 版可解锁无限连接器和决策"))
                        }
                    }
                }
                
                // Manage Section：只有 StoreKit 里有有效订阅才显示
                if subscriptionManager.status.plan == .pro {
                    Section {
                        Button {
                            showManageSubscriptions = true
                        } label: {
                            HStack {
                                Text(verbatim: String(localized: "管理订阅"))
                                    .foregroundStyle(Theme.text)
                                Spacer()
                                Image(systemName: "arrow.up.forward.app")
                                    .font(.system(size: 14))
                                    .foregroundStyle(Theme.muted)
                            }
                        }
                    }
                }
            }
            .navigationTitle(String(localized: "使用情况"))
            .refreshable {
                await loadEntitlement()
            }
        }
        .sheet(isPresented: $showPaywall) {
            PaywallView()
        }
        // 系统自带的订阅管理面板：留在 App 内，沙盒订阅也能看到。
        .manageSubscriptionsSheet(isPresented: $showManageSubscriptions)
        .task {
            await loadEntitlement()
        }
    }
    
    private func loadEntitlement() async {
        isLoading = true
        defer { isLoading = false }
        
        do {
            entitlement = try await appState.api.entitlement()
        } catch {
            print("Failed to load entitlement: \(error)")
        }
    }
}

struct UsageRow: View {
    let icon: String
    let title: String
    let current: Int
    let max: Int
    let color: Color
    
    private var percentage: Double {
        guard max > 0 else { return 0 }
        return min(Double(current) / Double(max), 1.0)
    }
    
    private var text: String {
        if max == 0 {
            return String(localized: "无限制")
        }
        return "\(current) / \(max)"
    }
    
    var body: some View {
        VStack(spacing: 12) {
            HStack {
                Image(systemName: icon)
                    .font(.system(size: 16))
                    .foregroundStyle(color)
                    .frame(width: 24)
                
                Text(verbatim: title)
                    .font(.system(size: 16))
                    .foregroundStyle(Theme.text)
                
                Spacer()
                
                Text(verbatim: text)
                    .font(.system(size: 15, weight: .medium))
                    .foregroundStyle(current >= max && max > 0 ? .red : Theme.text)
            }
            
            if max > 0 {
                GeometryReader { geo in
                    ZStack(alignment: .leading) {
                        RoundedRectangle(cornerRadius: 4)
                            .fill(Theme.muted.opacity(0.2))
                        
                        RoundedRectangle(cornerRadius: 4)
                            .fill(current >= max ? .red : color)
                            .frame(width: geo.size.width * percentage)
                    }
                }
                .frame(height: 6)
            }
        }
    }
}

#Preview {
    UsageView()
        .environment(AppState.shared)
}

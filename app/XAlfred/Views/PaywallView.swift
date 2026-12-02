import SwiftUI
import StoreKit
import XAlfredKit

struct PaywallView: View {
    @Environment(\.dismiss) private var dismiss
    @StateObject private var subscriptionManager = SubscriptionManager.shared
    @State private var selectedProduct: Product?
    @State private var isPurchasing = false
    @State private var errorMessage: String?
    
    let showCloseButton: Bool
    
    init(showCloseButton: Bool = true) {
        self.showCloseButton = showCloseButton
    }
    
    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(spacing: 32) {
                    // Header
                    VStack(spacing: 12) {
                        Image(systemName: "crown.fill")
                            .font(.system(size: 60))
                            .foregroundStyle(Theme.accent)
                        
                        Text(verbatim: "XAlfred Pro")
                            .font(.system(size: 32, weight: .bold))
                        
                        Text(verbatim: String(localized: "无限连接器，无限决策"))
                            .font(.system(size: 17))
                            .foregroundStyle(Theme.textSecondary)
                    }
                    .padding(.top, 40)
                    
                    // Features
                    VStack(spacing: 20) {
                        FeatureRow(icon: "link.circle.fill", title: String(localized: "无限连接器"), description: String(localized: "连接所有 AI 助手"))
                        FeatureRow(icon: "hand.tap.fill", title: String(localized: "无限决策"), description: String(localized: "每月处理无限请求"))
                        FeatureRow(icon: "applewatch", title: String(localized: "手表支持"), description: String(localized: "抬腕即答，随时响应"))
                        FeatureRow(icon: "bell.badge.fill", title: String(localized: "实时通知"), description: String(localized: "推送直达，不错过任何请求"))
                    }
                    .padding(.horizontal, 24)
                    
                    // Products
                    if subscriptionManager.isLoading {
                        ProgressView()
                            .padding()
                    } else if subscriptionManager.products.isEmpty {
                        Text(verbatim: String(localized: "加载订阅选项失败"))
                            .foregroundStyle(Theme.muted)
                            .padding()
                    } else {
                        VStack(spacing: 12) {
                            ForEach(subscriptionManager.products) { product in
                                ProductCard(product: product, isSelected: selectedProduct?.id == product.id) {
                                    selectedProduct = product
                                }
                            }
                        }
                        .padding(.horizontal, 24)
                    }
                    
                    // Subscribe Button
                    if let product = selectedProduct {
                        VStack(spacing: 12) {
                            Button {
                                Task { await purchase(product) }
                            } label: {
                                if isPurchasing {
                                    ProgressView()
                                        .tint(.white)
                                } else {
                                    Text(verbatim: String(localized: "开始 14 天免费试用"))
                                        .font(.system(size: 17, weight: .semibold))
                                }
                            }
                            .frame(maxWidth: .infinity)
                            .frame(height: 50)
                            .background(Theme.accent)
                            .foregroundStyle(.white)
                            .clipShape(RoundedRectangle(cornerRadius: 12))
                            .disabled(isPurchasing)
                            
                            Text(verbatim: String(localized: "试用期后自动续订，可随时取消"))
                                .font(.system(size: 13))
                                .foregroundStyle(Theme.muted)
                        }
                        .padding(.horizontal, 24)
                    }
                    
                    // Error
                    if let error = errorMessage {
                        Text(verbatim: error)
                            .font(.system(size: 14))
                            .foregroundStyle(.red)
                            .padding(.horizontal, 24)
                    }
                    
                    // Restore
                    Button {
                        Task { await restore() }
                    } label: {
                        Text(verbatim: String(localized: "恢复购买"))
                            .font(.system(size: 15))
                            .foregroundStyle(Theme.accent)
                    }
                    .disabled(isPurchasing)
                    
                    // Terms
                    HStack(spacing: 16) {
                        Link(String(localized: "服务条款"), destination: URL(string: "https://alfred.xfuteam.com/terms")!)
                        Text(verbatim: "·")
                        Link(String(localized: "隐私政策"), destination: URL(string: "https://alfred.xfuteam.com/privacy")!)
                    }
                    .font(.system(size: 13))
                    .foregroundStyle(Theme.muted)
                    .padding(.bottom, 40)
                }
            }
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                if showCloseButton {
                    ToolbarItem(placement: .topBarTrailing) {
                        Button {
                            dismiss()
                        } label: {
                            Image(systemName: "xmark.circle.fill")
                                .foregroundStyle(Theme.muted)
                        }
                    }
                }
            }
        }
        .task {
            if subscriptionManager.products.isEmpty {
                await subscriptionManager.loadProducts()
            }
            if selectedProduct == nil {
                selectedProduct = subscriptionManager.products.first
            }
        }
    }
    
    private func purchase(_ product: Product) async {
        isPurchasing = true
        errorMessage = nil
        
        do {
            _ = try await subscriptionManager.purchase(product)
            dismiss()
        } catch {
            errorMessage = error.localizedDescription
        }
        
        isPurchasing = false
    }
    
    private func restore() async {
        isPurchasing = true
        errorMessage = nil
        await subscriptionManager.restorePurchases()
        
        if subscriptionManager.status.plan == .pro {
            dismiss()
        } else {
            errorMessage = String(localized: "未找到有效订阅")
        }
        
        isPurchasing = false
    }
}

struct FeatureRow: View {
    let icon: String
    let title: String
    let description: String
    
    var body: some View {
        HStack(spacing: 16) {
            Image(systemName: icon)
                .font(.system(size: 24))
                .foregroundStyle(Theme.accent)
                .frame(width: 40, height: 40)
            
            VStack(alignment: .leading, spacing: 4) {
                Text(verbatim: title)
                    .font(.system(size: 16, weight: .semibold))
                    .foregroundStyle(Theme.text)
                
                Text(verbatim: description)
                    .font(.system(size: 14))
                    .foregroundStyle(Theme.textSecondary)
            }
            
            Spacer()
        }
    }
}

struct ProductCard: View {
    let product: Product
    let isSelected: Bool
    let onTap: () -> Void
    
    private var isYearly: Bool {
        product.id.contains("yearly")
    }
    
    private var savingsText: String? {
        guard isYearly else { return nil }
        return String(localized: "省 2 个月")
    }
    
    var body: some View {
        Button(action: onTap) {
            HStack {
                VStack(alignment: .leading, spacing: 6) {
                    HStack(spacing: 8) {
                        Text(verbatim: product.displayName)
                            .font(.system(size: 17, weight: .semibold))
                            .foregroundStyle(Theme.text)
                        
                        if let savings = savingsText {
                            Text(verbatim: savings)
                                .font(.system(size: 12, weight: .medium))
                                .padding(.horizontal, 8)
                                .padding(.vertical, 3)
                                .background(Theme.accent.opacity(0.15))
                                .foregroundStyle(Theme.accent)
                                .clipShape(Capsule())
                        }
                    }
                    
                    Text(verbatim: product.description)
                        .font(.system(size: 14))
                        .foregroundStyle(Theme.textSecondary)
                        .lineLimit(2)
                }
                
                Spacer()
                
                VStack(alignment: .trailing, spacing: 4) {
                    Text(verbatim: product.displayPrice)
                        .font(.system(size: 20, weight: .bold))
                        .foregroundStyle(Theme.text)
                    
                    Text(verbatim: isYearly ? String(localized: "/年") : String(localized: "/月"))
                        .font(.system(size: 13))
                        .foregroundStyle(Theme.muted)
                }
            }
            .padding(16)
            .background(Theme.surface)
            .overlay {
                RoundedRectangle(cornerRadius: 12)
                    .strokeBorder(isSelected ? Theme.accent : Color.clear, lineWidth: 2)
            }
            .clipShape(RoundedRectangle(cornerRadius: 12))
        }
    }
}

#Preview {
    PaywallView()
}

import Foundation
import StoreKit

public enum SubscriptionPlan: String, Sendable {
    case free
    case pro
}

public struct SubscriptionStatus: Sendable {
    public let plan: SubscriptionPlan
    public let expiresAt: Date?
    public let isInTrial: Bool
    public let autoRenewing: Bool

    public init(plan: SubscriptionPlan, expiresAt: Date? = nil, isInTrial: Bool = false, autoRenewing: Bool = false) {
        self.plan = plan
        self.expiresAt = expiresAt
        self.isInTrial = isInTrial
        self.autoRenewing = autoRenewing
    }
}

/// 订阅管理：StoreKit 2 购买 / 恢复，并把交易 JWS 交给服务端校验（服务端才是配额的依据）。
///
/// 链路：登录后 `configure(appAccountToken:uploader:)` → 购买时带 appAccountToken →
/// 购买成功 / Transaction.updates / 启动与恢复时的 currentEntitlements 都把 jwsRepresentation 上报。
/// 上报失败不影响本地状态，下次启动或恢复会重试；续订、过期、退款另由 Apple 服务端通知直达后端。
@MainActor
public final class SubscriptionManager: ObservableObject {
    public static let shared = SubscriptionManager()

    @Published public private(set) var status: SubscriptionStatus = SubscriptionStatus(plan: .free)
    @Published public private(set) var products: [Product] = []
    @Published public private(set) var isLoading = false
    /// 最近一次服务端返回的权益（上报成功后更新）。
    @Published public private(set) var serverEntitlement: Entitlement?

    private let productIDs = [
        "com.xfuteam.alfred.pro.monthly",
        "com.xfuteam.alfred.pro.yearly"
    ]

    private var updateTask: Task<Void, Never>?
    private var appAccountToken: UUID?
    private var uploader: (@Sendable (String) async throws -> Entitlement)?
    /// 本次进程里已成功上报的交易 ID，避免同一笔反复上传。
    private var uploaded: Set<UInt64> = []

    private init() {
        updateTask = Task {
            await loadProducts()
            await updateSubscriptionStatus()
            for await result in Transaction.updates {
                // 续订、家庭共享、在别的设备买的、Ask to Buy 通过后，都会从这里来。
                if case .verified(let transaction) = result {
                    await upload(result.jwsRepresentation, id: transaction.id)
                    await transaction.finish()
                }
                await updateSubscriptionStatus()
            }
        }
    }

    deinit {
        updateTask?.cancel()
    }

    // MARK: - Public Methods

    /// 登录后调用：token 来自 `GET /api/v1/me/entitlement` 的 appAccountToken，uploader 调 `APIClient.verifySubscription`。
    /// 退出登录时传 nil。配置后会立即把当前有效订阅同步一次。
    public func configure(appAccountToken: String?, uploader: (@Sendable (String) async throws -> Entitlement)?) async {
        self.appAccountToken = appAccountToken.flatMap(UUID.init(uuidString:))
        self.uploader = uploader
        uploaded.removeAll()
        serverEntitlement = nil
        if uploader != nil {
            await syncCurrentEntitlements()
        }
    }

    public func loadProducts() async {
        isLoading = true
        defer { isLoading = false }

        do {
            products = try await Product.products(for: productIDs)
                .sorted { $0.price < $1.price }
        } catch {
            print("SubscriptionManager: Failed to load products: \(error)")
            products = []
        }
    }

    public func purchase(_ product: Product) async throws -> Transaction? {
        var options: Set<Product.PurchaseOption> = []
        if let appAccountToken {
            options.insert(.appAccountToken(appAccountToken))
        }
        let result = try await product.purchase(options: options)

        switch result {
        case .success(let verification):
            let transaction = try checkVerified(verification)
            // 先让服务端记账再 finish：上报失败时交易不 finish，StoreKit 会在 updates 里再给一次。
            let synced = await upload(verification.jwsRepresentation, id: transaction.id)
            if synced || uploader == nil {
                await transaction.finish()
            }
            await updateSubscriptionStatus()
            return transaction

        case .userCancelled, .pending:
            return nil

        @unknown default:
            return nil
        }
    }

    public func restorePurchases() async {
        // AppStore.sync 会拉取该 Apple ID 的全部交易（可能弹出登录），之后再上报。
        try? await AppStore.sync()
        uploaded.removeAll()
        await updateSubscriptionStatus()
    }

    public func updateSubscriptionStatus() async {
        await syncCurrentEntitlements()

        // TestFlight 不再本地赠送 Pro：和正式版一样走付费墙，TestFlight 内购买免费、走沙盒，正好用来测购买链路。
        var highestStatus: SubscriptionStatus?
        var highestTransaction: Transaction?

        for await result in Transaction.currentEntitlements {
            do {
                let transaction = try checkVerified(result)

                // 只处理订阅
                guard transaction.productType == .autoRenewable else { continue }

                if let product = products.first(where: { $0.id == transaction.productID }) {
                    if let subscription = product.subscription {
                        let status = (try? await subscription.status)?.first
                        let expiresAt = transaction.expirationDate
                        let isInTrial = status?.state == .subscribed && transaction.offerType == .introductory
                        var autoRenewing = false
                        if case .verified(let renewal)? = status?.renewalInfo {
                            autoRenewing = renewal.willAutoRenew
                        }

                        let currentStatus = SubscriptionStatus(
                            plan: .pro,
                            expiresAt: expiresAt,
                            isInTrial: isInTrial,
                            autoRenewing: autoRenewing
                        )

                        // 选择最高等级的订阅（未过期的）
                        if let expires = expiresAt, expires > Date() {
                            if highestTransaction == nil || (highestTransaction?.expirationDate ?? .distantPast) < expires {
                                highestStatus = currentStatus
                                highestTransaction = transaction
                            }
                        }
                    }
                }
            } catch {
                print("SubscriptionManager: Failed to verify transaction: \(error)")
            }
        }

        status = highestStatus ?? SubscriptionStatus(plan: .free)
    }

    // MARK: - Server sync

    /// 把当前所有有效的自动续订交易上报（启动、登录、恢复购买时）。
    private func syncCurrentEntitlements() async {
        guard uploader != nil else { return }
        for await result in Transaction.currentEntitlements {
            guard case .verified(let transaction) = result, transaction.productType == .autoRenewable else { continue }
            await upload(result.jwsRepresentation, id: transaction.id)
        }
    }

    /// 上报一笔交易；未登录（uploader 为空）或已上报过直接返回。返回是否已同步到服务端。
    @discardableResult
    private func upload(_ jws: String, id: UInt64) async -> Bool {
        guard let uploader else { return false }
        if uploaded.contains(id) { return true }
        do {
            serverEntitlement = try await uploader(jws)
            uploaded.insert(id)
            return true
        } catch {
            print("SubscriptionManager: Failed to sync transaction \(id): \(error)")
            return false
        }
    }

    // MARK: - Private Helpers

    private func checkVerified<T>(_ result: VerificationResult<T>) throws -> T {
        switch result {
        case .unverified:
            throw StoreError.failedVerification
        case .verified(let safe):
            return safe
        }
    }
}

public enum StoreError: Error, LocalizedError {
    case failedVerification

    public var errorDescription: String? {
        switch self {
        case .failedVerification:
            return L("订阅验证失败")
        }
    }
}

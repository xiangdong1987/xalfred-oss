import SwiftUI
import UIKit
import UserNotifications
import XAlfredKit

@main
struct XAlfredApp: App {
    @UIApplicationDelegateAdaptor(AppDelegate.self) private var delegate
    @Environment(\.scenePhase) private var scenePhase
    @State private var state = AppState.shared

    var body: some Scene {
        WindowGroup {
            RootView()
                .environment(state)
        }
        .onChange(of: scenePhase) { _, phase in
            if phase == .active {
                state.registerForPush()
                Task { await state.uploadDeviceToken() }
                if state.isLoggedIn { Task { await InboxStore.shared.refresh() } }
            }
        }
    }
}

final class AppDelegate: NSObject, UIApplicationDelegate, UNUserNotificationCenterDelegate {
    func application(_ application: UIApplication, didFinishLaunchingWithOptions launchOptions: [UIApplication.LaunchOptionsKey: Any]? = nil) -> Bool {
        let center = UNUserNotificationCenter.current()
        center.delegate = self
        // 合并而不是覆盖：保留 Notification Service Extension 动态注册的 choose category。
        center.getNotificationCategories { existing in
            center.setNotificationCategories(existing.union(NotificationCatalog.staticCategories()))
        }
        return true
    }

    func application(_ application: UIApplication, didRegisterForRemoteNotificationsWithDeviceToken deviceToken: Data) {
        Task { @MainActor in AppState.shared.didRegister(deviceToken: deviceToken) }
    }

    func application(_ application: UIApplication, didFailToRegisterForRemoteNotificationsWithError error: Error) {
        print("[push] register failed: \(error)")
    }

    // 前台也展示收件箱推送。
    func userNotificationCenter(_ center: UNUserNotificationCenter, willPresent notification: UNNotification) async -> UNNotificationPresentationOptions {
        // 新请求进来时首页的卡片堆立刻更新。
        if NotificationCatalog.requestId(from: notification.request.content.userInfo) != nil {
            Task { @MainActor in await InboxStore.shared.refresh() }
        }
        return [.banner, .sound, .list]
    }

    func userNotificationCenter(_ center: UNUserNotificationCenter, didReceive response: UNNotificationResponse) async {
        let content = response.notification.request.content
        guard let requestId = NotificationCatalog.requestId(from: content.userInfo) else { return }
        let text = (response as? UNTextInputNotificationResponse)?.userText
        if let body = NotificationCatalog.answer(forAction: response.actionIdentifier, userText: text) {
            await AppState.shared.answerFromNotification(requestId: requestId, body: body, notificationId: response.notification.request.identifier)
        } else if response.actionIdentifier == UNNotificationDefaultActionIdentifier {
            await MainActor.run { AppState.shared.openRequestId = requestId }
        }
    }
}

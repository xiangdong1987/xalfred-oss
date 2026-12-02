import UserNotifications
import XAlfredKit

/// choose 推送到达时，按真实选项文字注册 XALFRED_CHOOSE.<requestId> category，让锁屏/手表上直接出现选项按钮。
final class NotificationService: UNNotificationServiceExtension {
    private var contentHandler: ((UNNotificationContent) -> Void)?
    private var bestAttempt: UNMutableNotificationContent?

    override func didReceive(_ request: UNNotificationRequest, withContentHandler contentHandler: @escaping (UNNotificationContent) -> Void) {
        self.contentHandler = contentHandler
        guard let content = request.content.mutableCopy() as? UNMutableNotificationContent else {
            contentHandler(request.content)
            return
        }
        bestAttempt = content
        let info = content.userInfo
        guard info["kind"] as? String == "choose",
              let requestId = NotificationCatalog.requestId(from: info),
              let options = info["options"] as? [String], !options.isEmpty else {
            contentHandler(content)
            return
        }
        let category = NotificationCatalog.chooseCategory(requestId: requestId, options: options)
        let center = UNUserNotificationCenter.current()
        center.getNotificationCategories { existing in
            center.setNotificationCategories(NotificationCatalog.merge(existing, adding: category))
            content.categoryIdentifier = category.identifier
            contentHandler(content)
        }
    }

    // 超时前交出原内容（退回静态 XALFRED_CHOOSE，点开 App 作答）。
    override func serviceExtensionTimeWillExpire() {
        if let contentHandler, let bestAttempt { contentHandler(bestAttempt) }
    }
}

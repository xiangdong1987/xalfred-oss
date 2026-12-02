import Foundation
import UserNotifications

/// 通知上直接作答：category / action 标识、choose 动态 category、动作 → 回答映射。
/// iOS App（处理作答）与 Notification Service Extension（注册 choose 动态 category）共用。
public enum NotificationCatalog {
    public static let askCategory = "XALFRED_ASK"
    public static let chooseCategory = "XALFRED_CHOOSE"
    public static let approveCategory = "XALFRED_APPROVE"
    public static let dynamicChoosePrefix = "XALFRED_CHOOSE."

    public static let replyAction = "XALFRED_REPLY"
    public static let approveYesAction = "XALFRED_APPROVE_YES"
    public static let approveNoAction = "XALFRED_APPROVE_NO"
    public static let optionActionPrefix = "XALFRED_OPT_"

    public static let maxDynamicCategories = 30

    public static func staticCategories() -> Set<UNNotificationCategory> {
        let reply = UNTextInputNotificationAction(identifier: replyAction, title: L("回复"), options: [], textInputButtonTitle: L("发送"), textInputPlaceholder: L("输入回复"))
        // 「同意」要求解锁设备，防止口袋里误触批准；「拒绝」不需要。
        let yes = UNNotificationAction(identifier: approveYesAction, title: L("同意"), options: [.authenticationRequired])
        let no = UNNotificationAction(identifier: approveNoAction, title: L("拒绝"), options: [.destructive])
        return [
            UNNotificationCategory(identifier: askCategory, actions: [reply], intentIdentifiers: [], options: []),
            UNNotificationCategory(identifier: approveCategory, actions: [yes, no], intentIdentifiers: [], options: []),
            UNNotificationCategory(identifier: chooseCategory, actions: [], intentIdentifiers: [], options: []),
        ]
    }

    public static func chooseCategoryIdentifier(requestId: String) -> String { dynamicChoosePrefix + requestId }

    /// choose 的按钮文字就是选项原文，动作标识按下标编号。
    public static func chooseCategory(requestId: String, options: [String]) -> UNNotificationCategory {
        let actions = options.prefix(4).enumerated().map { i, title in
            UNNotificationAction(identifier: optionActionPrefix + String(i), title: title, options: [])
        }
        return UNNotificationCategory(identifier: chooseCategoryIdentifier(requestId: requestId), actions: actions, intentIdentifiers: [], options: [])
    }

    /// 合并新 category；动态 choose category 按 requestId（时间有序）只保留最新的 maxDynamicCategories 个。
    public static func merge(_ existing: Set<UNNotificationCategory>, adding new: UNNotificationCategory) -> Set<UNNotificationCategory> {
        var all = existing.filter { $0.identifier != new.identifier }
        all.insert(new)
        let dynamic = all.filter { $0.identifier.hasPrefix(dynamicChoosePrefix) }
            .sorted { $0.identifier > $1.identifier }
        let drop = Set(dynamic.dropFirst(maxDynamicCategories).map(\.identifier))
        return all.filter { !drop.contains($0.identifier) }
    }

    /// 通知动作 → 回答；点开通知（默认动作）或未知动作返回 nil。
    public static func answer(forAction action: String, userText: String?) -> AnswerBody? {
        switch action {
        case replyAction:
            guard let text = userText?.trimmingCharacters(in: .whitespacesAndNewlines), !text.isEmpty else { return nil }
            return .text(text)
        case approveYesAction:
            return .approval(true, comment: nil)
        case approveNoAction:
            return .approval(false, comment: nil)
        default:
            guard action.hasPrefix(optionActionPrefix), let i = Int(action.dropFirst(optionActionPrefix.count)) else { return nil }
            return .choice(i)
        }
    }

    public static func requestId(from userInfo: [AnyHashable: Any]) -> String? { userInfo["inboxRequestId"] as? String }
}

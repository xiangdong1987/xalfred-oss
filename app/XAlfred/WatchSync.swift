import Foundation
import WatchConnectivity
import XAlfredKit

/// 把 XAlfred 登录凭据同步给手表（applicationContext 只保留最新一份，手表上线即拿到）。
final class WatchSync: NSObject, WCSessionDelegate, @unchecked Sendable {
    static let shared = WatchSync()
    private var pending: [String: Any]?

    func activate() {
        guard WCSession.isSupported() else { return }
        WCSession.default.delegate = self
        WCSession.default.activate()
    }

    func push(token: String?, apiBase: String) {
        let context: [String: Any] = [WatchSyncKeys.token: token ?? "", WatchSyncKeys.apiBase: apiBase]
        guard WCSession.isSupported(), WCSession.default.activationState == .activated else {
            pending = context
            return
        }
        try? WCSession.default.updateApplicationContext(context)
    }

    func session(_ session: WCSession, activationDidCompleteWith state: WCSessionActivationState, error: Error?) {
        if state == .activated, let pending {
            try? session.updateApplicationContext(pending)
            self.pending = nil
        }
    }

    func sessionDidBecomeInactive(_ session: WCSession) {}
    func sessionDidDeactivate(_ session: WCSession) { session.activate() }
}

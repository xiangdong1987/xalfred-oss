import Foundation

public enum AppEnvironment: Sendable {
    case testFlight
    case appStore
    case debug
}

public enum AppEnvironmentDetector {
    public static var current: AppEnvironment {
        #if DEBUG
        return .debug
        #else
        if isTestFlight {
            return .testFlight
        } else {
            return .appStore
        }
        #endif
    }
    
    private static var isTestFlight: Bool {
        // 检查是否通过 TestFlight 安装
        guard let receiptURL = Bundle.main.appStoreReceiptURL else {
            return false
        }
        
        // TestFlight 的收据路径包含 "sandboxReceipt"
        return receiptURL.path.contains("sandboxReceipt")
    }
}

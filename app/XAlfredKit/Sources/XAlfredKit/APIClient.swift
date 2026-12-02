import Foundation

public enum APIError: Error, Equatable, LocalizedError {
    case unauthorized
    case alreadyHandled
    case notFound
    case server(code: Int, message: String)
    case transport(String)
    case decoding(String)

    public var errorDescription: String? {
        switch self {
        case .unauthorized: L("登录已失效，请重新登录")
        case .alreadyHandled: L("已处理或已过期")
        case .notFound: L("内容不存在")
        case .server(_, let message): message
        case .transport(let m): String(format: L("网络错误：%@"), m)
        case .decoding: L("数据格式异常")
        }
    }
}

private struct Envelope<T: Decodable>: Decodable {
    let code: Int
    let data: T?
    let message: String
}

private struct Empty: Decodable {}

/// XAlfred 后端客户端；token 每次请求现取（登录/退出后无需重建实例）。
public final class APIClient: @unchecked Sendable {
    public let baseURL: URL
    private let token: @Sendable () -> String?
    private let session: URLSession

    public init(baseURL: URL, session: URLSession = URLSession(configuration: .ephemeral), token: @escaping @Sendable () -> String?) {
        self.baseURL = baseURL
        self.session = session
        self.token = token
    }

    // MARK: 登录 / 账号

    public func loginApple(identityToken: String, displayName: String?) async throws -> LoginResult {
        var body: [String: Any] = ["identityToken": identityToken]
        if let displayName, !displayName.isEmpty { body["displayName"] = displayName }
        return try await send("POST", "/api/v1/auth/apple", body: body, auth: false)
    }

    public func loginGoogle(idToken: String) async throws -> LoginResult {
        try await send("POST", "/api/v1/auth/google", body: ["idToken": idToken], auth: false)
    }

    public func me() async throws -> XUser { try await send("GET", "/api/v1/me") }
    
    public func entitlement() async throws -> Entitlement { try await send("GET", "/api/v1/me/entitlement") }

    /// 把 StoreKit 2 的 Transaction.jwsRepresentation 交给服务端校验并更新订阅，返回最新权益。
    public func verifySubscription(signedTransaction: String) async throws -> Entitlement {
        try await send("POST", "/api/v1/subscription/verify", body: ["signedTransaction": signedTransaction])
    }

    public func deleteAccount() async throws { try await sendEmpty("DELETE", "/api/v1/me") }

    // MARK: 连接器

    public func connectors() async throws -> [Connector] { try await send("GET", "/api/v1/connectors") }

    public func createConnector(name: String) async throws -> CreatedConnector {
        try await send("POST", "/api/v1/connectors", body: ["name": name])
    }

    /// 原地换新令牌：连接器和记录保留，旧令牌立即失效；返回与创建相同的结构（令牌只给这一次）。
    public func rotateConnectorToken(id: String) async throws -> CreatedConnector {
        try await send("POST", "/api/v1/connectors/\(id)/token")
    }

    public func revokeConnector(id: String) async throws { try await sendEmpty("DELETE", "/api/v1/connectors/\(id)") }

    // MARK: 收件箱

    public func inboxSummaries() async throws -> [ConnectorSummary] { try await send("GET", "/api/v1/inbox/connectors") }

    public func inbox(status: String = "pending", connectorId: String? = nil, page: Int = 1, pageSize: Int = 20) async throws -> Page<InboxRequest> {
        var q = [URLQueryItem(name: "status", value: status), URLQueryItem(name: "page", value: "\(page)"), URLQueryItem(name: "pageSize", value: "\(pageSize)")]
        if let connectorId { q.append(URLQueryItem(name: "connectorId", value: connectorId)) }
        return try await send("GET", "/api/v1/inbox", query: q)
    }

    public func request(id: String) async throws -> InboxRequest { try await send("GET", "/api/v1/inbox/\(id)") }

    public func answer(requestId: String, _ body: AnswerBody) async throws -> InboxRequest {
        try await send("POST", "/api/v1/inbox/\(requestId)/answer", body: body.json)
    }

    // MARK: 推送设备

    /// kind：nil = iPhone 通知；"widget" = 手表复杂功能的 WidgetKit 推送 token。
    public func registerDevice(token deviceToken: String, environment: String, kind: String? = nil) async throws {
        var body = ["token": deviceToken, "environment": environment]
        if let kind { body["kind"] = kind }
        try await sendEmpty("POST", "/api/v1/push-devices", body: body)
    }

    public func unregisterDevice(token deviceToken: String) async throws {
        try await sendEmpty("DELETE", "/api/v1/push-devices/\(deviceToken)")
    }

    // MARK: 底层

    private func sendEmpty(_ method: String, _ path: String, body: [String: Any]? = nil) async throws {
        let _: Empty? = try await perform(method, path, query: [], body: body, auth: true)
    }

    private func send<T: Decodable>(_ method: String, _ path: String, query: [URLQueryItem] = [], body: [String: Any]? = nil, auth: Bool = true) async throws -> T {
        guard let value: T = try await perform(method, path, query: query, body: body, auth: auth) else {
            throw APIError.decoding("empty data")
        }
        return value
    }

    private func perform<T: Decodable>(_ method: String, _ path: String, query: [URLQueryItem], body: [String: Any]?, auth: Bool) async throws -> T? {
        var comps = URLComponents(url: baseURL.appendingPathComponent(path), resolvingAgainstBaseURL: false)!
        if !query.isEmpty { comps.queryItems = query }
        var req = URLRequest(url: comps.url!)
        req.httpMethod = method
        req.timeoutInterval = 20
        if auth, let t = token() { req.setValue("Bearer \(t)", forHTTPHeaderField: "Authorization") }
        if let body {
            req.setValue("application/json", forHTTPHeaderField: "Content-Type")
            req.httpBody = try JSONSerialization.data(withJSONObject: body)
        }
        let data: Data
        let response: URLResponse
        do {
            (data, response) = try await session.data(for: req)
        } catch {
            throw APIError.transport(error.localizedDescription)
        }
        let status = (response as? HTTPURLResponse)?.statusCode ?? 0
        return try Self.decode(data: data, status: status)
    }

    static func decode<T: Decodable>(data: Data, status: Int) throws -> T? {
        switch status {
        case 401: throw APIError.unauthorized
        case 404: throw APIError.notFound
        case 409: throw APIError.alreadyHandled
        default: break
        }
        let env: Envelope<T>
        do {
            env = try JSONDecoder.xalfred.decode(Envelope<T>.self, from: data)
        } catch {
            if !(200..<300).contains(status) { throw APIError.server(code: status * 100, message: String(format: L("服务异常（%ld）"), status)) }
            throw APIError.decoding(String(describing: error))
        }
        guard env.code == 0 else { throw APIError.server(code: env.code, message: env.message) }
        return env.data
    }
}

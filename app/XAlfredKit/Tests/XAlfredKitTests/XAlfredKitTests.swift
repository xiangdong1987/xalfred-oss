import Foundation
import UserNotifications
import XCTest
@testable import XAlfredKit

/// 拦截 URLSession 请求：记录请求，返回预设的状态码与响应体。
final class StubProtocol: URLProtocol, @unchecked Sendable {
    nonisolated(unsafe) static var status = 200
    nonisolated(unsafe) static var body = Data()
    nonisolated(unsafe) static var lastRequest: URLRequest?
    nonisolated(unsafe) static var lastBody: [String: Any]?

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }
    override func startLoading() {
        Self.lastRequest = request
        if let stream = request.httpBodyStream {
            stream.open()
            var data = Data()
            let buf = UnsafeMutablePointer<UInt8>.allocate(capacity: 4096)
            while stream.hasBytesAvailable {
                let n = stream.read(buf, maxLength: 4096)
                if n <= 0 { break }
                data.append(buf, count: n)
            }
            buf.deallocate()
            Self.lastBody = try? JSONSerialization.jsonObject(with: data) as? [String: Any]
        } else {
            Self.lastBody = request.httpBody.flatMap { try? JSONSerialization.jsonObject(with: $0) as? [String: Any] }
        }
        let resp = HTTPURLResponse(url: request.url!, statusCode: Self.status, httpVersion: nil, headerFields: nil)!
        client?.urlProtocol(self, didReceive: resp, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: Self.body)
        client?.urlProtocolDidFinishLoading(self)
    }
    override func stopLoading() {}
}

final class APIClientTests: XCTestCase {
    func client(token: String? = "jwt-1") -> APIClient {
        let cfg = URLSessionConfiguration.ephemeral
        cfg.protocolClasses = [StubProtocol.self]
        return APIClient(baseURL: URL(string: "https://alfred.example")!, session: URLSession(configuration: cfg), token: { token })
    }

    func stub(_ status: Int, _ json: String) {
        StubProtocol.status = status
        StubProtocol.body = Data(json.utf8)
    }

    func testDecodesDatesWithAndWithoutFraction() async throws {
        stub(200, #"{"code":0,"message":"success","data":{"id":"u1","displayName":"A","email":null,"createdAt":"2026-11-08T01:08:25.62Z","lastLoginAt":"2026-11-08T01:08:25Z"}}"#)
        let u = try await client().me()
        XCTAssertEqual(u.id, "u1")
        XCTAssertEqual(StubProtocol.lastRequest?.value(forHTTPHeaderField: "Authorization"), "Bearer jwt-1")
        XCTAssertEqual(StubProtocol.lastRequest?.url?.path, "/api/v1/me")
    }

    func testInboxQueryAndPage() async throws {
        stub(200, #"{"code":0,"message":"success","data":{"items":[{"id":"r1","connectorId":"c1","kind":"choose","title":"t","body":null,"options":["A","B"],"action":null,"status":"answered","answer":{"index":1,"option":"B"},"createdAt":"2026-11-08T01:00:00Z","answeredAt":"2026-11-08T01:01:00.5Z","expiresAt":"2026-11-09T01:00:00Z"}],"total":1,"page":1,"pageSize":20}}"#)
        let page = try await client().inbox(status: "all", connectorId: "c1")
        XCTAssertEqual(page.items.first?.answer?.summary, "B")
        let q = URLComponents(url: StubProtocol.lastRequest!.url!, resolvingAgainstBaseURL: false)!.queryItems!
        XCTAssertEqual(Dictionary(uniqueKeysWithValues: q.map { ($0.name, $0.value!) }), ["status": "all", "page": "1", "pageSize": "20", "connectorId": "c1"])
    }

    func testAnswerBodies() async throws {
        stub(200, #"{"code":0,"message":"success","data":{"id":"r1","connectorId":"c1","kind":"approve","title":"t","body":null,"options":null,"action":"rm","status":"answered","answer":{"approved":false,"comment":"no"},"createdAt":"2026-11-08T01:00:00Z","answeredAt":null,"expiresAt":"2026-11-09T01:00:00Z"}}"#)
        let r = try await client().answer(requestId: "r1", .approval(false, comment: "no"))
        XCTAssertEqual(StubProtocol.lastRequest?.httpMethod, "POST")
        XCTAssertEqual(StubProtocol.lastRequest?.url?.path, "/api/v1/inbox/r1/answer")
        XCTAssertEqual(StubProtocol.lastBody?["approved"] as? Bool, false)
        XCTAssertEqual(StubProtocol.lastBody?["comment"] as? String, "no")
        XCTAssertEqual(r.answer?.approved, false)
        XCTAssertTrue(r.answer?.summary.hasSuffix("no") ?? false)
        XCTAssertEqual(AnswerBody.choice(2).json["index"] as? Int, 2)
        XCTAssertNil(AnswerBody.approval(true, comment: "").json["comment"])
    }

    func testEntitlementAndVerifySubscription() async throws {
        stub(200, #"{"code":0,"message":"success","data":{"plan":"free","maxConnectors":1,"maxDecisionsMonth":50,"decisionsUsed":3,"connectorsUsed":1,"appAccountToken":"0190f3a2-7b3c-4d5e-8f90-1234567890ab"}}"#)
        let ent = try await client().entitlement()
        XCTAssertTrue(ent.isFree)
        XCTAssertEqual(ent.appAccountToken, "0190f3a2-7b3c-4d5e-8f90-1234567890ab")
        XCTAssertNotNil(UUID(uuidString: ent.appAccountToken!))

        stub(200, #"{"code":0,"message":"success","data":{"plan":"pro","maxConnectors":0,"maxDecisionsMonth":0,"decisionsUsed":3,"connectorsUsed":1}}"#)
        let pro = try await client().verifySubscription(signedTransaction: "a.b.c")
        XCTAssertTrue(pro.isPro)
        XCTAssertNil(pro.appAccountToken)
        XCTAssertEqual(StubProtocol.lastRequest?.httpMethod, "POST")
        XCTAssertEqual(StubProtocol.lastRequest?.url?.path, "/api/v1/subscription/verify")
        XCTAssertEqual(StubProtocol.lastBody?["signedTransaction"] as? String, "a.b.c")
    }

    func testAnswerConflictMapsToAlreadyHandled() async {
        stub(409, #"{"code":40900,"data":null,"message":"该请求不可回答"}"#)
        do {
            _ = try await client().answer(requestId: "r1", .text("hi"))
            XCTFail("expected error")
        } catch {
            XCTAssertEqual(error as? APIError, .alreadyHandled)
        }
    }

    func testUnauthorizedError() async {
        stub(401, #"{"code":40100,"data":null,"message":"登录已失效"}"#)
        do {
            _ = try await client().connectors()
            XCTFail("expected error")
        } catch {
            XCTAssertEqual(error as? APIError, .unauthorized)
        }
    }

    func testBusinessErrorAndEmptyData() async throws {
        stub(400, #"{"code":40000,"data":null,"message":"name 必须是 1~60 字"}"#)
        do {
            _ = try await client().createConnector(name: "")
            XCTFail("expected error")
        } catch {
            XCTAssertEqual(error as? APIError, .server(code: 40000, message: "name 必须是 1~60 字"))
        }
        stub(200, #"{"code":0,"data":null,"message":"success"}"#)
        try await client().revokeConnector(id: "c1")
        XCTAssertEqual(StubProtocol.lastRequest?.httpMethod, "DELETE")
    }

    func testLoginDoesNotSendAuthorization() async throws {
        stub(200, #"{"code":0,"message":"success","data":{"token":"jwt","user":{"id":"u1","displayName":"A","email":null,"createdAt":"2026-11-08T01:00:00Z","lastLoginAt":"2026-11-08T01:00:00Z"}}}"#)
        let res = try await client().loginApple(identityToken: "id-tok", displayName: "Alice")
        XCTAssertEqual(res.token, "jwt")
        XCTAssertNil(StubProtocol.lastRequest?.value(forHTTPHeaderField: "Authorization"))
        XCTAssertEqual(StubProtocol.lastBody?["displayName"] as? String, "Alice")
    }
}

final class AvatarPaletteTests: XCTestCase {
    func testMatchesReferenceAlgorithm() {
        XCTAssertEqual(AvatarPalette.letter(for: "  claude code"), "C")
        XCTAssertEqual(AvatarPalette.letter(for: "   "), "?")
        XCTAssertEqual(AvatarPalette.colorIndex(for: ""), 0)
        let expected = "Claude code".utf16.reduce(0) { $0 + Int($1) } % 10
        XCTAssertEqual(AvatarPalette.colorIndex(for: "Claude code"), expected)
        XCTAssertEqual(AvatarPalette.hexColors.count, 10)
        XCTAssertEqual(AvatarPalette.hexColors.first, 0xE53935)
        XCTAssertEqual(AvatarPalette.hexColors.last, 0x6D4C41)
    }
}

final class NotificationCatalogTests: XCTestCase {
    func testChooseCategoryUsesRealOptionTitles() {
        let c = NotificationCatalog.chooseCategory(requestId: "01ABC", options: ["回滚 v1.2 🔙", "继续发布", "C", "D", "E"])
        XCTAssertEqual(c.identifier, "XALFRED_CHOOSE.01ABC")
        XCTAssertEqual(c.actions.map(\.title), ["回滚 v1.2 🔙", "继续发布", "C", "D"])
        XCTAssertEqual(c.actions.map(\.identifier), ["XALFRED_OPT_0", "XALFRED_OPT_1", "XALFRED_OPT_2", "XALFRED_OPT_3"])
    }

    func testApproveRequiresAuthenticationOnlyForYes() {
        let approve = NotificationCatalog.staticCategories().first { $0.identifier == "XALFRED_APPROVE" }!
        let yes = approve.actions.first { $0.identifier == NotificationCatalog.approveYesAction }!
        let no = approve.actions.first { $0.identifier == NotificationCatalog.approveNoAction }!
        XCTAssertTrue(yes.options.contains(.authenticationRequired))
        XCTAssertFalse(no.options.contains(.authenticationRequired))
    }

    func testCategoryMergeKeepsAtMost30Dynamic() {
        var set = NotificationCatalog.staticCategories()
        for i in 0..<40 {
            set = NotificationCatalog.merge(set, adding: NotificationCatalog.chooseCategory(requestId: String(format: "01J%03d", i), options: ["A", "B"]))
        }
        let dynamic = set.filter { $0.identifier.hasPrefix(NotificationCatalog.dynamicChoosePrefix) }
        XCTAssertEqual(dynamic.count, 30)
        XCTAssertTrue(set.contains { $0.identifier == "XALFRED_CHOOSE.01J039" })
        XCTAssertFalse(set.contains { $0.identifier == "XALFRED_CHOOSE.01J000" })
        XCTAssertEqual(set.count, 33)
    }

    func testActionToAnswer() {
        XCTAssertEqual(NotificationCatalog.answer(forAction: "XALFRED_OPT_2", userText: nil), .choice(2))
        XCTAssertEqual(NotificationCatalog.answer(forAction: "XALFRED_REPLY", userText: "  好的 "), .text("好的"))
        XCTAssertNil(NotificationCatalog.answer(forAction: "XALFRED_REPLY", userText: "   "))
        XCTAssertEqual(NotificationCatalog.answer(forAction: "XALFRED_APPROVE_YES", userText: nil), .approval(true, comment: nil))
        XCTAssertEqual(NotificationCatalog.answer(forAction: "XALFRED_APPROVE_NO", userText: nil), .approval(false, comment: nil))
        XCTAssertNil(NotificationCatalog.answer(forAction: UNNotificationDefaultActionIdentifier, userText: nil))
        XCTAssertEqual(NotificationCatalog.requestId(from: ["inboxRequestId": "r9"]), "r9")
    }
}

final class PendingSnapshotTests: XCTestCase {
    func request(_ id: String, connector: String, title: String) -> InboxRequest {
        let json = #"{"id":"\#(id)","connectorId":"\#(connector)","kind":"ask","title":"\#(title)","body":null,"options":null,"action":null,"status":"pending","answer":null,"createdAt":"2026-11-08T01:00:00Z","answeredAt":null,"expiresAt":"2026-11-09T01:00:00Z"}"#
        let d = JSONDecoder()
        d.dateDecodingStrategy = .iso8601
        return try! d.decode(InboxRequest.self, from: Data(json.utf8))
    }

    func summary(_ id: String, _ name: String) -> ConnectorSummary {
        let json = #"{"connectorId":"\#(id)","name":"\#(name)","revoked":false,"pendingCount":1,"lastRequest":null}"#
        return try! JSONDecoder().decode(ConnectorSummary.self, from: Data(json.utf8))
    }

    func testTotalAndTopFromFirstItem() {
        let now = Date(timeIntervalSince1970: 1_000)
        let page = Page(items: [request("r2", connector: "c2", title: "发布吗？"), request("r1", connector: "c1", title: "旧的")], total: 7, page: 1, pageSize: 1)
        let snap = PendingSnapshot.make(page: page, summaries: [summary("c1", "Codex"), summary("c2", "Claude Code")], now: now)
        XCTAssertEqual(snap, PendingSnapshot(count: 7, topTitle: "发布吗？", topFrom: "Claude Code", fetchedAt: now))
        XCTAssertEqual(PendingSnapshot.decode(snap.encoded()), snap)
    }

    func testEmptyAndUnknownConnector() {
        let now = Date(timeIntervalSince1970: 1_000)
        let empty = PendingSnapshot.make(page: Page(items: [], total: 0, page: 1, pageSize: 1), summaries: [], now: now)
        XCTAssertEqual(empty.count, 0)
        XCTAssertNil(empty.topTitle)
        XCTAssertNil(empty.topFrom)
        let orphan = PendingSnapshot.make(page: Page(items: [request("r1", connector: "gone", title: "t")], total: 1, page: 1, pageSize: 1), summaries: [], now: now)
        XCTAssertEqual(orphan.topFrom, "AI")
        XCTAssertNil(PendingSnapshot.decode("not json"))
        XCTAssertNil(PendingSnapshot.decode(nil))
    }

    func testRegisterWidgetDeviceSendsKind() async throws {
        let cfg = URLSessionConfiguration.ephemeral
        cfg.protocolClasses = [StubProtocol.self]
        let c = APIClient(baseURL: URL(string: "https://alfred.example")!, session: URLSession(configuration: cfg), token: { "jwt" })
        StubProtocol.status = 200
        StubProtocol.body = Data(#"{"code":0,"message":"success","data":null}"#.utf8)
        try await c.registerDevice(token: "abcd", environment: "production", kind: "widget")
        XCTAssertEqual(StubProtocol.lastBody?["kind"] as? String, "widget")
        try await c.registerDevice(token: "abcd", environment: "production")
        XCTAssertNil(StubProtocol.lastBody?["kind"])
    }
}

final class LocalizationTests: XCTestCase {
    /// 直接读各语言的 lproj，不依赖跑测试机器的系统语言。
    func value(_ key: String, _ lang: String) -> String? {
        guard let path = Bundle.module.path(forResource: lang, ofType: "lproj"), let b = Bundle(path: path) else { return nil }
        return b.localizedString(forKey: key, value: nil, table: nil)
    }

    func testThreeLanguagesShipped() {
        XCTAssertEqual(value("同意", "en"), "Approve")
        XCTAssertEqual(value("同意", "it"), "Approva")
        XCTAssertEqual(value("同意", "zh-Hans"), "同意")
        XCTAssertEqual(value("网络错误：%@", "it"), "Errore di rete: %@")
    }
}

final class AIClientTests: XCTestCase {
    func testDisplayNameMapsKnownClientInfo() {
        XCTAssertEqual(AIClient.displayName(forClientName: "claude-code"), "Claude Code")
        XCTAssertEqual(AIClient.displayName(forClientName: "cursor-vscode"), "Cursor")
        XCTAssertEqual(AIClient.displayName(forClientName: "codex-mcp-client"), "Codex")
        XCTAssertEqual(AIClient.displayName(forClientName: "grok-bot"), "Grok")
        XCTAssertEqual(AIClient.displayName(forClientName: "my-agent"), "my-agent")
        XCTAssertNil(AIClient.displayName(forClientName: nil))
        XCTAssertNil(AIClient.displayName(forClientName: "  "))
    }

    func testGuessPicksSnippetClientFromClientInfo() {
        XCTAssertEqual(AIClient.guess(forClientName: "claude-code"), .claudeCode)
        XCTAssertEqual(AIClient.guess(forClientName: "cursor-vscode"), .cursor)
        XCTAssertEqual(AIClient.guess(forClientName: "codex-mcp-client"), .codex)
        XCTAssertEqual(AIClient.guess(forClientName: "xai-sdk"), .grok)
        XCTAssertEqual(AIClient.guess(forClientName: "my-agent"), .other)
        XCTAssertNil(AIClient.guess(forClientName: nil))
        XCTAssertNil(AIClient.guess(forClientName: " "))
    }

    func testEverySnippetCarriesURLAndToken() {
        for c in AIClient.allCases {
            let s = c.snippet(mcpURL: "https://x.test/mcp", token: "xa_tok")
            XCTAssertTrue(s.contains("https://x.test/mcp"), "\(c)")
            XCTAssertTrue(s.contains("xa_tok"), "\(c)")
        }
    }

    func testShellClientsInstallWaitScript() {
        let install = "curl -fsSL https://x.test/install/xalfred-wait"
        XCTAssertEqual(AIClient.waitInstallCommand(mcpURL: "https://x.test/mcp"),
                       "mkdir -p ~/.local/bin && \(install) -o ~/.local/bin/xalfred-wait && chmod +x ~/.local/bin/xalfred-wait")
        for c in [AIClient.claudeCode, .codex] {
            XCTAssertTrue(c.snippet(mcpURL: "https://x.test/mcp", token: "t").contains(install), "\(c)")
        }
        // Cursor 片段要原样贴进 JSON 文件，不能混入 shell 命令
        XCTAssertFalse(AIClient.cursor.snippet(mcpURL: "https://x.test/mcp", token: "t").contains("curl"))
    }

    func testConnectorDecodesClientFields() throws {
        let json = #"{"id":"c1","name":"Mac","createdAt":"2026-11-08T10:00:00Z","lastUsedAt":null,"revokedAt":null,"clientName":"claude-code","clientVersion":"2.4.1"}"#
        let c = try JSONDecoder.xalfred.decode(Connector.self, from: Data(json.utf8))
        XCTAssertEqual(c.clientLabel, "Claude Code 2.4.1")
        let old = #"{"id":"c1","name":"Mac","createdAt":"2026-11-08T10:00:00Z","lastUsedAt":null,"revokedAt":null}"#
        XCTAssertNil(try JSONDecoder.xalfred.decode(Connector.self, from: Data(old.utf8)).clientLabel)
    }
}

final class InboxStatsTests: XCTestCase {
    private func req(_ id: String, connector: String, kind: String = "approve", status: String, created: String, answered: String? = nil, approved: Bool? = nil) throws -> InboxRequest {
        var json: [String: Any] = ["id": id, "connectorId": connector, "kind": kind, "title": "t", "status": status,
                                   "createdAt": created, "expiresAt": "2026-11-30T00:00:00Z"]
        if let answered { json["answeredAt"] = answered }
        if let approved { json["answer"] = ["approved": approved] }
        return try JSONDecoder.xalfred.decode(InboxRequest.self, from: JSONSerialization.data(withJSONObject: json))
    }

    func testWeekReport() throws {
        var cal = Calendar(identifier: .gregorian)
        cal.timeZone = TimeZone(identifier: "UTC")!
        let now = XDate.parse("2026-11-08T20:00:00Z")! // 统计 11-02 ~ 11-08
        let items = [
            try req("a", connector: "c1", status: "answered", created: "2026-11-08T10:00:00Z", answered: "2026-11-08T10:00:07Z", approved: true),
            try req("b", connector: "c1", status: "answered", created: "2026-11-05T10:00:00Z", answered: "2026-11-05T10:05:00Z", approved: false),
            try req("c", connector: "c2", kind: "ask", status: "pending", created: "2026-11-07T10:00:00Z"),
            try req("d", connector: "c3", status: "answered", created: "2026-11-01T10:00:00Z", answered: "2026-11-01T10:00:01Z"), // 8 天前，不算
        ]
        let r = InboxStats.week(items, now: now, calendar: cal)
        XCTAssertEqual(r.requests, 3)
        XCTAssertEqual(r.answered, 2)
        XCTAssertEqual(r.activeConnectors, 2)
        XCTAssertEqual(r.fastest, 7)
        XCTAssertEqual(r.approvalRate, 0.5)
        XCTAssertEqual(r.top.first, .init(connectorId: "c1", count: 2))
        XCTAssertEqual(r.persona, .steady) // 中位数 300 秒
        XCTAssertEqual(InboxStats.answeredToday(items, now: now, calendar: cal), 1)
        XCTAssertEqual(InboxStats.week([], now: now, calendar: cal).persona, .newcomer)
        XCTAssertEqual(r.start, XDate.parse("2026-11-02T00:00:00Z"))
    }
}

import Foundation

/// 新建连接器时可选的 AI 客户端：决定给用户哪种配置片段。
/// 连上后后端会用 MCP initialize 的 clientInfo 自动识别真实客户端（见 `AIClient.displayName(forClientName:)`）。
public enum AIClient: String, CaseIterable, Identifiable, Sendable {
    case claudeCode, codex, cursor, grok, bot, other

    public var id: String { rawValue }

    /// 产品名不翻译。
    public var title: String {
        switch self {
        case .claudeCode: "Claude Code"
        case .codex: "Codex"
        case .cursor: "Cursor"
        case .grok: "Grok"
        case .bot: L("自建 Bot")
        case .other: L("其他 MCP 客户端")
        }
    }

    public var defaultConnectorName: String {
        switch self {
        case .bot: L("我的 Bot")
        case .other: L("我的 AI")
        default: String(format: L("我的 %@"), title)
        }
    }

    /// 配置片段放在哪里（片段上方的说明）。
    public var setupHint: String {
        switch self {
        case .claudeCode: L("在终端运行")
        case .codex: L("写入 ~/.codex/config.toml，并在终端设置环境变量")
        case .cursor: L("写入 ~/.cursor/mcp.json")
        case .grok: L("加到 Grok API 请求的 tools 数组")
        case .bot: L("任何语言直接 POST 到 MCP 端点")
        case .other: L("填到任意支持 HTTP MCP 的客户端")
        }
    }

    /// 安装 xalfred-wait（一直等到请求有结果才退出的脚本，服务端 GET /install/xalfred-wait 提供，不含令牌）。
    /// 只拼给能跑 shell 的客户端；其余客户端由 MCP initialize 下发的规则告诉 AI 怎么等。
    public static func waitInstallCommand(mcpURL: String) -> String {
        var base = mcpURL
        if base.hasSuffix("/mcp") { base.removeLast(4) }
        return "mkdir -p ~/.local/bin && curl -fsSL \(base)/install/xalfred-wait -o ~/.local/bin/xalfred-wait && chmod +x ~/.local/bin/xalfred-wait"
    }

    public func snippet(mcpURL: String, token: String) -> String {
        switch self {
        case .claudeCode:
            return "claude mcp add --transport http xalfred \(mcpURL) --header \"Authorization: Bearer \(token)\" && \(Self.waitInstallCommand(mcpURL: mcpURL))"
        case .codex:
            return """
            [mcp_servers.xalfred]
            url = "\(mcpURL)"
            bearer_token_env_var = "XALFRED_TOKEN"

            export XALFRED_TOKEN=\(token)
            \(Self.waitInstallCommand(mcpURL: mcpURL))
            """
        case .cursor:
            return """
            {
              "mcpServers": {
                "xalfred": {
                  "url": "\(mcpURL)",
                  "headers": { "Authorization": "Bearer \(token)" }
                }
              }
            }
            """
        case .grok:
            return """
            {
              "type": "mcp",
              "server_label": "xalfred",
              "server_url": "\(mcpURL)",
              "authorization": "Bearer \(token)"
            }
            """
        case .bot:
            return """
            curl \(mcpURL) \\
              -H "Authorization: Bearer \(token)" \\
              -H "Content-Type: application/json" \\
              -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"ask","arguments":{"title":"Ship it?"}}}'
            """
        case .other:
            return "URL: \(mcpURL)\nAuthorization: Bearer \(token)"
        }
    }

    /// 把 clientInfo.name（如 "claude-code"、"cursor-vscode"、"codex-mcp-client"）转成给人看的名字；不认识就原样返回。
    public static func displayName(forClientName raw: String?) -> String? {
        guard let raw, !raw.trimmingCharacters(in: .whitespaces).isEmpty else { return nil }
        let s = raw.lowercased()
        let known: [(String, String)] = [
            ("claude-code", "Claude Code"), ("claude code", "Claude Code"), ("claude", "Claude"),
            ("codex", "Codex"), ("cursor", "Cursor"), ("grok", "Grok"), ("xai", "Grok"),
            ("windsurf", "Windsurf"), ("vscode", "VS Code"), ("visual studio code", "VS Code"),
        ]
        return known.first { s.contains($0.0) }?.1 ?? raw
    }

    /// 由连接器已识别的 clientInfo 反推该给哪种配置片段（重新生成令牌时预选）；从未握手过返回 nil。
    public static func guess(forClientName raw: String?) -> AIClient? {
        guard let raw, !raw.trimmingCharacters(in: .whitespaces).isEmpty else { return nil }
        let s = raw.lowercased()
        let known: [(String, AIClient)] = [
            ("claude", .claudeCode), ("codex", .codex), ("cursor", .cursor), ("grok", .grok), ("xai", .grok),
        ]
        return known.first { s.contains($0.0) }?.1 ?? .other
    }
}

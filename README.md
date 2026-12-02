# XAlfred

**A remote approve / decide inbox for AI agents.** When Claude Code, Codex, Cursor or any MCP client needs a human — approve a risky command, pick an option, answer a question — it asks XAlfred. XAlfred pushes the request to your iPhone and Apple Watch, you answer in a tap, and the agent picks up your reply and keeps working.

[中文说明](README.zh-CN.md)

<p>
  <img src="docs/appstore/screenshots/en-1-today.png" width="200" alt="Today">
  <img src="docs/appstore/screenshots/en-2-choose.png" width="200" alt="Choose">
  <img src="docs/appstore/screenshots/en-3-team.png" width="200" alt="Team">
</p>

## How it works

```
AI agent ──MCP──▶ XAlfred server ──APNs──▶ iPhone / Apple Watch
   ▲                                          │
   └────────── get_reply ◀──── your answer ───┘
```

The server exposes an MCP endpoint (Streamable HTTP) with six tools:

| Tool | What it does |
|---|---|
| `notify` | Tell you something, no answer needed |
| `ask` | Free-text question |
| `choose` | Pick one of 2–4 options |
| `approve` | Approve / reject an action (hold to approve on the watch) |
| `get_reply` | Wait up to 25 s for your answer |
| `cancel` | Withdraw a request that is no longer needed |

Each AI gets its own connector token (`xac_…`, stored only as a SHA-256 hash). Tokens can be rotated or revoked from the app.

## Quick start (hosted)

1. Install the XAlfred iOS app and sign in with Apple.
2. Team → **+** → pick your client → copy the generated config.
3. For Claude Code:

   ```bash
   claude mcp add --scope user --transport http xalfred https://alfred.xfuteam.com/mcp --header "Authorization: Bearer <TOKEN>"
   ```

Configs for Codex, Cursor, Grok and plain HTTP bots, plus the system prompt that tells your agent *when* to ask you, are in [docs/connect-your-ai.md](docs/connect-your-ai.md).

## Self-hosting

The server is a single Go binary backed by MySQL 8. See [deploy/README.md](deploy/README.md) and [server/README.md](server/README.md).

Push notifications go through APNs, which only delivers to apps signed by the same Apple developer team as the key. So a self-hosted server needs **your own build of the app** (change the team, bundle ids and API base in `app/project.yml` — see [app/README.md](app/README.md)). The App Store build talks only to the hosted service.

## Repository layout

| Path | Contents |
|---|---|
| `server/` | Go backend: Sign in with Apple / Google, connectors, inbox, push devices, MCP, APNs, StoreKit subscriptions, admin console |
| `app/` | Native iOS + watchOS app (SwiftUI, XcodeGen) and the `XAlfredKit` Swift package |
| `deploy/` | Docker Compose / Portainer stack, MySQL with backups, nginx example |
| `docs/` | Integration guide, subscription design, App Store assets |

## Development

```bash
# server (Go 1.26+)
cd server && go test ./...

# app
brew install xcodegen
cd app && xcodegen generate
(cd XAlfredKit && swift test)
xcodebuild -project XAlfred.xcodeproj -scheme XAlfred -destination 'generic/platform=iOS Simulator' CODE_SIGNING_ALLOWED=NO build
```

Code comments and most docs are in Chinese; issues and PRs in English or Chinese are both welcome. See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

[GNU AGPL-3.0](LICENSE). You can self-host and modify XAlfred freely; if you run a modified version as a network service, you must publish your changes under the same license.

Security issues: see [SECURITY.md](SECURITY.md).

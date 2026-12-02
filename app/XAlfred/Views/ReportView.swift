import SwiftUI
import XAlfredKit

/// 本周战报：一张可换配色、可直接分享成图片的卡片。数字都由本周收件箱记录算出。
struct ReportView: View {
    @Environment(InboxStore.self) private var store
    @State private var palette: SharePalette = .amber
    @State private var image: Image?

    var body: some View {
        let report = store.week
        ScrollView {
            VStack(spacing: 16) {
                ShareCard(report: report, names: names, palette: palette)
                    .shadow(color: .black.opacity(0.6), radius: 30, y: 20)
            }
            .padding(.horizontal, 20).padding(.top, 8).padding(.bottom, 24)
        }
        .screenBackground()
        .navigationTitle("本周战报")
        .navigationBarTitleDisplayMode(.inline)
        .toolbarBackground(Theme.bg, for: .navigationBar)
        .safeAreaInset(edge: .bottom) {
            VStack(spacing: 12) {
                HStack(spacing: 12) {
                    ForEach(SharePalette.allCases, id: \.self) { p in
                        Button { withAnimation(.snappy) { palette = p } } label: {
                            Circle().fill(p.accent).frame(width: 28, height: 28)
                                .overlay(Circle().stroke(p == palette ? Theme.text : Theme.bg, lineWidth: 3))
                                .frame(width: 44, height: 36)
                        }
                        .buttonStyle(.plain)
                        .accessibilityLabel(Text(verbatim: p.title))
                    }
                }
                if let image {
                    ShareLink(item: image, preview: SharePreview(Text("我的 XAlfred 本周战报"), image: image)) {
                        Label("分享战报", systemImage: "square.and.arrow.up")
                    }
                    .buttonStyle(PrimaryButtonStyle(fill: palette.accent))
                } else {
                    ProgressView().frame(height: 58)
                }
            }
            .padding(.horizontal, 20).padding(.top, 8).padding(.bottom, 12).background(Theme.bg)
        }
        .refreshable { await store.refresh() }
        .task(id: RenderKey(report: report, palette: palette, names: names)) { render(report) }
    }

    private var names: [String: String] {
        Dictionary(store.summaries.map { ($0.connectorId, $0.name) }, uniquingKeysWith: { a, _ in a })
    }

    /// 按 3 倍渲染成图片（330×560pt → 990×1680px），分享出去的就是屏幕上这张卡。
    @MainActor
    private func render(_ report: WeekReport) {
        let renderer = ImageRenderer(content: ShareCard(report: report, names: names, palette: palette).environment(\.colorScheme, .dark))
        renderer.scale = 3
        image = renderer.uiImage.map { Image(uiImage: $0) }
    }
}

private struct RenderKey: Equatable {
    let report: WeekReport
    let palette: SharePalette
    let names: [String: String]
}

enum SharePalette: CaseIterable {
    case amber, glacier, lime

    var accent: Color {
        switch self {
        case .amber: Color(hex: 0xF5B83D)
        case .glacier: Color(hex: 0x7DD3FC)
        case .lime: Color(hex: 0xA3E635)
        }
    }

    var background: Color {
        switch self {
        case .amber: Color(hex: 0x13151A)
        case .glacier: Color(hex: 0x0F1620)
        case .lime: Color(hex: 0x11160D)
        }
    }

    var title: String {
        switch self {
        case .amber: String(localized: "琥珀主题")
        case .glacier: String(localized: "冰川主题")
        case .lime: String(localized: "青柠主题")
        }
    }
}

/// 分享卡本体：固定 330×560，屏幕展示和导出图片共用。
struct ShareCard: View {
    let report: WeekReport
    let names: [String: String]
    let palette: SharePalette

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack {
                Text(verbatim: "XALFRED").font(.system(size: 12, weight: .semibold, design: .rounded)).kerning(1).foregroundStyle(palette.accent)
                Spacer()
                Text(verbatim: "\(report.start.formatted(.dateTime.month(.twoDigits).day(.twoDigits))) — \(report.end.formatted(.dateTime.month(.twoDigits).day(.twoDigits)))")
                    .font(.system(size: 12)).foregroundStyle(Theme.muted)
            }

            Text("这周我管着").font(.system(size: 15)).foregroundStyle(Color(hex: 0xC9CFD6)).padding(.top, 26)
            HStack(alignment: .firstTextBaseline, spacing: 8) {
                Text(verbatim: "\(report.activeConnectors)").font(Theme.number(84)).foregroundStyle(palette.accent)
                Text("个 AI 员工").font(.system(size: 24, weight: .heavy)).foregroundStyle(Theme.text)
            }
            Text(verbatim: String(format: String(localized: "替它们拍了 %ld 次板"), report.answered))
                .font(.system(size: 15)).foregroundStyle(Color(hex: 0xC9CFD6)).padding(.top, 6)

            HStack(spacing: 8) {
                Image(systemName: "bolt.fill").font(.system(size: 13))
                Text(verbatim: report.persona.title).font(.system(size: 14, weight: .bold))
                Text(verbatim: report.persona.subtitle).font(.system(size: 12)).foregroundStyle(Color(hex: 0xC9CFD6))
            }
            .foregroundStyle(palette.accent)
            .padding(.horizontal, 12).padding(.vertical, 8)
            .background(RoundedRectangle(cornerRadius: 12, style: .continuous).fill(palette.accent.opacity(0.12)))
            .overlay(RoundedRectangle(cornerRadius: 12, style: .continuous).stroke(palette.accent.opacity(0.3)))
            .padding(.top, 20)

            HStack(spacing: 8) {
                tile(report.fastest.map(shortDuration) ?? "—", String(localized: "最快拍板"))
                tile(report.approvalRate.map { "\(Int(($0 * 100).rounded()))%" } ?? "—", String(localized: "同意率"))
                tile("\(report.requests)", String(localized: "本周请求"))
            }
            .padding(.top, 20)

            if !report.top.isEmpty {
                VStack(alignment: .leading, spacing: 8) {
                    Text("最勤快的员工").font(.system(size: 12)).foregroundStyle(Theme.muted)
                    let maxCount = report.top.first?.count ?? 1
                    ForEach(Array(report.top.enumerated()), id: \.element.connectorId) { i, c in
                        let name = names[c.connectorId] ?? "AI"
                        HStack(spacing: 10) {
                            ConnectorAvatar(name: name, size: 26)
                            GeometryReader { g in
                                ZStack(alignment: .leading) {
                                    Capsule().fill(Color.white.opacity(0.06))
                                    Capsule().fill(palette.accent.opacity([1, 0.55, 0.35][min(i, 2)]))
                                        .frame(width: g.size.width * CGFloat(c.count) / CGFloat(max(maxCount, 1)))
                                }
                            }
                            .frame(height: 8)
                            Text(verbatim: "\(c.count)").font(Theme.number(13, weight: .semibold)).foregroundStyle(Theme.text).frame(width: 28, alignment: .trailing)
                        }
                    }
                }
                .padding(.top, 18)
            }

            Spacer(minLength: 12)
            HStack(alignment: .bottom) {
                Text("AI 干活，我拍板。").font(.system(size: 12)).foregroundStyle(Theme.muted)
                Spacer()
                Text(verbatim: "xAlfred").font(.system(size: 15, weight: .heavy, design: .rounded)).foregroundStyle(Theme.text)
            }
        }
        .padding(24)
        .frame(width: 330, height: 560)
        .background {
            ZStack(alignment: .topTrailing) {
                palette.background
                Circle().stroke(palette.accent.opacity(0.18)).frame(width: 220, height: 220).offset(x: 60, y: -60)
                Circle().stroke(palette.accent.opacity(0.28)).frame(width: 140, height: 140).offset(x: 20, y: -20)
            }
        }
        .clipShape(RoundedRectangle(cornerRadius: 28, style: .continuous))
        .overlay(RoundedRectangle(cornerRadius: 28, style: .continuous).stroke(Theme.stroke))
    }

    private func tile(_ value: String, _ label: String) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(verbatim: value).font(Theme.number(22)).foregroundStyle(Theme.text).lineLimit(1).minimumScaleFactor(0.6)
            Text(verbatim: label).font(.system(size: 11)).foregroundStyle(Theme.muted)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(10)
        .background(RoundedRectangle(cornerRadius: 14, style: .continuous).fill(Color.white.opacity(0.04)))
    }
}

import SwiftUI
import UIKit
import XAlfredKit

/// 设计稿的深色配色：近黑底 + 琥珀强调色 + 薄荷绿表示「已完成」。App 固定深色。
enum Theme {
    static let bg = Color(hex: 0x0C0E12)
    static let surface = Color(hex: 0x161A20)
    static let surfaceHigh = Color(hex: 0x1E232B)
    static let stroke = Color(hex: 0x2A3039)
    static let strokeStrong = Color(hex: 0x3A4250)
    static let text = Color(hex: 0xF3F1EC)
    static let textSecondary = Color(hex: 0xB5BCC5)
    static let muted = Color(hex: 0x9AA3AE)
    static let accent = Color(hex: 0xF5B83D)
    static let onAccent = Color(hex: 0x1A1405)
    static let accentTrack = Color(hex: 0x3A2E12)
    static let success = Color(hex: 0x5BD6A0)
    static let onSuccess = Color(hex: 0x08130E)
    static let danger = Color(hex: 0xFF6B5E)

    /// 大数字用圆体、等宽数字，接近设计稿里的 Space Grotesk。
    static func number(_ size: CGFloat, weight: Font.Weight = .bold) -> Font {
        .system(size: size, weight: weight, design: .rounded).monospacedDigit()
    }

    static func code(_ size: CGFloat = 13) -> Font { .system(size: size, design: .monospaced) }
}

extension Color {
    init(hex: UInt32, opacity: Double = 1) {
        self.init(.sRGB, red: Double((hex >> 16) & 0xFF) / 255, green: Double((hex >> 8) & 0xFF) / 255, blue: Double(hex & 0xFF) / 255, opacity: opacity)
    }
}

// MARK: - 通用小组件

/// 圆角方块头像（设计稿里 AI 都是圆角方块，人是圆形）。颜色与字母沿用 AvatarPalette，各端一致。
struct ConnectorAvatar: View {
    let name: String
    var size: CGFloat = 40
    var dimmed = false

    var body: some View {
        let c = AvatarPalette.rgb(for: name)
        RoundedRectangle(cornerRadius: size * 0.32, style: .continuous)
            .fill(Color(red: c.r, green: c.g, blue: c.b))
            .frame(width: size, height: size)
            .overlay(
                Text(verbatim: AvatarPalette.letter(for: name))
                    .font(.system(size: size * 0.44, weight: .bold))
                    .foregroundStyle(.white)
            )
            .opacity(dimmed ? 0.45 : 1)
            .accessibilityHidden(true)
    }
}

/// 小标签：kind / 状态 / 客户端。
struct Tag: View {
    enum Style { case accent, neutral, success }
    let text: String
    var style: Style = .neutral

    var body: some View {
        Text(verbatim: text)
            .font(.system(size: 12, weight: style == .neutral ? .regular : .semibold))
            .foregroundStyle(fg)
            .padding(.horizontal, 8).padding(.vertical, 4)
            .background(RoundedRectangle(cornerRadius: 8, style: .continuous).fill(bg))
            .overlay {
                if style == .neutral { RoundedRectangle(cornerRadius: 8, style: .continuous).stroke(Theme.stroke) }
            }
    }

    private var fg: Color {
        switch style {
        case .accent: Theme.accent
        case .neutral: Color(hex: 0xC9CFD6)
        case .success: Theme.success
        }
    }

    private var bg: Color {
        switch style {
        case .accent: Theme.accent.opacity(0.14)
        case .neutral: Theme.surface
        case .success: Theme.success.opacity(0.12)
        }
    }
}

/// 卡片底：深灰面 + 1pt 描边。
struct CardBackground: ViewModifier {
    var radius: CGFloat = 18
    var fill: Color = Theme.surface
    var stroke: Color = Theme.stroke
    var lineWidth: CGFloat = 1

    func body(content: Content) -> some View {
        content
            .background(RoundedRectangle(cornerRadius: radius, style: .continuous).fill(fill))
            .overlay(RoundedRectangle(cornerRadius: radius, style: .continuous).stroke(stroke, lineWidth: lineWidth))
    }
}

extension View {
    func card(radius: CGFloat = 18, fill: Color = Theme.surface, stroke: Color = Theme.stroke, lineWidth: CGFloat = 1) -> some View {
        modifier(CardBackground(radius: radius, fill: fill, stroke: stroke, lineWidth: lineWidth))
    }

    /// 整页深色底。
    func screenBackground() -> some View {
        background(Theme.bg.ignoresSafeArea())
    }
}

/// 大号主按钮（琥珀底）。
struct PrimaryButtonStyle: ButtonStyle {
    var fill: Color = Theme.accent
    var foreground: Color = Theme.onAccent
    var height: CGFloat = 58

    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .font(.system(size: 17, weight: .bold))
            .foregroundStyle(foreground)
            .frame(maxWidth: .infinity, minHeight: height)
            .background(RoundedRectangle(cornerRadius: 20, style: .continuous).fill(fill))
            .opacity(configuration.isPressed ? 0.85 : 1)
            .scaleEffect(configuration.isPressed ? 0.98 : 1)
    }
}

/// 描边次按钮。
struct SecondaryButtonStyle: ButtonStyle {
    var height: CGFloat = 58

    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .font(.system(size: 17, weight: .semibold))
            .foregroundStyle(Theme.text)
            .frame(maxWidth: .infinity, minHeight: height)
            .background(RoundedRectangle(cornerRadius: 20, style: .continuous).stroke(Theme.strokeStrong))
            .contentShape(Rectangle())
            .opacity(configuration.isPressed ? 0.7 : 1)
    }
}

/// 统计小方块：大数字 + 说明。
struct StatTile: View {
    let value: String
    let label: String
    var highlight = false

    var body: some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(verbatim: value)
                .font(Theme.number(20))
                .foregroundStyle(highlight ? Theme.accent : Theme.text)
                .lineLimit(1).minimumScaleFactor(0.6)
            Text(verbatim: label).font(.system(size: 11)).foregroundStyle(Theme.muted)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.horizontal, 12).padding(.vertical, 10)
        .card(radius: 14)
    }
}

/// 进度圆环。
struct Ring: View {
    let progress: Double
    var lineWidth: CGFloat = 8
    var track: Color = Theme.surfaceHigh
    var tint: Color = Theme.accent

    var body: some View {
        ZStack {
            Circle().stroke(track, lineWidth: lineWidth)
            Circle()
                .trim(from: 0, to: max(0, min(1, progress)))
                .stroke(tint, style: StrokeStyle(lineWidth: lineWidth, lineCap: .round))
                .rotationEffect(.degrees(-90))
        }
    }
}

/// 按住确认（iPhone 版）：按下后琥珀色从左往右填满，满了触感反馈并提交；中途松手回退。
struct HoldToApproveButton: View {
    var duration: Double = 1.0
    var height: CGFloat = 64
    var radius: CGFloat = 20
    let action: () -> Void
    @State private var progress: CGFloat = 0
    @State private var pressing = false
    @State private var fired = false

    var body: some View {
        GeometryReader { g in
            ZStack(alignment: .leading) {
                Theme.accentTrack
                Theme.accent.frame(width: g.size.width * progress)
                HStack(spacing: 8) {
                    Image(systemName: "hand.tap.fill")
                    Text(pressing ? "继续按住…" : "按住同意")
                }
                .font(.system(size: 17, weight: .bold))
                .foregroundStyle(progress > 0.45 ? Theme.onAccent : Theme.accent)
                .frame(maxWidth: .infinity)
            }
        }
        .frame(height: height)
        .clipShape(RoundedRectangle(cornerRadius: radius, style: .continuous))
        .contentShape(RoundedRectangle(cornerRadius: radius, style: .continuous))
        .onLongPressGesture(minimumDuration: duration, maximumDistance: 50) {
            fired = true
            UINotificationFeedbackGenerator().notificationOccurred(.success)
            action()
        } onPressingChanged: { isPressing in
            pressing = isPressing
            if isPressing {
                fired = false
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                withAnimation(.linear(duration: duration)) { progress = 1 }
            } else if !fired {
                withAnimation(.easeOut(duration: 0.2)) { progress = 0 }
            }
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text("同意"))
        .accessibilityAddTraits(.isButton)
        .accessibilityAction { action() }
    }
}

// MARK: - 文案辅助

extension InboxKind {
    /// 详情页抬头：「Claude Code 想执行一个操作」。
    func headline(_ name: String) -> String {
        switch self {
        case .approve: String(format: String(localized: "%@ 想执行一个操作"), name)
        case .choose: String(format: String(localized: "%@ 需要你选一个"), name)
        case .ask: String(format: String(localized: "%@ 在问你"), name)
        case .notify: String(format: String(localized: "%@ 告诉你"), name)
        }
    }
}

extension Date {
    var relative: String {
        RelativeDateTimeFormatter().localizedString(for: self, relativeTo: .now)
    }

    var clock: String { formatted(date: .omitted, time: .shortened) }
}

/// 「28 分钟后过期」；已过时间返回 nil。
func expiryText(_ expiresAt: Date, now: Date = .now) -> String? {
    let left = expiresAt.timeIntervalSince(now)
    guard left > 0 else { return nil }
    return String(format: String(localized: "%@后过期"), shortDuration(left))
}

func statusLabel(_ status: String) -> String {
    switch status {
    case "pending": String(localized: "待处理")
    case "answered": String(localized: "已回复")
    case "expired": String(localized: "已过期")
    case "done": String(localized: "已送达")
    default: status
    }
}

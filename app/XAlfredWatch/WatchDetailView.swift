import SwiftUI
import WatchKit
import XAlfredKit

/// 手表作答：ask 文本（听写/涂写）、choose 点选、approve 按住进度满才同意 / 拒绝（两个按钮等宽）。
struct WatchDetailView: View {
    @Environment(WatchStore.self) private var store
    @Environment(\.dismiss) private var dismiss
    let request: InboxRequest
    @State private var reply = ""
    @State private var busy = false
    @State private var error: String?
    @State private var done = false

    var body: some View {
        if done {
            WatchDoneView(request: store.lastAnswered, name: store.name(for: request), remaining: store.items.count) { dismiss() }
        } else {
            detail
        }
    }

    private var detail: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 8) {
                HStack(spacing: 6) {
                    WatchAvatar(name: store.name(for: request), size: 22)
                    Text(verbatim: "\(store.name(for: request)) · \(request.kindValue?.label ?? request.kind)")
                        .font(.system(size: 12)).foregroundStyle(WatchTheme.muted).lineLimit(1)
                }
                Text(request.title).font(.system(size: 17, weight: .bold))
                if let body = request.body, !body.isEmpty { Text(body).font(.system(size: 13)).foregroundStyle(WatchTheme.muted) }
                if let action = request.action {
                    Text(action).font(.system(size: 12, design: .monospaced)).padding(6)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .background(RoundedRectangle(cornerRadius: 8).fill(Color.white.opacity(0.08)))
                }
                actions.disabled(busy)
                if let error { Text(error).font(.footnote).foregroundStyle(.orange) }
            }
        }
    }

    @ViewBuilder
    private var actions: some View {
        switch request.kindValue {
        case .ask:
            TextField("回复", text: $reply)
            PillButton(title: "发送", color: WatchTheme.accent, foreground: WatchTheme.onAccent) { submit(.text(reply)) }
                .disabled(reply.trimmingCharacters(in: .whitespaces).isEmpty)
        case .choose:
            ForEach(Array((request.options ?? []).enumerated()), id: \.offset) { i, option in
                PillButton(verbatim: option, color: WatchTheme.surface) { submit(.choice(i)) }
            }
        case .approve:
            HStack(spacing: 6) {
                PillButton(title: "拒绝", color: WatchTheme.surface) { submit(.approval(false, comment: nil)) }
                HoldToConfirm(title: "按住同意") { submit(.approval(true, comment: nil)) }
            }
        default:
            EmptyView()
        }
    }

    private func submit(_ body: AnswerBody) {
        busy = true
        Task {
            error = await store.answer(request, body)
            busy = false
            if error == nil { withAnimation(.snappy) { done = true } }
        }
    }
}

/// 统一尺寸的胶囊按钮：通栏、44pt 高，保证同意 / 拒绝 / 选项一样宽。
struct PillButton: View {
    private let label: Text
    let color: Color
    var foreground: Color = .white
    let action: () -> Void

    init(title: LocalizedStringKey, color: Color, foreground: Color = .white, action: @escaping () -> Void) {
        label = Text(title)
        self.color = color
        self.foreground = foreground
        self.action = action
    }

    init(verbatim: String, color: Color, foreground: Color = .white, action: @escaping () -> Void) {
        label = Text(verbatim: verbatim)
        self.color = color
        self.foreground = foreground
        self.action = action
    }

    var body: some View {
        Button(action: action) {
            label
                .font(.system(size: 15, weight: .semibold))
                .foregroundStyle(foreground)
                .multilineTextAlignment(.center)
                .frame(maxWidth: .infinity, minHeight: 46)
                .background(Capsule().fill(color))
        }
        .buttonStyle(.plain)
    }
}

/// 按住确认：按下后进度从左到右填满（1.2 秒），满了震动并提交；中途松手进度回退、不提交。
struct HoldToConfirm: View {
    let title: LocalizedStringKey
    var duration: Double = 1.2
    let action: () -> Void
    @State private var progress: CGFloat = 0
    @State private var fired = false

    var body: some View {
        ZStack {
            Capsule().fill(WatchTheme.accentTrack)
            GeometryReader { g in
                Rectangle().fill(WatchTheme.accent).frame(width: g.size.width * progress)
            }
            Text(title)
                .font(.system(size: 15, weight: .bold))
                .foregroundStyle(progress > 0.45 ? WatchTheme.onAccent : WatchTheme.accent)
                .multilineTextAlignment(.center)
                .padding(.horizontal, 8)
        }
        .frame(maxWidth: .infinity, minHeight: 46, maxHeight: 46)
        .clipShape(Capsule())
        .contentShape(Capsule())
        .onLongPressGesture(minimumDuration: duration, maximumDistance: 40, pressing: { pressing in
            if pressing {
                fired = false
                WKInterfaceDevice.current().play(.click)
                withAnimation(.linear(duration: duration)) { progress = 1 }
            } else if !fired {
                withAnimation(.easeOut(duration: 0.2)) { progress = 0 }
            }
        }, perform: {
            fired = true
            WKInterfaceDevice.current().play(.success)
            action()
        })
        .accessibilityAddTraits(.isButton)
    }
}

/// 手表配色：与 iPhone 同一套琥珀 / 薄荷。
enum WatchTheme {
    static let accent = Color(red: 0xF5 / 255, green: 0xB8 / 255, blue: 0x3D / 255)
    static let accentTrack = Color(red: 0x3A / 255, green: 0x2E / 255, blue: 0x12 / 255)
    static let onAccent = Color(red: 0x1A / 255, green: 0x14 / 255, blue: 0x05 / 255)
    static let success = Color(red: 0x5B / 255, green: 0xD6 / 255, blue: 0xA0 / 255)
    static let surface = Color(red: 0x2A / 255, green: 0x2D / 255, blue: 0x33 / 255)
    static let muted = Color(red: 0xA8 / 255, green: 0xAF / 255, blue: 0xB8 / 255)
}

/// 手表完成页：和手机同一句话、同一个数字。
struct WatchDoneView: View {
    let request: InboxRequest?
    let name: String
    let remaining: Int
    let onClose: () -> Void

    var body: some View {
        VStack(spacing: 8) {
            Image(systemName: "checkmark")
                .font(.system(size: 28, weight: .bold))
                .foregroundStyle(Color(red: 0x08 / 255, green: 0x13 / 255, blue: 0x0E / 255))
                .frame(width: 60, height: 60)
                .background(Circle().fill(WatchTheme.success))
                .shadow(color: WatchTheme.success.opacity(0.4), radius: 14)
            Text(verbatim: String(format: String(localized: "已交还 %@"), name)).font(.system(size: 16, weight: .bold)).lineLimit(1)
            if let seconds = request.flatMap(InboxStats.responseTime) {
                Text(verbatim: shortDuration(seconds)).font(.system(size: 28, weight: .bold, design: .rounded)).foregroundStyle(WatchTheme.accent)
            }
            Button(remaining > 0 ? String(format: String(localized: "还剩 %ld 件"), remaining) : String(localized: "全部搞定"), action: onClose)
                .font(.system(size: 13)).foregroundStyle(WatchTheme.muted).buttonStyle(.plain)
        }
        .frame(maxWidth: .infinity)
    }
}

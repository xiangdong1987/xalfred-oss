import SwiftUI
import XAlfredKit

/// 完成页：「已交还给 Claude Code」+ 这次拍板用了多久 + 下一件。
struct DoneView: View {
    let request: InboxRequest
    let connectorName: String
    let remaining: [InboxRequest]
    let onNext: (InboxRequest) -> Void
    let onClose: () -> Void
    @State private var appeared = false

    var body: some View {
        VStack(spacing: 0) {
            ZStack {
                Circle().stroke(Color(hex: 0x1E3A2E)).frame(width: 168, height: 168)
                Circle().stroke(Color(hex: 0x25503D)).frame(width: 132, height: 132)
                Circle().fill(Theme.success).frame(width: 96, height: 96)
                    .shadow(color: Theme.success.opacity(0.35), radius: 30)
                Image(systemName: "checkmark").font(.system(size: 42, weight: .bold)).foregroundStyle(Theme.onSuccess)
            }
            .scaleEffect(appeared ? 1 : 0.6)
            .opacity(appeared ? 1 : 0)
            .padding(.top, 64)

            Text(verbatim: String(format: String(localized: "已交还给 %@"), connectorName))
                .font(.system(size: 26, weight: .heavy)).foregroundStyle(Theme.text)
                .multilineTextAlignment(.center).padding(.top, 28)

            if let seconds = InboxStats.responseTime(request) {
                Text("它已经拿到你的答复。从发出到拍板，你只用了")
                    .font(.system(size: 15)).foregroundStyle(Theme.muted)
                    .multilineTextAlignment(.center).padding(.top, 8)
                Text(verbatim: shortDuration(seconds))
                    .font(Theme.number(48)).foregroundStyle(Theme.accent).padding(.top, 10)
            } else {
                Text("它已经拿到你的答复。").font(.system(size: 15)).foregroundStyle(Theme.muted).padding(.top, 8)
            }

            VStack(alignment: .leading, spacing: 10) {
                HStack(spacing: 10) {
                    Circle().fill(Theme.success).frame(width: 8, height: 8)
                    Text(verbatim: "\(request.answer?.summary ?? statusLabel(request.status)) · \(request.title)")
                        .lineLimit(1)
                    Spacer()
                    Text("刚刚").font(.system(size: 12)).foregroundStyle(Theme.muted)
                }
                .font(.system(size: 14)).foregroundStyle(Theme.text)
                HStack(spacing: 10) {
                    Circle().stroke(Theme.accent, lineWidth: 1.5).frame(width: 8, height: 8)
                    Text(verbatim: String(format: String(localized: "%@ 会接着干活"), connectorName)).lineLimit(1)
                    Spacer()
                }
                .font(.system(size: 14)).foregroundStyle(Color(hex: 0xC9CFD6))
            }
            .padding(.horizontal, 16).padding(.vertical, 14)
            .card()
            .padding(.top, 28)

            Spacer()

            VStack(spacing: 10) {
                if let next = remaining.first {
                    Button { onNext(next) } label: {
                        HStack(spacing: 8) {
                            Text(verbatim: String(format: String(localized: "下一件 · 还剩 %ld 件"), remaining.count))
                            Image(systemName: "arrow.right")
                        }
                    }
                    .buttonStyle(PrimaryButtonStyle(height: 60))
                }
                Button(remaining.isEmpty ? String(localized: "全部搞定，回到今日") : String(localized: "回到今日"), action: onClose)
                    .font(.system(size: 15)).foregroundStyle(remaining.isEmpty ? Theme.onAccent : Theme.muted)
                    .frame(maxWidth: .infinity, minHeight: remaining.isEmpty ? 60 : 48)
                    .background {
                        if remaining.isEmpty { RoundedRectangle(cornerRadius: 20, style: .continuous).fill(Theme.accent) }
                    }
            }
        }
        .padding(.horizontal, 24).padding(.bottom, 24)
        .onAppear {
            withAnimation(.spring(response: 0.45, dampingFraction: 0.6)) { appeared = true }
        }
        .sensoryFeedback(.success, trigger: appeared)
    }
}

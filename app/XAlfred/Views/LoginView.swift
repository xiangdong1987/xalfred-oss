import AuthenticationServices
import SwiftUI

struct LoginView: View {
    @Environment(AppState.self) private var state
    @State private var error: String?
    @State private var busy = false

    var body: some View {
        VStack(spacing: 24) {
            Spacer()
            ZStack {
                Circle().stroke(Theme.accent.opacity(0.18)).frame(width: 168, height: 168)
                Circle().stroke(Theme.accent.opacity(0.3)).frame(width: 128, height: 128)
                Image(systemName: "checkmark.seal.fill")
                    .font(.system(size: 56))
                    .foregroundStyle(Theme.onAccent)
                    .frame(width: 96, height: 96)
                    .background(Circle().fill(Theme.accent))
                    .shadow(color: Theme.accent.opacity(0.35), radius: 30)
            }
            VStack(spacing: 10) {
                Text(verbatim: "XAlfred").font(.system(size: 34, weight: .heavy)).foregroundStyle(Theme.text)
                Text("AI 干活，你拍板。")
                    .font(.system(size: 20, weight: .bold)).foregroundStyle(Theme.accent)
                Text("AI 需要你拍板时，阿尔弗雷德会替你递到手腕上")
                    .font(.subheadline)
                    .foregroundStyle(Theme.muted)
                    .multilineTextAlignment(.center)
            }
            Spacer()
            SignInWithAppleButton(.signIn) { request in
                request.requestedScopes = [.fullName, .email]
            } onCompletion: { result in
                Task { await handle(result) }
            }
            .signInWithAppleButtonStyle(.white)
            .frame(height: 50)
            .disabled(busy)
            if let error {
                Text(error).font(.footnote).foregroundStyle(.red)
            }
        }
        .padding(24)
        .screenBackground()
    }

    private func handle(_ result: Result<ASAuthorization, Error>) async {
        switch result {
        case .failure(let err):
            if (err as? ASAuthorizationError)?.code != .canceled { error = err.localizedDescription }
        case .success(let auth):
            guard let credential = auth.credential as? ASAuthorizationAppleIDCredential else { return }
            busy = true
            defer { busy = false }
            do {
                try await state.signIn(with: credential)
                error = nil
            } catch {
                self.error = state.handle(error)
            }
        }
    }
}

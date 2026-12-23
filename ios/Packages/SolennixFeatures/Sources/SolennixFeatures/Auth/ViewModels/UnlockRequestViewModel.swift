import Foundation
import Observation
import SolennixCore
import SolennixNetwork

/// Form state to ask for a review of a blocked account (#367).
/// Lives as long as the token returned by the blocked sign-in.
@MainActor
@Observable
public final class UnlockRequestViewModel {

    /// Final state of a submission; the form is replaced by its message.
    public enum Outcome: Equatable, Sendable {
        case sent, alreadyPending, notBlocked, expired
    }

    nonisolated static let reasonMin = 20
    nonisolated static let reasonMax = 2000

    public var reason: String = ""
    public private(set) var isSubmitting = false
    public private(set) var errorMessage: String?
    public private(set) var outcome: Outcome?

    private let token: String
    private let authManager: AuthManager

    init(token: String, authManager: AuthManager) {
        self.token = token
        self.authManager = authManager
    }

    private var trimmedReason: String {
        reason.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    /// Counted like the backend does (Unicode code points), so an emoji made of
    /// several of them cannot pass here and be rejected there.
    var reasonLength: Int { trimmedReason.unicodeScalars.count }

    var isReasonValid: Bool { (Self.reasonMin...Self.reasonMax).contains(reasonLength) }

    func submit() async {
        guard isReasonValid, !isSubmitting else { return }
        isSubmitting = true
        errorMessage = nil
        defer { isSubmitting = false }

        do {
            try await authManager.requestAccountReview(token: token, reason: trimmedReason)
            outcome = .sent
        } catch let error as UnlockRequestError {
            switch error {
            case .alreadyPending: outcome = .alreadyPending
            case .accountNotBlocked: outcome = .notBlocked
            case .tokenExpired: outcome = .expired
            case .invalidReason: errorMessage = AuthStrings.unlockReasonHint(min: Self.reasonMin, max: Self.reasonMax)
            case .limitReached: errorMessage = AuthStrings.unlockLimitReached
            }
        } catch APIError.networkError {
            errorMessage = AuthStrings.errorNetwork
        } catch APIError.serverError(statusCode: 429, _) {
            errorMessage = AuthStrings.errorTooManyAttempts
        } catch {
            errorMessage = AuthStrings.unlockError
        }
    }
}

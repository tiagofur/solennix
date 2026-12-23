import Foundation

/// Why the backend turned down a request to review a blocked account
/// (`POST /auth/unlock-request`, #367).
public enum UnlockRequestError: Error, Equatable, Sendable {
    /// There is already a request under review.
    case alreadyPending
    /// The account was reactivated in the meantime.
    case accountNotBlocked
    /// The 30-minute token from the blocked sign-in ran out.
    case tokenExpired
    case invalidReason
    /// The per-user cap was reached (3 requests every 30 days).
    case limitReached

    /// Returns `nil` for other endpoints, for successes and for generic failures
    /// (per-IP rate limit, 5xx), which keep the regular `APIError` mapping.
    init?(response: HTTPURLResponse, data: Data) {
        guard response.url?.path.hasSuffix(Endpoint.unlockRequest) == true,
              !(200...299).contains(response.statusCode) else { return nil }
        if response.statusCode == 401 {
            self = .tokenExpired
            return
        }
        let json = try? JSONSerialization.jsonObject(with: data) as? [String: Any]
        switch json?["code"] as? String {
        case "already_pending": self = .alreadyPending
        case "account_not_blocked": self = .accountNotBlocked
        case "invalid_token": self = .tokenExpired
        case "invalid_reason": self = .invalidReason
        case "too_many_requests": self = .limitReached
        default: return nil
        }
    }
}

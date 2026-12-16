import Foundation

/// Device-local onboarding progress flags that the backend does not track.
/// Parity with web `quickQuoteDone_<uid>` (web/src/lib/onboarding.ts).
public enum OnboardingProgress {
    /// `@AppStorage` key: the organizer exported or converted a quick quote.
    public static let quickQuoteDoneKey = "onboarding.quickQuoteDone"

    public static func markQuickQuoteDone(_ defaults: UserDefaults = .standard) {
        defaults.set(true, forKey: quickQuoteDoneKey)
    }
}

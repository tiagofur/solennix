import XCTest
@testable import SolennixFeatures

// MARK: - Onboarding Localization Tests

/// Resolution smoke tests (B-1, system-locale resolution). See the contract in
/// `AuthLocalizationTests`; these tests assert the EXPECTED value for the
/// simulator's current system locale (no runtime override — retired in B-1).
final class OnboardingLocalizationTests: XCTestCase {

    private func expected(spanish: String, english: String) -> String {
        FeatureL10n.languageCode == "en" ? english : spanish
    }

    // MARK: - Navigation Actions

    func testActionSkip_Resolves() {
        XCTAssertEqual(OnboardingStrings.actionSkip, expected(spanish: "Omitir", english: "Skip"))
    }

    func testActionNext_Resolves() {
        XCTAssertEqual(OnboardingStrings.actionNext, expected(spanish: "Siguiente", english: "Next"))
    }

    func testActionCreateAccount_Resolves() {
        XCTAssertEqual(OnboardingStrings.actionCreateAccount, expected(spanish: "Crear cuenta gratis", english: "Create free account"))
    }

    func testActionSignIn_Resolves() {
        XCTAssertEqual(OnboardingStrings.actionSignIn, expected(spanish: "Ya tengo cuenta", english: "I already have an account"))
    }

    // MARK: - Page Titles

    func testCoreFeaturesTitle_Resolves() {
        XCTAssertEqual(OnboardingStrings.coreFeaturesTitle, expected(spanish: "Todo tu negocio de eventos, en un solo lugar", english: "Your whole event business in one place"))
    }

    func testGetStartedTitle_Resolves() {
        XCTAssertEqual(OnboardingStrings.getStartedTitle, expected(spanish: "Envía tu primera cotización hoy", english: "Send your first quote today"))
    }
}

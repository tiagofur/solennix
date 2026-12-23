import SolennixCore
import XCTest
@testable import Solennix

final class LanguageReporterTests: XCTestCase {

    private final class FakeStore: LanguageReportStoring {
        var lastReportedLanguage: String?
        var currencySuggestedUserId: String?
        init(lastReportedLanguage: String?) {
            self.lastReportedLanguage = lastReportedLanguage
        }
    }

    private struct Report: Equatable {
        let language: String
        let currency: String?
    }

    private var reports: [Report] = []

    private let oldAccount = LanguageReporterTests.user(createdAt: "2025-01-10T12:00:00Z")
    private let newAccount = LanguageReporterTests.user(createdAt: "2026-12-22T17:58:00.123456Z")

    private static func user(createdAt: String, currency: String = "MXN") -> User {
        User(
            id: "1", email: "test@example.com", name: "Test", plan: .basic,
            createdAt: createdAt, updatedAt: createdAt, defaultCurrency: currency
        )
    }

    private func makeReporter(
        store: FakeStore, language: String, currency: String, user: User?, error: Error? = nil
    ) -> LanguageReporter {
        LanguageReporter(
            store: store,
            currentLanguageProvider: { language },
            currentCurrencyProvider: { currency },
            currentUserProvider: { user },
            nowProvider: { Date.from(isoString: "2026-12-22T18:00:00Z")! },
            report: { [self] in
                reports.append(Report(language: $0, currency: $1))
                if let error { throw error }
            }
        )
    }

    func test_languageAlreadyReported_doesNothing() async {
        let reporter = makeReporter(
            store: FakeStore(lastReportedLanguage: "en"), language: "en", currency: "USD", user: oldAccount
        )

        let reported = await reporter.reportIfNeeded()

        XCTAssertFalse(reported)
        XCTAssertTrue(reports.isEmpty)
    }

    func test_changingPhoneLanguage_neverChangesAccountCurrency() async {
        let store = FakeStore(lastReportedLanguage: "es")
        let reporter = makeReporter(store: store, language: "en", currency: "USD", user: oldAccount)

        let first = await reporter.reportIfNeeded()
        let second = await reporter.reportIfNeeded()

        XCTAssertTrue(first)
        XCTAssertFalse(second, "The same language must not be reported twice.")
        XCTAssertEqual(reports, [Report(language: "en", currency: nil)])
        XCTAssertEqual(store.lastReportedLanguage, "en")
        XCTAssertNil(store.currencySuggestedUserId)
    }

    func test_newAccount_getsPhoneCurrencyOnce() async {
        let store = FakeStore(lastReportedLanguage: "es")
        let reporter = makeReporter(store: store, language: "es", currency: "COP", user: newAccount)

        let first = await reporter.reportIfNeeded()
        let second = await reporter.reportIfNeeded()

        XCTAssertTrue(first)
        XCTAssertFalse(second)
        XCTAssertEqual(reports, [Report(language: "es", currency: "COP")])
    }

    func test_newAccountThatChoseACurrency_keepsIt() async {
        let user = Self.user(createdAt: newAccount.createdAt, currency: "COP")
        let reporter = makeReporter(
            store: FakeStore(lastReportedLanguage: "es"), language: "es", currency: "USD", user: user
        )

        let reported = await reporter.reportIfNeeded()

        XCTAssertFalse(reported)
        XCTAssertTrue(reports.isEmpty)
    }

    func test_failedReport_isRetriedNextTime() async {
        let store = FakeStore(lastReportedLanguage: "es")
        let reporter = makeReporter(
            store: store, language: "en", currency: "USD", user: oldAccount, error: URLError(.notConnectedToInternet)
        )

        let first = await reporter.reportIfNeeded()
        let second = await reporter.reportIfNeeded()

        XCTAssertFalse(first)
        XCTAssertFalse(second)
        XCTAssertEqual(reports.count, 2)
        XCTAssertEqual(store.lastReportedLanguage, "es")
    }
}

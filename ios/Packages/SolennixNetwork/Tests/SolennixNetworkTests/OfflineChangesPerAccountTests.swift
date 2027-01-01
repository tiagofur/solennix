import XCTest
import SolennixCore
@testable import SolennixNetwork

/// Changes made offline must reach the server only from the account that made them (#1575).
@MainActor
final class OfflineChangesPerAccountTests: XCTestCase {

    private struct Body: Encodable, Sendable { let name: String }

    private struct Sent: Equatable {
        let method: String
        let path: String
        let accountId: String?
    }

    /// Requests seen by the mock server. Written from URLSession's threads.
    private final class Server: @unchecked Sendable {
        private let lock = NSLock()
        private var _sent: [Sent] = []
        private var _online = true

        var sent: [Sent] { lock.withLock { _sent } }
        var online: Bool {
            get { lock.withLock { _online } }
            set { lock.withLock { _online = newValue } }
        }

        func record(_ request: URLRequest) {
            let sent = Sent(
                method: request.httpMethod ?? "",
                path: request.url?.path.replacingOccurrences(of: "/api", with: "") ?? "",
                accountId: APIClient.accountId(of: request)
            )
            lock.withLock { _sent.append(sent) }
        }

        func clear() { lock.withLock { _sent = [] } }
    }

    private let suiteName = "OfflineChangesPerAccountTests"
    private lazy var defaults = UserDefaults(suiteName: suiteName)!
    private let keychain = MockKeychain()
    private let server = Server()
    private var session: URLSession!
    private var client: APIClient!
    private var authManager: AuthManager!

    override func setUp() async throws {
        try await super.setUp()
        defaults.removePersistentDomain(forName: suiteName)
        let server = server
        MockURLProtocol.handler = { request in
            guard server.online else { return .networkError }
            server.record(request)
            return .success(Data("{}".utf8))
        }
        let config = URLSessionConfiguration.ephemeral
        config.protocolClasses = [MockURLProtocol.self]
        config.timeoutIntervalForRequest = 2
        session = URLSession(configuration: config)
        client = APIClient(
            baseURL: URL(string: "https://backend.test/api")!,
            keychainHelper: keychain,
            session: session,
            offlineQueueDefaults: defaults
        )
        authManager = AuthManager(keychain: keychain, defaults: defaults)
        authManager.apiClient = client
    }

    override func tearDown() async throws {
        session.invalidateAndCancel()
        MockURLProtocol.handler = nil
        defaults.removePersistentDomain(forName: suiteName)
        try await super.tearDown()
    }

    // MARK: - Another account on the same phone

    func testAnotherAccountNeverSendsTheChange_AndItsOwnerStillCan() async {
        signIn("ana")
        await changeOffline("/events/1")
        endSession()

        signIn("beto")
        await client.flushQueuedMutations()
        XCTAssertEqual(server.sent, [])

        signIn("ana")
        await client.flushQueuedMutations()
        XCTAssertEqual(server.sent, [Sent(method: "PUT", path: "/events/1", accountId: "ana")])
        let pending = await queue().peekAll()
        XCTAssertTrue(pending.isEmpty)
    }

    func testAnotherAccountSendsItsOwnChangesPastTheOnesThatWait() async {
        signIn("ana")
        await changeOffline("/events/1")
        signIn("beto")
        await changeOffline("/events/2")

        await client.flushQueuedMutations()

        XCTAssertEqual(server.sent, [Sent(method: "PUT", path: "/events/2", accountId: "beto")])
        let owners = await queue().peekAll().map(\.ownerId)
        XCTAssertEqual(owners, ["ana"])
    }

    func testSamePathInTwoAccountsKeepsBothChanges() async {
        signIn("ana")
        await changeOffline("/users/me")
        signIn("beto")
        await changeOffline("/users/me")
        var owners = await queue().peekAll().map(\.ownerId)
        XCTAssertEqual(owners, ["ana", "beto"])

        let _: EmptyResponse? = try? await client.put("/users/me", body: Body(name: "online"))

        owners = await queue().peekAll().map(\.ownerId)
        XCTAssertEqual(owners, ["ana"])
    }

    func testAccountChangedWhileSendingStopsBeforeTheNextChange() async {
        signIn("ana")
        await changeOffline("/events/1")
        await changeOffline("/events/2")
        let server = server, keychain = keychain, beto = token("beto")
        MockURLProtocol.handler = { request in
            server.record(request)
            _ = keychain.saveString(beto, for: KeychainHelper.Keys.accessToken)
            return .success(Data("{}".utf8))
        }

        await client.flushQueuedMutations()

        XCTAssertEqual(server.sent, [Sent(method: "PUT", path: "/events/1", accountId: "ana")])
        let pending = await queue().peekAll().map(\.endpoint)
        XCTAssertEqual(pending, ["/events/2"])
    }

    func testChangeThatFailsAfterTheAccountChangedBelongsToWhoMadeIt() async {
        signIn("ana")
        let keychain = keychain, beto = token("beto")
        MockURLProtocol.handler = { _ in
            _ = keychain.saveString(beto, for: KeychainHelper.Keys.accessToken)
            return .networkError
        }

        let _: EmptyResponse? = try? await client.post("/events", body: Body(name: "x"))

        let owners = await queue().peekAll().map(\.ownerId)
        XCTAssertEqual(owners, ["ana"])
    }

    // MARK: - Sign-out

    func testSignOutSendsPendingChangesBeforeClosingTheSession() async {
        signIn("ana")
        await changeOffline("/events/1")

        await authManager.signOut()

        XCTAssertEqual(server.sent.map(\.path), ["/events/1", "/auth/logout"])
        XCTAssertEqual(server.sent.map(\.accountId), ["ana", "ana"])
    }

    func testSignOutWithoutConnectionKeepsTheChanges() async {
        signIn("ana")
        await changeOffline("/events/1")
        server.online = false

        await authManager.signOut()

        XCTAssertNil(keychain.readString(for: KeychainHelper.Keys.accessToken))
        let pending = await queue().peekAll().map(\.endpoint)
        XCTAssertEqual(pending, ["/events/1"])
    }

    func testSignOutDoesNotWaitForASlowServer() async {
        signIn("ana")
        await changeOffline("/events/1")
        authManager.signOutFlushLimit = .milliseconds(200)
        MockURLProtocol.handler = { request in
            request.url?.path.hasSuffix("/events/1") == true ? .noAnswer : .success(Data("{}".utf8))
        }

        let start = ContinuousClock.now
        await authManager.signOut()

        XCTAssertLessThan(ContinuousClock.now - start, .seconds(1))
        XCTAssertNil(keychain.readString(for: KeychainHelper.Keys.accessToken))
        await client.flushQueuedMutations()
        let owners = await queue().peekAll().map(\.ownerId)
        XCTAssertEqual(owners, ["ana"])
    }

    func testFlushRenewsAnExpiredTokenAndSendsTheChange() async {
        signIn("ana")
        await changeOffline("/events/1")
        let expired = "Bearer \(token("ana"))", renewed = token("ana", version: 2), server = server
        MockURLProtocol.handler = { request in
            if request.url?.path.hasSuffix(Endpoint.refresh) == true {
                return .success(Data(#"{"access_token":"\#(renewed)","refresh_token":"r2"}"#.utf8))
            }
            if request.value(forHTTPHeaderField: "Authorization") == expired {
                return .httpError(statusCode: 401)
            }
            server.record(request)
            return .success(Data("{}".utf8))
        }

        await client.flushQueuedMutations()

        XCTAssertEqual(server.sent, [Sent(method: "PUT", path: "/events/1", accountId: "ana")])
        let pending = await queue().peekAll()
        XCTAssertTrue(pending.isEmpty)
    }

    func testFlushStopsWhenTheRenewedTokenIsRefusedToo() async {
        signIn("ana")
        await changeOffline("/events/1")
        let renewed = token("ana", version: 2), server = server
        MockURLProtocol.handler = { request in
            if request.url?.path.hasSuffix(Endpoint.refresh) == true {
                return .success(Data(#"{"access_token":"\#(renewed)","refresh_token":"r2"}"#.utf8))
            }
            server.record(request)
            return .httpError(statusCode: 401)
        }

        await client.flushQueuedMutations()

        XCTAssertEqual(server.sent.count, 2)
        let owners = await queue().peekAll().map(\.ownerId)
        XCTAssertEqual(owners, ["ana"])
    }

    /// Saving an event takes several requests, and the session can close between them.
    func testChangeBuiltAfterTheSessionClosedStaysWithTheAccountThatHadIt() async {
        signIn("ana")
        await changeOffline("/events/1")
        endSession()
        await changeOffline("/events/1/items")

        signIn("beto")
        await client.flushQueuedMutations()

        XCTAssertEqual(server.sent, [])
        let owners = await queue().peekAll().map(\.ownerId)
        XCTAssertEqual(owners, ["ana", "ana"])
    }

    func testAnotherAccountSigningInMeanwhileDoesNotTakeThatChange() async {
        signIn("ana")
        await changeOffline("/events/1")
        endSession()
        let started = expectation(description: "Ana's request is in flight")
        MockURLProtocol.handler = { request in
            guard request.url?.path.hasSuffix("/events/1/items") == true else { return .success(Data("{}".utf8)) }
            started.fulfill()
            return .noAnswer
        }
        let client = client!
        let late = Task { let _: EmptyResponse? = try? await client.put("/events/1/items", body: Body(name: "x")) }
        await fulfillment(of: [started], timeout: 1)

        signIn("beto")
        let _: EmptyResponse? = try? await client.put("/events/2", body: Body(name: "online"))
        await late.value

        let pending = await queue().peekAll()
        XCTAssertEqual(pending.map(\.endpoint), ["/events/1", "/events/1/items"])
        XCTAssertEqual(pending.map(\.ownerId), ["ana", "ana"])
    }

    func testChangeWithoutAnyAccountIsNotQueued() async {
        await changeOffline("/events/1")
        let pending = await queue().peekAll()
        XCTAssertTrue(pending.isEmpty)
    }

    func testWaitingForTheFlushIsBounded() async {
        signIn("ana")
        await changeOffline("/events/1")
        MockURLProtocol.handler = { _ in
            Thread.sleep(forTimeInterval: 1)
            return .success(Data("{}".utf8))
        }

        let start = ContinuousClock.now
        await client.flushQueuedMutations(waitingAtMost: .milliseconds(200))

        XCTAssertLessThan(ContinuousClock.now - start, .milliseconds(800))
        // The request in flight still finishes, and only then the change leaves the phone.
        await client.flushQueuedMutations()
        let pending = await queue().peekAll()
        XCTAssertTrue(pending.isEmpty)
    }

    func testFlushesAtTheSameTimeSendEachChangeOnce() async {
        signIn("ana")
        await changeOffline("/events", method: "POST")

        async let first: Void = client.flushQueuedMutations()
        async let second: Void = client.flushQueuedMutations()
        _ = await (first, second)

        XCTAssertEqual(server.sent.count, 1)
    }

    // MARK: - Changes saved by earlier versions

    func testChangesWithoutAccountGoToTheFirstOneThatSends() async throws {
        let saved = """
            [{"id":"m1","endpoint":"/events/1","method":"PUT","idempotencyKey":"k1","createdAt":0}]
            """
        defaults.set(Data(saved.utf8), forKey: "solennix.offlineMutationQueue")
        signIn("ana")
        server.online = false
        await client.flushQueuedMutations()
        server.online = true

        signIn("beto")
        await client.flushQueuedMutations()
        XCTAssertEqual(server.sent, [])

        signIn("ana")
        await client.flushQueuedMutations()
        XCTAssertEqual(server.sent, [Sent(method: "PUT", path: "/events/1", accountId: "ana")])
    }

    func testAccountDeletionSavedByAnEarlierVersionIsNotReplayed() async {
        let saved = """
            [{"id":"m1","endpoint":"/users/me","method":"DELETE","idempotencyKey":"k1","createdAt":0}]
            """
        defaults.set(Data(saved.utf8), forKey: "solennix.offlineMutationQueue")
        signIn("beto")

        await client.flushQueuedMutations()

        XCTAssertEqual(server.sent, [])
    }

    // MARK: - Requests that must not wait

    func testAccountDeletionWithoutConnectionFailsInsteadOfWaiting() async {
        signIn("ana")
        server.online = false

        do {
            try await client.delete(Endpoint.deleteAccount)
            XCTFail("It must not look as if the account was deleted")
        } catch {}

        let pending = await queue().peekAll()
        XCTAssertTrue(pending.isEmpty)
    }

    func testPushUnregistrationDoesNotWait() {
        XCTAssertFalse(APIClient.shouldQueueMutation(endpoint: Endpoint.unregisterDevice, method: "POST"))
        XCTAssertTrue(APIClient.shouldQueueMutation(endpoint: Endpoint.deleteAccount, method: "PUT"))
    }

    func testDeletingTheAccountDiscardsOnlyItsChanges() async throws {
        signIn("beto")
        await changeOffline("/events/2")
        signIn("ana")
        await changeOffline("/events/1")

        try await client.delete(Endpoint.deleteAccount)

        let owners = await queue().peekAll().map(\.ownerId)
        XCTAssertEqual(owners, ["beto"])
    }

    // MARK: - Helpers

    private func queue() -> OfflineMutationQueue { OfflineMutationQueue(userDefaults: defaults) }

    private func token(_ accountId: String, version: Int = 1) -> String {
        let payload = Data(#"{"user_id":"\#(accountId)","v":\#(version),"email":"ñ?>@example.com"}"#.utf8)
            .base64EncodedString()
            .replacingOccurrences(of: "+", with: "-")
            .replacingOccurrences(of: "/", with: "_")
            .replacingOccurrences(of: "=", with: "")
        return "header.\(payload).signature"
    }

    private func signIn(_ accountId: String) {
        _ = keychain.saveString(token(accountId), for: KeychainHelper.Keys.accessToken)
        _ = keychain.saveString("refresh-\(accountId)", for: KeychainHelper.Keys.refreshToken)
    }

    private func endSession() {
        _ = keychain.delete(for: KeychainHelper.Keys.accessToken)
        _ = keychain.delete(for: KeychainHelper.Keys.refreshToken)
    }

    private func changeOffline(_ endpoint: String, method: String = "PUT") async {
        server.online = false
        if method == "POST" {
            let _: EmptyResponse? = try? await client.post(endpoint, body: Body(name: "offline"))
        } else {
            let _: EmptyResponse? = try? await client.put(endpoint, body: Body(name: "offline"))
        }
        server.online = true
    }
}

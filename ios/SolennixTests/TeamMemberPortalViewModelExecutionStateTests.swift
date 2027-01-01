import XCTest
import Foundation
import SolennixCore
import SolennixNetwork
@testable import SolennixFeatures

/// Keychain of a signed-in team member. Changes are kept offline only for an account.
private struct TeamMemberSession: KeychainStoring {
    func saveString(_ value: String, for key: String) -> Bool { true }
    func delete(for key: String) -> Bool { true }
    func readString(for key: String) -> String? {
        guard key == KeychainHelper.Keys.accessToken else { return nil }
        return "header.\(Data(#"{"user_id":"team-member"}"#.utf8).base64EncodedString()).signature"
    }
}

/// Focused coverage for team-portal execution-state sync (#875):
/// legacy migration, load failure, load gating, sync local apply, optimistic rollback.
final class TeamMemberPortalViewModelExecutionStateTests: XCTestCase {

    private var session: URLSession!
    private var apiClient: APIClient!
    private var viewModel: TeamMemberPortalViewModel!

    override func setUp() async throws {
        try await super.setUp()

        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [MockURLProtocol.self]
        session = URLSession(configuration: configuration)
        apiClient = APIClient(keychainHelper: TeamMemberSession(), session: session)
        viewModel = await TeamMemberPortalViewModel(apiClient: apiClient)
        await apiClient.setAuthManager(AuthManager())
        // Keep note-debounce tests snappy when used.
        await MainActor.run { viewModel.noteSaveDebounceNanoseconds = 20_000_000 }
    }

    override func tearDown() async throws {
        MockURLProtocol.requestHandler = nil
        viewModel = nil
        apiClient = nil
        session = nil
        try await super.tearDown()
    }

    // MARK: - Helpers

    private func makeAssignment(
        eventStaffId: String = "es_1",
        eventId: String = "ev_1"
    ) throws -> TeamMemberAssignment {
        let json: [String: Any] = [
            "event_staff_id": eventStaffId,
            "event_id": eventId,
            "event_name": "Boda Ana",
            "event_date": "2026-03-10",
            "staff_id": "st_7",
            "status": "confirmed",
            "role_override": NSNull(),
            "notes": NSNull(),
            "shift_start": NSNull(),
            "shift_end": NSNull(),
            "offer_group_id": NSNull(),
            "offer_slots": NSNull(),
            "notification_last_result": NSNull(),
            "notification_sent_at": NSNull()
        ]
        let data = try JSONSerialization.data(withJSONObject: json)
        let decoder = JSONDecoder()
        decoder.keyDecodingStrategy = .convertFromSnakeCase
        return try decoder.decode(TeamMemberAssignment.self, from: data)
    }

    private func executionStateJSON(
        arrival: Bool = false,
        materials: Bool = false,
        closing: Bool = false,
        quickNote: String = ""
    ) -> Data {
        let payload: [String: Any] = [
            "checklist": [
                "arrival": arrival,
                "materials": materials,
                "closing": closing
            ],
            "quick_note": quickNote
        ]
        return try! JSONSerialization.data(withJSONObject: payload)
    }

    private func okResponse(url: URL, data: Data) -> (HTTPURLResponse, Data) {
        (
            HTTPURLResponse(
                url: url,
                statusCode: 200,
                httpVersion: nil,
                headerFields: ["Content-Type": "application/json"]
            )!,
            data
        )
    }

    /// Prefer 4xx so `APIClient` does not spend ~3s retrying transient 5xx GETs.
    private func errorResponse(url: URL, status: Int = 422) -> (HTTPURLResponse, Data) {
        (
            HTTPURLResponse(
                url: url,
                statusCode: status,
                httpVersion: nil,
                headerFields: ["Content-Type": "application/json"]
            )!,
            Data(#"{"error":"failed"}"#.utf8)
        )
    }

    private func seedLegacy(
        eventId: String,
        arrival: Bool = true,
        materials: Bool = false,
        closing: Bool = false,
        quickNote: String = "legacy note"
    ) throws {
        let legacy: [String: Any] = [
            "arrivalReady": arrival,
            "materialsReady": materials,
            "closingDone": closing,
            "quickNote": quickNote
        ]
        let data = try JSONSerialization.data(withJSONObject: legacy)
        UserDefaults.standard.set(data, forKey: TeamMemberPortalViewModel.legacyDefaultsKey(eventId: eventId))
    }

    private func clearLegacy(eventId: String) {
        UserDefaults.standard.removeObject(
            forKey: TeamMemberPortalViewModel.legacyDefaultsKey(eventId: eventId)
        )
    }

    // MARK: - Load failure is not sticky default

    @MainActor
    func testLoadExecutionState_FailureLeavesCacheUnset_AndRetriesOnReopen() async throws {
        let assignment = try makeAssignment()
        var getCount = 0

        MockURLProtocol.requestHandler = { [self] request in
            let url = request.url!
            if request.httpMethod == "GET", url.path.contains("execution-state") {
                getCount += 1
                if getCount == 1 {
                    return errorResponse(url: url)
                }
                return okResponse(
                    url: url,
                    data: executionStateJSON(arrival: true, quickNote: "from server")
                )
            }
            return errorResponse(url: url)
        }

        await viewModel.loadExecutionState(for: assignment)

        XCTAssertNil(
            viewModel.executionStates[assignment.eventStaffId],
            "Failed load must not sticky-cache .defaultState"
        )
        XCTAssertEqual(
            viewModel.executionLoadStates[assignment.eventStaffId],
            .failed
        )
        XCTAssertNotNil(viewModel.executionErrorMessages[assignment.eventStaffId])
        XCTAssertNil(
            viewModel.errorMessage,
            "Execution load failure must not pollute list errorMessage"
        )

        await viewModel.loadExecutionState(for: assignment)

        XCTAssertEqual(getCount, 2, "reopen must retry GET when cache was left unset")
        let state = try XCTUnwrap(viewModel.executionStates[assignment.eventStaffId])
        XCTAssertTrue(state.checklist.arrival)
        XCTAssertEqual(state.quickNote, "from server")
        XCTAssertEqual(viewModel.executionLoadStates[assignment.eventStaffId], .ready)
        XCTAssertNil(
            viewModel.executionErrorMessages[assignment.eventStaffId],
            "successful load clears per-assignment execution error"
        )
    }

    // MARK: - Load gating (no default-based clobber)

    @MainActor
    func testLoadExecutionState_GatesEditsUntilReady_ServerSeedsCache() async throws {
        let assignment = try makeAssignment()
        let gate = Gate()
        var putCount = 0

        MockURLProtocol.requestHandler = { [self] request in
            let url = request.url!
            if request.httpMethod == "GET", url.path.contains("execution-state") {
                gate.waitSync()
                return okResponse(
                    url: url,
                    data: executionStateJSON(arrival: true, quickNote: "server seed")
                )
            }
            if request.httpMethod == "PUT", url.path.contains("execution-state") {
                putCount += 1
                return okResponse(url: url, data: request.httpBody ?? executionStateJSON())
            }
            return errorResponse(url: url)
        }

        let loadTask = Task { @MainActor in
            await viewModel.loadExecutionState(for: assignment)
        }

        // Yield so the GET is in flight behind the gate.
        try await Task.sleep(nanoseconds: 50_000_000)
        XCTAssertEqual(viewModel.executionLoadStates[assignment.eventStaffId], .loading)

        let local = AssignmentExecutionState(
            checklist: ExecutionChecklist(arrival: false, materials: true, closing: false),
            quickNote: "typed during load"
        )
        await viewModel.saveExecutionState(for: assignment, state: local, debounce: false)

        XCTAssertNil(
            viewModel.executionStates[assignment.eventStaffId],
            "Edits must not seed cache from defaults while load is in flight"
        )
        XCTAssertEqual(putCount, 0, "Gated edits must not PUT incomplete defaults")

        gate.open()
        await loadTask.value

        let state = try XCTUnwrap(viewModel.executionStates[assignment.eventStaffId])
        XCTAssertEqual(state.quickNote, "server seed")
        XCTAssertTrue(state.checklist.arrival)
        XCTAssertEqual(viewModel.executionLoadStates[assignment.eventStaffId], .ready)
        XCTAssertEqual(putCount, 0)
    }

    // MARK: - Sync local apply before await

    @MainActor
    func testApplyLocalExecutionState_MultiField_CacheHasBothBeforePutCompletes() async throws {
        let assignment = try makeAssignment()
        let putGate = Gate()
        var putBodies: [Data] = []

        MockURLProtocol.requestHandler = { [self] request in
            let url = request.url!
            if request.httpMethod == "GET", url.path.contains("execution-state") {
                return okResponse(url: url, data: executionStateJSON())
            }
            if request.httpMethod == "PUT", url.path.contains("execution-state") {
                putBodies.append(request.httpBody ?? Data())
                putGate.waitSync()
                return okResponse(url: url, data: request.httpBody ?? executionStateJSON())
            }
            return errorResponse(url: url)
        }

        await viewModel.loadExecutionState(for: assignment)

        var materials = AssignmentExecutionState.defaultState
        materials.checklist.materials = true
        viewModel.applyLocalExecutionState(materials, for: assignment)

        var both = materials
        both.quickNote = "note B"
        viewModel.applyLocalExecutionState(both, for: assignment)

        let cached = try XCTUnwrap(viewModel.executionStates[assignment.eventStaffId])
        XCTAssertTrue(cached.checklist.materials, "first field must remain after second apply")
        XCTAssertEqual(cached.quickNote, "note B", "second field must be present before any PUT completes")
        XCTAssertEqual(putBodies.count, 0, "applyLocal must not PUT")

        // Persist once with the coalesced cache.
        let persistTask = Task { @MainActor in
            await viewModel.persistExecutionState(for: assignment, debounce: false)
        }
        try await Task.sleep(nanoseconds: 50_000_000)
        putGate.open()
        await persistTask.value

        XCTAssertEqual(putBodies.count, 1)
        let final = try XCTUnwrap(viewModel.executionStates[assignment.eventStaffId])
        XCTAssertTrue(final.checklist.materials)
        XCTAssertEqual(final.quickNote, "note B")
    }

    // MARK: - lastSynced always advances on PUT success

    @MainActor
    func testPutSuccess_AlwaysAdvancesLastSynced_UnderConcurrentEdit() async throws {
        let assignment = try makeAssignment()
        let putGate = Gate()
        var putCount = 0

        MockURLProtocol.requestHandler = { [self] request in
            let url = request.url!
            if request.httpMethod == "GET", url.path.contains("execution-state") {
                return okResponse(url: url, data: executionStateJSON(arrival: true, quickNote: "synced"))
            }
            if request.httpMethod == "PUT", url.path.contains("execution-state") {
                putCount += 1
                if putCount == 1 {
                    // First PUT (materials) blocks so we can mutate cache mid-flight.
                    putGate.waitSync()
                }
                // Second PUT fails so rollback uses lastSynced from the first success.
                if putCount >= 2 {
                    return errorResponse(url: url, status: 422)
                }
                return okResponse(url: url, data: request.httpBody ?? executionStateJSON())
            }
            return errorResponse(url: url)
        }

        await viewModel.loadExecutionState(for: assignment)
        let id = assignment.eventStaffId
        XCTAssertEqual(viewModel.lastSyncedStates[id]?.quickNote, "synced")

        var midFlight = AssignmentExecutionState(
            checklist: ExecutionChecklist(arrival: true, materials: true, closing: false),
            quickNote: "synced"
        )
        let firstPut = Task { @MainActor in
            await viewModel.saveExecutionState(for: assignment, state: midFlight, debounce: false)
        }

        try await Task.sleep(nanoseconds: 50_000_000)

        // Concurrent local edit while first PUT is in flight.
        var concurrent = midFlight
        concurrent.quickNote = "newer local"
        viewModel.applyLocalExecutionState(concurrent, for: assignment)
        XCTAssertEqual(viewModel.executionStates[id]?.quickNote, "newer local")

        putGate.open()
        await firstPut.value

        XCTAssertEqual(
            viewModel.lastSyncedStates[id],
            midFlight,
            "Successful PUT must advance lastSynced even when cache already moved on"
        )
        XCTAssertEqual(viewModel.executionStates[id]?.quickNote, "newer local")

        // Persist the concurrent edit — PUT fails; rollback must use advanced lastSynced.
        await viewModel.persistExecutionState(for: assignment, debounce: false)
        let after = try XCTUnwrap(viewModel.executionStates[id])
        XCTAssertEqual(after, midFlight, "Rollback target must be the successful mid-flight payload")
        XCTAssertEqual(after.quickNote, "synced")
        XCTAssertTrue(after.checklist.materials)
    }

    // MARK: - Note debounce coalescing

    @MainActor
    func testNoteDebounce_CoalescesRapidEditsIntoSinglePut() async throws {
        let assignment = try makeAssignment()
        var putCount = 0

        MockURLProtocol.requestHandler = { [self] request in
            let url = request.url!
            if request.httpMethod == "GET", url.path.contains("execution-state") {
                return okResponse(url: url, data: executionStateJSON())
            }
            if request.httpMethod == "PUT", url.path.contains("execution-state") {
                putCount += 1
                // Echo final cached shape via lastSynced after success rather than
                // parsing httpBody (URLProtocol may surface body via stream only).
                return okResponse(
                    url: url,
                    data: executionStateJSON(quickNote: "abc")
                )
            }
            return errorResponse(url: url)
        }

        await viewModel.loadExecutionState(for: assignment)
        viewModel.noteSaveDebounceNanoseconds = 40_000_000

        for note in ["a", "ab", "abc"] {
            var state = viewModel.executionStates[assignment.eventStaffId] ?? .defaultState
            state.quickNote = note
            viewModel.applyLocalExecutionState(state, for: assignment)
            await viewModel.persistExecutionState(for: assignment, debounce: true)
        }

        // Wait past debounce window for the coalesced PUT.
        try await Task.sleep(nanoseconds: 120_000_000)

        XCTAssertEqual(putCount, 1, "rapid debounced notes must coalesce to one PUT")
        XCTAssertEqual(viewModel.executionStates[assignment.eventStaffId]?.quickNote, "abc")
        XCTAssertEqual(
            viewModel.lastSyncedStates[assignment.eventStaffId]?.quickNote,
            "abc",
            "Coalesced PUT must advance lastSynced to the final note"
        )
    }

    // MARK: - Offline queue treated as optimistic success

    @MainActor
    func testOfflineQueuedPut_KeepsLocalAndAdvancesLastSynced() async throws {
        let assignment = try makeAssignment()

        MockURLProtocol.requestHandler = { [self] request in
            let url = request.url!
            if request.httpMethod == "GET", url.path.contains("execution-state") {
                return okResponse(url: url, data: executionStateJSON(arrival: true))
            }
            if request.httpMethod == "PUT", url.path.contains("execution-state") {
                throw URLError(.notConnectedToInternet)
            }
            return errorResponse(url: url)
        }

        await viewModel.loadExecutionState(for: assignment)

        let offline = AssignmentExecutionState(
            checklist: ExecutionChecklist(arrival: true, materials: true, closing: false),
            quickNote: ""
        )
        await viewModel.saveExecutionState(for: assignment, state: offline, debounce: false)

        let cached = try XCTUnwrap(viewModel.executionStates[assignment.eventStaffId])
        XCTAssertEqual(cached, offline, "Offline-queued PUT must not roll back optimistic UI")
        XCTAssertEqual(
            viewModel.lastSyncedStates[assignment.eventStaffId],
            offline,
            "Offline-queued body is server-bound truth for rollback purposes"
        )
        XCTAssertNil(
            viewModel.executionErrorMessages[assignment.eventStaffId],
            "Queue acceptance must not surface as a hard save error"
        )
        XCTAssertNil(viewModel.errorMessage)
    }

    // MARK: - Quick note length cap

    @MainActor
    func testApplyLocalExecutionState_CapsQuickNoteAtMaxLength() async throws {
        let assignment = try makeAssignment()

        MockURLProtocol.requestHandler = { [self] request in
            let url = request.url!
            if request.httpMethod == "GET", url.path.contains("execution-state") {
                return okResponse(url: url, data: executionStateJSON())
            }
            return errorResponse(url: url)
        }

        await viewModel.loadExecutionState(for: assignment)

        let tooLong = String(repeating: "x", count: TeamMemberPortalViewModel.maxQuickNoteLength + 50)
        var state = AssignmentExecutionState.defaultState
        state.quickNote = tooLong
        viewModel.applyLocalExecutionState(state, for: assignment)

        let cached = try XCTUnwrap(viewModel.executionStates[assignment.eventStaffId])
        XCTAssertEqual(cached.quickNote.count, TeamMemberPortalViewModel.maxQuickNoteLength)
        XCTAssertNotNil(viewModel.executionErrorMessages[assignment.eventStaffId])
        XCTAssertNil(viewModel.errorMessage)

        // Trimming under the cap must clear the length error.
        var trimmed = cached
        trimmed.quickNote = "short"
        viewModel.applyLocalExecutionState(trimmed, for: assignment)
        XCTAssertNil(viewModel.executionErrorMessages[assignment.eventStaffId])
    }

    // MARK: - Optimistic rollback on PUT failure

    @MainActor
    func testSaveExecutionState_RestoresLastSynced_OnPutFailure() async throws {
        let assignment = try makeAssignment()

        MockURLProtocol.requestHandler = { [self] request in
            let url = request.url!
            if request.httpMethod == "GET", url.path.contains("execution-state") {
                return okResponse(url: url, data: executionStateJSON(arrival: true, quickNote: "synced"))
            }
            if request.httpMethod == "PUT", url.path.contains("execution-state") {
                return errorResponse(url: url, status: 422)
            }
            return errorResponse(url: url)
        }

        await viewModel.loadExecutionState(for: assignment)
        let before = try XCTUnwrap(viewModel.executionStates[assignment.eventStaffId])
        XCTAssertTrue(before.checklist.arrival)

        let failed = AssignmentExecutionState(
            checklist: ExecutionChecklist(arrival: true, materials: true, closing: false),
            quickNote: "synced"
        )
        await viewModel.saveExecutionState(for: assignment, state: failed, debounce: false)

        let after = try XCTUnwrap(viewModel.executionStates[assignment.eventStaffId])
        XCTAssertEqual(after, before, "PUT failure must restore last synced snapshot")
        XCTAssertFalse(after.checklist.materials)
        XCTAssertNotNil(viewModel.executionErrorMessages[assignment.eventStaffId])
        XCTAssertNil(viewModel.errorMessage)
    }

    // MARK: - Legacy delete only after successful PUT

    @MainActor
    func testLoadExecutionState_KeepsLegacyKey_WhenMigratePutFails() async throws {
        let eventId = "ev_legacy_fail"
        let assignment = try makeAssignment(eventStaffId: "es_legacy_fail", eventId: eventId)
        try seedLegacy(eventId: eventId, arrival: true, quickNote: "keep me")
        defer { clearLegacy(eventId: eventId) }

        MockURLProtocol.requestHandler = { [self] request in
            let url = request.url!
            if request.httpMethod == "GET", url.path.contains("execution-state") {
                return okResponse(url: url, data: executionStateJSON()) // server default
            }
            if request.httpMethod == "PUT", url.path.contains("execution-state") {
                return errorResponse(url: url, status: 422)
            }
            return errorResponse(url: url)
        }

        await viewModel.loadExecutionState(for: assignment)

        let key = TeamMemberPortalViewModel.legacyDefaultsKey(eventId: eventId)
        XCTAssertNotNil(
            UserDefaults.standard.data(forKey: key),
            "Legacy key must survive a failed migrate PUT"
        )
        XCTAssertNotNil(viewModel.executionErrorMessages[assignment.eventStaffId])
        XCTAssertNil(viewModel.errorMessage)
        XCTAssertNil(
            viewModel.executionStates[assignment.eventStaffId],
            "Failed migrate must clear cache so reopen retries GET+migrate"
        )
        XCTAssertEqual(
            viewModel.executionLoadStates[assignment.eventStaffId],
            .failed,
            "Failed migrate must leave load state failed so UI stays gated"
        )
    }

    @MainActor
    func testLoadExecutionState_DeletesLegacyKey_OnlyAfterSuccessfulMigratePut() async throws {
        let eventId = "ev_legacy_ok"
        let assignment = try makeAssignment(eventStaffId: "es_legacy_ok", eventId: eventId)
        try seedLegacy(eventId: eventId, arrival: true, materials: true, quickNote: "migrated")
        defer { clearLegacy(eventId: eventId) }

        var putCount = 0
        MockURLProtocol.requestHandler = { [self] request in
            let url = request.url!
            if request.httpMethod == "GET", url.path.contains("execution-state") {
                return okResponse(url: url, data: executionStateJSON()) // server default
            }
            if request.httpMethod == "PUT", url.path.contains("execution-state") {
                putCount += 1
                // Echo body so decode succeeds.
                return okResponse(url: url, data: request.httpBody ?? executionStateJSON(arrival: true, materials: true, quickNote: "migrated"))
            }
            return errorResponse(url: url)
        }

        await viewModel.loadExecutionState(for: assignment)

        XCTAssertEqual(putCount, 1)
        let key = TeamMemberPortalViewModel.legacyDefaultsKey(eventId: eventId)
        XCTAssertNil(
            UserDefaults.standard.data(forKey: key),
            "Legacy key must be removed only after successful migrate PUT"
        )
        let state = try XCTUnwrap(viewModel.executionStates[assignment.eventStaffId])
        XCTAssertTrue(state.checklist.arrival)
        XCTAssertTrue(state.checklist.materials)
        XCTAssertEqual(state.quickNote, "migrated")
    }

    // MARK: - Non-default server + richer legacy → union merge

    @MainActor
    func testLoadExecutionState_MergesRicherLegacy_WhenServerHasState() async throws {
        let eventId = "ev_legacy_merge"
        let assignment = try makeAssignment(eventStaffId: "es_legacy_merge", eventId: eventId)
        // Legacy has arrival + a longer note that server lacks.
        try seedLegacy(
            eventId: eventId,
            arrival: true,
            materials: false,
            closing: false,
            quickNote: "legacy field note that is longer"
        )
        defer { clearLegacy(eventId: eventId) }

        var putCount = 0
        var putBody: Data?
        MockURLProtocol.requestHandler = { [self] request in
            let url = request.url!
            if request.httpMethod == "GET", url.path.contains("execution-state") {
                return okResponse(
                    url: url,
                    data: executionStateJSON(
                        arrival: false,
                        materials: true,
                        closing: true,
                        quickNote: "server"
                    )
                )
            }
            if request.httpMethod == "PUT", url.path.contains("execution-state") {
                putCount += 1
                // URLProtocol often surfaces body via stream only — echo merged shape.
                let mergedEcho = executionStateJSON(
                    arrival: true,
                    materials: true,
                    closing: true,
                    quickNote: "legacy field note that is longer"
                )
                putBody = request.httpBody ?? mergedEcho
                return okResponse(url: url, data: mergedEcho)
            }
            return errorResponse(url: url)
        }

        await viewModel.loadExecutionState(for: assignment)

        XCTAssertEqual(putCount, 1, "merged state that differs from server must be PUT")
        let state = try XCTUnwrap(viewModel.executionStates[assignment.eventStaffId])
        XCTAssertTrue(state.checklist.arrival, "OR merge keeps legacy arrival")
        XCTAssertTrue(state.checklist.materials, "OR merge keeps server materials")
        XCTAssertTrue(state.checklist.closing, "OR merge keeps server closing")
        XCTAssertEqual(state.quickNote, "legacy field note that is longer")
        // Server-acked merge drops legacy.
        XCTAssertNil(
            UserDefaults.standard.data(forKey: TeamMemberPortalViewModel.legacyDefaultsKey(eventId: eventId))
        )
        XCTAssertEqual(viewModel.lastSyncedStates[assignment.eventStaffId], state)
        XCTAssertNotNil(putBody)
    }

    @MainActor
    func testLoadExecutionState_DropsLegacy_WhenServerAlreadyCoversIt() async throws {
        let eventId = "ev_legacy_covered"
        let assignment = try makeAssignment(eventStaffId: "es_legacy_covered", eventId: eventId)
        // Server has a superset of legacy (OR equals server; note equal/shorter).
        try seedLegacy(eventId: eventId, arrival: true, materials: false, quickNote: "short")
        defer { clearLegacy(eventId: eventId) }

        var putCount = 0
        MockURLProtocol.requestHandler = { [self] request in
            let url = request.url!
            if request.httpMethod == "GET", url.path.contains("execution-state") {
                return okResponse(
                    url: url,
                    data: executionStateJSON(
                        arrival: true,
                        materials: true,
                        closing: true,
                        quickNote: "server longer note"
                    )
                )
            }
            if request.httpMethod == "PUT", url.path.contains("execution-state") {
                putCount += 1
                return okResponse(url: url, data: request.httpBody ?? Data())
            }
            return errorResponse(url: url)
        }

        await viewModel.loadExecutionState(for: assignment)

        XCTAssertEqual(putCount, 0, "no PUT when merge equals server")
        let state = try XCTUnwrap(viewModel.executionStates[assignment.eventStaffId])
        XCTAssertEqual(state.quickNote, "server longer note")
        XCTAssertTrue(state.checklist.materials)
        XCTAssertNil(
            UserDefaults.standard.data(forKey: TeamMemberPortalViewModel.legacyDefaultsKey(eventId: eventId))
        )
    }

    // MARK: - Successful empty server is cached (distinct from failure)

    @MainActor
    func testLoadExecutionState_EmptyServerSuccessIsCached_AndDoesNotReGet() async throws {
        let assignment = try makeAssignment(eventStaffId: "es_empty", eventId: "ev_empty")
        var getCount = 0

        MockURLProtocol.requestHandler = { [self] request in
            let url = request.url!
            if request.httpMethod == "GET", url.path.contains("execution-state") {
                getCount += 1
                return okResponse(url: url, data: executionStateJSON())
            }
            return errorResponse(url: url)
        }

        await viewModel.loadExecutionState(for: assignment)
        await viewModel.loadExecutionState(for: assignment)

        XCTAssertEqual(getCount, 1, "authoritative empty success may short-circuit subsequent loads")
        let state = try XCTUnwrap(viewModel.executionStates[assignment.eventStaffId])
        XCTAssertTrue(state.isDefault)
        XCTAssertEqual(viewModel.executionLoadStates[assignment.eventStaffId], .ready)
        XCTAssertNil(viewModel.executionErrorMessages[assignment.eventStaffId])
    }

    // MARK: - Cancellation mid-GET is not a hard failure

    @MainActor
    func testLoadExecutionState_CancellationDoesNotSetFailedOrError() async throws {
        let assignment = try makeAssignment(eventStaffId: "es_cancel", eventId: "ev_cancel")
        let gate = Gate()

        MockURLProtocol.requestHandler = { [self] request in
            let url = request.url!
            if request.httpMethod == "GET", url.path.contains("execution-state") {
                gate.waitSync()
                // Simulate task cancellation surface (sheet dismiss cancels .task).
                throw CancellationError()
            }
            return errorResponse(url: url)
        }

        let loadTask = Task { @MainActor in
            await viewModel.loadExecutionState(for: assignment)
        }

        try await Task.sleep(nanoseconds: 50_000_000)
        XCTAssertEqual(viewModel.executionLoadStates[assignment.eventStaffId], .loading)

        loadTask.cancel()
        gate.open()
        await loadTask.value

        XCTAssertEqual(
            viewModel.executionLoadStates[assignment.eventStaffId],
            .idle,
            "Cancellation must reset to idle so reopen can re-GET"
        )
        XCTAssertNil(viewModel.executionStates[assignment.eventStaffId])
        XCTAssertNil(
            viewModel.executionErrorMessages[assignment.eventStaffId],
            "Cancellation must not surface an execution error banner"
        )
        XCTAssertNil(viewModel.errorMessage)
        XCTAssertNotEqual(viewModel.executionLoadStates[assignment.eventStaffId], .failed)
    }

    // MARK: - Migrate fail + concurrent persist must not PUT defaultState

    @MainActor
    func testMigrateFail_ConcurrentPersist_DoesNotPutDefaultState() async throws {
        let eventId = "ev_migrate_race"
        let assignment = try makeAssignment(eventStaffId: "es_migrate_race", eventId: eventId)
        try seedLegacy(eventId: eventId, arrival: true, quickNote: "legacy")
        defer { clearLegacy(eventId: eventId) }

        let putGate = Gate()
        var putBodies: [Data] = []
        var putCount = 0

        MockURLProtocol.requestHandler = { [self] request in
            let url = request.url!
            if request.httpMethod == "GET", url.path.contains("execution-state") {
                return okResponse(url: url, data: executionStateJSON()) // server default
            }
            if request.httpMethod == "PUT", url.path.contains("execution-state") {
                putCount += 1
                putBodies.append(request.httpBody ?? Data())
                putGate.waitSync()
                return errorResponse(url: url, status: 422)
            }
            return errorResponse(url: url)
        }

        let loadTask = Task { @MainActor in
            await viewModel.loadExecutionState(for: assignment)
        }

        // Yield so migrate PUT is in flight (still .loading, not .ready).
        try await Task.sleep(nanoseconds: 50_000_000)
        XCTAssertEqual(viewModel.executionLoadStates[assignment.eventStaffId], .loading)

        // Concurrent user edit while migrate is mid-flight — must be gated.
        var concurrent = AssignmentExecutionState.defaultState
        concurrent.checklist.materials = true
        await viewModel.saveExecutionState(for: assignment, state: concurrent, debounce: false)

        putGate.open()
        await loadTask.value

        XCTAssertEqual(putCount, 1, "only the migrate PUT should fire")
        // Decode migrate body if available — must not be empty defaults from concurrent edit.
        if let body = putBodies.first, !body.isEmpty,
           let decoded = try? JSONDecoder().decode(AssignmentExecutionState.self, from: body) {
            XCTAssertTrue(decoded.checklist.arrival, "migrate PUT must send legacy, not defaults")
            XCTAssertEqual(decoded.quickNote, "legacy")
            XCTAssertFalse(decoded.checklist.materials)
        }

        XCTAssertEqual(viewModel.executionLoadStates[assignment.eventStaffId], .failed)
        XCTAssertNil(viewModel.executionStates[assignment.eventStaffId])
        XCTAssertNotNil(
            UserDefaults.standard.data(
                forKey: TeamMemberPortalViewModel.legacyDefaultsKey(eventId: eventId)
            )
        )
    }

    // MARK: - Failed drain with re-armed pending still attempts newer state

    @MainActor
    func testFailedDrain_ReArmedPending_AttemptsNewerState() async throws {
        let assignment = try makeAssignment(eventStaffId: "es_drain", eventId: "ev_drain")
        let firstPutGate = Gate()
        var putCount = 0

        MockURLProtocol.requestHandler = { [self] request in
            let url = request.url!
            if request.httpMethod == "GET", url.path.contains("execution-state") {
                return okResponse(url: url, data: executionStateJSON(arrival: true, quickNote: "base"))
            }
            if request.httpMethod == "PUT", url.path.contains("execution-state") {
                putCount += 1
                if putCount == 1 {
                    firstPutGate.waitSync()
                    return errorResponse(url: url, status: 422)
                }
                // Second attempt (re-armed newer state) succeeds.
                return okResponse(
                    url: url,
                    data: executionStateJSON(arrival: true, materials: true, quickNote: "newer")
                )
            }
            return errorResponse(url: url)
        }

        await viewModel.loadExecutionState(for: assignment)
        let id = assignment.eventStaffId

        let first = AssignmentExecutionState(
            checklist: ExecutionChecklist(arrival: true, materials: true, closing: false),
            quickNote: "first"
        )
        let firstPut = Task { @MainActor in
            await viewModel.saveExecutionState(for: assignment, state: first, debounce: false)
        }

        try await Task.sleep(nanoseconds: 50_000_000)

        // Re-arm pending with a newer snapshot while first PUT is failing.
        let newer = AssignmentExecutionState(
            checklist: ExecutionChecklist(arrival: true, materials: true, closing: false),
            quickNote: "newer"
        )
        viewModel.applyLocalExecutionState(newer, for: assignment)
        let secondPut = Task { @MainActor in
            await viewModel.persistExecutionState(for: assignment, debounce: false)
        }

        firstPutGate.open()
        await firstPut.value
        await secondPut.value

        // Drain must attempt the re-armed newer state after the first hard failure.
        XCTAssertGreaterThanOrEqual(putCount, 2, "re-armed pending must trigger another PUT")
        XCTAssertEqual(viewModel.executionStates[id]?.quickNote, "newer")
        XCTAssertEqual(
            viewModel.lastSyncedStates[id]?.quickNote,
            "newer",
            "Successful retry of newer state must advance lastSynced"
        )
        XCTAssertNil(viewModel.executionErrorMessages[id])
    }

    // MARK: - Offline migrate keeps legacy until server ack

    @MainActor
    func testLoadExecutionState_KeepsLegacy_OnOfflineQueuedMigrate() async throws {
        let eventId = "ev_legacy_offline"
        let assignment = try makeAssignment(eventStaffId: "es_legacy_offline", eventId: eventId)
        try seedLegacy(eventId: eventId, arrival: true, materials: true, quickNote: "offline migrate")
        defer { clearLegacy(eventId: eventId) }

        MockURLProtocol.requestHandler = { [self] request in
            let url = request.url!
            if request.httpMethod == "GET", url.path.contains("execution-state") {
                return okResponse(url: url, data: executionStateJSON()) // server default
            }
            if request.httpMethod == "PUT", url.path.contains("execution-state") {
                throw URLError(.notConnectedToInternet)
            }
            return errorResponse(url: url)
        }

        await viewModel.loadExecutionState(for: assignment)

        let key = TeamMemberPortalViewModel.legacyDefaultsKey(eventId: eventId)
        XCTAssertNotNil(
            UserDefaults.standard.data(forKey: key),
            "Offline-queued migrate must NOT delete legacy UserDefaults"
        )
        XCTAssertEqual(viewModel.executionLoadStates[assignment.eventStaffId], .ready)
        let state = try XCTUnwrap(viewModel.executionStates[assignment.eventStaffId])
        XCTAssertTrue(state.checklist.arrival)
        XCTAssertEqual(state.quickNote, "offline migrate")
        XCTAssertNil(viewModel.executionErrorMessages[assignment.eventStaffId])
    }

    // MARK: - Offline success clears prior execution error

    @MainActor
    func testOfflineQueuedPut_ClearsPriorExecutionError() async throws {
        let assignment = try makeAssignment(eventStaffId: "es_offline_clear", eventId: "ev_offline_clear")
        var putCount = 0

        MockURLProtocol.requestHandler = { [self] request in
            let url = request.url!
            if request.httpMethod == "GET", url.path.contains("execution-state") {
                return okResponse(url: url, data: executionStateJSON(arrival: true))
            }
            if request.httpMethod == "PUT", url.path.contains("execution-state") {
                putCount += 1
                if putCount == 1 {
                    return errorResponse(url: url, status: 422)
                }
                throw URLError(.notConnectedToInternet)
            }
            return errorResponse(url: url)
        }

        await viewModel.loadExecutionState(for: assignment)

        let failing = AssignmentExecutionState(
            checklist: ExecutionChecklist(arrival: true, materials: true, closing: false),
            quickNote: ""
        )
        await viewModel.saveExecutionState(for: assignment, state: failing, debounce: false)
        XCTAssertNotNil(
            viewModel.executionErrorMessages[assignment.eventStaffId],
            "hard PUT failure must set execution error"
        )

        let offline = AssignmentExecutionState(
            checklist: ExecutionChecklist(arrival: true, materials: true, closing: true),
            quickNote: "queued"
        )
        await viewModel.saveExecutionState(for: assignment, state: offline, debounce: false)

        XCTAssertNil(
            viewModel.executionErrorMessages[assignment.eventStaffId],
            "Offline-queue acceptance must clear prior execution error like HTTP success"
        )
        XCTAssertEqual(viewModel.executionStates[assignment.eventStaffId], offline)
        XCTAssertEqual(viewModel.lastSyncedStates[assignment.eventStaffId], offline)
    }

    // MARK: - Cross-assignment error isolation

    @MainActor
    func testExecutionError_IsScopedPerAssignment() async throws {
        let assignmentA = try makeAssignment(eventStaffId: "es_err_a", eventId: "ev_err_a")
        let assignmentB = try makeAssignment(eventStaffId: "es_err_b", eventId: "ev_err_b")

        MockURLProtocol.requestHandler = { [self] request in
            let url = request.url!
            if request.httpMethod == "GET", url.path.contains("execution-state") {
                return okResponse(url: url, data: executionStateJSON(arrival: true))
            }
            if request.httpMethod == "PUT", url.path.contains("execution-state") {
                // Fail only assignment A's PUT.
                if url.path.contains("es_err_a") {
                    return errorResponse(url: url, status: 422)
                }
                return okResponse(url: url, data: request.httpBody ?? executionStateJSON())
            }
            return errorResponse(url: url)
        }

        await viewModel.loadExecutionState(for: assignmentA)
        await viewModel.loadExecutionState(for: assignmentB)

        var failA = AssignmentExecutionState(
            checklist: ExecutionChecklist(arrival: true, materials: true, closing: false),
            quickNote: ""
        )
        await viewModel.saveExecutionState(for: assignmentA, state: failA, debounce: false)

        XCTAssertNotNil(viewModel.executionErrorMessages[assignmentA.eventStaffId])
        XCTAssertNil(
            viewModel.executionErrorMessages[assignmentB.eventStaffId],
            "Error for A must not leak into B's sheet"
        )

        // B can still save cleanly while A's error remains keyed to A.
        var okB = AssignmentExecutionState(
            checklist: ExecutionChecklist(arrival: true, materials: true, closing: false),
            quickNote: "b ok"
        )
        await viewModel.saveExecutionState(for: assignmentB, state: okB, debounce: false)
        XCTAssertNil(viewModel.executionErrorMessages[assignmentB.eventStaffId])
        XCTAssertNotNil(viewModel.executionErrorMessages[assignmentA.eventStaffId])
        XCTAssertEqual(viewModel.executionStates[assignmentB.eventStaffId]?.quickNote, "b ok")
    }

    // MARK: - GET fail + non-default legacy → offline ready

    @MainActor
    func testLoadExecutionState_GETFail_SeedsLegacyOfflineReady() async throws {
        let eventId = "ev_cold_offline"
        let assignment = try makeAssignment(eventStaffId: "es_cold_offline", eventId: eventId)
        try seedLegacy(eventId: eventId, arrival: true, materials: true, quickNote: "offline progress")
        defer { clearLegacy(eventId: eventId) }

        var putCount = 0
        MockURLProtocol.requestHandler = { [self] request in
            let url = request.url!
            if request.httpMethod == "GET", url.path.contains("execution-state") {
                // Prefer 4xx so APIClient does not retry transient network/5xx.
                return errorResponse(url: url, status: 422)
            }
            if request.httpMethod == "PUT", url.path.contains("execution-state") {
                putCount += 1
                return errorResponse(url: url, status: 422)
            }
            return errorResponse(url: url)
        }

        await viewModel.loadExecutionState(for: assignment)

        XCTAssertEqual(viewModel.executionLoadStates[assignment.eventStaffId], .ready)
        let state = try XCTUnwrap(viewModel.executionStates[assignment.eventStaffId])
        XCTAssertTrue(state.checklist.arrival)
        XCTAssertTrue(state.checklist.materials)
        XCTAssertEqual(state.quickNote, "offline progress")
        XCTAssertEqual(
            viewModel.lastSyncedStates[assignment.eventStaffId],
            state,
            "Seeded legacy is the rollback baseline until a later PUT"
        )
        XCTAssertNil(
            viewModel.executionErrorMessages[assignment.eventStaffId],
            "Legacy seed must not surface as hard load error"
        )
        XCTAssertEqual(putCount, 0, "GET-fail seed must not auto-PUT (avoids clobber on hard fail)")
        // Legacy kept until server-acked PUT.
        XCTAssertNotNil(
            UserDefaults.standard.data(forKey: TeamMemberPortalViewModel.legacyDefaultsKey(eventId: eventId))
        )
    }

    // MARK: - Local edit after offline migrate rewrites legacy

    @MainActor
    func testApplyLocal_AfterOfflineMigrate_RewritesLegacyBlob() async throws {
        let eventId = "ev_legacy_rewrite"
        let assignment = try makeAssignment(eventStaffId: "es_legacy_rewrite", eventId: eventId)
        try seedLegacy(eventId: eventId, arrival: true, materials: false, quickNote: "original")
        defer { clearLegacy(eventId: eventId) }

        MockURLProtocol.requestHandler = { [self] request in
            let url = request.url!
            if request.httpMethod == "GET", url.path.contains("execution-state") {
                return okResponse(url: url, data: executionStateJSON()) // server default
            }
            if request.httpMethod == "PUT", url.path.contains("execution-state") {
                throw URLError(.notConnectedToInternet)
            }
            return errorResponse(url: url)
        }

        await viewModel.loadExecutionState(for: assignment)
        XCTAssertEqual(viewModel.executionLoadStates[assignment.eventStaffId], .ready)

        var edited = try XCTUnwrap(viewModel.executionStates[assignment.eventStaffId])
        edited.checklist.materials = true
        edited.quickNote = "edited offline"
        viewModel.applyLocalExecutionState(edited, for: assignment)

        let key = TeamMemberPortalViewModel.legacyDefaultsKey(eventId: eventId)
        let data = try XCTUnwrap(UserDefaults.standard.data(forKey: key))
        // Decode legacy shape and assert rewrite matches cache (not stale original).
        struct LegacyBlob: Codable {
            var arrivalReady: Bool
            var materialsReady: Bool
            var closingDone: Bool
            var quickNote: String
        }
        let blob = try JSONDecoder().decode(LegacyBlob.self, from: data)
        XCTAssertTrue(blob.arrivalReady)
        XCTAssertTrue(blob.materialsReady, "legacy rewrite must include offline edit")
        XCTAssertEqual(blob.quickNote, "edited offline")
    }

    // MARK: - Server-acked PUT clears leftover legacy after offline migrate

    @MainActor
    func testServerAckedPut_ClearsLegacy_AfterOfflineMigrate() async throws {
        let eventId = "ev_legacy_ack_clear"
        let assignment = try makeAssignment(eventStaffId: "es_legacy_ack_clear", eventId: eventId)
        try seedLegacy(eventId: eventId, arrival: true, quickNote: "pending")
        defer { clearLegacy(eventId: eventId) }

        var putCount = 0
        MockURLProtocol.requestHandler = { [self] request in
            let url = request.url!
            if request.httpMethod == "GET", url.path.contains("execution-state") {
                return okResponse(url: url, data: executionStateJSON())
            }
            if request.httpMethod == "PUT", url.path.contains("execution-state") {
                putCount += 1
                if putCount == 1 {
                    // First migrate PUT is offline-queued.
                    throw URLError(.notConnectedToInternet)
                }
                // Later edit succeeds on the wire.
                return okResponse(url: url, data: request.httpBody ?? executionStateJSON(arrival: true))
            }
            return errorResponse(url: url)
        }

        await viewModel.loadExecutionState(for: assignment)
        let key = TeamMemberPortalViewModel.legacyDefaultsKey(eventId: eventId)
        XCTAssertNotNil(UserDefaults.standard.data(forKey: key), "legacy survives offline migrate")

        var next = try XCTUnwrap(viewModel.executionStates[assignment.eventStaffId])
        next.checklist.materials = true
        await viewModel.saveExecutionState(for: assignment, state: next, debounce: false)

        XCTAssertNil(
            UserDefaults.standard.data(forKey: key),
            "Any server-acked PUT must drop leftover legacy"
        )
        XCTAssertTrue(viewModel.executionStates[assignment.eventStaffId]?.checklist.materials == true)
    }

    // MARK: - Offline-queue error detector

    func testIsOfflineQueuedError_PrefersTypedQueuedOffline() {
        XCTAssertTrue(TeamMemberPortalViewModel.isOfflineQueuedError(APIError.queuedOffline))
        // Legacy substring fallback for pre-typed networkError copy.
        let legacyQueued = APIError.networkError(
            "Sin conexión: guardamos tu cambio y se enviará automáticamente al reconectarte."
        )
        let plain = APIError.networkError("Sin conexión a internet.")
        XCTAssertTrue(TeamMemberPortalViewModel.isOfflineQueuedError(legacyQueued))
        XCTAssertFalse(TeamMemberPortalViewModel.isOfflineQueuedError(plain))
        XCTAssertFalse(TeamMemberPortalViewModel.isOfflineQueuedError(APIError.decodingError))
    }

    func testIsCancellationError_MatchesCancellationSurfaces() {
        XCTAssertTrue(TeamMemberPortalViewModel.isCancellationError(CancellationError()))
        XCTAssertTrue(TeamMemberPortalViewModel.isCancellationError(URLError(.cancelled)))
        XCTAssertFalse(TeamMemberPortalViewModel.isCancellationError(URLError(.notConnectedToInternet)))
        XCTAssertFalse(TeamMemberPortalViewModel.isCancellationError(APIError.decodingError))
    }

    func testMergeExecutionStates_ORsChecklistAndPrefersRicherNote() {
        let server = AssignmentExecutionState(
            checklist: ExecutionChecklist(arrival: false, materials: true, closing: false),
            quickNote: "short"
        )
        let legacy = AssignmentExecutionState(
            checklist: ExecutionChecklist(arrival: true, materials: false, closing: true),
            quickNote: "a much longer legacy note"
        )
        let merged = TeamMemberPortalViewModel.mergeExecutionStates(server: server, legacy: legacy)
        XCTAssertTrue(merged.checklist.arrival)
        XCTAssertTrue(merged.checklist.materials)
        XCTAssertTrue(merged.checklist.closing)
        XCTAssertEqual(merged.quickNote, "a much longer legacy note")
    }

    // MARK: - Merge PUT 4xx keeps merged local truth + legacy (no silent drop)

    @MainActor
    func testLoadExecutionState_MergePutFail_KeepsMergedCacheAndLegacy() async throws {
        let eventId = "ev_merge_put_fail"
        let assignment = try makeAssignment(eventStaffId: "es_merge_put_fail", eventId: eventId)
        // Legacy has arrival + longer note that server lacks.
        try seedLegacy(
            eventId: eventId,
            arrival: true,
            materials: false,
            closing: false,
            quickNote: "legacy field note that is longer"
        )
        defer { clearLegacy(eventId: eventId) }

        var putCount = 0
        MockURLProtocol.requestHandler = { [self] request in
            let url = request.url!
            if request.httpMethod == "GET", url.path.contains("execution-state") {
                return okResponse(
                    url: url,
                    data: executionStateJSON(
                        arrival: false,
                        materials: true,
                        closing: true,
                        quickNote: "server"
                    )
                )
            }
            if request.httpMethod == "PUT", url.path.contains("execution-state") {
                putCount += 1
                return errorResponse(url: url, status: 422)
            }
            return errorResponse(url: url)
        }

        await viewModel.loadExecutionState(for: assignment)

        XCTAssertEqual(putCount, 1)
        let id = assignment.eventStaffId
        let state = try XCTUnwrap(viewModel.executionStates[id])
        XCTAssertTrue(state.checklist.arrival, "merged cache must keep legacy-only arrival")
        XCTAssertTrue(state.checklist.materials, "merged cache must keep server materials")
        XCTAssertTrue(state.checklist.closing, "merged cache must keep server closing")
        XCTAssertEqual(state.quickNote, "legacy field note that is longer")
        XCTAssertEqual(
            viewModel.lastSyncedStates[id]?.quickNote,
            "server",
            "lastSynced stays server so rollback baseline is honest"
        )
        XCTAssertFalse(viewModel.lastSyncedStates[id]?.checklist.arrival == true)
        XCTAssertEqual(viewModel.executionLoadStates[id], .ready)
        XCTAssertNotNil(viewModel.executionErrorMessages[id], "save error banner on merge PUT fail")
        XCTAssertNotNil(
            UserDefaults.standard.data(forKey: TeamMemberPortalViewModel.legacyDefaultsKey(eventId: eventId)),
            "Legacy must NOT be deleted on failed merge path"
        )

        // Retry PUT must still send merged (not server-only), so legacy fields are not dropped.
        var retryPutNote: String?
        MockURLProtocol.requestHandler = { [self] request in
            let url = request.url!
            if request.httpMethod == "PUT", url.path.contains("execution-state") {
                if let body = request.httpBody,
                   let decoded = try? JSONDecoder().decode(AssignmentExecutionState.self, from: body) {
                    retryPutNote = decoded.quickNote
                    XCTAssertTrue(decoded.checklist.arrival)
                }
                return okResponse(
                    url: url,
                    data: executionStateJSON(
                        arrival: true,
                        materials: true,
                        closing: true,
                        quickNote: "legacy field note that is longer"
                    )
                )
            }
            return errorResponse(url: url)
        }
        await viewModel.persistExecutionState(for: assignment, debounce: false)
        // Body may arrive via stream only; assert via lastSynced after success.
        XCTAssertEqual(
            viewModel.lastSyncedStates[id]?.quickNote,
            "legacy field note that is longer"
        )
        XCTAssertTrue(viewModel.lastSyncedStates[id]?.checklist.arrival == true)
        XCTAssertNil(
            UserDefaults.standard.data(forKey: TeamMemberPortalViewModel.legacyDefaultsKey(eventId: eventId)),
            "Server-acked retry may drop legacy"
        )
        _ = retryPutNote // silence unused when body stream is empty
    }

    // MARK: - Cancel mid-migrate is idle, not failed

    @MainActor
    func testLoadExecutionState_CancelDuringMigratePut_ResetsIdleWithoutBanner() async throws {
        let eventId = "ev_cancel_migrate"
        let assignment = try makeAssignment(eventStaffId: "es_cancel_migrate", eventId: eventId)
        try seedLegacy(eventId: eventId, arrival: true, quickNote: "keep on cancel")
        defer { clearLegacy(eventId: eventId) }

        let putGate = Gate()
        MockURLProtocol.requestHandler = { [self] request in
            let url = request.url!
            if request.httpMethod == "GET", url.path.contains("execution-state") {
                return okResponse(url: url, data: executionStateJSON()) // server default → migrate
            }
            if request.httpMethod == "PUT", url.path.contains("execution-state") {
                putGate.waitSync()
                throw CancellationError()
            }
            return errorResponse(url: url)
        }

        let loadTask = Task { @MainActor in
            await viewModel.loadExecutionState(for: assignment)
        }

        try await Task.sleep(nanoseconds: 50_000_000)
        XCTAssertEqual(viewModel.executionLoadStates[assignment.eventStaffId], .loading)

        loadTask.cancel()
        putGate.open()
        await loadTask.value

        XCTAssertEqual(
            viewModel.executionLoadStates[assignment.eventStaffId],
            .idle,
            "Cancel mid-migrate must reset to idle (not .failed)"
        )
        XCTAssertNil(viewModel.executionStates[assignment.eventStaffId])
        XCTAssertNil(
            viewModel.executionErrorMessages[assignment.eventStaffId],
            "Cancel must not surface load/save error banner"
        )
        XCTAssertNotNil(
            UserDefaults.standard.data(forKey: TeamMemberPortalViewModel.legacyDefaultsKey(eventId: eventId)),
            "Legacy retained so reopen can re-migrate"
        )
        XCTAssertNil(viewModel.errorMessage)
    }

    // MARK: - Concurrent load joins in-flight Task (no sticky loading)

    @MainActor
    func testLoadExecutionState_ConcurrentCallJoinsInFlightLoad() async throws {
        let assignment = try makeAssignment(eventStaffId: "es_join_load", eventId: "ev_join_load")
        let gate = Gate()
        var getCount = 0

        MockURLProtocol.requestHandler = { [self] request in
            let url = request.url!
            if request.httpMethod == "GET", url.path.contains("execution-state") {
                getCount += 1
                gate.waitSync()
                return okResponse(url: url, data: executionStateJSON(arrival: true, quickNote: "joined"))
            }
            return errorResponse(url: url)
        }

        let first = Task { @MainActor in
            await viewModel.loadExecutionState(for: assignment)
        }
        try await Task.sleep(nanoseconds: 50_000_000)
        XCTAssertEqual(viewModel.executionLoadStates[assignment.eventStaffId], .loading)

        let second = Task { @MainActor in
            await viewModel.loadExecutionState(for: assignment)
        }

        gate.open()
        await first.value
        await second.value

        XCTAssertEqual(getCount, 1, "concurrent callers must share a single GET")
        XCTAssertEqual(viewModel.executionLoadStates[assignment.eventStaffId], .ready)
        XCTAssertEqual(viewModel.executionStates[assignment.eventStaffId]?.quickNote, "joined")
        XCTAssertEqual(viewModel.executionServerSeeded[assignment.eventStaffId], true)
    }

    // MARK: - Hard PUT rollback rewrites legacy (#875 R6)

    @MainActor
    func testSaveExecutionState_HardPutFail_RewritesLegacyToRollback() async throws {
        let eventId = "ev_put_fail_legacy"
        let assignment = try makeAssignment(eventStaffId: "es_put_fail_legacy", eventId: eventId)
        try seedLegacy(eventId: eventId, arrival: true, materials: false, quickNote: "baseline")
        defer { clearLegacy(eventId: eventId) }

        var putCount = 0
        MockURLProtocol.requestHandler = { [self] request in
            let url = request.url!
            if request.httpMethod == "GET", url.path.contains("execution-state") {
                // Server default → migrate offline-queues and keeps legacy.
                return okResponse(url: url, data: executionStateJSON())
            }
            if request.httpMethod == "PUT", url.path.contains("execution-state") {
                putCount += 1
                if putCount == 1 {
                    // Offline migrate path.
                    throw URLError(.notConnectedToInternet)
                }
                // Live edit fails hard — memory + legacy must both roll back.
                return errorResponse(url: url, status: 422)
            }
            return errorResponse(url: url)
        }

        await viewModel.loadExecutionState(for: assignment)
        XCTAssertEqual(viewModel.executionLoadStates[assignment.eventStaffId], .ready)

        let failed = AssignmentExecutionState(
            checklist: ExecutionChecklist(arrival: true, materials: true, closing: true),
            quickNote: "should roll back"
        )
        await viewModel.saveExecutionState(for: assignment, state: failed, debounce: false)

        let after = try XCTUnwrap(viewModel.executionStates[assignment.eventStaffId])
        XCTAssertFalse(after.checklist.materials, "memory rolls back materials")
        XCTAssertFalse(after.checklist.closing)
        XCTAssertEqual(after.quickNote, "baseline")

        let key = TeamMemberPortalViewModel.legacyDefaultsKey(eventId: eventId)
        let data = try XCTUnwrap(UserDefaults.standard.data(forKey: key))
        struct Blob: Decodable {
            var arrivalReady: Bool
            var materialsReady: Bool
            var closingDone: Bool
            var quickNote: String
        }
        let blob = try JSONDecoder().decode(Blob.self, from: data)
        XCTAssertEqual(blob.quickNote, "baseline", "legacy must match rolled-back memory")
        XCTAssertFalse(blob.materialsReady)
        XCTAssertFalse(blob.closingDone)
    }

    // MARK: - Note merge equal-length distinct prefers legacy (#875 R6)

    func testMergeExecutionStates_EqualLengthDifferentNotes_PrefersLegacy() {
        let server = AssignmentExecutionState(
            checklist: ExecutionChecklist(arrival: true, materials: false, closing: false),
            quickNote: "server!!"
        )
        let legacy = AssignmentExecutionState(
            checklist: ExecutionChecklist(arrival: false, materials: true, closing: false),
            quickNote: "legacy!!"
        )
        XCTAssertEqual(server.quickNote.count, legacy.quickNote.count)
        XCTAssertNotEqual(server.quickNote, legacy.quickNote)

        let merged = TeamMemberPortalViewModel.mergeExecutionStates(server: server, legacy: legacy)
        XCTAssertEqual(merged.quickNote, "legacy!!", "equal-length distinct → prefer legacy")
        XCTAssertTrue(merged.checklist.arrival)
        XCTAssertTrue(merged.checklist.materials)
        // Merged differs from server → caller must not drop legacy without PUT ack.
        XCTAssertNotEqual(merged, server)
    }

    func testMergeExecutionStates_ServerLongerWins_EmptyTakesNonEmpty() {
        let serverLong = AssignmentExecutionState(
            checklist: .init(arrival: false, materials: false, closing: false),
            quickNote: "server is longer here"
        )
        let legacyShort = AssignmentExecutionState(
            checklist: .init(arrival: false, materials: false, closing: false),
            quickNote: "short"
        )
        XCTAssertEqual(
            TeamMemberPortalViewModel.mergeExecutionStates(server: serverLong, legacy: legacyShort).quickNote,
            "server is longer here"
        )

        let serverEmpty = AssignmentExecutionState(
            checklist: .init(arrival: false, materials: false, closing: false),
            quickNote: ""
        )
        let legacyNote = AssignmentExecutionState(
            checklist: .init(arrival: false, materials: false, closing: false),
            quickNote: "only legacy"
        )
        XCTAssertEqual(
            TeamMemberPortalViewModel.mergeExecutionStates(server: serverEmpty, legacy: legacyNote).quickNote,
            "only legacy"
        )
    }

    // MARK: - Offline seed re-GETs on next open (#875 R6)

    @MainActor
    func testLoadExecutionState_OfflineSeed_RegetsOnNextOpen() async throws {
        let eventId = "ev_offline_reget"
        let assignment = try makeAssignment(eventStaffId: "es_offline_reget", eventId: eventId)
        try seedLegacy(eventId: eventId, arrival: true, materials: true, quickNote: "offline progress")
        defer { clearLegacy(eventId: eventId) }

        var getCount = 0
        MockURLProtocol.requestHandler = { [self] request in
            let url = request.url!
            if request.httpMethod == "GET", url.path.contains("execution-state") {
                getCount += 1
                if getCount == 1 {
                    return errorResponse(url: url, status: 422)
                }
                // Second open: server now has a value (covers legacy → drop blob).
                return okResponse(
                    url: url,
                    data: executionStateJSON(
                        arrival: true,
                        materials: true,
                        quickNote: "offline progress"
                    )
                )
            }
            if request.httpMethod == "PUT", url.path.contains("execution-state") {
                return okResponse(url: url, data: request.httpBody ?? Data())
            }
            return errorResponse(url: url)
        }

        await viewModel.loadExecutionState(for: assignment)
        XCTAssertEqual(getCount, 1)
        XCTAssertEqual(viewModel.executionLoadStates[assignment.eventStaffId], .ready)
        XCTAssertEqual(
            viewModel.executionServerSeeded[assignment.eventStaffId],
            false,
            "GET-fail seed must not mark server-seeded"
        )
        XCTAssertEqual(
            viewModel.executionStates[assignment.eventStaffId]?.quickNote,
            "offline progress"
        )

        // Second open must not short-circuit — soft-revalidate re-GETs.
        await viewModel.loadExecutionState(for: assignment)
        XCTAssertEqual(getCount, 2, "next open must re-GET when not server-seeded")
        XCTAssertEqual(viewModel.executionServerSeeded[assignment.eventStaffId], true)
        XCTAssertEqual(viewModel.executionLoadStates[assignment.eventStaffId], .ready)
        XCTAssertEqual(
            viewModel.executionStates[assignment.eventStaffId]?.quickNote,
            "offline progress"
        )

        // Third open short-circuits once server-seeded.
        await viewModel.loadExecutionState(for: assignment)
        XCTAssertEqual(getCount, 2, "server-seeded ready must short-circuit further GETs")
    }

    // MARK: - Offline mutation drop notification surfaces dirty state

    @MainActor
    func testOfflineMutationDropped_SurfacesExecutionErrorAndClearsServerSeeded() async throws {
        let assignment = try makeAssignment(eventStaffId: "es_drop_notify", eventId: "ev_drop_notify")

        MockURLProtocol.requestHandler = { [self] request in
            let url = request.url!
            if request.httpMethod == "GET", url.path.contains("execution-state") {
                return okResponse(url: url, data: executionStateJSON(arrival: true, quickNote: "ok"))
            }
            return errorResponse(url: url)
        }

        await viewModel.loadExecutionState(for: assignment)
        XCTAssertEqual(viewModel.executionServerSeeded[assignment.eventStaffId], true)
        let id = assignment.eventStaffId
        // Simulate offline-queue advancing lastSynced to a body that was never
        // server-acked (the dishonest baseline the drop must clear).
        let droppedBody = AssignmentExecutionState(
            checklist: ExecutionChecklist(arrival: true, materials: true, closing: false),
            quickNote: "dropped body"
        )
        viewModel.lastSyncedStates[id] = droppedBody
        viewModel.executionStates[id] = droppedBody

        NotificationCenter.default.post(
            name: APIClient.offlineMutationDroppedNotification,
            object: nil,
            userInfo: [
                APIClient.offlineMutationDroppedMethodKey: "PUT",
                APIClient.offlineMutationDroppedEndpointKey:
                    "/staff/assignments/\(assignment.eventStaffId)/execution-state",
                APIClient.offlineMutationDroppedStatusCodeKey: 422
            ]
        )
        // Observer dispatches via Task { @MainActor } — yield once.
        await Task.yield()
        try await Task.sleep(nanoseconds: 20_000_000)

        XCTAssertEqual(viewModel.executionServerSeeded[id], false)
        XCTAssertNotNil(viewModel.executionErrorMessages[id])
        XCTAssertNil(
            viewModel.lastSyncedStates[id],
            "offline drop must clear lastSynced so it is not equal to the dropped body"
        )
        XCTAssertEqual(
            viewModel.executionStates[id],
            droppedBody,
            "offline drop must keep optimistic cache"
        )
    }

    // MARK: - Offline drop + hard fail must not restore dropped body

    @MainActor
    func testOfflineMutationDropped_HardFailAfterDrop_DoesNotRestoreDroppedBody() async throws {
        let assignment = try makeAssignment(
            eventStaffId: "es_drop_hardfail",
            eventId: "ev_drop_hardfail"
        )
        let id = assignment.eventStaffId

        MockURLProtocol.requestHandler = { [self] request in
            let url = request.url!
            if request.httpMethod == "GET", url.path.contains("execution-state") {
                return okResponse(
                    url: url,
                    data: executionStateJSON(arrival: true, quickNote: "server ack")
                )
            }
            if request.httpMethod == "PUT", url.path.contains("execution-state") {
                return errorResponse(url: url, status: 422)
            }
            return errorResponse(url: url)
        }

        await viewModel.loadExecutionState(for: assignment)
        XCTAssertEqual(viewModel.lastSyncedStates[id]?.quickNote, "server ack")

        // Offline-queued body advanced lastSynced (never server-acked).
        let droppedBody = AssignmentExecutionState(
            checklist: ExecutionChecklist(arrival: true, materials: true, closing: true),
            quickNote: "dropped offline body"
        )
        viewModel.executionStates[id] = droppedBody
        viewModel.lastSyncedStates[id] = droppedBody

        NotificationCenter.default.post(
            name: APIClient.offlineMutationDroppedNotification,
            object: nil,
            userInfo: [
                APIClient.offlineMutationDroppedMethodKey: "PUT",
                APIClient.offlineMutationDroppedEndpointKey:
                    "/staff/assignments/\(id)/execution-state",
                APIClient.offlineMutationDroppedStatusCodeKey: 422
            ]
        )
        await Task.yield()
        try await Task.sleep(nanoseconds: 20_000_000)

        XCTAssertNil(viewModel.lastSyncedStates[id])

        // New edit after drop — hard fail must keep cache, not restore dropped body.
        let retry = AssignmentExecutionState(
            checklist: ExecutionChecklist(arrival: true, materials: false, closing: false),
            quickNote: "retry after drop"
        )
        await viewModel.saveExecutionState(for: assignment, state: retry, debounce: false)

        XCTAssertEqual(
            viewModel.executionStates[id]?.quickNote,
            "retry after drop",
            "hard fail with nil lastSynced must keep live cache, not restore dropped body"
        )
        XCTAssertNotEqual(
            viewModel.executionStates[id],
            droppedBody,
            "dropped body must not be restored on hard fail after drop"
        )
        XCTAssertNil(viewModel.lastSyncedStates[id])
        XCTAssertNotNil(viewModel.executionErrorMessages[id])
    }

    // MARK: - Soft revalidate mid-edit does not clobber concurrent toggle/note

    @MainActor
    func testSoftRevalidate_MidEdit_DoesNotDropConcurrentToggleAndNote() async throws {
        let eventId = "ev_soft_mid_edit"
        let assignment = try makeAssignment(eventStaffId: "es_soft_mid_edit", eventId: eventId)
        // Offline seed → ready, not server-seeded → next open soft-revalidates.
        try seedLegacy(eventId: eventId, arrival: true, materials: false, quickNote: "offline base")
        defer { clearLegacy(eventId: eventId) }

        let getGate = Gate()
        var getCount = 0
        var putBodies: [Data] = []

        MockURLProtocol.requestHandler = { [self] request in
            let url = request.url!
            if request.httpMethod == "GET", url.path.contains("execution-state") {
                getCount += 1
                if getCount == 1 {
                    // First open: cold offline seed path.
                    return errorResponse(url: url, status: 422)
                }
                // Soft revalidate GET blocks so we can edit mid-flight.
                getGate.waitSync()
                // Server has arrival only — concurrent materials+note must survive merge.
                return okResponse(
                    url: url,
                    data: executionStateJSON(arrival: true, materials: false, quickNote: "server note")
                )
            }
            if request.httpMethod == "PUT", url.path.contains("execution-state") {
                putBodies.append(request.httpBody ?? Data())
                return okResponse(url: url, data: request.httpBody ?? Data())
            }
            return errorResponse(url: url)
        }

        // Open 1: GET fails → offline seed ready, not server-seeded.
        await viewModel.loadExecutionState(for: assignment)
        XCTAssertEqual(viewModel.executionLoadStates[assignment.eventStaffId], .ready)
        XCTAssertEqual(viewModel.executionServerSeeded[assignment.eventStaffId], false)
        XCTAssertEqual(viewModel.executionStates[assignment.eventStaffId]?.quickNote, "offline base")

        // Open 2: soft revalidate — GET in flight while we edit.
        let revalidateTask = Task { @MainActor in
            await viewModel.loadExecutionState(for: assignment)
        }
        try await Task.sleep(nanoseconds: 50_000_000)
        XCTAssertEqual(getCount, 2, "soft revalidate must re-GET")
        XCTAssertEqual(
            viewModel.executionLoadStates[assignment.eventStaffId],
            .ready,
            "soft revalidate must keep editing enabled"
        )

        // Concurrent mid-GET edit: toggle materials + richer note.
        var midEdit = try XCTUnwrap(viewModel.executionStates[assignment.eventStaffId])
        midEdit.checklist.materials = true
        midEdit.quickNote = "concurrent mid-get note that is longer"
        viewModel.applyLocalExecutionState(midEdit, for: assignment)
        XCTAssertEqual(
            viewModel.executionStates[assignment.eventStaffId]?.quickNote,
            "concurrent mid-get note that is longer"
        )
        XCTAssertTrue(viewModel.executionStates[assignment.eventStaffId]?.checklist.materials == true)

        getGate.open()
        await revalidateTask.value

        let final = try XCTUnwrap(viewModel.executionStates[assignment.eventStaffId])
        XCTAssertTrue(final.checklist.arrival, "server arrival must remain")
        XCTAssertTrue(
            final.checklist.materials,
            "concurrent materials toggle must not be clobbered by soft revalidate"
        )
        XCTAssertEqual(
            final.quickNote,
            "concurrent mid-get note that is longer",
            "concurrent note must not be clobbered by soft revalidate merge"
        )
        XCTAssertEqual(viewModel.executionLoadStates[assignment.eventStaffId], .ready)
    }

    // MARK: - Soft revalidate mid-edit: subtractive uncheck is authoritative

    @MainActor
    func testSoftRevalidate_MidEdit_UncheckServerTrue_KeepsFalse() async throws {
        let eventId = "ev_soft_uncheck"
        let assignment = try makeAssignment(eventStaffId: "es_soft_uncheck", eventId: eventId)
        // Offline seed has materials true — soft revalidate will re-GET.
        try seedLegacy(
            eventId: eventId,
            arrival: true,
            materials: true,
            quickNote: "offline with materials"
        )
        defer { clearLegacy(eventId: eventId) }

        let getGate = Gate()
        var getCount = 0

        MockURLProtocol.requestHandler = { [self] request in
            let url = request.url!
            if request.httpMethod == "GET", url.path.contains("execution-state") {
                getCount += 1
                if getCount == 1 {
                    return errorResponse(url: url, status: 422)
                }
                getGate.waitSync()
                // Server still has materials true — OR-merge would resurrect uncheck.
                return okResponse(
                    url: url,
                    data: executionStateJSON(
                        arrival: true,
                        materials: true,
                        quickNote: "server still true"
                    )
                )
            }
            if request.httpMethod == "PUT", url.path.contains("execution-state") {
                return okResponse(url: url, data: request.httpBody ?? Data())
            }
            return errorResponse(url: url)
        }

        await viewModel.loadExecutionState(for: assignment)
        XCTAssertEqual(viewModel.executionLoadStates[assignment.eventStaffId], .ready)
        XCTAssertEqual(viewModel.executionServerSeeded[assignment.eventStaffId], false)
        XCTAssertTrue(viewModel.executionStates[assignment.eventStaffId]?.checklist.materials == true)

        let revalidateTask = Task { @MainActor in
            await viewModel.loadExecutionState(for: assignment)
        }
        try await Task.sleep(nanoseconds: 50_000_000)
        XCTAssertEqual(getCount, 2)

        // Concurrent mid-GET subtractive edit: uncheck materials.
        var midEdit = try XCTUnwrap(viewModel.executionStates[assignment.eventStaffId])
        midEdit.checklist.materials = false
        viewModel.applyLocalExecutionState(midEdit, for: assignment)
        XCTAssertTrue(viewModel.executionStates[assignment.eventStaffId]?.checklist.materials == false)

        getGate.open()
        await revalidateTask.value

        let final = try XCTUnwrap(viewModel.executionStates[assignment.eventStaffId])
        XCTAssertFalse(
            final.checklist.materials,
            "mid-GET uncheck must stay false — soft revalidate must not OR-merge server true"
        )
        XCTAssertTrue(final.checklist.arrival)
        XCTAssertEqual(viewModel.executionLoadStates[assignment.eventStaffId], .ready)
    }

    // MARK: - Soft revalidate mid-edit: clear to default does not resurrect legacy

    @MainActor
    func testSoftRevalidate_MidEdit_ClearToDefault_DoesNotResurrectFrozenLegacy() async throws {
        let eventId = "ev_soft_clear_default"
        let assignment = try makeAssignment(
            eventStaffId: "es_soft_clear_default",
            eventId: eventId
        )
        try seedLegacy(
            eventId: eventId,
            arrival: true,
            materials: true,
            quickNote: "frozen legacy progress"
        )
        defer { clearLegacy(eventId: eventId) }

        let getGate = Gate()
        var getCount = 0

        MockURLProtocol.requestHandler = { [self] request in
            let url = request.url!
            if request.httpMethod == "GET", url.path.contains("execution-state") {
                getCount += 1
                if getCount == 1 {
                    return errorResponse(url: url, status: 422)
                }
                getGate.waitSync()
                // Server empty default — resurrecting frozen legacy would be wrong.
                return okResponse(url: url, data: executionStateJSON())
            }
            if request.httpMethod == "PUT", url.path.contains("execution-state") {
                return okResponse(url: url, data: request.httpBody ?? Data())
            }
            return errorResponse(url: url)
        }

        await viewModel.loadExecutionState(for: assignment)
        XCTAssertEqual(viewModel.executionLoadStates[assignment.eventStaffId], .ready)
        XCTAssertEqual(
            viewModel.executionStates[assignment.eventStaffId]?.quickNote,
            "frozen legacy progress"
        )

        let revalidateTask = Task { @MainActor in
            await viewModel.loadExecutionState(for: assignment)
        }
        try await Task.sleep(nanoseconds: 50_000_000)
        XCTAssertEqual(getCount, 2)

        // Concurrent mid-GET clear to intentional default.
        viewModel.applyLocalExecutionState(.defaultState, for: assignment)
        XCTAssertTrue(
            viewModel.executionStates[assignment.eventStaffId]?.isDefault == true,
            "live cache must be intentional default before GET resolves"
        )

        getGate.open()
        await revalidateTask.value

        let final = try XCTUnwrap(viewModel.executionStates[assignment.eventStaffId])
        XCTAssertTrue(
            final.isDefault,
            "intentional clear-to-default mid-GET must not resurrect frozen legacy blob"
        )
        XCTAssertNotEqual(final.quickNote, "frozen legacy progress")
        XCTAssertEqual(viewModel.executionLoadStates[assignment.eventStaffId], .ready)
    }

    // MARK: - Soft revalidate GET fail: intentional default stays default

    @MainActor
    func testSoftRevalidate_GetFail_MidClearDefault_KeepsDefault() async throws {
        let eventId = "ev_soft_fail_default"
        let assignment = try makeAssignment(
            eventStaffId: "es_soft_fail_default",
            eventId: eventId
        )
        try seedLegacy(
            eventId: eventId,
            arrival: true,
            materials: true,
            quickNote: "preGet progress that must not resurrect"
        )
        defer { clearLegacy(eventId: eventId) }

        let getGate = Gate()
        var getCount = 0

        MockURLProtocol.requestHandler = { [self] request in
            let url = request.url!
            if request.httpMethod == "GET", url.path.contains("execution-state") {
                getCount += 1
                if getCount == 1 {
                    return errorResponse(url: url, status: 422)
                }
                getGate.waitSync()
                // Soft revalidate GET fails after mid clear-to-default.
                return errorResponse(url: url, status: 422)
            }
            return errorResponse(url: url)
        }

        await viewModel.loadExecutionState(for: assignment)
        XCTAssertEqual(viewModel.executionLoadStates[assignment.eventStaffId], .ready)
        XCTAssertEqual(viewModel.executionServerSeeded[assignment.eventStaffId], false)
        XCTAssertEqual(
            viewModel.executionStates[assignment.eventStaffId]?.quickNote,
            "preGet progress that must not resurrect"
        )

        let revalidateTask = Task { @MainActor in
            await viewModel.loadExecutionState(for: assignment)
        }
        try await Task.sleep(nanoseconds: 50_000_000)
        XCTAssertEqual(getCount, 2)

        // Mid-GET intentional clear to default while soft revalidate GET is in flight.
        viewModel.applyLocalExecutionState(.defaultState, for: assignment)
        XCTAssertTrue(
            viewModel.executionStates[assignment.eventStaffId]?.isDefault == true,
            "live cache must be intentional default before GET fails"
        )

        getGate.open()
        await revalidateTask.value

        let final = try XCTUnwrap(viewModel.executionStates[assignment.eventStaffId])
        XCTAssertTrue(
            final.isDefault,
            "GET fail must keep intentional default — not resurrect preGet/legacy"
        )
        XCTAssertNotEqual(final.quickNote, "preGet progress that must not resurrect")
        XCTAssertEqual(viewModel.executionLoadStates[assignment.eventStaffId], .ready)
        XCTAssertEqual(viewModel.executionServerSeeded[assignment.eventStaffId], false)
        // Live stays intentional default. lastSynced may still hold the prior offline
        // baseline (honest dirty marker) — it must NOT be reassigned from a
        // resurrected seed path that also overwrote executionStates.
        XCTAssertNotEqual(
            viewModel.executionStates[assignment.eventStaffId],
            viewModel.lastSyncedStates[assignment.eventStaffId],
            "intentional default must remain dirty vs lastSynced baseline, not equal to resurrected seed"
        )
    }

    // MARK: - Soft revalidate pre-GET dirty uncheck: no OR resurrect

    @MainActor
    func testSoftRevalidate_PreGetUncheck_DirtyVsLastSynced_KeepsFalse() async throws {
        let eventId = "ev_soft_preget_uncheck"
        let assignment = try makeAssignment(
            eventStaffId: "es_soft_preget_uncheck",
            eventId: eventId
        )
        // Offline seed materials true — lastSynced will match seed after cold fail seed.
        try seedLegacy(
            eventId: eventId,
            arrival: true,
            materials: true,
            quickNote: "offline materials true"
        )
        defer { clearLegacy(eventId: eventId) }

        var getCount = 0
        var putBodies: [Data] = []

        MockURLProtocol.requestHandler = { [self] request in
            let url = request.url!
            if request.httpMethod == "GET", url.path.contains("execution-state") {
                getCount += 1
                if getCount == 1 {
                    return errorResponse(url: url, status: 422)
                }
                // Soft revalidate: server still materials true — OR-merge would resurrect.
                return okResponse(
                    url: url,
                    data: executionStateJSON(
                        arrival: true,
                        materials: true,
                        quickNote: "server still true"
                    )
                )
            }
            if request.httpMethod == "PUT", url.path.contains("execution-state") {
                putBodies.append(request.httpBody ?? Data())
                return okResponse(url: url, data: request.httpBody ?? Data())
            }
            return errorResponse(url: url)
        }

        await viewModel.loadExecutionState(for: assignment)
        XCTAssertEqual(viewModel.executionLoadStates[assignment.eventStaffId], .ready)
        XCTAssertEqual(viewModel.executionServerSeeded[assignment.eventStaffId], false)
        XCTAssertTrue(viewModel.executionStates[assignment.eventStaffId]?.checklist.materials == true)

        // Pre-GET subtractive edit (not mid-GET): dirty live vs lastSynced before revalidate.
        var preGetUncheck = try XCTUnwrap(viewModel.executionStates[assignment.eventStaffId])
        preGetUncheck.checklist.materials = false
        viewModel.applyLocalExecutionState(preGetUncheck, for: assignment)
        XCTAssertTrue(viewModel.executionStates[assignment.eventStaffId]?.checklist.materials == false)
        XCTAssertNotEqual(
            viewModel.executionStates[assignment.eventStaffId],
            viewModel.lastSyncedStates[assignment.eventStaffId],
            "pre-GET uncheck must be dirty vs lastSynced"
        )

        // Soft revalidate with no further mid-GET edit (live == preGetCache, dirty vs lastSynced).
        await viewModel.loadExecutionState(for: assignment)

        let final = try XCTUnwrap(viewModel.executionStates[assignment.eventStaffId])
        XCTAssertFalse(
            final.checklist.materials,
            "pre-GET uncheck must stay false — soft revalidate must not OR-merge server true"
        )
        XCTAssertTrue(final.checklist.arrival)
        XCTAssertEqual(viewModel.executionLoadStates[assignment.eventStaffId], .ready)
        XCTAssertFalse(
            putBodies.isEmpty,
            "dirty live vs server must push live full-state via PUT"
        )
    }

    // MARK: - Offline mutation flush notification clears serverSeeded only

    @MainActor
    func testOfflineMutationFlushed_ClearsServerSeeded_KeepsLocalCache() async throws {
        let assignment = try makeAssignment(eventStaffId: "es_flush_notify", eventId: "ev_flush_notify")

        MockURLProtocol.requestHandler = { [self] request in
            let url = request.url!
            if request.httpMethod == "GET", url.path.contains("execution-state") {
                return okResponse(
                    url: url,
                    data: executionStateJSON(arrival: true, quickNote: "seeded")
                )
            }
            return errorResponse(url: url)
        }

        await viewModel.loadExecutionState(for: assignment)
        XCTAssertEqual(viewModel.executionServerSeeded[assignment.eventStaffId], true)

        // Dirty the cache relative to lastSynced (simulate offline edit after seed).
        var dirty = try XCTUnwrap(viewModel.executionStates[assignment.eventStaffId])
        dirty.checklist.materials = true
        dirty.quickNote = "dirty local after seed"
        viewModel.applyLocalExecutionState(dirty, for: assignment)

        NotificationCenter.default.post(
            name: APIClient.offlineMutationFlushedNotification,
            object: nil,
            userInfo: [
                APIClient.offlineMutationFlushedMethodKey: "PUT",
                APIClient.offlineMutationFlushedEndpointKey:
                    "/staff/assignments/\(assignment.eventStaffId)/execution-state"
            ]
        )
        await Task.yield()
        try await Task.sleep(nanoseconds: 20_000_000)

        XCTAssertEqual(
            viewModel.executionServerSeeded[assignment.eventStaffId],
            false,
            "flush success must clear serverSeeded so next open soft-revalidates"
        )
        XCTAssertEqual(
            viewModel.executionStates[assignment.eventStaffId]?.quickNote,
            "dirty local after seed",
            "flush success must not wipe dirty local cache"
        )
        XCTAssertTrue(viewModel.executionStates[assignment.eventStaffId]?.checklist.materials == true)
        XCTAssertNil(
            viewModel.executionErrorMessages[assignment.eventStaffId],
            "flush success is not an error"
        )

        // Next open must re-GET (not short-circuit) because serverSeeded was cleared.
        var getCount = 0
        MockURLProtocol.requestHandler = { [self] request in
            let url = request.url!
            if request.httpMethod == "GET", url.path.contains("execution-state") {
                getCount += 1
                return okResponse(
                    url: url,
                    data: executionStateJSON(
                        arrival: true,
                        materials: true,
                        quickNote: "dirty local after seed"
                    )
                )
            }
            if request.httpMethod == "PUT", url.path.contains("execution-state") {
                return okResponse(url: url, data: request.httpBody ?? Data())
            }
            return errorResponse(url: url)
        }

        await viewModel.loadExecutionState(for: assignment)
        XCTAssertEqual(getCount, 1, "cleared serverSeeded must allow soft revalidate GET")
        XCTAssertEqual(viewModel.executionServerSeeded[assignment.eventStaffId], true)
        XCTAssertTrue(viewModel.executionStates[assignment.eventStaffId]?.checklist.materials == true)
    }

    /// Soft revalidate PUT fail must not rewrite frozen post-GET `current` over mid-PUT live edits.
    @MainActor
    func testSoftRevalidate_PutFail_MidPutEdit_KeepsConcurrentLive() async throws {
        let eventId = "ev_soft_put_fail"
        let assignment = try makeAssignment(eventStaffId: "es_soft_put_fail", eventId: eventId)
        try seedLegacy(
            eventId: eventId,
            arrival: true,
            materials: false,
            quickNote: "offline base"
        )
        defer { clearLegacy(eventId: eventId) }

        let putGate = Gate()
        var getCount = 0
        var putCount = 0

        MockURLProtocol.requestHandler = { [self] request in
            let url = request.url!
            if request.httpMethod == "GET", url.path.contains("execution-state") {
                getCount += 1
                if getCount == 1 {
                    // First open: force offline seed path.
                    return errorResponse(url: url, status: 422)
                }
                // Soft revalidate GET: server differs so a PUT will run.
                return okResponse(
                    url: url,
                    data: executionStateJSON(
                        arrival: true,
                        materials: false,
                        quickNote: "server note"
                    )
                )
            }
            if request.httpMethod == "PUT", url.path.contains("execution-state") {
                putCount += 1
                putGate.waitSync()
                return errorResponse(url: url, status: 422)
            }
            return errorResponse(url: url)
        }

        await viewModel.loadExecutionState(for: assignment)
        XCTAssertEqual(viewModel.executionLoadStates[assignment.eventStaffId], .ready)
        XCTAssertEqual(viewModel.executionServerSeeded[assignment.eventStaffId], false)

        // Soft revalidate on a concurrent task so we can edit mid-PUT.
        let loadTask = Task { @MainActor in
            await viewModel.loadExecutionState(for: assignment)
        }

        // Wait until soft revalidate has started the PUT.
        for _ in 0..<50 where putCount == 0 {
            try await Task.sleep(nanoseconds: 20_000_000)
        }
        XCTAssertEqual(putCount, 1, "soft revalidate should issue PUT when live != server")

        // Mid-PUT concurrent edit (materials on + note) while PUT is gated.
        var advanced = try XCTUnwrap(viewModel.executionStates[assignment.eventStaffId])
        advanced.checklist.materials = true
        advanced.quickNote = "mid-put concurrent"
        viewModel.applyLocalExecutionState(advanced, for: assignment)

        putGate.open()
        await loadTask.value

        XCTAssertEqual(
            viewModel.executionStates[assignment.eventStaffId]?.checklist.materials,
            true,
            "PUT fail must not clobber mid-PUT live materials with frozen post-GET current"
        )
        XCTAssertEqual(
            viewModel.executionStates[assignment.eventStaffId]?.quickNote,
            "mid-put concurrent",
            "PUT fail must not clobber mid-PUT live note with frozen post-GET current"
        )
    }
}

// MARK: - Sync gate for mid-flight GET races

/// Blocks the URLProtocol handler thread until `open()` is called from the test.
private final class Gate: @unchecked Sendable {
    private let semaphore = DispatchSemaphore(value: 0)

    func waitSync() {
        _ = semaphore.wait(timeout: .now() + 2)
    }

    func open() {
        semaphore.signal()
    }
}


// MARK: - Mock URLProtocol (SolennixTests-local)

private final class MockURLProtocol: URLProtocol {
    static var requestHandler: ((URLRequest) throws -> (HTTPURLResponse, Data))?

    override class func canInit(with request: URLRequest) -> Bool { true }

    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        guard let handler = MockURLProtocol.requestHandler else { return }
        do {
            let (response, data) = try handler(request)
            client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
            client?.urlProtocol(self, didLoad: data)
            client?.urlProtocolDidFinishLoading(self)
        } catch {
            client?.urlProtocol(self, didFailWithError: error)
        }
    }

    override func stopLoading() {}
}

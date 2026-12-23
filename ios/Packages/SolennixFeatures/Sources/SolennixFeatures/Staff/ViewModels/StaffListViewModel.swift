import Foundation
import Observation
import SolennixCore
import SolennixNetwork

// MARK: - Sort Key

public enum StaffSortKey: String, CaseIterable {
    case name
    case roleLabel
    case createdAt

    public var label: String {
        switch self {
        case .name:        return StaffStrings.sortName
        case .roleLabel:   return StaffStrings.sortRole
        case .createdAt:   return StaffStrings.sortCreatedAt
        }
    }
}

// MARK: - Staff List View Model

@Observable
public final class StaffListViewModel {

    // MARK: - Properties

    public var staff: [Staff] = []
    public var filteredStaff: [Staff] = []
    public var searchText: String = "" {
        didSet { applyFilters() }
    }
    public var isLoading: Bool = false
    public var sortKey: StaffSortKey = .name {
        didSet {
            // Cancel any in-flight sort reload before spawning a new one to prevent races
            sortReloadTask?.cancel()
            currentPage = 1
            sortReloadTask = Task { await loadStaff() }
        }
    }
    public var sortAscending: Bool = true {
        didSet {
            // Cancel any in-flight sort reload before spawning a new one to prevent races
            sortReloadTask?.cancel()
            currentPage = 1
            sortReloadTask = Task { await loadStaff() }
        }
    }
    public var deleteTarget: Staff?
    public var showDeleteConfirm: Bool = false
    public var errorMessage: String?

    // MARK: - Seat Quota (#1366)

    /// Seat usage from `GET /api/staff/limits`; `nil` until loaded or on fetch failure.
    public var limits: StaffLimits?

    /// Proactive creation block (parity with web): true when the plan has a
    /// finite capacity and it is already fully used.
    public var isAtLimit: Bool {
        guard let limits, !limits.unlimited, let max = limits.max else { return false }
        return limits.used >= max
    }

    // MARK: - Pagination

    public var currentPage: Int = 1
    public let pageSize: Int = 20
    public var totalPages: Int = 1
    public var totalItems: Int = 0
    public var isLoadingMore: Bool = false

    /// Whether there are more server pages to fetch.
    public var hasMorePages: Bool {
        currentPage < totalPages
    }

    /// Backward-compatible computed property. When using server-side pagination
    /// this returns the full `filteredStaff` array (already paginated on server).
    public var paginatedStaff: [Staff] {
        filteredStaff
    }

    // MARK: - Dependencies

    private let apiClient: APIClient
    /// Tracks the most recent sort-triggered reload task so rapid sort changes cancel the previous one.
    private var sortReloadTask: Task<Void, Never>?

    // MARK: - Init

    public init(apiClient: APIClient) {
        self.apiClient = apiClient
    }

    // MARK: - Computed

    /// Whether a search filter is active (skip server pagination).
    private var isFiltering: Bool {
        !searchText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    // MARK: - Data Loading

    /// Bumped by every full reload. Responses that belong to an older reload
    /// are dropped, so a reload and an infinite-scroll page never mix.
    private var loadGeneration = 0
    /// Changes when a reload finishes; rows use it to re-check whether they are
    /// the last one, because their `.task` does not run again by itself.
    public private(set) var listRevision = 0

    /// - Parameter keepingPages: `true` when the list reappears, to refresh every
    ///   page already loaded instead of going back to the first one.
    @MainActor
    public func loadStaff(keepingPages: Bool = false) async {
        loadGeneration += 1
        let generation = loadGeneration
        let pages = keepingPages ? currentPage : 1
        currentPage = pages
        isLoadingMore = false
        isLoading = true
        errorMessage = nil

        do {
            // Seat quota refreshes on every load; a failure must not block the
            // list (non-fatal), #1366.
            limits = try? await apiClient.fetchStaffLimits()

            if isFiltering {
                // Server search via `q` param.
                let trimmed = searchText.trimmingCharacters(in: .whitespacesAndNewlines)
                let result: [Staff] = try await apiClient.getAll(
                    Endpoint.staff,
                    params: ["q": trimmed]
                )
                guard generation == loadGeneration else { return }
                staff = result
                currentPage = 1
                totalPages = 1
                totalItems = result.count
            } else {
                let sortParam: String
                switch sortKey {
                case .name:      sortParam = "name"
                case .roleLabel: sortParam = "role_label"
                case .createdAt: sortParam = "created_at"
                }
                let params: [String: String] = [
                    "sort": sortParam,
                    "order": sortAscending ? "asc" : "desc"
                ]
                let paginated: PaginatedResponse<Staff> = try await apiClient.getLoadedPages(
                    Endpoint.staff, params: params, pageSize: pageSize, pages: pages
                )
                guard generation == loadGeneration else { return }
                staff = paginated.data
                currentPage = paginated.page
                totalPages = paginated.totalPages
                totalItems = paginated.total
            }
            applyFilters()
        } catch {
            guard generation == loadGeneration else { return }
            // Leaving the screen cancels the request: not a failure.
            guard !Task.isCancelled else { isLoading = false; return }
            errorMessage = mapError(error)
        }

        isLoading = false
        listRevision += 1
    }

    /// Load the next page (infinite scroll).
    @MainActor
    public func loadMore() async {
        guard !isLoading, !isLoadingMore, hasMorePages, !isFiltering else { return }
        isLoadingMore = true
        let generation = loadGeneration
        let page = currentPage + 1

        do {
            let sortParam: String
            switch sortKey {
            case .name:      sortParam = "name"
            case .roleLabel: sortParam = "role_label"
            case .createdAt: sortParam = "created_at"
            }
            let params: [String: String] = [
                "page": "\(page)",
                "limit": "\(pageSize)",
                "sort": sortParam,
                "order": sortAscending ? "asc" : "desc"
            ]
            let paginated: PaginatedResponse<Staff> = try await apiClient.getPaginated(
                Endpoint.staff,
                params: params
            )
            guard generation == loadGeneration else { return }
            let loaded = Set(staff.map(\.id))
            staff.append(contentsOf: paginated.data.filter { !loaded.contains($0.id) })
            currentPage = page
            totalPages = paginated.totalPages
            totalItems = paginated.total
            applyFilters()
        } catch {
            guard generation == loadGeneration else { return }
            // A row leaving the screen cancels its page request: not a failure.
            if !Task.isCancelled {
                errorMessage = mapError(error)
            }
        }
        isLoadingMore = false
    }

    /// Reset pagination and reload from page 1.
    @MainActor
    public func resetPagination() async {
        currentPage = 1
        totalPages = 1
        totalItems = 0
        staff = []
        await loadStaff()
    }

    // MARK: - Delete

    @MainActor
    public func deleteStaff(_ item: Staff) async {
        do {
            try await apiClient.delete(Endpoint.staff(item.id))
            staff.removeAll { $0.id == item.id }
            applyFilters()
            limits = try? await apiClient.fetchStaffLimits()
        } catch {
            errorMessage = mapError(error)
        }
    }

    /// Remove the staff from the local list immediately (for undo pattern).
    /// Returns the removed staff and its index for restoration.
    @MainActor
    public func softDeleteStaff(_ item: Staff) -> (staff: Staff, index: Int)? {
        guard let index = staff.firstIndex(where: { $0.id == item.id }) else { return nil }
        let removed = staff.remove(at: index)
        applyFilters()
        return (removed, index)
    }

    /// Restore a previously soft-deleted staff.
    @MainActor
    public func restoreStaff(_ item: Staff, at index: Int) {
        let safeIndex = min(index, staff.count)
        staff.insert(item, at: safeIndex)
        applyFilters()
    }

    /// Permanently delete via API (after undo grace period).
    @MainActor
    public func confirmDeleteStaff(_ item: Staff) async {
        errorMessage = nil
        do {
            try await apiClient.delete(Endpoint.staff(item.id))
            limits = try? await apiClient.fetchStaffLimits()
        } catch {
            // Restore on failure
            staff.append(item)
            applyFilters()
            errorMessage = mapError(error)
        }
    }

    // MARK: - Filtering & Sorting

    public func applyFilters() {
        var result = staff

        let query = searchText.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        if !query.isEmpty {
            result = result.filter { s in
                s.name.lowercased().contains(query)
                || (s.roleLabel?.lowercased().contains(query) ?? false)
                || (s.phone?.lowercased().contains(query) ?? false)
                || (s.email?.lowercased().contains(query) ?? false)
            }
        }

        result.sort { a, b in
            let ascending: Bool
            switch sortKey {
            case .name:
                ascending = a.name.localizedCaseInsensitiveCompare(b.name) == .orderedAscending
            case .roleLabel:
                let aRole = a.roleLabel ?? ""
                let bRole = b.roleLabel ?? ""
                ascending = aRole.localizedCaseInsensitiveCompare(bRole) == .orderedAscending
            case .createdAt:
                ascending = a.createdAt < b.createdAt
            }
            return sortAscending ? ascending : !ascending
        }

        filteredStaff = result
    }

    // MARK: - Error Mapping

    private func mapError(_ error: Error) -> String {
        if let apiError = error as? APIError {
            return apiError.errorDescription ?? StaffStrings.unexpectedError
        }
        return StaffStrings.unexpectedErrorRetry
    }
}

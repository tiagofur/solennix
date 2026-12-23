import Foundation
import Observation
import SolennixCore
import SolennixNetwork

// MARK: - Sort Key

public enum ClientSortKey: String, CaseIterable {
    case updatedAt
    case name
    case totalEvents
    case totalSpent
    case createdAt

    public var label: String {
        switch self {
        case .updatedAt:
            return FeatureL10n.text("clients.sort.updated_at", "Última actualización")
        case .name:
            return FeatureL10n.text("clients.sort.name", "Nombre")
        case .totalEvents:
            return FeatureL10n.text("clients.sort.total_events", "Total eventos")
        case .totalSpent:
            return FeatureL10n.text("clients.sort.total_spent", "Total gastado")
        case .createdAt:
            return FeatureL10n.text("clients.sort.created_at", "Fecha de creación")
        }
    }
}

// MARK: - Client List View Model

@Observable
public final class ClientListViewModel {

    // MARK: - Properties

    public var clients: [Client] = []
    public var filteredClients: [Client] = []
    public var searchText: String = "" {
        didSet { applyFilters() }
    }
    public var isLoading: Bool = false
    public var sortKey: ClientSortKey = .updatedAt {
        didSet { applyFilters() }
    }
    public var sortAscending: Bool = false {
        didSet { applyFilters() }
    }
    public var deleteTarget: Client?
    public var showDeleteConfirm: Bool = false
    public var errorMessage: String?
    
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
    /// this returns the full `filteredClients` array (already paginated on server).
    public var paginatedClients: [Client] {
        filteredClients
    }

    /// Whether the current data was loaded from cache (not fresh from API).
    public var isShowingCachedData: Bool = false

    // MARK: - Dependencies

    private let apiClient: APIClient
    private var cacheManager: CacheManager?
    private let cacheMaxAge: TimeInterval = 30 * 60

    // MARK: - Init

    public init(apiClient: APIClient) {
        self.apiClient = apiClient
    }

    /// Set the cache manager for offline support.
    public func setCacheManager(_ manager: CacheManager?) {
        self.cacheManager = manager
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
    public func loadClients(keepingPages: Bool = false) async {
        loadGeneration += 1
        let generation = loadGeneration
        let pages = keepingPages ? currentPage : 1
        currentPage = pages
        isLoadingMore = false
        isLoading = true
        errorMessage = nil

        // Show cached data immediately while fetching from network
        if clients.isEmpty, let cached = try? cacheManager?.getCachedClients(maxAge: cacheMaxAge), !cached.isEmpty {
            clients = cached
            isShowingCachedData = true
            applyFilters()
        }

        do {
            if isFiltering {
                // Fetch all clients for client-side search filtering.
                let result: [Client] = try await apiClient.getAll(Endpoint.clients)
                guard generation == loadGeneration else { return }
                clients = result
                currentPage = 1
                totalPages = 1
                totalItems = result.count
            } else {
                let sortParam: String
                switch sortKey {
                case .updatedAt:   sortParam = "updated_at"
                case .name:        sortParam = "name"
                case .totalEvents: sortParam = "total_events"
                case .totalSpent:  sortParam = "total_spent"
                case .createdAt:   sortParam = "created_at"
                }
                let params: [String: String] = [
                    "sort": sortParam,
                    "order": sortAscending ? "asc" : "desc"
                ]
                let paginated: PaginatedResponse<Client> = try await apiClient.getLoadedPages(
                    Endpoint.clients, params: params, pageSize: pageSize, pages: pages
                )
                guard generation == loadGeneration else { return }
                clients = paginated.data
                currentPage = paginated.page
                totalPages = paginated.totalPages
                totalItems = paginated.total
            }
            isShowingCachedData = false
            applyFilters()

            // Update cache with fresh data
            if currentPage >= totalPages {
                try? cacheManager?.cacheClients(clients)
            } else {
                try? cacheManager?.cacheSomeClients(clients)
            }
        } catch {
            guard generation == loadGeneration else { return }
            // Leaving the screen cancels the request: not a failure.
            guard !Task.isCancelled else { isLoading = false; return }
            // If we have no data at all, try cache as fallback
            // The load failed: old saved data, marked as such, beats an empty list.
            if clients.isEmpty, let cached = try? cacheManager?.getCachedClients(), !cached.isEmpty {
                clients = cached
                isShowingCachedData = true
                applyFilters()
            } else {
                errorMessage = mapError(error)
            }
        }

        isLoading = false
        listRevision += 1
    }

    /// Load the next page of clients (for infinite scroll).
    @MainActor
    public func loadMore() async {
        guard !isLoading, !isLoadingMore, hasMorePages, !isFiltering else { return }
        isLoadingMore = true
        let generation = loadGeneration
        let page = currentPage + 1

        do {
            let sortParam: String
            switch sortKey {
            case .updatedAt:   sortParam = "updated_at"
            case .name:        sortParam = "name"
            case .totalEvents: sortParam = "total_events"
            case .totalSpent:  sortParam = "total_spent"
            case .createdAt:   sortParam = "created_at"
            }
            let params: [String: String] = [
                "page": "\(page)",
                "limit": "\(pageSize)",
                "sort": sortParam,
                "order": sortAscending ? "asc" : "desc"
            ]
            let paginated: PaginatedResponse<Client> = try await apiClient.getPaginated(Endpoint.clients, params: params)
            guard generation == loadGeneration else { return }
            let loaded = Set(clients.map(\.id))
            clients.append(contentsOf: paginated.data.filter { !loaded.contains($0.id) })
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

    /// Reset pagination and reload from page 1. Call when sort/filters change.
    @MainActor
    public func resetPagination() async {
        currentPage = 1
        totalPages = 1
        totalItems = 0
        clients = []
        await loadClients()
    }

    // MARK: - Delete

    @MainActor
    public func deleteClient(_ client: Client) async {
        do {
            try await apiClient.delete(Endpoint.client(client.id))
            clients.removeAll { $0.id == client.id }
            applyFilters()
        } catch {
            errorMessage = mapError(error)
        }
    }

    /// Remove the client from the local list immediately (for undo pattern).
    /// Returns the removed client and its index for restoration.
    @MainActor
    public func softDeleteClient(_ client: Client) -> (client: Client, index: Int)? {
        guard let index = clients.firstIndex(where: { $0.id == client.id }) else { return nil }
        let removed = clients.remove(at: index)
        applyFilters()
        return (removed, index)
    }

    /// Restore a previously soft-deleted client.
    @MainActor
    public func restoreClient(_ client: Client, at index: Int) {
        let safeIndex = min(index, clients.count)
        clients.insert(client, at: safeIndex)
        applyFilters()
    }

    /// Permanently delete a client via API (called after undo grace period).
    @MainActor
    public func confirmDeleteClient(_ client: Client) async {
        errorMessage = nil
        do {
            try await apiClient.delete(Endpoint.client(client.id))
        } catch {
            // Restore on failure
            clients.append(client)
            applyFilters()
            errorMessage = mapError(error)
        }
    }

    // MARK: - Filtering & Sorting

    public func applyFilters() {
        var result = clients

        // Filter by search text
        let query = searchText.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        if !query.isEmpty {
            result = result.filter { client in
                client.name.lowercased().contains(query)
                || client.phone.lowercased().contains(query)
                || (client.email?.lowercased().contains(query) ?? false)
                || (client.city?.lowercased().contains(query) ?? false)
            }
        }

        // Sort
        result.sort { a, b in
            let ascending: Bool
            switch sortKey {
            case .updatedAt:
                ascending = a.updatedAt < b.updatedAt
            case .name:
                ascending = a.name.localizedCaseInsensitiveCompare(b.name) == .orderedAscending
            case .totalEvents:
                ascending = (a.totalEvents ?? 0) < (b.totalEvents ?? 0)
            case .totalSpent:
                ascending = (a.totalSpent ?? 0) < (b.totalSpent ?? 0)
            case .createdAt:
                ascending = a.createdAt < b.createdAt
            }
            return sortAscending ? ascending : !ascending
        }

        filteredClients = result
    }

    // MARK: - Error Mapping

    private func mapError(_ error: Error) -> String {
        if let apiError = error as? APIError {
            return apiError.errorDescription
                ?? FeatureL10n.text("clients.error.unexpected", "Ocurrió un error inesperado.")
        }
        return FeatureL10n.text("clients.error.unexpected_retry", "Ocurrió un error inesperado. Intenta de nuevo.")
    }
}

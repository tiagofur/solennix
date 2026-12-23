import Foundation
import SolennixCore
import SolennixNetwork

extension APIClient {

    /// Fetches again the first `pages` pages of an infinite-scroll list.
    ///
    /// Reloading only page 1 when the user returns from a detail shortens the
    /// list under them and loses their place. The rows are requested in blocks
    /// as large as the API allows; `page` in the result is the last page of
    /// `pageSize` rows that is now loaded.
    func getLoadedPages<T: Decodable & Identifiable>(
        _ endpoint: String,
        params: [String: String],
        pageSize: Int,
        pages: Int
    ) async throws -> PaginatedResponse<T> {
        let maxBlock = 100 // API limit per request
        let wanted = max(1, pages) * pageSize
        let block = min(wanted, maxBlock / pageSize * pageSize)

        var rows: [T] = []
        var seen = Set<T.ID>()
        var total = 0
        var blockPage = 0
        var blockCount = 1

        repeat {
            blockPage += 1
            var blockParams = params
            blockParams["page"] = "\(blockPage)"
            blockParams["limit"] = "\(block)"
            let response: PaginatedResponse<T> = try await getPaginated(endpoint, params: blockParams)
            rows.append(contentsOf: response.data.filter { seen.insert($0.id).inserted })
            total = response.total
            blockCount = response.totalPages
        } while blockPage * block < wanted && blockPage < blockCount

        let totalPages = max(1, (total + pageSize - 1) / pageSize)
        return PaginatedResponse(
            data: rows,
            total: total,
            page: min(blockPage * block / pageSize, totalPages),
            limit: pageSize,
            totalPages: totalPages
        )
    }
}

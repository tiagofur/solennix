import Foundation
import SolennixCore

// MARK: - Onboarding starter catalog

/// Typed helpers for the onboarding starter catalog (issue #1431, parity with
/// web's "¿A qué te dedicas?" picker).
extension APIClient {
    /// `GET /api/onboarding/starter-catalogs` — localized example catalogs.
    public func fetchStarterCatalogs() async throws -> StarterCatalogsResponse {
        try await get(Endpoint.onboardingStarterCatalogs)
    }

    /// `POST /api/onboarding/starter-catalog` — creates the vertical's example
    /// products. Fails with 409 when the catalog already has items.
    public func applyStarterCatalog(vertical: String) async throws -> AppliedStarterCatalog {
        try await post(Endpoint.onboardingStarterCatalog, body: ["vertical": vertical])
    }
}

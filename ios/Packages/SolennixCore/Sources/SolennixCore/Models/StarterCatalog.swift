import Foundation

/// Business verticals offered by the onboarding starter catalog
/// (`GET /api/onboarding/starter-catalogs`). Parity with web `StarterVertical`.
public enum StarterVertical: String, Codable, Sendable, CaseIterable {
    case catering
    case decoration
    case kidsParty = "kids_party"
    case weddingPlanner = "wedding_planner"
    case general
}

/// One example product of a starter catalog (preview only; the backend creates
/// the real products when the catalog is applied).
public struct StarterProductPreview: Codable, Sendable, Hashable {
    public let name: String
    public let category: String
    public let basePrice: Double

    public init(name: String, category: String, basePrice: Double) {
        self.name = name
        self.category = category
        self.basePrice = basePrice
    }
}

/// A localized example catalog for one business vertical.
public struct StarterCatalog: Codable, Sendable, Hashable, Identifiable {
    /// Raw vertical string, kept as `String` so an unknown future vertical
    /// still decodes instead of failing the whole response.
    public let vertical: String
    public let label: String
    public let description: String
    public let products: [StarterProductPreview]

    public var id: String { vertical }

    public init(vertical: String, label: String, description: String, products: [StarterProductPreview]) {
        self.vertical = vertical
        self.label = label
        self.description = description
        self.products = products
    }
}

/// Response of `GET /api/onboarding/starter-catalogs`. `pricesIncluded` is
/// false when the organizer's currency is not MXN (every base price is 0).
public struct StarterCatalogsResponse: Codable, Sendable, Equatable {
    public let currency: String
    public let pricesIncluded: Bool
    public let catalogs: [StarterCatalog]

    public init(currency: String, pricesIncluded: Bool, catalogs: [StarterCatalog]) {
        self.currency = currency
        self.pricesIncluded = pricesIncluded
        self.catalogs = catalogs
    }
}

/// Response of `POST /api/onboarding/starter-catalog` (only the fields the
/// clients need; the created products are refetched through the normal lists).
public struct AppliedStarterCatalog: Codable, Sendable, Equatable {
    public let vertical: String

    public init(vertical: String) {
        self.vertical = vertical
    }
}

import Foundation

/// Client-only actions recorded by the first-party activation analytics
/// (`POST /api/analytics/events`). Raw values match the backend allowlist.
public enum ProductEvent: String, Sendable, CaseIterable {
    case quickQuoteExported = "quick_quote_exported"
    case quoteShared = "quote_shared"
    case portalLinkShared = "portal_link_shared"
}

extension APIClient {
    /// Fire-and-forget beacon: never throws and never blocks the caller. A lost
    /// event only makes the admin funnel slightly undercount.
    nonisolated public func track(_ event: ProductEvent) {
        Task.detached(priority: .utility) { [self] in
            _ = try? await self.postData(Endpoint.analyticsEvents, body: ["name": event.rawValue])
        }
    }
}

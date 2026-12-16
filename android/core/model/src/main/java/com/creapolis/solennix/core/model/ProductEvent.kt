package com.creapolis.solennix.core.model

import kotlinx.serialization.Serializable

/**
 * Client-only actions recorded by the first-party activation analytics
 * (`POST /api/analytics/events`). Wire names match the backend allowlist.
 */
enum class ProductEvent(val wireName: String) {
    QUICK_QUOTE_EXPORTED("quick_quote_exported"),
    QUOTE_SHARED("quote_shared"),
    PORTAL_LINK_SHARED("portal_link_shared"),
}

/** Body of `POST /api/analytics/events`. */
@Serializable
data class ProductEventRequest(val name: String)

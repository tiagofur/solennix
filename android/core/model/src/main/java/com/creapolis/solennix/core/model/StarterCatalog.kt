package com.creapolis.solennix.core.model

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/**
 * One example product of an onboarding starter catalog (preview only; the
 * backend creates the real products when the catalog is applied).
 */
@Serializable
data class StarterProductPreview(
    val name: String,
    val category: String,
    @SerialName("base_price") val basePrice: Double
)

/**
 * Localized example catalog for one business vertical
 * (`catering`, `decoration`, `kids_party`, `wedding_planner`, `general`).
 * `vertical` stays a String so a future vertical never breaks decoding.
 */
@Serializable
data class StarterCatalog(
    val vertical: String,
    val label: String,
    val description: String,
    val products: List<StarterProductPreview> = emptyList()
)

/** `GET /api/onboarding/starter-catalogs`. Prices are 0 unless the currency is MXN. */
@Serializable
data class StarterCatalogsResponse(
    val currency: String,
    @SerialName("prices_included") val pricesIncluded: Boolean,
    val catalogs: List<StarterCatalog>
)

/** Body of `POST /api/onboarding/starter-catalog`. */
@Serializable
data class ApplyStarterCatalogRequest(val vertical: String)

/** Response of `POST /api/onboarding/starter-catalog` (products are refetched via sync). */
@Serializable
data class AppliedStarterCatalog(val vertical: String)

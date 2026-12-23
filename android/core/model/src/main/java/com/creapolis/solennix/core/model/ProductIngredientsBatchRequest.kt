package com.creapolis.solennix.core.model

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

@Serializable
data class ProductIngredientsBatchRequest(
    @SerialName("product_ids") val productIds: List<String>
)

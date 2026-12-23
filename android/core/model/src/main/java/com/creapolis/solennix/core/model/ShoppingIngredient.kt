package com.creapolis.solennix.core.model

/** One ingredient of the event's products: how much the event needs and what is missing. */
data class ShoppingIngredient(
    val inventoryId: String,
    val name: String?,
    val unit: String,
    val required: Double,
    val currentStock: Double,
    val unitCost: Double,
) {
    val toBuy: Double get() = (required - currentStock).coerceAtLeast(0.0)
    val needsToBuy: Boolean get() = toBuy > 0

    companion object {
        /** Same rule as web `aggregateIngredients` and iOS `EventShoppingListView`. */
        fun aggregate(
            recipes: List<ProductIngredient>,
            products: List<EventProduct>,
        ): List<ShoppingIngredient> {
            val quantities = products.groupBy { it.productId }
                .mapValues { (_, lines) -> lines.sumOf { it.quantity } }
            return recipes
                .filter { it.type == InventoryType.INGREDIENT }
                .groupBy { it.inventoryId }
                .map { (inventoryId, uses) ->
                    val first = uses.first()
                    ShoppingIngredient(
                        inventoryId = inventoryId,
                        name = first.ingredientName,
                        unit = first.unit.orEmpty(),
                        required = uses.sumOf { it.quantityRequired * (quantities[it.productId] ?: 0.0) },
                        currentStock = first.currentStock ?: 0.0,
                        unitCost = first.unitCost ?: 0.0,
                    )
                }
                .sortedWith(compareByDescending<ShoppingIngredient> { it.needsToBuy }.thenBy { it.name?.lowercase() })
        }
    }
}

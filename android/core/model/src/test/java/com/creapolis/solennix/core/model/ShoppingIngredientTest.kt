package com.creapolis.solennix.core.model

import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Test

class ShoppingIngredientTest {

    private fun line(productId: String, quantity: Double) =
        EventProduct(eventId = "e1", productId = productId, quantity = quantity, unitPrice = 10.0)

    private fun recipe(
        productId: String, inventoryId: String, required: Double, stock: Double,
        type: InventoryType = InventoryType.INGREDIENT,
    ) = ProductIngredient(
        productId = productId, inventoryId = inventoryId, quantityRequired = required,
        ingredientName = inventoryId, unit = "kg", unitCost = 20.0, type = type, currentStock = stock
    )

    @Test
    fun `adds up every product that uses the ingredient and subtracts the stock`() {
        val result = ShoppingIngredient.aggregate(
            recipes = listOf(recipe("taco", "carne", 0.1, 5.0), recipe("torta", "carne", 0.2, 5.0)),
            products = listOf(line("taco", 100.0), line("torta", 10.0), line("torta", 10.0)),
        ).single()

        assertEquals(14.0, result.required, 1e-9)
        assertEquals(9.0, result.toBuy, 1e-9)
    }

    @Test
    fun `lists what is missing first and leaves equipment and supplies out`() {
        val result = ShoppingIngredient.aggregate(
            recipes = listOf(
                recipe("taco", "aceite", 0.1, 50.0),
                recipe("taco", "tortilla", 2.0, 0.0),
                recipe("taco", "plancha", 1.0, 0.0, InventoryType.EQUIPMENT),
                recipe("taco", "vasos", 1.0, 0.0, InventoryType.SUPPLY),
            ),
            products = listOf(line("taco", 10.0)),
        )

        assertEquals(listOf("tortilla", "aceite"), result.map { it.inventoryId })
        assertEquals(0.0, result.last().toBuy)
    }
}

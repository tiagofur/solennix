package com.creapolis.solennix.feature.events.viewmodel

import androidx.lifecycle.viewModelScope
import com.creapolis.solennix.core.model.EventProduct
import com.creapolis.solennix.core.model.ProductIngredient
import com.creapolis.solennix.core.model.ProductIngredientsBatchRequest
import com.creapolis.solennix.core.model.ShoppingIngredient
import com.creapolis.solennix.core.network.Endpoints
import com.creapolis.solennix.core.network.post
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.launch

/** What the event's products need from the kitchen, for the shopping list. */
sealed interface ShoppingIngredientsState {
    data object Loading : ShoppingIngredientsState
    data object Failed : ShoppingIngredientsState
    data class Loaded(val ingredients: List<ShoppingIngredient>) : ShoppingIngredientsState
}

fun EventDetailViewModel.loadShoppingIngredients(products: List<EventProduct>) {
    shoppingJob?.cancel()
    shoppingJob = viewModelScope.launch {
        val productIds = products.map { it.productId }.filter { it.isNotEmpty() }.distinct()
        if (productIds.isEmpty()) {
            _shoppingIngredients.value = ShoppingIngredientsState.Loaded(emptyList())
            return@launch
        }
        _shoppingIngredients.value = ShoppingIngredientsState.Loading
        _shoppingIngredients.value = try {
            val recipes: List<ProductIngredient> =
                apiService.post(Endpoints.BATCH_INGREDIENTS, ProductIngredientsBatchRequest(productIds))
            ShoppingIngredientsState.Loaded(ShoppingIngredient.aggregate(recipes, products))
        } catch (e: CancellationException) {
            throw e
        } catch (_: Exception) {
            ShoppingIngredientsState.Failed
        }
    }
}

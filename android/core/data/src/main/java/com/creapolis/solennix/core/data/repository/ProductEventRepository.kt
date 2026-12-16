package com.creapolis.solennix.core.data.repository

import com.creapolis.solennix.core.model.ProductEvent
import com.creapolis.solennix.core.model.ProductEventRequest
import com.creapolis.solennix.core.network.ApiService
import com.creapolis.solennix.core.network.Endpoints
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch
import javax.inject.Inject
import javax.inject.Singleton

/**
 * First-party activation beacon. Fire-and-forget on its own scope so the event
 * survives the screen closing right after a share; failures are dropped (the
 * admin funnel just undercounts).
 */
@Singleton
class ProductEventRepository internal constructor(
    private val apiService: ApiService,
    private val scope: CoroutineScope,
) {
    @Inject
    constructor(apiService: ApiService) : this(apiService, CoroutineScope(SupervisorJob() + Dispatchers.IO))

    fun track(event: ProductEvent) {
        scope.launch {
            runCatching { apiService.postBytes(Endpoints.ANALYTICS_EVENTS, ProductEventRequest(event.wireName)) }
        }
    }
}

package com.creapolis.solennix.core.data.repository

import com.creapolis.solennix.core.database.dao.EventDao
import com.creapolis.solennix.core.database.dao.EventItemDao
import com.creapolis.solennix.core.database.entity.asEntity
import com.creapolis.solennix.core.database.entity.asExternalModel
import com.creapolis.solennix.core.database.entity.SyncStatus
import com.creapolis.solennix.core.model.*
import com.creapolis.solennix.core.network.*
import io.ktor.util.reflect.typeInfo
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.map
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import javax.inject.Inject
import javax.inject.Singleton

interface EventRepository {
    fun getEvents(): Flow<List<Event>>
    fun getUpcomingEvents(limit: Int = 5, today: String = java.time.LocalDate.now().toString()): Flow<List<Event>>
    fun getEventCountForMonth(userId: String, monthStart: String, monthEnd: String): Flow<Int>
    suspend fun getEventsByDateRangeFromApi(start: String, end: String): List<Event>
    suspend fun getEvent(id: String): Event?
    fun observeEvent(id: String): Flow<Event?>
    suspend fun getPendingEvents(): List<PendingEvent>
    suspend fun syncEvents()
    suspend fun createEvent(event: Event): Event
    suspend fun updateEvent(event: Event): Event
    suspend fun deleteEvent(id: String)
    suspend fun updateItems(
        eventId: String,
        products: List<EventProduct>,
        extras: List<EventExtra>,
        equipment: List<EventEquipment> = emptyList(),
        supplies: List<EventSupply> = emptyList(),
        staff: List<EventStaffAssignmentPayload> = emptyList()
    )
    fun getEventProducts(eventId: String): Flow<List<EventProduct>>
    fun getEventExtras(eventId: String): Flow<List<EventExtra>>
    suspend fun syncEventItems(eventId: String)

    // Direct API access (bypasses Room cache)
    suspend fun getEventsFromApi(): List<Event>
    suspend fun getEventsFromSearchApi(
        query: String? = null,
        status: String? = null,
        fromDate: String? = null,
        toDate: String? = null
    ): List<Event>
    suspend fun getEventProductsFromApi(eventId: String): List<EventProduct>
    suspend fun getEventEquipmentFromApi(eventId: String): List<EventEquipment>
    suspend fun getEventSuppliesFromApi(eventId: String): List<EventSupply>

    // Equipment and Supplies
    suspend fun getEquipmentConflicts(
        eventDate: String,
        equipmentIds: List<String>,
        excludeEventId: String? = null
    ): List<EquipmentConflict>

    suspend fun getEquipmentAvailability(
        date: String,
        equipmentIds: List<String>,
        excludeEventId: String? = null
    ): List<EquipmentAvailability>

    suspend fun getEquipmentSuggestions(
        productIds: List<String>
    ): List<EquipmentSuggestion>

    suspend fun getSupplySuggestions(
        productIds: List<String>,
        numPeople: Int
    ): List<SupplySuggestion>


    // Photos
    suspend fun getEventPhotos(eventId: String): List<EventPhoto>
    suspend fun uploadImage(bytes: ByteArray, fileName: String, mimeType: String): UploadResponse
    suspend fun uploadEventPhoto(eventId: String, imageUrl: String, caption: String? = null): EventPhoto
    suspend fun deleteEventPhoto(eventId: String, photoId: String)
}

@Singleton
class OfflineFirstEventRepository @Inject constructor(
    private val eventDao: EventDao,
    private val eventItemDao: EventItemDao,
    private val apiService: ApiService
) : EventRepository {

    override fun getEvents(): Flow<List<Event>> =
        eventDao.getEvents().map { it.map { entity -> entity.asExternalModel() } }

    override fun getUpcomingEvents(limit: Int, today: String): Flow<List<Event>> =
        eventDao.getUpcomingEvents(today, limit).map { it.map { entity -> entity.asExternalModel() } }

    override fun getEventCountForMonth(userId: String, monthStart: String, monthEnd: String): Flow<Int> =
        eventDao.getEventCountForMonth(userId, monthStart, monthEnd)

    override suspend fun getEventsByDateRangeFromApi(start: String, end: String): List<Event> =
        apiService.get(Endpoints.EVENTS, mapOf("start" to start, "end" to end))

    override suspend fun getEvent(id: String): Event? =
        eventDao.getEvent(id)?.asExternalModel()

    override fun observeEvent(id: String): Flow<Event?> =
        eventDao.observeEvent(id).map { it?.asExternalModel() }

    override suspend fun getPendingEvents(): List<PendingEvent> =
        eventDao.getPendingEvents().map { cached ->
            PendingEvent(
                event = cached.asExternalModel(),
                action = when (cached.syncStatus) {
                    SyncStatus.PENDING_INSERT -> PendingAction.INSERT
                    SyncStatus.PENDING_UPDATE -> PendingAction.UPDATE
                    SyncStatus.PENDING_DELETE -> PendingAction.DELETE
                    SyncStatus.SYNCED -> PendingAction.UPDATE
                }
            )
        }

    override suspend fun syncEvents() {
        val networkEvents: List<Event> = apiService.get(Endpoints.EVENTS)
        eventDao.syncEvents(networkEvents.map { it.asEntity(SyncStatus.SYNCED) })
    }

    override suspend fun createEvent(event: Event): Event {
        return try {
            val remoteEvent: Event = apiService.post(Endpoints.EVENTS, event)
            // The backend assigns its own id. If a local PENDING_INSERT row exists under
            // the client-generated id (offline create being replayed by SyncWorker), drop
            // it — otherwise it stays pending and is re-POSTed on every sync, creating a
            // duplicate event server-side each time.
            if (remoteEvent.id != event.id) {
                eventDao.getEvent(event.id)?.let { eventDao.deleteEvent(it) }
            }
            eventDao.insertEvents(listOf(remoteEvent.asEntity(SyncStatus.SYNCED)))
            remoteEvent
        } catch (e: Exception) {
            // Only queue offline for network errors. Server errors (400, 409, plan
            // limit, 5xx…) must reach the UI; queuing them would replay a doomed or
            // already-applied request on every sync.
            if (e !is SolennixException.Network) throw e
            val localEvent = event.asEntity(SyncStatus.PENDING_INSERT)
            eventDao.insertEvents(listOf(localEvent))
            event
        }
    }

    override suspend fun updateEvent(event: Event): Event {
        return try {
            val remoteEvent: Event = apiService.put(Endpoints.event(event.id), event)
            eventDao.insertEvents(listOf(remoteEvent.asEntity(SyncStatus.SYNCED)))
            remoteEvent
        } catch (e: Exception) {
            // Only cache locally for network errors (offline).
            // Server errors (400, 404, etc.) must be propagated to UI.
            if (e is SolennixException.Network) {
                val localEvent = event.asEntity(SyncStatus.PENDING_UPDATE)
                eventDao.insertEvents(listOf(localEvent))
                event
            } else {
                throw e
            }
        }
    }

    override suspend fun deleteEvent(id: String) {
        try {
            apiService.delete(Endpoints.event(id))
            val cached = eventDao.getEvent(id)
            if (cached != null) {
                eventDao.deleteEvent(cached)
            }
        } catch (e: Exception) {
            if (e is SolennixException.Auth) throw e
            // Offline support: mark as pending delete
            eventDao.updateSyncStatus(id, SyncStatus.PENDING_DELETE)
        }
    }

    override suspend fun updateItems(
        eventId: String,
        products: List<EventProduct>,
        extras: List<EventExtra>,
        equipment: List<EventEquipment>,
        supplies: List<EventSupply>,
        staff: List<EventStaffAssignmentPayload>
    ) {
        val payload = UpdateItemsPayload(
            products = products.map {
                ProductItemPayload(
                    productId = it.productId,
                    quantity = it.quantity,
                    unitPrice = it.unitPrice,
                    discount = it.discount
                )
            },
            extras = extras.map {
                ExtraItemPayload(
                    description = it.description,
                    cost = it.cost,
                    price = it.price,
                    excludeUtility = it.excludeUtility,
                    includeInChecklist = it.includeInChecklist
                )
            },
            equipment = equipment.map {
                EquipmentItemPayload(
                    inventoryId = it.inventoryId,
                    quantity = it.quantity,
                    notes = it.notes
                )
            },
            supplies = supplies.map {
                SupplyItemPayload(
                    inventoryId = it.inventoryId,
                    quantity = it.quantity,
                    unitCost = it.unitCost,
                    source = it.source.name.lowercase(),
                    excludeCost = it.excludeCost
                )
            },
            staff = staff
        )
        apiService.put<Any>(Endpoints.eventItems(eventId), payload)
        syncEventItems(eventId)
    }

    override fun getEventProducts(eventId: String): Flow<List<EventProduct>> =
        eventItemDao.getProductsByEventId(eventId).map { it.map { it.asExternalModel() } }

    override fun getEventExtras(eventId: String): Flow<List<EventExtra>> =
        eventItemDao.getExtrasByEventId(eventId).map { it.map { it.asExternalModel() } }

    override suspend fun syncEventItems(eventId: String) {
        val products: List<EventProduct> = apiService.get(Endpoints.eventProducts(eventId))
        val extras: List<EventExtra> = apiService.get(Endpoints.eventExtras(eventId))
        eventItemDao.replaceEventItems(
            eventId = eventId,
            products = products.map { it.asEntity() },
            extras = extras.map { it.asEntity() }
        )
    }

    override suspend fun getEventsFromApi(): List<Event> =
        apiService.get(Endpoints.EVENTS)

    override suspend fun getEventsFromSearchApi(
        query: String?,
        status: String?,
        fromDate: String?,
        toDate: String?
    ): List<Event> {
        val params = buildMap {
            query?.let { put("q", it) }
            status?.let { put("status", it) }
            fromDate?.let { put("from", it) }
            toDate?.let { put("to", it) }
        }
        return apiService.get(Endpoints.EVENTS_SEARCH, params)
    }

    override suspend fun getEventProductsFromApi(eventId: String): List<EventProduct> =
        try {
            apiService.get(Endpoints.eventProducts(eventId))
        } catch (_: Exception) {
            emptyList()
        }

    override suspend fun getEventEquipmentFromApi(eventId: String): List<EventEquipment> =
        try {
            apiService.get(Endpoints.eventEquipment(eventId))
        } catch (_: Exception) {
            emptyList()
        }

    override suspend fun getEventSuppliesFromApi(eventId: String): List<EventSupply> =
        try {
            apiService.get(Endpoints.eventSupplies(eventId))
        } catch (_: Exception) {
            emptyList()
        }

    override suspend fun getEquipmentConflicts(
        eventDate: String,
        equipmentIds: List<String>,
        excludeEventId: String?
    ): List<EquipmentConflict> {
        if (equipmentIds.isEmpty()) return emptyList()
        val params = buildMap {
            put("event_date", eventDate)
            put("equipment_ids", equipmentIds.joinToString(","))
            excludeEventId?.let { put("exclude_event_id", it) }
        }
        return apiService.get(Endpoints.EQUIPMENT_CONFLICTS, params)
    }

    override suspend fun getEquipmentAvailability(
        date: String,
        equipmentIds: List<String>,
        excludeEventId: String?
    ): List<EquipmentAvailability> {
        if (equipmentIds.isEmpty()) return emptyList()
        val params = buildMap {
            put("date", date)
            put("inventory_ids", equipmentIds.joinToString(","))
            excludeEventId?.let { put("exclude_event_id", it) }
        }
        return apiService.get(Endpoints.EQUIPMENT_AVAILABILITY, params)
    }

    override suspend fun getEquipmentSuggestions(
        productIds: List<String>
    ): List<EquipmentSuggestion> {
        if (productIds.isEmpty()) return emptyList()
        val params = mapOf("product_ids" to productIds.joinToString(","))
        return apiService.get(Endpoints.EQUIPMENT_SUGGESTIONS, params)
    }

    override suspend fun getSupplySuggestions(
        productIds: List<String>,
        numPeople: Int
    ): List<SupplySuggestion> {
        if (productIds.isEmpty()) return emptyList()
        val params = mapOf(
            "product_ids" to productIds.joinToString(","),
            "num_people" to numPeople.toString()
        )
        return apiService.get(Endpoints.SUPPLY_SUGGESTIONS, params)
    }

    override suspend fun getEventPhotos(eventId: String): List<EventPhoto> {
        return apiService.get(Endpoints.eventPhotos(eventId))
    }

    override suspend fun uploadImage(bytes: ByteArray, fileName: String, mimeType: String): UploadResponse {
        return apiService.upload(Endpoints.UPLOAD_IMAGE, bytes, fileName, mimeType)
    }

    override suspend fun uploadEventPhoto(eventId: String, imageUrl: String, caption: String?): EventPhoto {
        val payload = PhotoPayload(
            url = imageUrl,
            caption = caption
        )
        return apiService.post(Endpoints.eventPhotos(eventId), payload)
    }

    override suspend fun deleteEventPhoto(eventId: String, photoId: String) {
        apiService.delete(Endpoints.eventPhoto(eventId, photoId))
    }
}

@Serializable
data class UpdateItemsPayload(
    val products: List<ProductItemPayload>,
    val extras: List<ExtraItemPayload>,
    val equipment: List<EquipmentItemPayload>,
    val supplies: List<SupplyItemPayload>,
    val staff: List<EventStaffAssignmentPayload> = emptyList()
)

@Serializable
data class ProductItemPayload(
    @SerialName("product_id") val productId: String,
    val quantity: Double,
    @SerialName("unit_price") val unitPrice: Double,
    val discount: Double
)

@Serializable
data class ExtraItemPayload(
    val description: String,
    val cost: Double,
    val price: Double,
    @SerialName("exclude_utility") val excludeUtility: Boolean,
    @SerialName("include_in_checklist") val includeInChecklist: Boolean = true
)

@Serializable
data class EquipmentItemPayload(
    @SerialName("inventory_id") val inventoryId: String,
    val quantity: Int,
    val notes: String? = null
)

@Serializable
data class SupplyItemPayload(
    @SerialName("inventory_id") val inventoryId: String,
    val quantity: Double,
    @SerialName("unit_cost") val unitCost: Double,
    val source: String,
    @SerialName("exclude_cost") val excludeCost: Boolean
)

@Serializable
data class PhotoPayload(
    val url: String,
    val caption: String? = null
)

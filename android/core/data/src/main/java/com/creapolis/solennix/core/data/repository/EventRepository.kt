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
import java.util.concurrent.ConcurrentHashMap
import javax.inject.Inject
import javax.inject.Singleton

interface EventRepository {
    fun getEvents(): Flow<List<Event>>
    fun getUpcomingEvents(limit: Int = 5, today: String = java.time.LocalDate.now().toString()): Flow<List<Event>>
    fun getEventCountForMonth(userId: String, monthStart: String, monthEnd: String): Flow<Int>
    suspend fun getEventsByDateRangeFromApi(start: String, end: String): List<Event>
    suspend fun getEvent(id: String): Event?

    /** Downloads one event and stores it, for events created outside this phone (e.g. a converted request). */
    suspend fun fetchEvent(id: String): Event
    fun observeEvent(id: String): Flow<Event?>
    suspend fun getPendingEvents(): List<PendingEvent>

    /** Sends a change that was queued offline. Throws if it has to stay queued. */
    suspend fun sendPending(pending: PendingEvent)
    suspend fun syncEvents()
    suspend fun createEvent(event: Event): Event
    suspend fun updateEvent(event: Event): Event
    /**
     * Saves an edited event together with its lines. Use this instead of
     * [updateEvent] + [updateItems] whenever the lines may have changed.
     *
     * A null list means "could not be loaded": the server keeps what it has. The
     * server always replaces products and extras, so without them no list is sent.
     */
    suspend fun updateEventWithItems(
        event: Event,
        products: List<EventProduct>?,
        extras: List<EventExtra>?,
        equipment: List<EventEquipment>? = null,
        supplies: List<EventSupply>? = null,
        staff: List<EventStaffAssignmentPayload>? = null
    ): Event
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

    /** Server ids of events created offline, for screens that still hold the local one. */
    private val sentIds = ConcurrentHashMap<String, String>()

    private fun Event.withServerId() = sentIds[id]?.let { copy(id = it) } ?: this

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

    override suspend fun fetchEvent(id: String): Event {
        val remoteEvent: Event = apiService.get(Endpoints.event(id))
        eventDao.insertEvents(listOf(remoteEvent.asEntity(SyncStatus.SYNCED)))
        return remoteEvent
    }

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

    override suspend fun sendPending(pending: PendingEvent) {
        // It may have been edited again since the list was read.
        val row = eventDao.getEvent(pending.event.id) ?: return
        val event = row.asExternalModel()
        when (row.syncStatus) {
            SyncStatus.PENDING_INSERT -> createEvent(event)
            SyncStatus.PENDING_UPDATE -> sendUpdate(event)
            SyncStatus.PENDING_DELETE -> sendDeletion(event.id)
            SyncStatus.SYNCED -> Unit
        }
    }

    /**
     * The row stays queued until everything was accepted. The lines are not sent: they were
     * not saved offline, so the server keeps its own.
     */
    private suspend fun sendUpdate(event: Event) {
        val endpoint = Endpoints.event(event.id)
        apiService.put<Event>(endpoint, EventDetailsPayload(event))
        val saved = try {
            apiService.put<Event>(endpoint, EventTotalsPayload(event))
        } catch (e: SolennixException) {
            // As in [updateEventWithItems]: a refused status must not leave the old total.
            if (e !is SolennixException.Network) {
                try {
                    apiService.put<Event>(endpoint, EventAmountsPayload(event))
                } catch (totalsError: SolennixException) {
                    e.addSuppressed(totalsError)
                }
            }
            throw e
        }
        eventDao.saveSent(event.asEntity(SyncStatus.PENDING_UPDATE), saved.asEntity())
    }

    /** The server may have created [local] even if its answer never arrived. */
    private suspend fun findOnServer(local: Event): Event? = getEventsFromApi().firstOrNull {
        it.clientId == local.clientId &&
            it.eventDate.take(DATE_LENGTH) == local.eventDate.take(DATE_LENGTH) &&
            it.startTime?.take(TIME_LENGTH) == local.startTime?.take(TIME_LENGTH) &&
            it.endTime?.take(TIME_LENGTH) == local.endTime?.take(TIME_LENGTH) &&
            it.serviceType == local.serviceType &&
            it.numPeople == local.numPeople &&
            it.totalAmount == local.totalAmount &&
            it.notes.orEmpty() == local.notes.orEmpty()
    }

    private suspend fun saveCreated(local: Event, remote: Event) {
        sentIds[local.id] = remote.id
        eventDao.saveSent(local.asEntity(SyncStatus.PENDING_INSERT), remote.asEntity())
    }

    /** An event the server does not know yet is still sent as a creation after editing it. */
    private suspend fun queueUpdate(event: Event) {
        val isNew = eventDao.getEvent(event.id)?.syncStatus == SyncStatus.PENDING_INSERT
        val status = if (isNew) SyncStatus.PENDING_INSERT else SyncStatus.PENDING_UPDATE
        eventDao.insertEvents(listOf(event.asEntity(status)))
    }

    override suspend fun syncEvents() {
        val networkEvents: List<Event> = apiService.get(Endpoints.EVENTS)
        eventDao.syncEvents(networkEvents.map { it.asEntity(SyncStatus.SYNCED) })
    }

    override suspend fun createEvent(event: Event): Event {
        // Queued by an earlier attempt of the same form and already sent since.
        sentIds[event.id]?.let { return updateEvent(event.copy(id = it)) }
        val queued = eventDao.getEvent(event.id)
            ?.takeIf { it.syncStatus == SyncStatus.PENDING_INSERT }
            ?.asExternalModel()
        return try {
            val found = queued?.let { findOnServer(it) }
            if (queued != null && found != null) {
                saveCreated(queued, found)
                return if (queued == event) found else updateEvent(event)
            }
            val remoteEvent: Event = apiService.post(Endpoints.EVENTS, event)
            saveCreated(event, remoteEvent)
            remoteEvent
        } catch (e: Exception) {
            // Only queue offline for network errors. Server errors (400, 409, plan
            // limit, 5xx…) must reach the UI; queuing them would replay a doomed or
            // already-applied request on every sync.
            if (e !is SolennixException.Network) throw e
            // A row that only failed to be sent is left alone: it may have changed meanwhile.
            if (queued != event) eventDao.insertEvents(listOf(event.asEntity(SyncStatus.PENDING_INSERT)))
            event
        }
    }

    override suspend fun updateEvent(event: Event): Event {
        @Suppress("NAME_SHADOWING") val event = event.withServerId()
        return try {
            val remoteEvent: Event = apiService.put(Endpoints.event(event.id), event)
            eventDao.insertEvents(listOf(remoteEvent.asEntity(SyncStatus.SYNCED)))
            remoteEvent
        } catch (e: Exception) {
            // Only cache locally for network errors (offline).
            // Server errors (400, 404, etc.) must be propagated to UI.
            if (e is SolennixException.Network) {
                queueUpdate(event)
                event
            } else {
                throw e
            }
        }
    }

    override suspend fun updateEventWithItems(
        event: Event,
        products: List<EventProduct>?,
        extras: List<EventExtra>?,
        equipment: List<EventEquipment>?,
        supplies: List<EventSupply>?,
        staff: List<EventStaffAssignmentPayload>?
    ): Event {
        @Suppress("NAME_SHADOWING") val event = event.withServerId()
        // The server checks total_amount against the lines it has stored, so the
        // totals go after the lines. The status goes last too: completing checks the
        // balance against the new total and confirming deducts the new supplies.
        putEvent(event, EventDetailsPayload(event))
        if (products != null && extras != null) {
            putItems(event.id, products, extras, equipment, supplies, staff)
        }
        val saved = try {
            putEvent(event, EventTotalsPayload(event))
        } catch (e: SolennixException) {
            // The status can be refused (completing with a pending balance, say) when
            // the new lines are already stored. Save the totals without it: with the
            // old total the event could later be completed as fully paid. Without
            // connection the whole event is already queued.
            if (e !is SolennixException.Network) {
                try {
                    putEvent(event, EventAmountsPayload(event))
                    syncEventItems(event.id)
                } catch (totalsError: SolennixException) {
                    e.addSuppressed(totalsError)
                }
            }
            throw e
        }
        syncEventItems(event.id)
        return saved
    }

    /** Sends part of [event]; without connection the whole event is queued, as in [updateEvent]. */
    private suspend fun putEvent(event: Event, body: Any): Event {
        val saved: Event = try {
            apiService.put(Endpoints.event(event.id), body)
        } catch (e: SolennixException.Network) {
            queueUpdate(event)
            throw e
        }
        eventDao.insertEvents(listOf(saved.asEntity(SyncStatus.SYNCED)))
        return saved
    }

    override suspend fun deleteEvent(id: String) {
        @Suppress("NAME_SHADOWING") val id = sentIds[id] ?: id
        try {
            sendDeletion(id)
        } catch (e: SolennixException.Network) {
            // Offline support: UnsentChangesUploader sends it later.
            eventDao.updateSyncStatus(id, SyncStatus.PENDING_DELETE)
        }
    }

    private suspend fun sendDeletion(id: String) {
        apiService.deleteIfPresent(Endpoints.event(id))
        val cached = eventDao.getEvent(id)
        if (cached != null) {
            eventDao.deleteEvent(cached)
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
        putItems(eventId, products, extras, equipment, supplies, staff)
        syncEventItems(eventId)
    }

    private suspend fun putItems(
        eventId: String,
        products: List<EventProduct>,
        extras: List<EventExtra>,
        equipment: List<EventEquipment>?,
        supplies: List<EventSupply>?,
        staff: List<EventStaffAssignmentPayload>?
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
            equipment = equipment?.map {
                EquipmentItemPayload(
                    inventoryId = it.inventoryId,
                    quantity = it.quantity,
                    notes = it.notes
                )
            },
            supplies = supplies?.map {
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

private const val DATE_LENGTH = 10 // yyyy-MM-dd
private const val TIME_LENGTH = 5 // HH:mm

/**
 * Event data without status or totals. No property has a default value: the HTTP
 * client skips defaults, so a cleared field (discount 0, no invoice) would never
 * reach the server.
 */
@Serializable
internal data class EventDetailsPayload(
    @SerialName("client_id") val clientId: String,
    @SerialName("event_date") val eventDate: String,
    @SerialName("start_time") val startTime: String?,
    @SerialName("end_time") val endTime: String?,
    @SerialName("service_type") val serviceType: String,
    @SerialName("num_people") val numPeople: Int,
    val discount: Double,
    @SerialName("discount_type") val discountType: DiscountType,
    @SerialName("requires_invoice") val requiresInvoice: Boolean,
    @SerialName("tax_rate") val taxRate: Double,
    val location: String?,
    val city: String?,
    @SerialName("deposit_percent") val depositPercent: Double?,
    @SerialName("cancellation_days") val cancellationDays: Double?,
    @SerialName("refund_percent") val refundPercent: Double?,
    val notes: String?,
    val currency: String
) {
    constructor(event: Event) : this(
        clientId = event.clientId,
        eventDate = event.eventDate,
        startTime = event.startTime,
        endTime = event.endTime,
        serviceType = event.serviceType,
        numPeople = event.numPeople,
        discount = event.discount,
        discountType = event.discountType,
        requiresInvoice = event.requiresInvoice,
        taxRate = event.taxRate,
        location = event.location,
        city = event.city,
        depositPercent = event.depositPercent,
        cancellationDays = event.cancellationDays,
        refundPercent = event.refundPercent,
        notes = event.notes,
        currency = event.currencyCode
    )
}

/** Sent after the lines. Without default values, so a total of 0 is sent too. */
@Serializable
internal data class EventTotalsPayload(
    val status: EventStatus,
    @SerialName("tax_amount") val taxAmount: Double,
    @SerialName("total_amount") val totalAmount: Double
) {
    constructor(event: Event) : this(event.status, event.taxAmount, event.totalAmount)
}

/** [EventTotalsPayload] without the status, for when the server refuses it. */
@Serializable
internal data class EventAmountsPayload(
    @SerialName("tax_amount") val taxAmount: Double,
    @SerialName("total_amount") val totalAmount: Double
) {
    constructor(event: Event) : this(event.taxAmount, event.totalAmount)
}

/**
 * A null list is left out of the request and the server keeps the stored one. An
 * empty list is sent (it is not the default value) and clears it.
 */
@Serializable
data class UpdateItemsPayload(
    val products: List<ProductItemPayload>,
    val extras: List<ExtraItemPayload>,
    val equipment: List<EquipmentItemPayload>? = null,
    val supplies: List<SupplyItemPayload>? = null,
    val staff: List<EventStaffAssignmentPayload>? = null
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
    // No default: the JSON encoder skips default values and the server reads a missing flag as false.
    @SerialName("include_in_checklist") val includeInChecklist: Boolean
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

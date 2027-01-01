package com.creapolis.solennix.core.data.repository

import com.creapolis.solennix.core.data.creation.KEY_LIFETIME_MS
import com.creapolis.solennix.core.data.creation.newIdempotencyKey
import com.creapolis.solennix.core.database.dao.EventDao
import com.creapolis.solennix.core.database.dao.EventItemDao
import com.creapolis.solennix.core.database.entity.CachedEvent
import com.creapolis.solennix.core.database.entity.asEntity
import com.creapolis.solennix.core.database.entity.asExternalModel
import com.creapolis.solennix.core.database.entity.SyncStatus
import com.creapolis.solennix.core.model.*
import com.creapolis.solennix.core.network.*
import io.ktor.http.ContentType
import io.ktor.http.content.TextContent
import io.ktor.util.reflect.typeInfo
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.encodeToJsonElement
import kotlinx.serialization.json.jsonObject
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

    /** New events still queued only because the server failed: their form showed an error. */
    private val failedCreations = mutableSetOf<String>()

    /** One creation at a time, so the form and the uploader never send the same event twice. */
    private val creating = Mutex()

    private val json = Json { ignoreUnknownKeys = true }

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
        eventDao.getEvent(sentIds[id] ?: id)?.asExternalModel()

    override suspend fun fetchEvent(id: String): Event {
        val remoteEvent: Event = apiService.get(Endpoints.event(sentIds[id] ?: id))
        eventDao.insertEvents(listOf(remoteEvent.asEntity(SyncStatus.SYNCED)))
        return remoteEvent
    }

    override fun observeEvent(id: String): Flow<Event?> =
        eventDao.observeEvent(sentIds[id] ?: id).map { it?.asExternalModel() }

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
        when (row.syncStatus) {
            SyncStatus.PENDING_INSERT -> sendQueuedCreation(row.id)
            SyncStatus.PENDING_UPDATE -> sendUpdate(row)
            SyncStatus.PENDING_DELETE -> sendDeletion(row.id)
            SyncStatus.SYNCED -> Unit
        }
    }

    /** Creates on the server an event that was queued offline, unless it was already sent. */
    private suspend fun sendQueuedCreation(id: String) = creating.withLock {
        eventDao.getEvent(id)?.takeIf { it.syncStatus == SyncStatus.PENDING_INSERT }?.let { sendCreation(it) }
    }

    private suspend fun sendCreation(queued: CachedEvent): Event {
        val event = queued.asExternalModel()
        val next = if (queued.hasCurrentKey()) {
            createOnServer(queued, event)
        } else {
            // No key tells whether the server has it.
            val found = getEventsFromApi().firstOrNull { it.id !in sentIds.values && it.looksLike(queued.triedCreation()) }
            if (found != null) saveCreated(queued, found) else createOnServer(queued.withCurrentKey(event), event)
        }
        return if (next.syncStatus == SyncStatus.PENDING_UPDATE) sendUpdate(next) else next.asExternalModel()
    }

    /** False if an earlier version queued the event, or if the server may have forgotten the key. */
    private fun CachedEvent.hasCurrentKey() = idempotencyKey != null && sentAs != null &&
        System.currentTimeMillis() - (idempotencyKeyAt ?: 0) < KEY_LIFETIME_MS

    /** An old key is kept, with its data, because the server may still know it. */
    private suspend fun CachedEvent.withCurrentKey(event: Event) = copy(
        sentAs = sentAs.takeIf { idempotencyKey != null } ?: json.encodeToString(event),
        idempotencyKey = idempotencyKey ?: newIdempotencyKey(),
        idempotencyKeyAt = System.currentTimeMillis()
    ).storeCreation()

    /** Stored before sending: the app may be closed before the answer arrives. */
    private suspend fun CachedEvent.storeCreation() = also {
        eventDao.updateCreation(id, sentAs, idempotencyKey, idempotencyKeyAt)
    }

    /** Sends the original data. If the server does not accept it, sends [event], the edited one. */
    private suspend fun createOnServer(queued: CachedEvent, event: Event): CachedEvent {
        var row = queued
        val answer = try {
            postCreation(row)
        } catch (e: SolennixException) {
            if (!e.isDataRefused || row.isSentAs(event)) throw e
            // Nothing was created, so the key is still free.
            row = row.copy(sentAs = json.encodeToString(event)).storeCreation()
            postCreation(row)
        }
        if (!answer.isRepeated) return saveCreated(row, answer.record)
        // What was answered then may be out of date.
        val id = answer.record.id
        val current = apiService.findCreated<Event>(Endpoints.event(id), Endpoints.EVENTS) { it.id == id }
        if (current != null) return saveCreated(row, current)
        // Deleted there while it was still queued here, for example because it was listed twice.
        // Its key is used up, and the original data no longer matters.
        row = row.copy(
            sentAs = json.encodeToString(event),
            idempotencyKey = newIdempotencyKey(),
            idempotencyKeyAt = System.currentTimeMillis()
        ).storeCreation()
        return saveCreated(row, postCreation(row).record)
    }

    private suspend fun postCreation(row: CachedEvent): Created<Event> =
        apiService.create(Endpoints.EVENTS, checkNotNull(row.sentAs), checkNotNull(row.idempotencyKey))

    /** Returns the row that replaces [local]: still pending if it was edited after being sent. */
    private suspend fun saveCreated(local: CachedEvent, server: Event): CachedEvent {
        val next = if (local.isSentAs(local.asExternalModel())) {
            server.asEntity()
        } else {
            local.withoutCreation().copy(id = server.id, syncStatus = SyncStatus.PENDING_UPDATE)
        }
        sentIds[local.id] = server.id
        eventDao.saveSent(local, next)
        return next
    }

    /** What the server may have received. Rows of earlier versions only have their content. */
    private fun CachedEvent.triedCreation(): Event = sentAs?.let { json.decodeFromString<Event>(it) } ?: asExternalModel()

    private fun CachedEvent.isSentAs(event: Event) = triedCreation().copy(userId = event.userId) == event

    /**
     * Sends an edit in one request, so the server accepts all of it or nothing and the row stays
     * queued until then. The lines are not sent: they were not saved offline, and the server keeps its own.
     */
    private suspend fun sendUpdate(row: CachedEvent): Event {
        val event = row.asExternalModel()
        val body = JsonObject(
            json.encodeToJsonElement(EventDetailsPayload(event)).jsonObject +
                json.encodeToJsonElement(EventTotalsPayload(event)).jsonObject
        )
        val saved: Event = apiService.put(
            Endpoints.event(event.id),
            TextContent(body.toString(), ContentType.Application.Json)
        )
        eventDao.saveSent(row, saved.asEntity())
        return saved
    }

    /** An event the server may not know yet is still sent as a creation after editing it. */
    private suspend fun queueUpdate(edited: Event) {
        val event = edited.withServerId()
        eventDao.replace(event.id) { row ->
            if (row?.syncStatus == SyncStatus.PENDING_INSERT) {
                event.asEntity(SyncStatus.PENDING_INSERT).copy(
                    sentAs = row.sentAs ?: json.encodeToString(row.asExternalModel()),
                    idempotencyKey = row.idempotencyKey,
                    idempotencyKeyAt = row.idempotencyKeyAt
                )
            } else {
                event.asEntity(SyncStatus.PENDING_UPDATE)
            }
        }
    }

    /** The event under its server id, creating it first if it was still queued. */
    private suspend fun Event.readyToUpdate(): Event {
        if (eventDao.getEvent(id)?.syncStatus == SyncStatus.PENDING_INSERT) {
            // Queued first: what the server has to accept is the edited version.
            queueUpdate(this)
            try {
                sendQueuedCreation(id)
            } catch (e: SolennixException.Network) {
                // It stays queued.
            }
        }
        return withServerId()
    }

    override suspend fun syncEvents() {
        val networkEvents: List<Event> = apiService.get(Endpoints.EVENTS)
        eventDao.syncEvents(networkEvents.map { it.asEntity(SyncStatus.SYNCED) })
    }

    override suspend fun createEvent(event: Event): Event = creating.withLock {
        // Queued by an earlier attempt of the same form and already sent since.
        sentIds[event.id]?.let { return updateEvent(event.copy(id = it)) }
        val isQueued = eventDao.getEvent(event.id)?.syncStatus == SyncStatus.PENDING_INSERT
        if (isQueued) {
            queueUpdate(event)
        } else {
            // Queued before sending it, also when online: the app may be closed before the answer arrives.
            eventDao.insertEvents(
                listOf(
                    event.asEntity(SyncStatus.PENDING_INSERT).copy(
                        sentAs = json.encodeToString(event),
                        idempotencyKey = newIdempotencyKey(),
                        idempotencyKeyAt = System.currentTimeMillis()
                    )
                )
            )
        }
        val row = checkNotNull(eventDao.getEvent(event.id))
        try {
            sendCreation(row)
        } catch (e: SolennixException.Network) {
            // The form reports it as saved, so from here on a refusal does not delete it.
            failedCreations -= row.id
            event.withServerId()
        } catch (e: SolennixException) {
            // A new event the server refused (400, 409, plan limit…) is not kept: sending it again
            // would fail again. After a 5xx the server may have it, so it stays queued with its key
            // until the server accepts or refuses it. The screen shows the error in all cases.
            val isRefused = if (isQueued) row.id in failedCreations && e.isDataRefused else !e.isResultUnknown
            if (isRefused) {
                failedCreations -= row.id
                eventDao.getEvent(row.id)?.takeIf { it.asExternalModel() == row.asExternalModel() }
                    ?.let { eventDao.deleteEvent(it) }
            } else if (!isQueued) {
                failedCreations += row.id
            }
            throw e
        }
    }

    override suspend fun updateEvent(event: Event): Event {
        @Suppress("NAME_SHADOWING") val event = event.readyToUpdate()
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
        @Suppress("NAME_SHADOWING") val event = event.readyToUpdate()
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
        if (eventDao.getEvent(id)?.syncStatus == SyncStatus.PENDING_INSERT) {
            // Waits for a creation being sent: until it ends, the server id is unknown.
            creating.withLock {
                val queued = eventDao.getEvent(id)?.takeIf { it.syncStatus == SyncStatus.PENDING_INSERT }
                if (queued != null) {
                    // If the server has it, the next download brings it back to be deleted there.
                    // An event is never deleted from the server just because it looks the same.
                    eventDao.deleteEvent(queued)
                    return
                }
            }
        }
        deleteOrQueue(sentIds[id] ?: id)
    }

    private suspend fun deleteOrQueue(id: String) {
        try {
            sendDeletion(id)
        } catch (e: SolennixException.Network) {
            // Offline support: UnsentChangesUploader sends it later.
            eventDao.updateSyncStatus(id, SyncStatus.PENDING_DELETE)
        }
    }

    private suspend fun sendDeletion(id: String) {
        apiService.deleteIfPresent(Endpoints.event(id))
        eventDao.getEvent(id)?.let { eventDao.deleteEvent(it) }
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

/**
 * Event data without status or totals. The properties have no default value: the HTTP
 * client skips defaults, so a cleared field (discount 0, no invoice) would never
 * reach the server. An unknown currency is the exception: the server keeps its own.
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
    val currency: String? = null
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
        currency = event.currency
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

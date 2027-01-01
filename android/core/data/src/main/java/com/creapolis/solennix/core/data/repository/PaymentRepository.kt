package com.creapolis.solennix.core.data.repository

import com.creapolis.solennix.core.data.creation.RecordCreator
import com.creapolis.solennix.core.data.creation.create
import androidx.paging.Pager
import androidx.paging.PagingConfig
import androidx.paging.PagingData
import kotlin.math.roundToInt
import com.creapolis.solennix.core.data.paging.RemotePagingSource
import com.creapolis.solennix.core.database.dao.PaymentDao
import com.creapolis.solennix.core.database.entity.asEntity
import com.creapolis.solennix.core.database.entity.asExternalModel
import com.creapolis.solennix.core.model.CreatePaymentRequest
import com.creapolis.solennix.core.model.PaginatedResponse
import com.creapolis.solennix.core.model.Payment
import com.creapolis.solennix.core.network.ApiService
import com.creapolis.solennix.core.network.SolennixException
import com.creapolis.solennix.core.network.get
import com.creapolis.solennix.core.network.put
import com.creapolis.solennix.core.network.Endpoints
import io.ktor.util.reflect.typeInfo
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.map
import javax.inject.Inject
import javax.inject.Singleton

interface PaymentRepository {
    fun getPayments(): Flow<List<Payment>>
    fun getPaymentsByEventId(eventId: String): Flow<List<Payment>>
    suspend fun getPayment(id: String): Payment?
    suspend fun syncPayments()
    suspend fun syncPaymentsByEventId(eventId: String)
    suspend fun createPayment(payment: Payment): Payment
    suspend fun updatePayment(payment: Payment): Payment
    suspend fun deletePayment(id: String)

    /**
     * Returns a [PagingData] stream that loads payment pages directly from
     * the remote API using server-side pagination.
     */
    fun getPaymentsRemotePaging(
        sort: String = "payment_date",
        order: String = "desc",
        eventId: String? = null
    ): Flow<PagingData<Payment>>
}

@Singleton
class OfflineFirstPaymentRepository @Inject constructor(
    private val paymentDao: PaymentDao,
    private val apiService: ApiService,
    private val recordCreator: RecordCreator
) : PaymentRepository {

    override fun getPayments(): Flow<List<Payment>> =
        paymentDao.getPayments().map { it.map { entity -> entity.asExternalModel() } }

    override fun getPaymentsByEventId(eventId: String): Flow<List<Payment>> =
        paymentDao.getPaymentsByEventId(eventId).map { it.map { entity -> entity.asExternalModel() } }

    override suspend fun getPayment(id: String): Payment? {
        val cachedPayment = paymentDao.getPayment(id)?.asExternalModel()
        if (cachedPayment != null) {
            return cachedPayment
        }

        val networkPayment: Payment = apiService.get(Endpoints.payment(id))
        paymentDao.insertPayments(listOf(networkPayment.asEntity()))
        return networkPayment
    }

    override suspend fun syncPayments() {
        val networkPayments: List<Payment> = apiService.get(Endpoints.PAYMENTS)
        paymentDao.insertPayments(networkPayments.map { it.asEntity() })
    }

    override suspend fun syncPaymentsByEventId(eventId: String) {
        val networkPayments: List<Payment> = apiService.get(Endpoints.PAYMENTS, mapOf("event_id" to eventId))
        paymentDao.insertPayments(networkPayments.map { it.asEntity() })
    }

    override suspend fun createPayment(payment: Payment): Payment {
        // Round to 2 decimal places to avoid sub-cent floating-point noise that
        // causes the backend to reject the request with 400.
        val roundedAmount = (payment.amount * 100).roundToInt() / 100.0
        val request = CreatePaymentRequest(
            eventId = payment.eventId,
            userId = payment.userId,
            amount = roundedAmount,
            paymentDate = payment.paymentDate,
            paymentMethod = payment.paymentMethod,
            notes = payment.notes
        )
        // Without an id, the dialog closed before the answer and only the content identifies a retry.
        val networkPayment: Payment = recordCreator.create(
            Endpoints.PAYMENTS, payment.id.ifBlank { null }, request,
            find = { old ->
                apiService.findCreated(
                    Endpoints.payment(old.id), Endpoints.PAYMENTS, mapOf("event_id" to old.eventId)
                ) { it.id == old.id }
            },
            edit = {
                updatePayment(
                    it.copy(
                        amount = roundedAmount,
                        paymentDate = payment.paymentDate,
                        paymentMethod = payment.paymentMethod,
                        notes = payment.notes
                    )
                )
            }
        )
        paymentDao.insertPayments(listOf(networkPayment.asEntity()))
        return networkPayment
    }

    override suspend fun updatePayment(payment: Payment): Payment {
        val networkPayment: Payment = apiService.put(Endpoints.payment(payment.id), payment)
        paymentDao.insertPayments(listOf(networkPayment.asEntity()))
        return networkPayment
    }

    override suspend fun deletePayment(id: String) {
        try {
            apiService.delete(Endpoints.payment(id))
            val cached = paymentDao.getPayment(id)
            if (cached != null) {
                paymentDao.deletePayment(cached)
            }
        } catch (e: Exception) {
            if (e is SolennixException.Auth) throw e
            throw e
        }
    }

    override fun getPaymentsRemotePaging(
        sort: String,
        order: String,
        eventId: String?
    ): Flow<PagingData<Payment>> {
        val params = buildMap {
            put("sort", sort)
            put("order", order)
            if (!eventId.isNullOrBlank()) put("event_id", eventId)
        }
        return Pager(
            config = PagingConfig(
                pageSize = 20,
                enablePlaceholders = true
            ),
            pagingSourceFactory = {
                RemotePagingSource<Payment>(
                    apiService = apiService,
                    endpoint = Endpoints.PAYMENTS,
                    params = params,
                    typeInfo = typeInfo<PaginatedResponse<Payment>>(),
                    pageSize = 20
                )
            }
        ).flow
    }
}

package com.creapolis.solennix.core.designsystem.component

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import java.util.UUID

/**
 * The payment form of a screen, kept by its view model. Each opening records one payment at most:
 * it cannot be saved while it is being sent, nor once it is confirmed.
 */
class PaymentFormState {
    private var id = ""

    var isOpen by mutableStateOf(false)
        private set
    var initialAmount by mutableStateOf<Double?>(null)
        private set
    var isSaving by mutableStateOf(false)
        private set
    var error by mutableStateOf<String?>(null)
        private set

    /** Returns false, and opens nothing, while a payment is being sent. */
    fun open(initialAmount: Double? = null): Boolean {
        if (isSaving) return false
        id = UUID.randomUUID().toString()
        this.initialAmount = initialAmount
        error = null
        isOpen = true
        return true
    }

    /** Returns false, and closes nothing, while a payment is being sent: its result belongs to this form. */
    fun dismiss(): Boolean {
        if (isSaving) return false
        isOpen = false
        return true
    }

    /**
     * Call it before launching the request, so that a second tap finds the form busy.
     *
     * @return the id of the payment, the same in every attempt from this opening, or null if this
     *   form cannot be saved now.
     */
    fun startSaving(): String? {
        if (!isOpen || isSaving) return null
        isSaving = true
        error = null
        return id
    }

    fun onSaved() {
        isSaving = false
        isOpen = false
    }

    /** Leaves the form open with its data. */
    fun onFailed(message: String) {
        isSaving = false
        error = message
    }
}

package com.creapolis.solennix.core.designsystem.component

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.CalendarToday
import androidx.compose.material3.DatePicker
import androidx.compose.material3.DatePickerDialog
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberDatePickerState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.SheetValue
import androidx.compose.material3.rememberModalBottomSheetState
import com.creapolis.solennix.core.designsystem.theme.Spacing
import com.creapolis.solennix.core.designsystem.R
import com.creapolis.solennix.core.designsystem.util.adaptiveSheetPadding
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneOffset
import kotlin.math.roundToLong
import com.creapolis.solennix.core.model.extensions.DecimalInput

/**
 * How much a payment exceeds the event's balance, in cents precision; 0 when it
 * fits. A settled or overpaid event has no balance left, never a negative one.
 */
internal fun overpaymentExcess(amount: Double, balance: Double): Double {
    fun cents(value: Double) = (value * 100).roundToLong()
    return (cents(amount) - cents(balance.coerceAtLeast(0.0))).coerceAtLeast(0) / 100.0
}

/**
 * @param remaining the event's pending balance. A larger payment asks for
 * confirmation before [onConfirm] is called.
 * @param formatAmount formats money in the event's currency.
 * @param isSaving the payment is being sent: it cannot be confirmed again and the form stays open.
 * @param errorMessage shown inside the form, which covers the screen's own messages.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun PaymentModal(
    remaining: Double,
    formatAmount: (Double) -> String,
    initialAmount: Double? = null,
    title: String? = null,
    confirmLabel: String? = null,
    isSaving: Boolean = false,
    errorMessage: String? = null,
    onDismiss: () -> Unit,
    onConfirm: (Double, String, String, String) -> Unit
) {
    val modalTitle = title ?: stringResource(R.string.payment_modal_title)
    val modalConfirmLabel = confirmLabel ?: stringResource(R.string.payment_modal_confirm)
    val prefillAmount = initialAmount ?: if (remaining > 0) remaining else null
    var amount by remember { mutableStateOf(DecimalInput.text(prefillAmount)) }
    var amountHasError by remember { mutableStateOf(false) }
    var method by remember { mutableStateOf("cash") }
    var notes by remember { mutableStateOf("") }
    var paymentDate by remember { mutableStateOf(LocalDate.now().toString()) }
    var showDatePicker by remember { mutableStateOf(false) }
    // Amount waiting for the user to confirm that it exceeds the balance.
    var overpaidAmount by remember { mutableStateOf<Double?>(null) }
    val focusManager = LocalFocusManager.current
    val datePickerState = rememberDatePickerState(
        // The picker works in UTC days; the current instant is already tomorrow in the evening.
        initialSelectedDateMillis = LocalDate.now().atStartOfDay(ZoneOffset.UTC).toInstant().toEpochMilli()
    )

    val currentIsSaving by rememberUpdatedState(isSaving)
    val sheetState = rememberModalBottomSheetState(
        skipPartiallyExpanded = true,
        // Remembered because a new lambda would create the sheet again.
        confirmValueChange = remember { { value -> value != SheetValue.Hidden || !currentIsSaving } }
    )
    fun confirm(amt: Double) {
        // A tap while the sheet slides away must not send a payment from a closed form.
        if (sheetState.targetValue != SheetValue.Hidden) onConfirm(amt, method, notes, paymentDate)
    }

    if (showDatePicker) {
        DatePickerDialog(
            onDismissRequest = { showDatePicker = false },
            confirmButton = {
                TextButton(onClick = {
                    datePickerState.selectedDateMillis?.let { millis ->
                        val instant = Instant.ofEpochMilli(millis)
                        paymentDate = instant.atZone(ZoneOffset.UTC).toLocalDate().toString()
                    }
                    showDatePicker = false
                }) {
                    Text(stringResource(R.string.common_accept))
                }
            },
            dismissButton = {
                TextButton(onClick = { showDatePicker = false }) {
                    Text(stringResource(R.string.common_cancel))
                }
            }
        ) {
            DatePicker(state = datePickerState)
        }
    }

    overpaidAmount?.let { amt ->
        AlertDialog(
            onDismissRequest = { overpaidAmount = null },
            title = { Text(stringResource(R.string.payment_overpayment_title)) },
            text = {
                Text(
                    stringResource(
                        R.string.payment_overpayment_message,
                        formatAmount(remaining.coerceAtLeast(0.0)),
                        formatAmount(overpaymentExcess(amt, remaining))
                    )
                )
            },
            confirmButton = {
                TextButton(onClick = {
                    overpaidAmount = null
                    confirm(amt)
                }) {
                    Text(stringResource(R.string.payment_overpayment_confirm))
                }
            },
            dismissButton = {
                TextButton(onClick = { overpaidAmount = null }) {
                    Text(stringResource(R.string.payment_overpayment_correct))
                }
            }
        )
    }

    ModalBottomSheet(
        onDismissRequest = { if (!isSaving) onDismiss() },
        sheetState = sheetState
    ) {
        Column(
            modifier = Modifier
                .verticalScroll(rememberScrollState())
                .padding(adaptiveSheetPadding())
                .fillMaxWidth()
        ) {
            Text(modalTitle, style = MaterialTheme.typography.titleLarge)
            Spacer(modifier = Modifier.height(Spacing.md))

            OutlinedTextField(
                value = amount,
                onValueChange = {
                    amount = it
                    amountHasError = false
                },
                label = { Text(stringResource(R.string.payment_modal_amount)) },
                singleLine = true,
                isError = amountHasError,
                supportingText = if (amountHasError) {
                    { Text(stringResource(R.string.payment_modal_amount_invalid)) }
                } else null,
                keyboardOptions = KeyboardOptions(
                    keyboardType = KeyboardType.Decimal,
                    imeAction = ImeAction.Done
                ),
                keyboardActions = KeyboardActions(onDone = { focusManager.clearFocus() }),
                modifier = Modifier.fillMaxWidth()
            )
            Spacer(modifier = Modifier.height(Spacing.md))

            OutlinedTextField(
                value = paymentDate,
                onValueChange = {},
                label = { Text(stringResource(R.string.payment_modal_date)) },
                readOnly = true,
                trailingIcon = {
                    IconButton(onClick = { showDatePicker = true }) {
                        Icon(Icons.Default.CalendarToday, contentDescription = stringResource(R.string.payment_modal_select_date_a11y))
                    }
                },
                modifier = Modifier
                    .fillMaxWidth()
                    .clickable { showDatePicker = true }
            )
            Spacer(modifier = Modifier.height(Spacing.md))

            Text(stringResource(R.string.payment_modal_method), style = MaterialTheme.typography.labelMedium)
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(vertical = Spacing.sm),
                horizontalArrangement = Arrangement.spacedBy(Spacing.sm)
            ) {
                listOf(
                    "cash" to stringResource(R.string.payment_method_cash),
                    "transfer" to stringResource(R.string.payment_method_transfer),
                    "card" to stringResource(R.string.payment_method_card)
                ).forEach { (key, label) ->
                    FilterChip(
                        selected = method == key,
                        onClick = { method = key },
                        label = { Text(label) }
                    )
                }
            }
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(bottom = Spacing.sm),
                horizontalArrangement = Arrangement.spacedBy(Spacing.sm)
            ) {
                listOf(
                    "check" to stringResource(R.string.payment_method_check),
                    "other" to stringResource(R.string.payment_method_other)
                ).forEach { (key, label) ->
                    FilterChip(
                        selected = method == key,
                        onClick = { method = key },
                        label = { Text(label) }
                    )
                }
            }

            OutlinedTextField(
                value = notes,
                onValueChange = { notes = it },
                label = { Text(stringResource(R.string.payment_modal_notes_optional)) },
                modifier = Modifier.fillMaxWidth()
            )
            if (errorMessage != null) {
                Spacer(modifier = Modifier.height(Spacing.md))
                Text(
                    errorMessage,
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.error,
                    modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite }
                )
            }
            Spacer(modifier = Modifier.height(Spacing.xl))

            PremiumButton(
                text = modalConfirmLabel,
                onClick = {
                    val amt = DecimalInput.parse(amount)
                    when {
                        amt == null || amt <= 0 -> amountHasError = true
                        overpaymentExcess(amt, remaining) > 0 -> overpaidAmount = amt
                        else -> confirm(amt)
                    }
                },
                isLoading = isSaving,
                modifier = Modifier.fillMaxWidth()
            )
            Spacer(modifier = Modifier.height(Spacing.xxl))
        }
    }
}

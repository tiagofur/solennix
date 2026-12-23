package com.creapolis.solennix.feature.requests.ui

import android.content.Intent
import android.net.Uri
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DatePicker
import androidx.compose.material3.DatePickerDialog
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberDatePickerState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.creapolis.solennix.core.designsystem.component.SolennixTopAppBar
import com.creapolis.solennix.core.designsystem.theme.SolennixTheme
import com.creapolis.solennix.core.designsystem.util.HapticFeedbackType
import com.creapolis.solennix.core.designsystem.util.rememberHapticFeedback
import com.creapolis.solennix.core.model.PublicRequest
import com.creapolis.solennix.core.model.extensions.DecimalInput
import com.creapolis.solennix.feature.requests.R
import com.creapolis.solennix.feature.requests.viewmodel.RequestsInboxViewModel
import java.time.LocalDate
import java.time.format.DateTimeFormatter
import java.time.format.FormatStyle

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun RequestDetailScreen(
    requestId: String,
    viewModel: RequestsInboxViewModel,
    onNavigateBack: () -> Unit,
    onOpenEvent: (String) -> Unit = {}
) {
    val uiState by viewModel.uiState.collectAsStateWithLifecycle()
    val snackbarHostState = remember { SnackbarHostState() }
    val haptic = rememberHapticFeedback()
    val context = LocalContext.current
    var showRespond by remember { mutableStateOf(false) }
    var showDecline by remember { mutableStateOf(false) }
    var showConvert by remember { mutableStateOf(false) }
    var amountText by remember { mutableStateOf("") }
    var currencyText by remember { mutableStateOf("MXN") }
    var validUntilText by remember { mutableStateOf(RequestsInboxViewModel.defaultValidUntil()) }
    var inclusionsText by remember { mutableStateOf("") }
    var messageText by remember { mutableStateOf("") }
    var declineReason by remember { mutableStateOf("") }

    LaunchedEffect(requestId) {
        viewModel.loadDetail(requestId)
    }
    LaunchedEffect(uiState.convertedEventId) {
        val eventId = uiState.convertedEventId ?: return@LaunchedEffect
        viewModel.clearConvertedEventId()
        onOpenEvent(eventId)
    }
    LaunchedEffect(uiState.actionSuccess) {
        uiState.actionSuccess?.let {
            snackbarHostState.showSnackbar(it)
            haptic(HapticFeedbackType.SUCCESS)
            viewModel.clearActionMessages()
            showRespond = false
            showDecline = false
            showConvert = false
        }
    }
    LaunchedEffect(uiState.actionError) {
        uiState.actionError?.let {
            snackbarHostState.showSnackbar(it)
            viewModel.clearActionMessages()
        }
    }

    Scaffold(
        topBar = {
            SolennixTopAppBar(
                title = { Text(stringResource(R.string.requests_detail_title)) },
                navigationIcon = {
                    IconButton(onClick = onNavigateBack) {
                        Icon(
                            Icons.AutoMirrored.Filled.ArrowBack,
                            contentDescription = stringResource(R.string.requests_inbox_back)
                        )
                    }
                }
            )
        },
        snackbarHost = { SnackbarHost(snackbarHostState) }
    ) { padding ->
        when {
            uiState.isLoadingDetail && uiState.detail?.request?.id != requestId -> {
                Column(
                    modifier = Modifier
                        .fillMaxSize()
                        .padding(padding),
                    verticalArrangement = Arrangement.Center,
                    horizontalAlignment = Alignment.CenterHorizontally
                ) {
                    CircularProgressIndicator()
                }
            }
            uiState.detail?.request?.id == requestId -> {
                val detail = uiState.detail!!
                val request = detail.request
                Column(
                    modifier = Modifier
                        .fillMaxSize()
                        .padding(padding)
                        .verticalScroll(rememberScrollState())
                        .padding(16.dp),
                    verticalArrangement = Arrangement.spacedBy(16.dp)
                ) {
                    request.dateConflict?.let { conflict ->
                        Card(
                            colors = CardDefaults.cardColors(
                                containerColor = SolennixTheme.colors.warning.copy(alpha = 0.12f)
                            ),
                            border = BorderStroke(1.dp, SolennixTheme.colors.warning.copy(alpha = 0.4f)),
                            modifier = Modifier.fillMaxWidth()
                        ) {
                            Column(
                                modifier = Modifier.padding(12.dp),
                                verticalArrangement = Arrangement.spacedBy(4.dp)
                            ) {
                                if (conflict.eventsCount > 0) {
                                    Text(
                                        text = stringResource(R.string.requests_conflict_events, conflict.eventsCount),
                                        style = MaterialTheme.typography.bodyMedium,
                                        fontWeight = FontWeight.SemiBold
                                    )
                                }
                                if (conflict.isUnavailable) {
                                    Text(
                                        text = conflict.unavailableReason?.takeIf { it.isNotBlank() }?.let {
                                            stringResource(R.string.requests_conflict_unavailable_reason, it)
                                        } ?: stringResource(R.string.requests_conflict_unavailable),
                                        style = MaterialTheme.typography.bodySmall
                                    )
                                }
                            }
                        }
                    }

                    SectionTitle(stringResource(R.string.requests_section_contact))
                    LabeledRow(stringResource(R.string.requests_field_email), request.contactEmail)
                    request.contactPhone?.takeIf { it.isNotBlank() }?.let {
                        LabeledRow(stringResource(R.string.requests_field_phone), it)
                    }
                    request.contactName?.takeIf { it.isNotBlank() }?.let {
                        LabeledRow(stringResource(R.string.requests_field_name), it)
                    }

                    val eventType = request.eventType?.takeIf { it.isNotBlank() }?.let { eventTypeLabel(it) }
                    SectionTitle(stringResource(R.string.requests_section_event))
                    LabeledRow(
                        stringResource(R.string.requests_field_type),
                        eventType ?: stringResource(R.string.requests_fallback_event)
                    )
                    request.eventDate?.takeIf { it.isNotBlank() }?.let {
                        LabeledRow(stringResource(R.string.requests_field_date), it)
                    }
                    request.location?.takeIf { it.isNotBlank() }?.let {
                        LabeledRow(stringResource(R.string.requests_field_location), it)
                    }
                    request.guestCount?.let {
                        LabeledRow(stringResource(R.string.requests_field_guests), it.toString())
                    }
                    request.budget?.let {
                        LabeledRow(
                            stringResource(R.string.requests_field_budget),
                            "${it.toInt()} ${request.currency}"
                        )
                    }
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Text(
                            stringResource(R.string.requests_field_status),
                            color = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                        StatusChip(status = request.status)
                    }

                    if (request.services.isNotEmpty()) {
                        SectionTitle(stringResource(R.string.requests_section_services))
                        request.services.forEach { service ->
                            LabeledRow(
                                service.name,
                                service.price?.let { it.toInt().toString() }.orEmpty()
                            )
                        }
                    }

                    request.message?.takeIf { it.isNotBlank() }?.let { msg ->
                        SectionTitle(stringResource(R.string.requests_section_message))
                        Text(msg, style = MaterialTheme.typography.bodyMedium)
                    }

                    if (detail.responses.isNotEmpty()) {
                        SectionTitle(stringResource(R.string.requests_section_responses))
                        detail.responses.forEach { response ->
                            Text(
                                "${response.quoteAmount.toInt()} ${response.currency}",
                                style = MaterialTheme.typography.titleMedium,
                                fontWeight = FontWeight.SemiBold
                            )
                            response.message?.takeIf { it.isNotBlank() }?.let {
                                Text(it, style = MaterialTheme.typography.bodySmall)
                            }
                            Text(
                                response.createdAt,
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                            Spacer(Modifier.height(8.dp))
                        }
                    }

                    if (canAct(request) || request.eventId != null || !request.contactPhone.isNullOrBlank() || request.contactEmail.isNotBlank()) {
                        HorizontalDivider()
                        SectionTitle(stringResource(R.string.requests_section_actions))
                        if (request.status == "pending" || request.status == "info_requested") {
                            Button(
                                onClick = { showRespond = true },
                                enabled = !uiState.actionInFlight,
                                modifier = Modifier.fillMaxWidth()
                            ) {
                                Text(stringResource(R.string.requests_action_respond))
                            }
                            if (request.status == "pending") {
                                OutlinedButton(
                                    onClick = { viewModel.requestInfo(request.id) },
                                    enabled = !uiState.actionInFlight,
                                    modifier = Modifier.fillMaxWidth()
                                ) {
                                    Text(stringResource(R.string.requests_action_request_info))
                                }
                            }
                            OutlinedButton(
                                onClick = { showDecline = true },
                                enabled = !uiState.actionInFlight,
                                modifier = Modifier.fillMaxWidth(),
                                colors = ButtonDefaults.outlinedButtonColors(
                                    contentColor = SolennixTheme.colors.error
                                )
                            ) {
                                Text(stringResource(R.string.requests_action_decline))
                            }
                        }
                        if (canConvert(request)) {
                            Button(
                                onClick = {
                                    if (needsDate(request) || needsGuests(request)) {
                                        showConvert = true
                                    } else {
                                        viewModel.convertToEvent(request.id)
                                    }
                                },
                                enabled = !uiState.actionInFlight,
                                modifier = Modifier.fillMaxWidth()
                            ) {
                                Text(stringResource(R.string.requests_action_convert))
                            }
                        }
                        request.eventId?.takeIf { it.isNotBlank() }?.let { evId ->
                            Button(
                                onClick = { onOpenEvent(evId) },
                                modifier = Modifier.fillMaxWidth()
                            ) {
                                Text(stringResource(R.string.requests_action_view_event))
                            }
                        }
                        val phoneDigits = request.contactPhone.orEmpty().filter { it.isDigit() }
                        val summaryLines = buildList {
                            eventType?.let { add(it) }
                            request.eventDate?.takeIf { it.isNotBlank() }?.let { add(it) }
                            request.guestCount?.let { add("$it invitados") }
                        }.joinToString(" · ")
                        val summarySuffix = if (summaryLines.isNotBlank()) "\n$summaryLines" else ""
                        val replyBody = stringResource(
                            R.string.requests_quick_reply_body,
                            request.displayName,
                            summarySuffix
                        )
                        val replySubject = stringResource(
                            R.string.requests_quick_reply_subject,
                            eventType ?: stringResource(R.string.requests_fallback_event)
                        )
                        if (phoneDigits.length >= 7 || request.contactEmail.isNotBlank()) {
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.spacedBy(8.dp)
                            ) {
                                if (phoneDigits.length >= 7) {
                                    OutlinedButton(
                                        onClick = {
                                            val url = "https://wa.me/$phoneDigits?text=${Uri.encode(replyBody)}"
                                            runCatching {
                                                context.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(url)))
                                            }
                                        },
                                        modifier = Modifier.weight(1f)
                                    ) {
                                        Text(stringResource(R.string.requests_action_whatsapp))
                                    }
                                }
                                if (request.contactEmail.isNotBlank()) {
                                    OutlinedButton(
                                        onClick = {
                                            val uri = Uri.parse(
                                                "mailto:${Uri.encode(request.contactEmail)}?subject=${Uri.encode(replySubject)}&body=${Uri.encode(replyBody)}"
                                            )
                                            runCatching {
                                                context.startActivity(Intent(Intent.ACTION_SENDTO, uri))
                                            }
                                        },
                                        modifier = Modifier.weight(1f)
                                    ) {
                                        Text(stringResource(R.string.requests_action_email))
                                    }
                                }
                            }
                        }
                    }
                    Spacer(Modifier.height(24.dp))
                }
            }
            else -> {
                Column(
                    modifier = Modifier
                        .fillMaxSize()
                        .padding(padding),
                    verticalArrangement = Arrangement.Center,
                    horizontalAlignment = Alignment.CenterHorizontally
                ) {
                    CircularProgressIndicator()
                }
            }
        }
    }

    if (showRespond) {
        AlertDialog(
            onDismissRequest = { showRespond = false },
            title = { Text(stringResource(R.string.requests_respond_title)) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedTextField(
                        value = amountText,
                        onValueChange = { amountText = it },
                        label = { Text(stringResource(R.string.requests_respond_amount)) },
                        isError = amountText.isNotBlank() && DecimalInput.parse(amountText) == null,
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal),
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth()
                    )
                    OutlinedTextField(
                        value = currencyText,
                        onValueChange = { currencyText = it.uppercase() },
                        label = { Text(stringResource(R.string.requests_respond_currency)) },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth()
                    )
                    OutlinedTextField(
                        value = validUntilText,
                        onValueChange = { validUntilText = it },
                        label = { Text(stringResource(R.string.requests_respond_valid_until)) },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth()
                    )
                    OutlinedTextField(
                        value = inclusionsText,
                        onValueChange = { inclusionsText = it },
                        label = { Text(stringResource(R.string.requests_respond_inclusions)) },
                        minLines = 3,
                        modifier = Modifier.fillMaxWidth()
                    )
                    OutlinedTextField(
                        value = messageText,
                        onValueChange = { messageText = it },
                        label = { Text(stringResource(R.string.requests_respond_message)) },
                        minLines = 2,
                        modifier = Modifier.fillMaxWidth()
                    )
                }
            },
            confirmButton = {
                Button(
                    onClick = {
                        val amount = DecimalInput.parse(amountText)
                        if (amount != null) {
                            val inclusions = inclusionsText
                                .lines()
                                .map { it.trim() }
                                .filter { it.isNotEmpty() }
                            viewModel.respond(
                                id = requestId,
                                amount = amount,
                                currency = currencyText.trim().ifBlank { "MXN" },
                                inclusions = inclusions,
                                validUntil = validUntilText.trim().ifBlank { null },
                                message = messageText.trim().ifBlank { null }
                            )
                        }
                    },
                    enabled = !uiState.actionInFlight &&
                        DecimalInput.parse(amountText) != null
                ) {
                    Text(stringResource(R.string.requests_action_send))
                }
            },
            dismissButton = {
                TextButton(onClick = { showRespond = false }) {
                    Text(stringResource(R.string.requests_action_cancel))
                }
            }
        )
    }

    val convertRequest = uiState.detail?.request
    if (showConvert && convertRequest != null) {
        ConvertRequestDialog(
            needsDate = needsDate(convertRequest),
            needsGuests = needsGuests(convertRequest),
            enabled = !uiState.actionInFlight,
            onDismiss = { showConvert = false },
            onConfirm = { date, guests ->
                viewModel.convertToEvent(convertRequest.id, eventDate = date, guestCount = guests)
            }
        )
    }

    if (showDecline) {
        AlertDialog(
            onDismissRequest = { showDecline = false },
            title = { Text(stringResource(R.string.requests_decline_title)) },
            text = {
                OutlinedTextField(
                    value = declineReason,
                    onValueChange = { declineReason = it },
                    label = { Text(stringResource(R.string.requests_decline_reason)) },
                    minLines = 2,
                    modifier = Modifier.fillMaxWidth()
                )
            },
            confirmButton = {
                Button(
                    onClick = {
                        viewModel.decline(
                            requestId,
                            declineReason.trim().ifBlank { null }
                        )
                    },
                    enabled = !uiState.actionInFlight,
                    colors = ButtonDefaults.buttonColors(
                        containerColor = SolennixTheme.colors.error
                    )
                ) {
                    Text(stringResource(R.string.requests_action_decline))
                }
            },
            dismissButton = {
                TextButton(onClick = { showDecline = false }) {
                    Text(stringResource(R.string.requests_action_cancel))
                }
            }
        )
    }
}

private fun canAct(request: PublicRequest): Boolean =
    request.status in setOf("pending", "info_requested", "responded", "accepted_by_client")

private fun needsDate(request: PublicRequest): Boolean = request.eventDate.isNullOrBlank()

private fun needsGuests(request: PublicRequest): Boolean = (request.guestCount ?: 0) < 1

/** Asks for the date and guest count the visitor left empty before creating the event. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun ConvertRequestDialog(
    needsDate: Boolean,
    needsGuests: Boolean,
    enabled: Boolean,
    onDismiss: () -> Unit,
    onConfirm: (date: String?, guests: Int?) -> Unit
) {
    var date by remember { mutableStateOf<LocalDate?>(null) }
    var guestsText by remember { mutableStateOf("") }
    var showPicker by remember { mutableStateOf(false) }
    val guests = guestsText.toIntOrNull()?.takeIf { it > 0 }

    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(stringResource(R.string.requests_action_convert)) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text(stringResource(R.string.requests_convert_hint))
                if (needsDate) {
                    OutlinedButton(
                        onClick = { showPicker = true },
                        modifier = Modifier.fillMaxWidth()
                    ) {
                        Text(
                            date?.format(DateTimeFormatter.ofLocalizedDate(FormatStyle.LONG))
                                ?: stringResource(R.string.requests_convert_pick_date)
                        )
                    }
                }
                if (needsGuests) {
                    OutlinedTextField(
                        value = guestsText,
                        onValueChange = { guestsText = it.filter(Char::isDigit) },
                        label = { Text(stringResource(R.string.requests_field_guests)) },
                        singleLine = true,
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
                        modifier = Modifier.fillMaxWidth()
                    )
                }
            }
        },
        confirmButton = {
            Button(
                onClick = { onConfirm(date?.toString(), if (needsGuests) guests else null) },
                enabled = enabled && (!needsDate || date != null) && (!needsGuests || guests != null)
            ) {
                Text(stringResource(R.string.requests_convert_submit))
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) {
                Text(stringResource(R.string.requests_action_cancel))
            }
        }
    )

    if (showPicker) {
        val pickerState = rememberDatePickerState(
            initialSelectedDateMillis = (date ?: LocalDate.now()).toEpochDay() * MILLIS_PER_DAY
        )
        DatePickerDialog(
            onDismissRequest = { showPicker = false },
            confirmButton = {
                TextButton(
                    onClick = {
                        pickerState.selectedDateMillis?.let {
                            date = LocalDate.ofEpochDay(it / MILLIS_PER_DAY)
                        }
                        showPicker = false
                    }
                ) {
                    Text(stringResource(android.R.string.ok))
                }
            },
            dismissButton = {
                TextButton(onClick = { showPicker = false }) {
                    Text(stringResource(R.string.requests_action_cancel))
                }
            }
        ) {
            DatePicker(state = pickerState)
        }
    }
}

private const val MILLIS_PER_DAY = 86_400_000L

private fun canConvert(request: PublicRequest): Boolean =
    request.eventId == null &&
        request.status in setOf("pending", "info_requested", "responded", "accepted_by_client")

@Composable
private fun SectionTitle(text: String) {
    Text(
        text = text,
        style = MaterialTheme.typography.titleSmall,
        fontWeight = FontWeight.Bold,
        color = SolennixTheme.colors.primary
    )
}

@Composable
private fun LabeledRow(label: String, value: String) {
    if (value.isBlank()) return
    Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.SpaceBetween
    ) {
        Text(label, color = MaterialTheme.colorScheme.onSurfaceVariant)
        Text(value, fontWeight = FontWeight.Medium)
    }
}

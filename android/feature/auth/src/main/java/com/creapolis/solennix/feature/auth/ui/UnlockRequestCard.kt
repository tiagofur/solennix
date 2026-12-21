package com.creapolis.solennix.feature.auth.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.Info
import androidx.compose.material.icons.filled.Lock
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.creapolis.solennix.core.designsystem.component.PremiumButton
import com.creapolis.solennix.core.designsystem.theme.SolennixTheme
import com.creapolis.solennix.feature.auth.R
import com.creapolis.solennix.feature.auth.viewmodel.UNLOCK_REASON_MAX
import com.creapolis.solennix.feature.auth.viewmodel.UNLOCK_REASON_MIN
import com.creapolis.solennix.feature.auth.viewmodel.UnlockOutcome

/**
 * Shown on the login screen when the account is blocked (#367): a neutral
 * notice plus a form to ask for a review. Never shows the internal reason.
 */
@Composable
fun UnlockRequestCard(
    outcome: UnlockOutcome?,
    reason: String,
    onReasonChange: (String) -> Unit,
    reasonLength: Int,
    isReasonValid: Boolean,
    isSubmitting: Boolean,
    error: String?,
    onSubmit: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val colors = SolennixTheme.colors
    if (outcome != null) {
        val success = outcome == UnlockOutcome.SENT || outcome == UnlockOutcome.ALREADY_PENDING
        val tint = if (success) colors.success else colors.warning
        Card(
            modifier = modifier.fillMaxWidth().testTag("unlock_request_outcome"),
            shape = RoundedCornerShape(12.dp),
            border = BorderStroke(1.dp, tint.copy(alpha = 0.4f)),
            colors = CardDefaults.cardColors(containerColor = tint.copy(alpha = 0.08f)),
        ) {
            Row(Modifier.padding(16.dp), verticalAlignment = Alignment.Top) {
                Icon(
                    imageVector = if (success) Icons.Default.CheckCircle else Icons.Default.Info,
                    contentDescription = null,
                    tint = tint,
                    modifier = Modifier.size(20.dp),
                )
                Spacer(Modifier.width(12.dp))
                Text(
                    text = stringResource(
                        when (outcome) {
                            UnlockOutcome.SENT -> R.string.auth_unlock_outcome_sent
                            UnlockOutcome.ALREADY_PENDING -> R.string.auth_unlock_outcome_already_pending
                            UnlockOutcome.NOT_BLOCKED -> R.string.auth_unlock_outcome_not_blocked
                            UnlockOutcome.EXPIRED -> R.string.auth_unlock_outcome_expired
                        }
                    ),
                    style = MaterialTheme.typography.bodyMedium,
                    color = colors.primaryText,
                )
            }
        }
        return
    }

    var open by rememberSaveable { mutableStateOf(false) }

    Card(
        modifier = modifier.fillMaxWidth().testTag("unlock_request_card"),
        shape = RoundedCornerShape(12.dp),
        border = BorderStroke(1.dp, colors.error.copy(alpha = 0.4f)),
        colors = CardDefaults.cardColors(containerColor = colors.error.copy(alpha = 0.06f)),
    ) {
        Column(Modifier.padding(16.dp)) {
            Row(verticalAlignment = Alignment.Top) {
                Icon(Icons.Default.Lock, contentDescription = null, tint = colors.error, modifier = Modifier.size(20.dp))
                Spacer(Modifier.width(12.dp))
                Column {
                    Text(
                        text = stringResource(R.string.auth_unlock_blocked_title),
                        style = MaterialTheme.typography.titleSmall.copy(fontWeight = FontWeight.Bold),
                        color = colors.error,
                    )
                    Spacer(Modifier.size(4.dp))
                    Text(
                        text = stringResource(R.string.auth_unlock_blocked_body),
                        style = MaterialTheme.typography.bodySmall,
                        color = colors.secondaryText,
                    )
                }
            }

            Spacer(Modifier.size(12.dp))

            if (!open) {
                OutlinedButton(onClick = { open = true }, modifier = Modifier.fillMaxWidth()) {
                    Text(stringResource(R.string.auth_unlock_open_form), color = colors.primaryText)
                }
            } else {
                OutlinedTextField(
                    value = reason,
                    onValueChange = { if (it.length <= UNLOCK_REASON_MAX) onReasonChange(it) },
                    label = { Text(stringResource(R.string.auth_unlock_reason_label)) },
                    placeholder = { Text(stringResource(R.string.auth_unlock_reason_placeholder)) },
                    minLines = 4,
                    maxLines = 8,
                    modifier = Modifier.fillMaxWidth().heightIn(min = 120.dp).testTag("unlock_reason"),
                    colors = OutlinedTextFieldDefaults.colors(
                        focusedBorderColor = colors.primary,
                        unfocusedBorderColor = colors.border,
                    ),
                )
                Row(
                    modifier = Modifier.fillMaxWidth().padding(top = 4.dp),
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    Text(
                        text = stringResource(R.string.auth_unlock_reason_hint, UNLOCK_REASON_MIN, UNLOCK_REASON_MAX),
                        style = MaterialTheme.typography.labelSmall,
                        color = colors.tertiaryText,
                    )
                    Text(
                        text = stringResource(R.string.auth_unlock_counter, reasonLength, UNLOCK_REASON_MAX),
                        style = MaterialTheme.typography.labelSmall,
                        color = colors.tertiaryText,
                    )
                }
                if (error != null) {
                    Spacer(Modifier.size(8.dp))
                    Text(error, style = MaterialTheme.typography.bodySmall, color = colors.error)
                }
                Spacer(Modifier.size(8.dp))
                Text(
                    text = stringResource(R.string.auth_unlock_sla),
                    style = MaterialTheme.typography.labelSmall,
                    color = colors.tertiaryText,
                )
                Spacer(Modifier.size(12.dp))
                PremiumButton(
                    text = stringResource(R.string.auth_unlock_submit),
                    onClick = onSubmit,
                    isLoading = isSubmitting,
                    enabled = isReasonValid && !isSubmitting,
                )
            }
        }
    }
}

package com.creapolis.solennix.core.designsystem.component

import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.input.KeyboardType
import com.creapolis.solennix.core.model.extensions.DecimalInput

/**
 * Text field for an amount or a decimal quantity.
 *
 * Keeps exactly what the person types and reports the parsed number, or null while
 * the field is empty or incomplete. The text is read again from [value] only when
 * [stateKey] or [enabled] changes, so an update from outside never rewrites it mid-typing.
 */
@Composable
fun DecimalField(
    value: Double?,
    onValueChange: (Double?) -> Unit,
    label: String,
    modifier: Modifier = Modifier,
    stateKey: Any? = Unit,
    enabled: Boolean = true,
    placeholder: String? = null,
    leadingIcon: (@Composable () -> Unit)? = null,
    maxFractionDigits: Int = 2,
) {
    var text by remember(stateKey, enabled) {
        mutableStateOf(DecimalInput.text(value, maxFractionDigits))
    }

    OutlinedTextField(
        value = if (enabled) text else DecimalInput.text(value, maxFractionDigits),
        onValueChange = { raw ->
            if (raw.all { it.isDigit() || it.isWhitespace() || it in ".,$" }) {
                text = raw
                onValueChange(DecimalInput.parse(raw))
            }
        },
        label = { Text(label) },
        placeholder = placeholder?.let { { Text(it) } },
        leadingIcon = leadingIcon,
        enabled = enabled,
        isError = enabled && text.isNotBlank() && DecimalInput.parse(text) == null,
        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal),
        singleLine = true,
        shape = MaterialTheme.shapes.small,
        modifier = modifier,
    )
}

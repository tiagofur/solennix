package com.creapolis.solennix.feature.dashboard.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.AutoAwesome
import androidx.compose.material.icons.filled.Download
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.RadioButton
import androidx.compose.material3.RadioButtonDefaults
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.creapolis.solennix.core.designsystem.component.PremiumButton
import com.creapolis.solennix.core.designsystem.theme.SolennixTheme
import com.creapolis.solennix.core.model.StarterCatalog
import com.creapolis.solennix.core.model.extensions.asMXN
import com.creapolis.solennix.feature.dashboard.R
import com.creapolis.solennix.feature.dashboard.viewmodel.StarterCatalogUiState

/**
 * "¿A qué te dedicas?" — loads an editable example catalog for the organizer's
 * business vertical in one tap. Parity with web `StarterCatalogPicker` and iOS
 * `StarterCatalogPickerView`. Shown inside the checklist only while the catalog is empty.
 */
@Composable
fun StarterCatalogPicker(
    state: StarterCatalogUiState,
    onLoad: () -> Unit,
    onSelect: (String) -> Unit,
    onApply: () -> Unit,
    onAddManually: () -> Unit,
    modifier: Modifier = Modifier
) {
    LaunchedEffect(Unit) { onLoad() }
    val response = state.response ?: return

    Column(
        modifier = modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(12.dp))
            .background(SolennixTheme.colors.primaryLight.copy(alpha = 0.35f))
            .padding(12.dp)
    ) {
        Row(verticalAlignment = Alignment.Top) {
            Icon(
                Icons.Default.AutoAwesome,
                contentDescription = null,
                tint = SolennixTheme.colors.primary,
                modifier = Modifier.size(20.dp)
            )
            Spacer(Modifier.width(8.dp))
            Column {
                Text(
                    text = stringResource(R.string.dashboard_starter_title),
                    style = MaterialTheme.typography.titleSmall,
                    fontWeight = FontWeight.SemiBold,
                    color = SolennixTheme.colors.primaryText
                )
                Text(
                    text = stringResource(R.string.dashboard_starter_subtitle),
                    style = MaterialTheme.typography.bodySmall,
                    color = SolennixTheme.colors.secondaryText
                )
            }
        }

        Spacer(Modifier.height(12.dp))

        Column(
            modifier = Modifier.selectableGroup(),
            verticalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            response.catalogs.forEach { catalog ->
                VerticalOption(
                    catalog = catalog,
                    selected = state.selected == catalog.vertical,
                    onSelect = { onSelect(catalog.vertical) }
                )
            }
        }

        response.catalogs.firstOrNull { it.vertical == state.selected }?.let { catalog ->
            Spacer(Modifier.height(12.dp))
            CatalogPreview(catalog, pricesIncluded = response.pricesIncluded)
        }

        Spacer(Modifier.height(12.dp))
        PremiumButton(
            text = stringResource(R.string.dashboard_starter_apply),
            onClick = onApply,
            icon = Icons.Default.Download,
            isLoading = state.isApplying,
            enabled = state.selected != null && !state.isApplying,
            modifier = Modifier.fillMaxWidth()
        )
        TextButton(onClick = onAddManually, modifier = Modifier.fillMaxWidth()) {
            Text(
                text = stringResource(R.string.dashboard_starter_skip),
                color = SolennixTheme.colors.primary
            )
        }
    }
}

@Composable
private fun VerticalOption(catalog: StarterCatalog, selected: Boolean, onSelect: () -> Unit) {
    val shape = RoundedCornerShape(10.dp)
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clip(shape)
            .background(SolennixTheme.colors.card)
            .border(
                width = 1.dp,
                color = if (selected) SolennixTheme.colors.primary else SolennixTheme.colors.divider,
                shape = shape
            )
            .selectable(selected = selected, onClick = onSelect, role = Role.RadioButton)
            .padding(horizontal = 4.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        RadioButton(
            selected = selected,
            onClick = null,
            colors = RadioButtonDefaults.colors(selectedColor = SolennixTheme.colors.primary)
        )
        Spacer(Modifier.width(4.dp))
        Column(Modifier.weight(1f)) {
            Text(
                text = catalog.label,
                style = MaterialTheme.typography.bodyMedium,
                fontWeight = FontWeight.Medium,
                color = SolennixTheme.colors.primaryText
            )
            Text(
                text = catalog.description,
                style = MaterialTheme.typography.bodySmall,
                color = SolennixTheme.colors.secondaryText
            )
        }
    }
}

@Composable
private fun CatalogPreview(catalog: StarterCatalog, pricesIncluded: Boolean) {
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        Text(
            text = pluralStringResource(R.plurals.dashboard_starter_preview, catalog.products.size, catalog.products.size),
            style = MaterialTheme.typography.labelMedium,
            color = SolennixTheme.colors.secondaryText
        )
        catalog.products.forEach { product ->
            Row(Modifier.fillMaxWidth()) {
                Text(
                    text = product.name,
                    style = MaterialTheme.typography.bodySmall,
                    color = SolennixTheme.colors.primaryText,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f)
                )
                if (pricesIncluded) {
                    Text(
                        text = product.basePrice.asMXN(),
                        style = MaterialTheme.typography.bodySmall,
                        color = SolennixTheme.colors.secondaryText
                    )
                }
            }
        }
        Text(
            text = stringResource(
                if (pricesIncluded) R.string.dashboard_starter_prices_hint
                else R.string.dashboard_starter_no_prices_hint
            ),
            style = MaterialTheme.typography.labelSmall,
            color = SolennixTheme.colors.secondaryText
        )
    }
}

package com.creapolis.solennix.feature.events.ui

import android.content.Intent
import android.net.Uri
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.animation.ExperimentalSharedTransitionApi
import com.creapolis.solennix.core.designsystem.util.LocalNavAnimatedVisibilityScope
import com.creapolis.solennix.core.designsystem.util.LocalSharedTransitionScope
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.Article
import androidx.compose.material.icons.automirrored.filled.PlaylistAddCheck
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.creapolis.solennix.core.designsystem.R as DesignSystemR
import com.creapolis.solennix.core.designsystem.component.*
import com.creapolis.solennix.core.designsystem.component.SnackbarVariant
import com.creapolis.solennix.core.designsystem.event.rememberSnackbarController
import com.creapolis.solennix.core.designsystem.event.SolennixSnackbarHost
import com.creapolis.solennix.core.designsystem.component.SolennixTopAppBar
import com.creapolis.solennix.core.designsystem.component.adaptive.AdaptiveDetailLayout
import com.creapolis.solennix.core.designsystem.theme.SolennixTheme
import com.creapolis.solennix.core.model.Client
import com.creapolis.solennix.core.model.DiscountType
import com.creapolis.solennix.core.model.EventEquipment
import com.creapolis.solennix.core.model.EventExtra
import com.creapolis.solennix.core.model.EventProduct
import com.creapolis.solennix.core.model.EventStatus
import com.creapolis.solennix.core.model.EventSupply
import com.creapolis.solennix.core.model.SupplySource
import com.creapolis.solennix.core.model.EventPhoto
import com.creapolis.solennix.core.model.extensions.asCurrency
import com.creapolis.solennix.core.model.extensions.formatQuantity
import com.creapolis.solennix.core.model.extensions.toPaymentMethodLabel
import com.creapolis.solennix.core.network.UrlResolver
import com.creapolis.solennix.feature.events.R
import coil3.compose.AsyncImage
import coil3.request.ImageRequest
import coil3.request.crossfade
import androidx.compose.ui.draw.clip
import androidx.compose.ui.layout.ContentScale
import com.creapolis.solennix.feature.events.viewmodel.*
import androidx.window.layout.FoldingFeature
import androidx.window.layout.WindowInfoTracker
import java.io.File

/**
 * Tolerance (in currency units) for treating an event as fully paid when deciding whether
 * the "completed" transition is allowed client-side. Mirrors the backend's 0.01 tolerance
 * (see `backend/internal/handlers/crud_handler.go`) and the iOS `remaining <= 0.01` guard.
 */
private const val BALANCE_TOLERANCE = 0.01

@OptIn(ExperimentalMaterial3Api::class, ExperimentalSharedTransitionApi::class)
@Composable
fun EventDetailScreen(
    viewModel: EventDetailViewModel,
    onNavigateBack: () -> Unit,
    onEditClick: (String) -> Unit,
    onSearchClick: (() -> Unit)? = null,
    onChecklistClick: (String) -> Unit = {},
    onFinancesClick: (String) -> Unit = {},
    onPaymentsClick: (String) -> Unit = {},
    onProductsClick: (String) -> Unit = {},
    onExtrasClick: (String) -> Unit = {},
    onEquipmentClick: (String) -> Unit = {},
    onSuppliesClick: (String) -> Unit = {},
    onShoppingListClick: (String) -> Unit = {},
    onPhotosClick: (String) -> Unit = {},
    onContractPreviewClick: (String) -> Unit = {},
    onStaffClick: (String) -> Unit = {},
    onDuplicateClick: () -> Unit = {},
    sharedElementKey: String? = null
) {
    val uiState by viewModel.uiState.collectAsStateWithLifecycle()
    val scrollState = rememberScrollState()
    val context = LocalContext.current
    var showPaymentModal by remember { mutableStateOf(false) }
    var paymentInitialAmount by remember { mutableStateOf<Double?>(null) }
    var showPhotoGallery by remember { mutableStateOf(false) }
    var showDeleteDialog by remember { mutableStateOf(false) }
    var showClientPortalSheet by remember { mutableStateOf(false) }
    var showBalanceDialog by remember { mutableStateOf(false) }
    val snackbarController = rememberSnackbarController()

    val windowInfoTracker = WindowInfoTracker.getOrCreate(context)
    val windowLayoutInfo by (context as? android.app.Activity)?.let { activity ->
        windowInfoTracker.windowLayoutInfo(activity)
    }?.collectAsStateWithLifecycle(initialValue = null) ?: remember { mutableStateOf(null) }

    val foldingFeature = windowLayoutInfo?.displayFeatures
        ?.filterIsInstance<FoldingFeature>()
        ?.firstOrNull()

    val isTableTop = foldingFeature?.state == FoldingFeature.State.HALF_OPENED &&
            foldingFeature.orientation == FoldingFeature.Orientation.HORIZONTAL

    // Navigate back on delete success; consume flag so re-entry doesn't re-fire.
    LaunchedEffect(viewModel.deleteSuccess) {
        if (viewModel.deleteSuccess) {
            viewModel.consumeDeleteSuccess()
            onNavigateBack()
        }
    }

    // Surface post-load errors (e.g. delete/status failures) via Snackbar when event is loaded.
    // Guard with event != null so we don't race with the full-screen error on initial load failure.
    // Pick the snackbar variant from the message semantics: balance-pending warnings (already
    // localized by the ViewModel) render as WARNING; everything else is ERROR.
    val balanceTitle = stringResource(R.string.events_detail_balance_pending_title)
    LaunchedEffect(uiState.errorMessage) {
        val msg = uiState.errorMessage
        if (msg != null && uiState.event != null) {
            snackbarController.currentVariant =
                if (msg.contains(balanceTitle)) SnackbarVariant.WARNING else SnackbarVariant.ERROR
            snackbarController.hostState.showSnackbar(msg)
            viewModel.onErrorShown()
        }
    }

    // Show success Snackbar only after the repository call confirms success (not optimistically).
    val addPaymentSuccessLabel = stringResource(R.string.events_detail_payments_add_success)
    LaunchedEffect(viewModel.addPaymentSuccess) {
        if (viewModel.addPaymentSuccess) {
            viewModel.consumeAddPaymentSuccess()
            snackbarController.hostState.showSnackbar(addPaymentSuccessLabel)
        }
    }

    val sts = LocalSharedTransitionScope.current
    val avs = LocalNavAnimatedVisibilityScope.current
    val sharedBoundsModifier: Modifier = if (sharedElementKey != null && sts != null && avs != null) {
        with(sts) {
            Modifier.sharedBounds(
                rememberSharedContentState(key = sharedElementKey),
                animatedVisibilityScope = avs
            )
        }
    } else Modifier

    Scaffold(
        modifier = sharedBoundsModifier,
        snackbarHost = { SolennixSnackbarHost(snackbarController) },
        topBar = {
            SolennixTopAppBar(
                title = { Text(stringResource(R.string.events_detail_title)) },
                onSearchClick = onSearchClick,
                navigationIcon = {
                    IconButton(onClick = onNavigateBack) {
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.ArrowBack,
                            contentDescription = stringResource(DesignSystemR.string.cd_back)
                        )
                    }
                },
                actions = {
                    uiState.event?.let { event ->
                        EventDetailTopBarActions(
                            onEditClick = { onEditClick(event.id) },
                            onDuplicateClick = {
                                if (viewModel.prepareDuplicate()) {
                                    onDuplicateClick()
                                }
                            },
                            onDeleteClick = { showDeleteDialog = true }
                        )
                    }
                }
            )
        }
    ) { padding ->
        if (uiState.isLoading && uiState.event == null) {
            Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                CircularProgressIndicator()
            }
        } else if (uiState.errorMessage != null && uiState.event == null) {
            Box(Modifier.fillMaxSize().padding(padding), contentAlignment = Alignment.Center) {
                Column(Modifier.padding(24.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                    Text(uiState.errorMessage.orEmpty(), color = SolennixTheme.colors.error, textAlign = TextAlign.Center)
                    TextButton(onClick = viewModel::loadEvent) {
                        Text(stringResource(DesignSystemR.string.common_retry))
                    }
                }
            }
        } else if (uiState.event != null) {
            val event = uiState.event ?: return@Scaffold
            val remaining = event.totalAmount - uiState.totalPaid

            val content = @Composable {
                Column(
                    modifier = Modifier
                        .fillMaxSize()
                        .padding(16.dp),
                    verticalArrangement = Arrangement.spacedBy(16.dp)
                ) {
                    // Hub layout: Info + Financial cards side by side on tablet
                    AdaptiveDetailLayout(
                        left = {
                            // Event Info Card (header)
                            EventInfoCard(
                                event = event,
                                onStatusChange = { newStatus ->
                                    // Client-side guard (parity with iOS): block the transition to
                                    // COMPLETED when there's a pending balance. Avoids the network
                                    // round-trip and the raw English backend error; shows an instant
                                    // modal alert with the localized remaining amount.
                                    if (newStatus == EventStatus.COMPLETED && remaining > BALANCE_TOLERANCE) {
                                        showBalanceDialog = true
                                    } else {
                                        viewModel.updateEventStatus(newStatus)
                                    }
                                }
                            )

                            // Client Info
                            ClientInfoHeader(
                                client = uiState.client,
                                onPhoneClick = { phone ->
                                    val intent = Intent(Intent.ACTION_DIAL, Uri.parse("tel:$phone"))
                                    context.startActivity(intent)
                                },
                                onEmailClick = { email ->
                                    val intent = Intent(Intent.ACTION_SENDTO, Uri.parse("mailto:$email"))
                                    context.startActivity(intent)
                                }
                            )

                            // Content navigation cards grid
                            ContentCardsGrid(
                                productsCount = uiState.products.size,
                                extrasCount = uiState.extras.size,
                                suppliesCount = uiState.supplies.size,
                                equipmentCount = uiState.equipment.size,
                                purchaseSuppliesCount = uiState.supplies.count { it.source == SupplySource.PURCHASE },
                                photosCount = uiState.photos.size,
                                staffCount = uiState.staff.size,
                                onProductsClick = { onProductsClick(event.id) },
                                onExtrasClick = { onExtrasClick(event.id) },
                                onSuppliesClick = { onSuppliesClick(event.id) },
                                onEquipmentClick = { onEquipmentClick(event.id) },
                                onShoppingListClick = { onShoppingListClick(event.id) },
                                onPhotosClick = { onPhotosClick(event.id) },
                                onStaffClick = { onStaffClick(event.id) }
                            )

                            // Photos preview strip (first 4 photos)
                            if (uiState.photos.isNotEmpty()) {
                                PhotosPreviewCard(
                                    photos = uiState.photos,
                                    onClick = { onPhotosClick(event.id) }
                                )
                            }
                        },
                        right = {
                            // Finance Summary Card (navigable)
                            FinanceSummaryCard(
                                event = event,
                                products = uiState.products,
                                extras = uiState.extras,
                                supplies = uiState.supplies,
                                productUnitCosts = uiState.productUnitCosts,
                                onClick = { onFinancesClick(event.id) }
                            )

                            // Payment Summary Card (navigable)
                            PaymentSummaryCard(
                                event = event,
                                totalPaid = uiState.totalPaid,
                                paymentsCount = uiState.payments.size,
                                onClick = { onPaymentsClick(event.id) }
                            )

                            // Action Buttons — paridad con iOS: Registrar Pago
                            // + Liquidar en la misma fila, Anticipo como fila
                            // propia abajo si hay saldo de anticipo pendiente.
                            if (remaining > 0.01) {
                                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                                    Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                        PremiumButton(
                                            text = stringResource(R.string.events_detail_payments_record),
                                            onClick = {
                                                paymentInitialAmount = null
                                                showPaymentModal = true
                                            },
                                            modifier = Modifier.weight(1f),
                                            icon = Icons.Default.Add
                                        )

                                        PremiumButton(
                                            text = stringResource(R.string.events_detail_payments_settle, remaining.asCurrency(event.currencyCode)),
                                            onClick = {
                                                paymentInitialAmount = remaining
                                                showPaymentModal = true
                                            },
                                            modifier = Modifier.weight(1f),
                                            icon = Icons.Default.Check
                                        )
                                    }

                                    val depositPct = event.depositPercent
                                    if (depositPct != null && depositPct > 0) {
                                        val depositTarget = event.totalAmount * depositPct / 100
                                        val depositRemaining = (depositTarget - uiState.totalPaid).coerceAtLeast(0.0)
                                        if (depositRemaining > 0) {
                                            OutlinedButton(
                                                onClick = {
                                                    paymentInitialAmount = depositRemaining
                                                    showPaymentModal = true
                                                },
                                                modifier = Modifier.fillMaxWidth(),
                                                shape = MaterialTheme.shapes.medium
                                            ) {
                                                Icon(
                                                    imageVector = Icons.Default.Savings,
                                                    contentDescription = stringResource(DesignSystemR.string.cd_savings),
                                                    modifier = Modifier.size(18.dp)
                                                )
                                                Spacer(modifier = Modifier.width(4.dp))
                                                Text(stringResource(R.string.events_detail_payments_deposit, depositRemaining.asCurrency(event.currencyCode)))
                                            }
                                        }
                                    }
                                }
                            }

                            // Quick nav cards
                            ChecklistButton(onClick = { onChecklistClick(event.id) })
                            ContractPreviewButton(onClick = { onContractPreviewClick(event.id) })
                            ClientPortalCard(onClick = { showClientPortalSheet = true })

                            // Documents/PDFs
                            Text(stringResource(R.string.events_detail_generate_documents), style = MaterialTheme.typography.titleMedium)
                            DocumentActionsGrid(
                                uiState = uiState,
                                context = context,
                                viewModel = viewModel,
                                onSharePdf = { file -> openPdfFile(context, file) }
                            )
                        }
                    )

                    // Bottom spacing
                    Spacer(modifier = Modifier.height(32.dp))
                }
            }

            if (isTableTop) {
                Row(modifier = Modifier.padding(padding).fillMaxSize()) {
                    Box(modifier = Modifier.weight(1f).verticalScroll(scrollState)) {
                        content()
                    }
                }
            } else {
                Box(modifier = Modifier.padding(padding).fillMaxSize().verticalScroll(scrollState)) {
                    content()
                }
            }

            if (showPaymentModal) {
                PaymentModal(
                    remaining = remaining,
                    formatAmount = { it.asCurrency(event.currencyCode) },
                    initialAmount = paymentInitialAmount,
                    onDismiss = { showPaymentModal = false },
                    onConfirm = { amount, method, notes, date ->
                        viewModel.addPayment(amount, method, notes, date)
                        showPaymentModal = false
                        // Success feedback is driven by viewModel.addPaymentSuccess (LaunchedEffect above)
                        // so it only fires after the repository call confirms — not optimistically.
                    }
                )
            }

            if (showClientPortalSheet) {
                val event = uiState.event
                if (event != null) {
                    ClientPortalShareBottomSheet(
                        eventId = event.id,
                        onDismiss = { showClientPortalSheet = false }
                    )
                }
            }

            if (showPhotoGallery) {
                PhotoGallerySheet(
                    photos = uiState.photos,
                    isLoading = uiState.isPhotosLoading,
                    isUploading = uiState.isPhotoUploading,
                    onDismiss = { showPhotoGallery = false },
                    onPhotoSelected = { uri ->
                        viewModel.uploadPhoto(context, uri)
                    },
                    onDeletePhoto = { photo ->
                        viewModel.deletePhoto(photo)
                    }
                )
            }

            if (showDeleteDialog) {
                AlertDialog(
                    onDismissRequest = { showDeleteDialog = false },
                    title = { Text(stringResource(R.string.events_detail_delete_title)) },
                    text = { Text(stringResource(R.string.events_detail_delete_message)) },
                    confirmButton = {
                        TextButton(
                            onClick = {
                                showDeleteDialog = false
                                viewModel.deleteEvent()
                            },
                            colors = ButtonDefaults.textButtonColors(contentColor = SolennixTheme.colors.error)
                        ) {
                            Text(stringResource(R.string.events_detail_action_delete))
                        }
                    },
                    dismissButton = {
                        TextButton(onClick = { showDeleteDialog = false }) {
                            Text(stringResource(R.string.events_list_cancel))
                        }
                    }
                )
            }

            if (showBalanceDialog) {
                InfoAlertDialog(
                    title = stringResource(R.string.events_detail_balance_pending_title),
                    message = stringResource(
                        R.string.events_detail_balance_pending_message,
                        remaining.asCurrency(event.currencyCode)
                    ),
                    confirmText = stringResource(R.string.events_detail_balance_pending_action),
                    severity = AlertSeverity.WARNING,
                    onConfirm = { showBalanceDialog = false }
                )
            }
        }
    }
}


import SwiftUI
import SolennixCore
import SolennixDesign
import SolennixNetwork

// MARK: - Event Payments Detail View

public struct EventPaymentsDetailView: View {

    let eventId: String

    @State private var viewModel: EventDetailViewModel
    @State private var deletePaymentTarget: Payment?
    @State private var showDeletePaymentConfirm: Bool = false
    @Environment(CacheManager.self) private var cacheManager: CacheManager?
    @Environment(\.horizontalSizeClass) private var sizeClass
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    public init(eventId: String, apiClient: APIClient) {
        self.eventId = eventId
        self._viewModel = State(initialValue: EventDetailViewModel(apiClient: apiClient))
    }

    public var body: some View {
        Group {
            if viewModel.isLoading && viewModel.event == nil {
                ProgressView(tr("events.detail.payments.loading", "Cargando..."))
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else if let event = viewModel.event {
                content(event)
            } else {
                ContentUnavailableView {
                    Label(tr("events.detail.error.title", "Error"), systemImage: "exclamationmark.triangle")
                } description: {
                    Text(viewModel.errorMessage ?? tr("events.detail.payments.error.load", "No se pudo cargar"))
                }
            }
        }
        .background(SolennixColors.surfaceGrouped)
        .navigationTitle(tr("events.detail.payments.title", "Pagos"))
        .navigationBarTitleDisplayMode(.inline)
        .sheet(isPresented: $viewModel.showPaymentSheet) {
            paymentSheet
        }
        .alert(tr("events.detail.error.title", "Error"), isPresented: Binding(
            get: { viewModel.event != nil && viewModel.errorMessage != nil },
            set: { _ in viewModel.errorMessage = nil }
        )) {
            Button(tr("events.form.ok", "OK"), role: .cancel) { }
        } message: {
            Text(viewModel.errorMessage ?? "")
        }
        // Warning haptic fires when the dialog opens
        .sensoryFeedback(.warning, trigger: showDeletePaymentConfirm) { _, new in new }
        .confirmationDialog(
            tr("events.detail.payments.delete.title", "Eliminar pago"),
            isPresented: $showDeletePaymentConfirm,
            presenting: deletePaymentTarget
        ) { payment in
            Button(tr("events.detail.payments.delete.confirm", "Eliminar"), role: .destructive) {
                Task { await viewModel.deletePayment(id: payment.id, eventId: eventId) }
            }
            Button(tr("events.form.cancel", "Cancelar"), role: .cancel) {}
        } message: { payment in
            Text(trf("events.detail.payments.delete.message", "¿Eliminar el pago de %@?", payment.amount.formattedCurrency(code: viewModel.event?.currency)))
        }
        .task {
            viewModel.setCacheManager(cacheManager)
            await viewModel.loadData(eventId: eventId)
        }
    }

    private func content(_ event: Event) -> some View {
        ScrollView {
            VStack(spacing: Spacing.lg) {
                // Summary KPIs
                let kpiLayout = dynamicTypeSize.isAccessibilitySize
                    ? AnyLayout(VStackLayout(spacing: Spacing.sm))
                    : AnyLayout(HStackLayout(spacing: Spacing.sm))
                kpiLayout {
                    kpiCard(label: tr("events.detail.payments.kpi.total", "Total"), value: event.totalAmount.formattedCurrency(code: event.currency), color: SolennixColors.primary, bgColor: SolennixColors.primaryLight)
                    kpiCard(label: tr("events.detail.payments.kpi.paid", "Pagado"), value: viewModel.totalPaid.formattedCurrency(code: event.currency), color: SolennixColors.success, bgColor: SolennixColors.successBg)
                    kpiCard(label: tr("events.detail.payments.kpi.balance", "Saldo"), value: viewModel.remaining.formattedCurrency(code: event.currency),
                            color: viewModel.isFullyPaid ? SolennixColors.success : SolennixColors.warning,
                            bgColor: viewModel.isFullyPaid ? SolennixColors.successBg : SolennixColors.errorBg)
                }

                // Progress bar
                VStack(spacing: Spacing.sm) {
                    GeometryReader { geo in
                        ZStack(alignment: .leading) {
                            RoundedRectangle(cornerRadius: 6)
                                .fill(SolennixColors.surfaceAlt)
                                .frame(height: 12)

                            RoundedRectangle(cornerRadius: 6)
                                .fill(SolennixColors.primary)
                                .frame(width: geo.size.width * viewModel.progress / 100, height: 12)
                        }
                    }
                    .frame(height: 12)

                    HStack {
                        Text(trf("events.detail.payments.progress", "%@ cobrado", String(format: "%.0f", viewModel.progress) + "%"))
                            .font(.caption)
                            .foregroundStyle(SolennixColors.textSecondary)
                        Spacer()
                    }
                }
                .padding(Spacing.lg)
                .solennixCard(border: false)

                // Deposit status
                if let depositPercent = event.depositPercent, depositPercent > 0 {
                    let depositAmount = event.totalAmount * (depositPercent / 100)
                    let isDepositMet = viewModel.totalPaid >= (depositAmount - 0.01)
                    HStack(spacing: Spacing.sm) {
                        Image(systemName: isDepositMet ? "checkmark.seal.fill" : "exclamationmark.triangle.fill")
                            .font(.title3)
                            .foregroundStyle(isDepositMet ? SolennixColors.success : SolennixColors.warning)

                        AdaptiveValueRow {
                            VStack(alignment: .leading, spacing: 2) {
                                Text(trf("events.detail.payments.deposit.title", "Anticipo %@%%", String(Int(depositPercent))))
                                    .font(.subheadline)
                                    .fontWeight(.semibold)
                                    .foregroundStyle(SolennixColors.text)
                                Text(isDepositMet
                                     ? tr("events.detail.payments.deposit.covered", "Anticipo cubierto")
                                     : trf("events.detail.payments.deposit.missing", "Faltan %@", (depositAmount - viewModel.totalPaid).formattedCurrency(code: event.currency)))
                                    .font(.caption)
                                    .foregroundStyle(isDepositMet ? SolennixColors.success : SolennixColors.warning)
                            }
                        } value: {
                            Text(depositAmount.formattedCurrency(code: event.currency))
                                .font(.subheadline)
                                .fontWeight(.bold)
                                .foregroundStyle(isDepositMet ? SolennixColors.success : SolennixColors.warning)
                        }
                    }
                    .padding(Spacing.lg)
                    .background(isDepositMet ? SolennixColors.successBg : SolennixColors.warningBg)
                    .clipShape(RoundedRectangle(cornerRadius: CornerRadius.card))
                }

                // Action buttons
                if viewModel.remaining > 0.01 {
                    Menu {
                        Button {
                            viewModel.showRecordPaymentSheet()
                        } label: {
                            Label(tr("events.detail.payments.action.record", "Registrar pago"), systemImage: "pencil.and.outline")
                        }

                        Button {
                            viewModel.payRemaining()
                        } label: {
                            Label(trf("events.detail.payments.action.settle", "Liquidar %@", viewModel.remaining.formattedCurrency(code: event.currency)), systemImage: "checkmark.circle")
                        }

                        if viewModel.depositBalance > 0.01 {
                            Button {
                                viewModel.payDeposit()
                            } label: {
                                Label(trf("events.detail.payments.action.deposit", "Anticipo %@", viewModel.depositBalance.formattedCurrency(code: event.currency)), systemImage: "clock")
                            }
                        }
                    } label: {
                        HStack(spacing: Spacing.xs) {
                            Spacer()
                            Image(systemName: "creditcard")
                                .font(.subheadline.weight(.semibold))
                            Text(tr("events.detail.payments.action.record", "Registrar pago"))
                                .font(.subheadline.weight(.bold))
                            Image(systemName: "chevron.up.chevron.down")
                                .font(.caption2)
                            Spacer()
                        }
                        .foregroundStyle(SolennixColors.primary)
                        .padding(.vertical, 12)
                        .background(SolennixColors.primaryLight)
                        .clipShape(Capsule())
                    }
                    .buttonStyle(.plain)
                }

                // Payment history
                VStack(alignment: .leading, spacing: Spacing.sm) {
                    Text(tr("events.detail.payments.history_title", "Historial de pagos"))
                        .font(.headline)
                        .foregroundStyle(SolennixColors.text)

                    if viewModel.payments.isEmpty {
                        VStack(spacing: Spacing.sm) {
                            Image(systemName: "dollarsign.circle")
                                .font(.largeTitle)
                                .foregroundStyle(SolennixColors.textTertiary)
                            Text(tr("events.detail.payments.empty", "No hay pagos registrados"))
                                .font(.subheadline)
                                .foregroundStyle(SolennixColors.textSecondary)
                        }
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, Spacing.xl)
                    } else {
                        ForEach(viewModel.payments) { payment in
                            paymentRow(payment)
                        }
                    }
                }
                .padding(Spacing.lg)
                .solennixCard(border: false)
            }
            .padding(.horizontal, sizeClass == .regular ? Spacing.xl : Spacing.md)
            .padding(.vertical, sizeClass == .regular ? Spacing.xl : Spacing.lg)
        }
    }

    private func kpiCard(label: String, value: String, color: Color, bgColor: Color) -> some View {
        VStack(spacing: Spacing.xs) {
            Text(value)
                .font(dynamicTypeSize.isAccessibilitySize ? .subheadline : .caption)
                .fontWeight(.bold)
                .foregroundStyle(color)
                .lineLimit(1)
                .minimumScaleFactor(0.6)
                .padding(.horizontal, Spacing.xs)

            Text(label)
                .font(.caption2)
                .foregroundStyle(SolennixColors.textSecondary)
        }
        .frame(maxWidth: .infinity)
        .padding(.vertical, Spacing.md)
        .background(bgColor)
        .clipShape(RoundedRectangle(cornerRadius: CornerRadius.md))
    }

    private func paymentRow(_ payment: Payment) -> some View {
        let rowLayout = dynamicTypeSize.isAccessibilitySize
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: Spacing.xs))
            : AnyLayout(HStackLayout(spacing: Spacing.sm))
        return HStack(spacing: Spacing.sm) {
            rowLayout {
                VStack(alignment: .leading, spacing: Spacing.xxs) {
                    Text(formatDate(payment.paymentDate))
                        .font(.subheadline)
                        .fontWeight(.medium)
                        .foregroundStyle(SolennixColors.text)

                    Text(paymentMethodLabel(payment.paymentMethod))
                        .font(.caption)
                        .foregroundStyle(SolennixColors.textSecondary)

                    if let notes = payment.notes, !notes.isEmpty {
                        Text(notes)
                            .font(.caption2)
                            .foregroundStyle(SolennixColors.textTertiary)
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)

                Text(payment.amount.formattedCurrency(code: viewModel.event?.currency))
                    .font(.body)
                    .fontWeight(.bold)
                    .lineLimit(1)
                    .fixedSize()
                    .foregroundStyle(SolennixColors.success)
            }

            Button {
                deletePaymentTarget = payment
                showDeletePaymentConfirm = true
            } label: {
                Image(systemName: "trash")
                    .font(.caption)
                    .foregroundStyle(SolennixColors.error)
                    .padding(Spacing.xs)
            }
        }
        .padding(Spacing.md)
        .background(SolennixColors.surface)
        .clipShape(RoundedRectangle(cornerRadius: CornerRadius.md))
    }

    // MARK: - Payment Sheet

    private var paymentSheet: some View {
        PaymentEntrySheet(
            amount: $viewModel.paymentAmount,
            method: $viewModel.paymentMethod,
            notes: $viewModel.paymentNotes,
            balance: viewModel.remaining,
            currency: viewModel.event?.currency,
            isSaving: viewModel.isSavingPayment,
            onCancel: { viewModel.showPaymentSheet = false },
            onConfirm: { Task { await viewModel.addPayment(eventId: eventId) } }
        )
    }

    // MARK: - Helpers

    private func formatDate(_ dateString: String) -> String {
        guard let date = Date.fromServerDay(dateString) else { return dateString }
        // UTC display formatter — parse/display timezone must match to avoid day shift.
        return date.formattedServerDay(style: "d MMM yyyy")
    }

    private func paymentMethodLabel(_ method: String) -> String {
        switch method.lowercased() {
        case "cash", "efectivo": return tr("events.detail.payments.method.cash", "Efectivo")
        case "transfer", "transferencia": return tr("events.detail.payments.method.transfer", "Transferencia")
        case "card", "tarjeta": return tr("events.detail.payments.method.card", "Tarjeta")
        case "check", "cheque": return tr("events.detail.payments.method.check", "Cheque")
        default: return method.capitalized
        }
    }

    private func tr(_ key: String, _ value: String) -> String {
        FeatureL10n.text(key, value)
    }

    private func trf(_ key: String, _ value: String, _ arg: String) -> String {
        String(format: tr(key, value), locale: FeatureL10n.locale, arg)
    }
}

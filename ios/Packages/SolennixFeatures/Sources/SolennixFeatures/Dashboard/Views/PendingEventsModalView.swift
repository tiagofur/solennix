import SwiftUI
import SolennixCore
import SolennixDesign
import SolennixNetwork

public struct PendingEventsModalView: View {
    @State private var viewModel: PendingEventsViewModel

    private func tr(_ key: String, _ value: String) -> String {
        FeatureL10n.text(key, value)
    }

    public init(apiClient: APIClient) {
        _viewModel = State(initialValue: PendingEventsViewModel(apiClient: apiClient))
    }

    public var body: some View {
        Group {
            if viewModel.isPresented && !viewModel.pendingEvents.isEmpty {
                SolennixColors.accent.opacity(0.55)
                    .ignoresSafeArea()
                    .overlay(alignment: .center) {
                        modalContent
                            .padding(Spacing.lg)
                    }
                    .transition(.opacity)
            } else {
                EmptyView()
            }
        }
        .task {
            await viewModel.loadPendingEvents()
        }
        .sheet(item: $viewModel.paymentSheetEvent) { pendingEvent in
            paymentSheet(for: pendingEvent)
        }
        .alert(
            viewModel.transientMessage ?? "",
            isPresented: Binding(
                get: { viewModel.transientMessage != nil },
                set: { if !$0 { viewModel.consumeTransientMessage() } }
            )
        ) {
            Button(tr("dashboard.action.ok", "OK"), role: .cancel) { viewModel.consumeTransientMessage() }
        }
    }

    // MARK: - Modal content

    private var modalContent: some View {
        VStack(spacing: 0) {
            // Header
            HStack(alignment: .top, spacing: Spacing.sm) {
                ZStack {
                    Circle()
                        .fill(SolennixColors.primaryLight)
                        .frame(width: 40, height: 40)

                    Image(systemName: "exclamationmark.circle")
                        .font(.title3)
                        .foregroundStyle(SolennixColors.primary)
                }
                .accessibilityHidden(true)

                VStack(alignment: .leading, spacing: 4) {
                    Text(tr("dashboard.pending_modal.title", "Eventos pendientes de cierre"))
                        .font(.title3)
                        .fontWeight(.bold)
                        .foregroundStyle(SolennixColors.text)

                    Text(
                        String(
                            format: tr("dashboard.pending_modal.description", "Tienes %@ evento(s) que requieren tu atención."),
                            locale: FeatureL10n.locale,
                            String(viewModel.pendingEvents.count)
                        )
                    )
                        .font(.caption)
                        .foregroundStyle(SolennixColors.textSecondary)
                }

                Spacer()

                Button {
                    withAnimation {
                        viewModel.isPresented = false
                    }
                } label: {
                    Image(systemName: "xmark")
                        .font(.callout.weight(.semibold))
                        .foregroundStyle(SolennixColors.textTertiary)
                        .padding(8)
                }
                .accessibilityLabel(tr("dashboard.pending_modal.close_a11y", "Cerrar"))
            }
            .padding(Spacing.lg)

            // List
            ScrollView {
                VStack(spacing: Spacing.sm) {
                    ForEach(viewModel.pendingEvents) { pendingEvent in
                        eventRow(pendingEvent)
                    }
                }
                .padding(.horizontal, Spacing.lg)
                .padding(.bottom, Spacing.lg)
            }
            .frame(maxHeight: 360)

            Divider()

            // Footer Action
            Button {
                withAnimation {
                    viewModel.isPresented = false
                }
            } label: {
                Text(tr("dashboard.pending_modal.close_for_now", "Cerrar por ahora"))
                    .font(.body)
                    .fontWeight(.medium)
                    .foregroundStyle(SolennixColors.textSecondary)
                    .frame(maxWidth: .infinity)
                    .padding(.vertical, Spacing.md)
            }
        }
        .solennixCard(radius: CornerRadius.xl, shadow: false, border: false)
        .shadowLg()
    }

    // MARK: - Event row

    private func eventRow(_ pendingEvent: PendingEventWithReason) -> some View {
        VStack(alignment: .leading, spacing: Spacing.sm) {
            HStack(alignment: .top) {
                VStack(alignment: .leading, spacing: 2) {
                    Text(pendingEvent.event.serviceType)
                        .font(.subheadline)
                        .fontWeight(.bold)
                        .foregroundStyle(SolennixColors.text)

                    Text(DashboardFormatting.compactDate(from: pendingEvent.event.eventDate))
                        .font(.caption2)
                        .foregroundStyle(SolennixColors.textSecondary)
                }

                Spacer()

                Text(pendingEvent.reasonLabel)
                    .font(.caption2)
                    .fontWeight(.bold)
                    .foregroundStyle(SolennixColors.warning)
                    .padding(.horizontal, Spacing.sm)
                    .padding(.vertical, Spacing.xs)
                    .background(SolennixColors.warningBg)
                    .clipShape(RoundedRectangle(cornerRadius: CornerRadius.sm))
            }
            // VoiceOver: merge service type + date + reason badge into one
            // utterance ("Banquete, 14 jul, Pago pendiente") instead of three.
            .accessibilityElement(children: .combine)

            actionButtons(for: pendingEvent)
        }
        .padding(Spacing.md)
        .background(SolennixColors.surface)
        .clipShape(RoundedRectangle(cornerRadius: CornerRadius.md))
    }

    @ViewBuilder
    private func actionButtons(for pendingEvent: PendingEventWithReason) -> some View {
        let isUpdating = viewModel.updatingEventId == pendingEvent.event.id
        let disabled = viewModel.updatingEventId != nil

        switch pendingEvent.reason {
        case .paymentDue:
            HStack(spacing: Spacing.sm) {
                primaryButton(
                    title: tr("dashboard.attention.register_payment", "Registrar pago"),
                    icon: "dollarsign.circle",
                    isLoading: isUpdating,
                    disabled: disabled
                ) {
                    viewModel.openPaymentSheet(for: pendingEvent)
                }
            }

        case .overdueEvent:
            VStack(spacing: Spacing.sm) {
                if pendingEvent.hasPendingPayment {
                    primaryButton(
                        title: tr("dashboard.attention.pay_and_complete", "Pagar y completar"),
                        icon: "dollarsign.circle",
                        isLoading: isUpdating,
                        disabled: disabled
                    ) {
                        viewModel.openPaymentSheet(for: pendingEvent)
                    }
                    HStack(spacing: Spacing.sm) {
                        cancelButton(disabled: disabled) {
                            Task {
                                await viewModel.updateEventStatus(eventId: pendingEvent.event.id, newStatus: .cancelled)
                            }
                        }
                        Button {
                            Task {
                                await viewModel.updateEventStatus(eventId: pendingEvent.event.id, newStatus: .completed)
                            }
                        } label: {
                            Text(tr("dashboard.attention.complete_only", "Solo completar"))
                                .font(.caption)
                                .fontWeight(.semibold)
                                .foregroundStyle(SolennixColors.textSecondary)
                                .underline()
                                .frame(maxWidth: .infinity)
                                .padding(.vertical, 8)
                        }
                        .disabled(disabled)
                    }
                } else {
                    HStack(spacing: Spacing.sm) {
                        Button {
                            Task {
                                await viewModel.updateEventStatus(eventId: pendingEvent.event.id, newStatus: .completed)
                            }
                        } label: {
                            HStack(spacing: 4) {
                                if isUpdating {
                                    ProgressView().controlSize(.small).tint(SolennixColors.textInverse)
                                } else {
                                    Image(systemName: "checkmark.circle")
                                    Text(tr("dashboard.attention.complete", "Completar"))
                                }
                            }
                            .font(.caption)
                            .fontWeight(.bold)
                            .foregroundStyle(SolennixColors.textInverse)
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 8)
                            .background(SolennixColors.success)
                            .clipShape(RoundedRectangle(cornerRadius: CornerRadius.sm))
                        }
                        .disabled(disabled)

                        cancelButton(disabled: disabled) {
                            Task {
                                await viewModel.updateEventStatus(eventId: pendingEvent.event.id, newStatus: .cancelled)
                            }
                        }
                    }
                }
            }

        case .quoteUrgent:
            HStack {
                Spacer()
                Text(tr("dashboard.attention.unconfirmed_event_kind", "Sin confirmar"))
                    .font(.caption)
                    .foregroundStyle(SolennixColors.textSecondary)
                Spacer()
            }
        }
    }

    // MARK: - Reusable button styles

    private func primaryButton(
        title: String,
        icon: String,
        isLoading: Bool,
        disabled: Bool,
        action: @escaping () -> Void
    ) -> some View {
        Button(action: action) {
            HStack(spacing: 4) {
                if isLoading {
                    ProgressView().controlSize(.small).tint(SolennixColors.primaryDark)
                } else {
                    Image(systemName: icon)
                    Text(title)
                }
            }
            .font(.caption)
            .fontWeight(.bold)
            .foregroundStyle(SolennixColors.primaryDark)
            .frame(maxWidth: .infinity)
            .padding(.vertical, 8)
            .background(SolennixColors.primaryLight)
            .clipShape(Capsule())
            .adaptiveGlass(in: Capsule(), fallback: .material)
        }
        .disabled(disabled)
    }

    private func cancelButton(disabled: Bool, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            HStack(spacing: 4) {
                Image(systemName: "xmark.circle")
                Text(tr("dashboard.action.cancel", "Cancelar"))
            }
            .font(.caption)
            .fontWeight(.bold)
            .foregroundStyle(SolennixColors.error)
            .frame(maxWidth: .infinity)
            .padding(.vertical, 8)
            .background(SolennixColors.errorBg)
            .clipShape(RoundedRectangle(cornerRadius: CornerRadius.sm))
            .overlay(
                RoundedRectangle(cornerRadius: CornerRadius.sm)
                    .strokeBorder(SolennixColors.error.opacity(0.2), lineWidth: 1)
            )
        }
        .disabled(disabled)
    }

    // MARK: - Payment sheet

    private func paymentSheet(for pendingEvent: PendingEventWithReason) -> some View {
        let confirmLabel = pendingEvent.reason == .overdueEvent && pendingEvent.hasPendingPayment
            ? tr("dashboard.attention.pay_and_complete", "Pagar y completar")
            : tr("dashboard.payment.save_payment", "Guardar pago")
        let title = pendingEvent.reason == .overdueEvent && pendingEvent.hasPendingPayment
            ? tr("dashboard.attention.register_payment_and_complete", "Registrar pago y completar")
            : tr("dashboard.attention.register_payment", "Registrar pago")

        return PaymentEntrySheet(
            amount: $viewModel.paymentAmount,
            method: $viewModel.paymentMethod,
            notes: $viewModel.paymentNotes,
            balance: pendingEvent.pendingAmount,
            currency: pendingEvent.event.currency,
            title: title,
            confirmLabel: confirmLabel,
            isSaving: viewModel.isSavingPayment,
            onCancel: { viewModel.dismissPaymentSheet() },
            onConfirm: { Task { await viewModel.registerPayment() } }
        )
    }
}

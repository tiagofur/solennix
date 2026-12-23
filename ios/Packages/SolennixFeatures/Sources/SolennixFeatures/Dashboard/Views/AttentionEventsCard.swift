import SwiftUI
import SolennixCore
import SolennixDesign

struct AttentionEventsCard: View {

    let events: [DashboardAttentionEvent]

    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    private func tr(_ key: String, _ value: String) -> String {
        FeatureL10n.text(key, value)
    }

    var body: some View {
        if !events.isEmpty {
            VStack(alignment: .leading, spacing: Spacing.md) {
                header

                VStack(spacing: Spacing.sm) {
                    ForEach(events) { attentionEvent in
                        NavigationLink(value: Route.eventDetail(id: attentionEvent.event.id)) {
                            attentionEventRow(attentionEvent)
                        }
                        .buttonStyle(.plain)
                    }
                }
            }
            .padding(Spacing.md)
            .solennixCard(border: false)
        }
    }

    private var header: some View {
        HStack(spacing: Spacing.sm) {
            ZStack {
                Circle()
                    .fill(SolennixColors.primaryLight)
                    .frame(width: 36, height: 36)

                Image(systemName: "exclamationmark.circle.fill")
                    .font(.callout.weight(.semibold))
                    .foregroundStyle(SolennixColors.warning)
            }

            Text(tr("dashboard.attention.title", "Requieren atención"))
                .font(.headline)
                .foregroundStyle(SolennixColors.text)

            Text("\(events.count)")
                .font(.caption)
                .fontWeight(.bold)
                .foregroundStyle(SolennixColors.warning)
                .padding(.horizontal, Spacing.sm)
                .padding(.vertical, Spacing.xs)
                .background(SolennixColors.warningBg)
                .clipShape(Capsule())

            Spacer()
        }
    }

    private func attentionEventRow(_ attentionEvent: DashboardAttentionEvent) -> some View {
        HStack(alignment: .top, spacing: Spacing.md) {
            VStack(alignment: .leading, spacing: Spacing.xs) {
                if dynamicTypeSize.isAccessibilitySize {
                    reasonBadge(for: attentionEvent.kind)
                }

                Text(attentionEvent.event.serviceType)
                    .font(.subheadline)
                    .fontWeight(.semibold)
                    .foregroundStyle(SolennixColors.text)
                    .multilineTextAlignment(.leading)

                Text(attentionEvent.clientName)
                    .font(.caption)
                    .foregroundStyle(SolennixColors.textSecondary)

                ViewThatFits(in: .horizontal) {
                    HStack(spacing: Spacing.sm) { dateAndAmount(attentionEvent) }
                    VStack(alignment: .leading, spacing: Spacing.xs) { dateAndAmount(attentionEvent) }
                }
            }

            Spacer(minLength: Spacing.sm)

            VStack(alignment: .trailing, spacing: Spacing.sm) {
                if !dynamicTypeSize.isAccessibilitySize {
                    reasonBadge(for: attentionEvent.kind)
                }

                Image(systemName: "chevron.right")
                    .font(.caption)
                    .foregroundStyle(SolennixColors.textTertiary)
            }
        }
        .padding(Spacing.md)
        .background(SolennixColors.surface)
        .clipShape(RoundedRectangle(cornerRadius: CornerRadius.md))
        // VoiceOver: one utterance per row — "Pago pendiente: Boda de Ana,
        // 15 Jun, restan $8,500. Abrir detalle." — instead of one swipe per
        // chip, label, icon.
        .accessibilityElement(children: .combine)
        .accessibilityLabel(accessibilityLabel(for: attentionEvent))
        .accessibilityHint(tr("dashboard.attention.open_detail_hint", "Abrir detalle del evento"))
    }

    @ViewBuilder
    private func dateAndAmount(_ attentionEvent: DashboardAttentionEvent) -> some View {
        Label(compactDate(for: attentionEvent.event.eventDate), systemImage: "calendar")
            .font(.caption)
            .foregroundStyle(SolennixColors.textTertiary)
            .lineLimit(1)

        if shouldShowPendingAmount(for: attentionEvent) {
            Text(DashboardFormatting.currencyMXN(attentionEvent.outstandingAmount))
                .font(.caption)
                .fontWeight(.semibold)
                .foregroundStyle(SolennixColors.warning)
                .lineLimit(1)
        }
    }

    private func accessibilityLabel(for attentionEvent: DashboardAttentionEvent) -> String {
        var parts = [
            attentionEvent.kind.title,
            attentionEvent.event.serviceType,
            String(
                format: tr("dashboard.attention.from_client", "de %@"),
                locale: FeatureL10n.locale,
                attentionEvent.clientName
            ),
            compactDate(for: attentionEvent.event.eventDate),
        ]
        if shouldShowPendingAmount(for: attentionEvent) {
            parts.append(
                String(
                    format: tr("dashboard.attention.remaining_amount", "restan %@"),
                    locale: FeatureL10n.locale,
                    DashboardFormatting.currencyMXN(attentionEvent.outstandingAmount)
                )
            )
        }
        return parts.joined(separator: ", ")
    }

    private func reasonBadge(for kind: DashboardAttentionEventKind) -> some View {
        Text(kind.title)
            .font(.caption2)
            .fontWeight(.bold)
            .lineLimit(1)
            .fixedSize()
            .foregroundStyle(reasonForegroundColor(for: kind))
            .padding(.horizontal, Spacing.sm)
            .padding(.vertical, Spacing.xs)
            .background(reasonBackgroundColor(for: kind))
            .clipShape(RoundedRectangle(cornerRadius: CornerRadius.sm))
    }

    private func shouldShowPendingAmount(for attentionEvent: DashboardAttentionEvent) -> Bool {
        attentionEvent.kind == .pendingPayment && attentionEvent.outstandingAmount > 0.01
    }

    private func compactDate(for dateString: String) -> String {
        DashboardFormatting.compactDate(from: dateString)
    }

    private func reasonForegroundColor(for kind: DashboardAttentionEventKind) -> Color {
        switch kind {
        case .overdueEvent:
            return SolennixColors.error
        case .pendingPayment:
            return SolennixColors.warning
        case .unconfirmedEvent:
            return SolennixColors.primary
        }
    }

    private func reasonBackgroundColor(for kind: DashboardAttentionEventKind) -> Color {
        switch kind {
        case .overdueEvent:
            return SolennixColors.errorBg
        case .pendingPayment:
            return SolennixColors.warningBg
        case .unconfirmedEvent:
            return SolennixColors.primaryLight
        }
    }
}

#Preview("Attention Events Card") {
    NavigationStack {
        AttentionEventsCard(events: [])
            .padding()
            .background(SolennixColors.surfaceGrouped)
    }
}

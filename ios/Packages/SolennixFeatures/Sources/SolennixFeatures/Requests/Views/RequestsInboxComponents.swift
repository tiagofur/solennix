import SwiftUI
import SolennixCore
import SolennixDesign

// MARK: - Status badge

struct PublicRequestStatusBadge: View {
    let status: PublicRequestStatus

    var body: some View {
        Text(RequestsStrings.statusLabel(status))
            .font(.caption2.weight(.semibold))
            .lineLimit(1)
            .fixedSize()
            .padding(.horizontal, 8)
            .padding(.vertical, 3)
            .foregroundStyle(foreground)
            .background(background, in: Capsule())
    }

    private var foreground: Color {
        switch status {
        case .pending, .infoRequested: return SolennixColors.warning
        case .responded, .acceptedByClient: return SolennixColors.info
        case .booked: return SolennixColors.success
        case .declinedProvider, .declinedClient, .expired: return SolennixColors.error
        }
    }

    private var background: Color {
        foreground.opacity(0.12)
    }
}

// MARK: - List row

struct PublicRequestRow: View {
    let request: PublicRequest

    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    private var isLargeText: Bool { dynamicTypeSize.isAccessibilitySize }

    var body: some View {
        let rowLayout = isLargeText
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: 8))
            : AnyLayout(HStackLayout(alignment: .top, spacing: 12))
        rowLayout {
            VStack(alignment: .leading, spacing: 4) {
                HStack(spacing: 6) {
                    if !request.isRead {
                        Circle()
                            .fill(SolennixColors.primary)
                            .frame(width: 8, height: 8)
                            .accessibilityLabel(RequestsStrings.unreadBadgeA11y)
                    }
                    Text(request.displayName)
                        .font(.body.weight(request.isRead ? .regular : .semibold))
                        .foregroundStyle(SolennixColors.text)
                        .lineLimit(isLargeText ? 2 : 1)
                }
                Text(RequestsStrings.eventTypeLabel(request.eventType))
                    .font(.subheadline)
                    .foregroundStyle(SolennixColors.textSecondary)
                    .lineLimit(isLargeText ? 2 : 1)
                let metadataLayout = isLargeText
                    ? AnyLayout(VStackLayout(alignment: .leading, spacing: 4))
                    : AnyLayout(HStackLayout(spacing: 8))
                metadataLayout {
                    if let date = request.eventDate, !date.isEmpty {
                        Label(CommonFormatting.serverDay(date), systemImage: "calendar")
                    }
                    if let location = request.location, !location.isEmpty {
                        Label(location, systemImage: "mappin")
                    }
                }
                .labelStyle(.compact)
                .font(.caption)
                .foregroundStyle(SolennixColors.textTertiary)
                .lineLimit(1)
                if request.dateConflict != nil {
                    Label(RequestsStrings.conflictBadge, systemImage: "exclamationmark.triangle.fill")
                        .labelStyle(.compact)
                        .font(.caption2.weight(.semibold))
                        .lineLimit(1)
                        .foregroundStyle(SolennixColors.warning)
                        .padding(.horizontal, 8)
                        .padding(.vertical, 2)
                        .background(SolennixColors.warning.opacity(0.14), in: Capsule())
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            PublicRequestStatusBadge(status: request.status)
        }
        .padding(.vertical, 4)
    }
}

// MARK: - Skeleton

struct PublicRequestSkeletonRow: View {
    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            RoundedRectangle(cornerRadius: 4)
                .fill(SolennixColors.surfaceAlt)
                .frame(width: 140, height: 14)
            RoundedRectangle(cornerRadius: 4)
                .fill(SolennixColors.surfaceAlt)
                .frame(width: 200, height: 12)
            RoundedRectangle(cornerRadius: 4)
                .fill(SolennixColors.surfaceAlt)
                .frame(width: 100, height: 10)
        }
        .padding(.vertical, 8)
        .redacted(reason: .placeholder)
    }
}

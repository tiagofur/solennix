import SwiftUI
import SolennixCore
import SolennixDesign

// MARK: - Settings Shared Components

struct SettingsCardContainer<Content: View>: View {
    let title: String
    @ViewBuilder let content: Content

    init(title: String, @ViewBuilder content: () -> Content) {
        self.title = title
        self.content = content()
    }

    var body: some View {
        VStack(alignment: .leading, spacing: Spacing.md) {
            Text(title)
                .font(.headline)
                .foregroundStyle(SolennixColors.text)

            VStack(alignment: .leading, spacing: Spacing.sm) {
                content
            }
        }
        .padding(Spacing.lg)
        .solennixCard(border: false)
    }
}

struct SettingsNavRow: View {
    let title: String
    let systemImage: String

    var body: some View {
        HStack {
            Label(title, systemImage: systemImage)
                .foregroundStyle(SolennixColors.text)
                .multilineTextAlignment(.leading)
                .fixedSize(horizontal: false, vertical: true)

            Spacer(minLength: Spacing.xs)

            Image(systemName: "chevron.right")
                .font(.caption)
                .foregroundStyle(SolennixColors.textTertiary)
        }
        .contentShape(Rectangle())
    }
}

struct SettingsExternalRow: View {
    let title: String
    let systemImage: String
    var color: Color = SolennixColors.text

    var body: some View {
        HStack {
            Label(title, systemImage: systemImage)
                .foregroundStyle(color)
                .multilineTextAlignment(.leading)
                .fixedSize(horizontal: false, vertical: true)

            Spacer(minLength: Spacing.xs)

            Image(systemName: "arrow.up.right.square")
                .font(.caption)
                .foregroundStyle(SolennixColors.textTertiary)
        }
        .contentShape(Rectangle())
    }
}

struct SettingsUserHeaderContent: View {
    let user: User

    var body: some View {
        HStack(spacing: Spacing.md) {
            ZStack {
                Circle()
                    .fill(SolennixGradient.premium)
                    .frame(width: 60, height: 60)

                Text(user.name.prefix(1).uppercased())
                    .font(.title2)
                    .fontWeight(.bold)
                    .foregroundStyle(SolennixColors.onPrimary)
            }

            VStack(alignment: .leading, spacing: Spacing.xs) {
                Text(user.name)
                    .font(.headline)
                    .foregroundStyle(SolennixColors.text)

                Text(user.email)
                    .font(.subheadline)
                    .foregroundStyle(SolennixColors.textSecondary)
                    // Wrapping an address adds hyphens that are not part of it.
                    .lineLimit(1)
                    .minimumScaleFactor(0.6)
                    .truncationMode(.middle)

                HStack(spacing: Spacing.xs) {
                    PlanBadge(plan: user.plan)

                    if let businessName = user.businessName, !businessName.isEmpty {
                        Text(businessName)
                            .font(.caption)
                            .foregroundStyle(SolennixColors.textTertiary)
                    }
                }
            }

            Spacer()
        }
    }
}

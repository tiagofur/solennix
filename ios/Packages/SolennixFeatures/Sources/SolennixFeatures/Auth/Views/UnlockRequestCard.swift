import SwiftUI
import SolennixDesign

/// Shown on the sign-in screens when the account is blocked (#367): a neutral
/// notice plus a form to ask for a review. Never shows the internal reason.
struct UnlockRequestCard: View {

    @Bindable var viewModel: UnlockRequestViewModel

    @State private var isFormOpen = false
    @FocusState private var isReasonFocused: Bool

    var body: some View {
        Group {
            if let outcome = viewModel.outcome {
                outcomeContent(outcome)
            } else {
                requestContent
            }
        }
        // Return in the reason field must not trigger the sign-in form around this card.
        .submitScope()
        .onChange(of: viewModel.outcome) { _, outcome in
            guard let outcome else { return }
            AccessibilityNotification.Announcement(message(for: outcome)).post()
        }
        .onChange(of: viewModel.errorMessage) { _, error in
            guard let error else { return }
            AccessibilityNotification.Announcement(error).post()
        }
    }

    // MARK: - Notice + Form

    private var requestContent: some View {
        VStack(alignment: .leading, spacing: Spacing.md) {
            HStack(alignment: .top, spacing: Spacing.sm) {
                Image(systemName: "lock.fill")
                    .foregroundStyle(SolennixColors.error)
                    .accessibilityHidden(true)
                VStack(alignment: .leading, spacing: Spacing.xs) {
                    Text(AuthStrings.unlockBlockedTitle)
                        .font(.headline)
                        .foregroundStyle(SolennixColors.error)
                    Text(AuthStrings.unlockBlockedBody)
                        .font(.subheadline)
                        .foregroundStyle(SolennixColors.text)
                }
            }
            .accessibilityElement(children: .combine)

            if isFormOpen {
                form
            } else {
                PremiumButton(title: AuthStrings.unlockOpenForm, style: .secondary) {
                    isFormOpen = true
                    isReasonFocused = true
                }
                .accessibilityIdentifier("unlock_request_open_button")
            }
        }
        .modifier(CardChrome(tint: SolennixColors.error, fill: SolennixColors.errorBg))
    }

    private var form: some View {
        VStack(alignment: .leading, spacing: Spacing.sm) {
            Text(AuthStrings.unlockReasonLabel)
                .font(.subheadline.weight(.semibold))
                .foregroundStyle(SolennixColors.text)
                .accessibilityHidden(true)

            TextField(AuthStrings.unlockReasonPlaceholder, text: $viewModel.reason, axis: .vertical)
                .lineLimit(4...8)
                .font(.body)
                .foregroundStyle(SolennixColors.text)
                .focused($isReasonFocused)
                .disabled(viewModel.isSubmitting)
                .padding(Spacing.sm + 4)
                .background(SolennixColors.card)
                .clipShape(RoundedRectangle(cornerRadius: CornerRadius.md))
                .overlay(
                    RoundedRectangle(cornerRadius: CornerRadius.md)
                        .stroke(isReasonFocused ? SolennixColors.primary : SolennixColors.border, lineWidth: 1)
                )
                .accessibilityLabel(AuthStrings.unlockReasonLabel)
                .accessibilityHint(reasonHint)
                .accessibilityIdentifier("unlock_request_reason_field")

            HStack(alignment: .firstTextBaseline, spacing: Spacing.sm) {
                Text(reasonHint)
                Spacer(minLength: 0)
                Text(AuthStrings.unlockCounter(viewModel.reasonLength, max: UnlockRequestViewModel.reasonMax))
                    .monospacedDigit()
                    .foregroundStyle(isTooLong ? SolennixColors.error : SolennixColors.textSecondary)
            }
            .font(.caption)
            .foregroundStyle(SolennixColors.textSecondary)

            if let error = viewModel.errorMessage {
                Text(error)
                    .font(.subheadline)
                    .foregroundStyle(SolennixColors.error)
                    .accessibilityIdentifier("unlock_request_error")
            }

            Text(AuthStrings.unlockSLA)
                .font(.caption)
                .foregroundStyle(SolennixColors.textSecondary)

            PremiumButton(
                title: AuthStrings.unlockSubmit,
                isLoading: viewModel.isSubmitting,
                isDisabled: !viewModel.isReasonValid
            ) {
                isReasonFocused = false
                Task { await viewModel.submit() }
            }
            .accessibilityIdentifier("unlock_request_submit_button")
        }
    }

    private var reasonHint: String {
        AuthStrings.unlockReasonHint(min: UnlockRequestViewModel.reasonMin, max: UnlockRequestViewModel.reasonMax)
    }

    private var isTooLong: Bool { viewModel.reasonLength > UnlockRequestViewModel.reasonMax }

    // MARK: - Outcome

    private func outcomeContent(_ outcome: UnlockRequestViewModel.Outcome) -> some View {
        let isSuccess = outcome == .sent || outcome == .alreadyPending
        let tint = isSuccess ? SolennixColors.success : SolennixColors.warning
        return HStack(alignment: .top, spacing: Spacing.sm) {
            Image(systemName: isSuccess ? "checkmark.circle.fill" : "info.circle.fill")
                .foregroundStyle(tint)
                .accessibilityHidden(true)
            Text(message(for: outcome))
                .font(.subheadline)
                .foregroundStyle(SolennixColors.text)
                .frame(maxWidth: .infinity, alignment: .leading)
        }
        .modifier(CardChrome(tint: tint, fill: isSuccess ? SolennixColors.successBg : SolennixColors.warningBg))
        .accessibilityElement(children: .combine)
        .accessibilityIdentifier("unlock_request_outcome")
    }

    private func message(for outcome: UnlockRequestViewModel.Outcome) -> String {
        switch outcome {
        case .sent: AuthStrings.unlockOutcomeSent
        case .alreadyPending: AuthStrings.unlockOutcomeAlreadyPending
        case .notBlocked: AuthStrings.unlockOutcomeNotBlocked
        case .expired: AuthStrings.unlockOutcomeExpired
        }
    }
}

private struct CardChrome: ViewModifier {
    let tint: Color
    let fill: Color

    func body(content: Content) -> some View {
        content
            .padding(Spacing.md)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(fill)
            .clipShape(RoundedRectangle(cornerRadius: CornerRadius.md))
            .overlay(
                RoundedRectangle(cornerRadius: CornerRadius.md)
                    .stroke(tint.opacity(0.4), lineWidth: 1)
            )
    }
}

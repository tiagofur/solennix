import SwiftUI
import SolennixDesign

// MARK: - Onboarding View

/// Full-screen onboarding experience shown on first launch.
/// Guides the user through app features with a paged tab view.
public struct OnboardingView: View {

    @AppStorage("hasSeenOnboarding") private var hasSeenOnboarding = false
    @State private var currentPage = 0
    @Environment(\.dismiss) private var dismiss
    @Environment(\.horizontalSizeClass) private var sizeClass
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    private let totalPages = 2
    private let onCreateAccount: () -> Void

    /// - Parameter onCreateAccount: Called before dismissing when the user asks to
    ///   create an account, so sign-up can open instead of the login form.
    public init(onCreateAccount: @escaping () -> Void = {}) {
        self.onCreateAccount = onCreateAccount
    }

    // MARK: - Body

    public var body: some View {
        ZStack {
            // Background
            SolennixColors.background
                .ignoresSafeArea()

            if sizeClass == .regular {
                iPadBody
            } else {
                iPhoneBody
            }
        }
    }

    // MARK: - iPhone Body

    private var iPhoneBody: some View {
        VStack(spacing: 0) {
            // Skip button
            skipButton

            // Paged content
            pagedTabView

            // Page indicator & navigation
            pageIndicatorAndNavigation
        }
    }

    // MARK: - iPad Body

    private var iPadBody: some View {
        VStack(spacing: 0) {
            // Skip button
            skipButton

            HStack(spacing: 0) {
                // Left: illustration/icon
                currentPageIllustration
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
                    .background(SolennixGradient.premium.opacity(0.1))

                // Right: text + navigation
                VStack(spacing: Spacing.xl) {
                    Spacer()

                    currentPageText

                    Spacer()

                    pageIndicatorAndNavigation
                }
                .frame(maxWidth: .infinity)
                .padding(.horizontal, Spacing.xxxl)
            }
        }
    }

    // MARK: - Shared Components

    private var skipButton: some View {
        HStack {
            Spacer()
            Button {
                completeOnboarding()
            } label: {
                Text(OnboardingStrings.actionSkip)
                    .font(.subheadline)
                    .foregroundStyle(SolennixColors.textSecondary)
            }
            .padding(.trailing, Spacing.xl)
            .padding(.top, Spacing.sm)
            .opacity(currentPage < totalPages - 1 ? 1 : 0)
            .animation(reduceMotion ? nil : .easeInOut(duration: 0.2), value: currentPage)
        }
    }

    private var pagedTabView: some View {
        TabView(selection: $currentPage) {
            coreFeaturesPage
                .tag(0)

            getStartedPage
                .tag(1)
        }
        .tabViewStyle(.page(indexDisplayMode: .never))
        .animation(reduceMotion ? nil : .smooth(duration: 0.35), value: currentPage)
    }

    private var pageIndicatorAndNavigation: some View {
        VStack(spacing: Spacing.lg) {
            // Custom page dots
            HStack(spacing: Spacing.sm) {
                ForEach(0..<totalPages, id: \.self) { index in
                    Circle()
                        .fill(index == currentPage
                              ? SolennixColors.primary
                              : SolennixColors.border)
                        .frame(width: index == currentPage ? 10 : 8,
                               height: index == currentPage ? 10 : 8)
                        .animation(reduceMotion ? nil : .smooth(duration: 0.35), value: currentPage)
                }
            }

            // Navigation button
            if currentPage < totalPages - 1 {
                Button {
                    withAnimation(reduceMotion ? nil : .bouncy) {
                        currentPage += 1
                    }
                } label: {
                    HStack(spacing: Spacing.sm) {
                        Text(OnboardingStrings.actionNext)
                            .font(.headline)
                        Image(systemName: "arrow.right")
                            .font(.headline)
                    }
                    .foregroundStyle(SolennixColors.primary)
                    .padding(.vertical, Spacing.md)
                    .frame(maxWidth: sizeClass == .regular ? 440 : .infinity)
                }
            } else {
                VStack(spacing: Spacing.sm) {
                    PremiumButton(title: OnboardingStrings.actionCreateAccount) {
                        onCreateAccount()
                        completeOnboarding()
                    }
                    .accessibilityIdentifier("onboarding_create_account_button")

                    Button {
                        completeOnboarding()
                    } label: {
                        Text(OnboardingStrings.actionSignIn)
                            .font(.headline)
                            .foregroundStyle(SolennixColors.primary)
                            .frame(maxWidth: .infinity, minHeight: 44)
                    }
                    .accessibilityIdentifier("onboarding_sign_in_button")
                }
                .frame(maxWidth: sizeClass == .regular ? 440 : .infinity)
                .padding(.horizontal, Spacing.xl)
            }
        }
        .padding(.horizontal, Spacing.xl)
        .padding(.bottom, Spacing.xxl)
    }

    // MARK: - iPad Page Content

    @ViewBuilder
    private var currentPageIllustration: some View {
        let iconName = currentPage == 0 ? "rectangle.stack.fill" : "doc.text.fill"

        VStack {
            Spacer()
            Image(systemName: iconName)
                .font(.system(size: 120, weight: .light))
                .foregroundStyle(SolennixGradient.premium)
                .symbolRenderingMode(.hierarchical)
            Spacer()
        }
        .animation(reduceMotion ? nil : .easeInOut(duration: 0.3), value: currentPage)
    }

    @ViewBuilder
    private var currentPageText: some View {
        Group {
            if currentPage == 0 {
                iPadTextContent(title: OnboardingStrings.coreFeaturesTitle, features: coreFeatures)
            } else {
                iPadTextContent(
                    title: OnboardingStrings.getStartedTitle,
                    description: OnboardingStrings.getStartedDescription,
                    features: getStartedSteps
                )
            }
        }
        .animation(.easeInOut(duration: 0.3), value: currentPage)
    }

    private func iPadTextContent(
        title: String,
        description: String? = nil,
        features: [String]? = nil
    ) -> some View {
        VStack(alignment: .leading, spacing: Spacing.lg) {
            Text(title)
                .font(.largeTitle)
                .fontWeight(.bold)
                .foregroundStyle(SolennixColors.text)

            if let description {
                Text(description)
                    .font(.title3)
                    .foregroundStyle(SolennixColors.textSecondary)
                    .lineSpacing(4)
            }

            if let features {
                VStack(alignment: .leading, spacing: Spacing.md) {
                    ForEach(features, id: \.self) { feature in
                        HStack(spacing: Spacing.sm) {
                            Image(systemName: "checkmark.circle.fill")
                                .font(.title3)
                                .foregroundStyle(SolennixColors.primary)

                            Text(feature)
                                .font(.body)
                                .foregroundStyle(SolennixColors.text)
                        }
                    }
                }
                .padding(.top, Spacing.sm)
            }
        }
    }

    // MARK: - Pages

    private var coreFeatures: [String] {
        [
            OnboardingStrings.coreFeaturesItem1,
            OnboardingStrings.coreFeaturesItem2,
            OnboardingStrings.coreFeaturesItem3,
            OnboardingStrings.coreFeaturesItem4
        ]
    }

    private var getStartedSteps: [String] {
        [
            OnboardingStrings.getStartedItem1,
            OnboardingStrings.getStartedItem2,
            OnboardingStrings.getStartedItem3
        ]
    }

    private var coreFeaturesPage: some View {
        OnboardingPageView(
            iconName: "rectangle.stack.fill",
            title: OnboardingStrings.coreFeaturesTitle,
            features: coreFeatures
        )
    }

    private var getStartedPage: some View {
        OnboardingPageView(
            iconName: "doc.text.fill",
            title: OnboardingStrings.getStartedTitle,
            description: OnboardingStrings.getStartedDescription,
            features: getStartedSteps
        )
    }

    // MARK: - Actions

    private func completeOnboarding() {
        withAnimation(reduceMotion ? nil : .bouncy) {
            hasSeenOnboarding = true
        }
        dismiss()
    }
}

// MARK: - Preview

#Preview("Onboarding") {
    OnboardingView()
}

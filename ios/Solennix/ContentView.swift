import SwiftUI
import CoreSpotlight
import GoogleSignIn
import SolennixCore
import SolennixNetwork
import SolennixDesign
import SolennixFeatures

// MARK: - Content View

/// DEBUG-only launch-arg gate used by UI tests to render the main layout without
/// going through auth (the app is otherwise auth-gated). Compiled out in Release
/// so it can never affect production. Set via `SOLX_UI_TEST_BYPASS_AUTH=1` in the
/// app's launch environment.
#if DEBUG
private enum SolennixUITestBypass {
    static let authBypassEnabled =
        ProcessInfo.processInfo.environment["SOLX_UI_TEST_BYPASS_AUTH"] == "1"
    static let mockLoginEnabled =
        ProcessInfo.processInfo.environment["SOLX_UI_TEST_MOCK_LOGIN"] == "1"
    /// UI tests must not show onboarding — launch-arg UserDefaults seeding is flaky in CI.
    static var skipsOnboarding: Bool { authBypassEnabled || mockLoginEnabled }
}
#endif

/// The root view of the app. Switches between auth, biometric gate,
/// splash, and the main layout based on `AuthManager.authState`.
struct ContentView: View {

    @Environment(AuthManager.self) private var authManager
    @Environment(\.apiClient) private var apiClient
    @Environment(NetworkMonitor.self) private var networkMonitor
    @Environment(\.horizontalSizeClass) private var sizeClass
    @Environment(\.verticalSizeClass) private var verticalSizeClass

    @AppStorage("hasSeenOnboarding") private var hasSeenOnboarding = false
    @State private var deepLinkResetToken: String?
    @State private var deepLinkTeamInviteToken: String?
    @State private var pendingSpotlightRoute: Route?
    @State private var showsRegister = false

    private var isRegularSizeClass: Bool {
        sizeClass == .regular && verticalSizeClass == .regular
    }

    var body: some View {
        VStack(spacing: 0) {
            // MARK: - Offline Banner
            if !networkMonitor.isConnected {
                offlineBanner
            }

            Group {
                #if DEBUG
                if SolennixUITestBypass.authBypassEnabled {
                    // UI-test bypass: render the main layout directly (no auth) so
                    // the bottom-nav slot fit can be validated against the REAL
                    // `CompactTabLayout`. Compiled out in Release builds.
                    mainLayout
                } else {
                    authDrivenContent
                }
                #else
                authDrivenContent
                #endif
            }
            .frame(maxHeight: .infinity)
            .animation(.smooth, value: authManager.authState)
        }
        .animation(.easeInOut(duration: 0.3), value: networkMonitor.isConnected)
        .fullScreenCover(isPresented: onboardingBinding) {
            OnboardingView(onCreateAccount: {
                // A session restored behind the onboarding must not leave sign-up open for later.
                if case .authenticated = authManager.authState { return }
                showsRegister = true
            })
        }
        .onOpenURL { url in
            GIDSignIn.sharedInstance.handle(url)
            handleDeepLink(url)
        }
        .onReceive(NotificationCenter.default.publisher(for: .spotlightNavigationRequested)) { notification in
            guard canStageRoute,
                  let route = notification.userInfo?["route"] as? Route else { return }
            pendingSpotlightRoute = route
        }
        .onChange(of: authManager.authState) { oldState, newState in
            switch newState {
            case .unauthenticated:
                // Whoever signs in next must not land on a route opened before.
                pendingSpotlightRoute = nil
                DeepLinkPendingAction.openPaymentEventId = nil
            case .authenticated:
                // Signing out later must open the login form, not sign-up.
                showsRegister = false
                let tappedRoute = NotificationManager.shared.takeRouteAwaitingSession()
                if oldState != .unauthenticated, let tappedRoute {
                    pendingSpotlightRoute = tappedRoute
                }
            case .unknown, .biometricLocked:
                break
            }
        }
        .onAppear {
            WidgetDataSync.shared.syncUserPlan(authManager.currentUser?.plan.rawValue)
            WidgetDataSync.shared.syncCurrencyCode(authManager.currentUser?.defaultCurrency)
        }
        .onChange(of: authManager.currentUser?.plan.rawValue) { _, newValue in
            WidgetDataSync.shared.syncUserPlan(newValue)
        }
        .onChange(of: authManager.currentUser?.defaultCurrency) { _, newValue in
            WidgetDataSync.shared.syncCurrencyCode(newValue)
        }
    }

    // MARK: - Offline Banner

    /// Banner shown at the top of the screen when the device has no network connectivity.
    private var offlineBanner: some View {
        HStack(spacing: 8) {
            Image(systemName: "wifi.slash")
                .font(.subheadline)

            Text(LocalizedStringKey("app.offline.banner"))
                .font(.subheadline)
                .fontWeight(.medium)
        }
        .foregroundStyle(.white)
        .frame(maxWidth: .infinity)
        .padding(.vertical, 10)
        .padding(.horizontal, 16)
        .background(SolennixColors.warning)
        .transition(.move(edge: .top).combined(with: .opacity))
    }

    // MARK: - Main Layout

    /// Adaptive layout:
    /// - iPhone (compact): always tabs
    /// - iPad portrait: tabs (like iPhone)
    /// - iPad landscape: sidebar split
    @ViewBuilder
    private var mainLayout: some View {
        if isRegularSizeClass {
            SidebarSplitLayout(pendingSpotlightRoute: $pendingSpotlightRoute)
        } else {
            CompactTabLayout(apiClient: apiClient, pendingSpotlightRoute: $pendingSpotlightRoute)
        }
    }

    @ViewBuilder
    private var authenticatedLayout: some View {
        switch portalDestination(forRole: authManager.currentUser?.role) {
        case .secretary:
            AssistantPortalView(apiClient: apiClient)
        case .teamMember:
            TeamMemberPortalView(apiClient: apiClient)
        case .organizer:
            mainLayout
        }
    }

    /// The production auth-driven content switch (bypassed only under the DEBUG
    /// UI-test gate above). Each branch carries `.transition(.opacity)` so that
    /// when `authState` resolves out of `.unknown`, the splash fades into the
    /// real content instead of hard-swapping. The cross-fade is driven by the
    /// `.animation(.smooth, value: authManager.authState)` on the container in
    /// `body` — it is gated on the auth state, never on a timer.
    @ViewBuilder
    private var authDrivenContent: some View {
        switch authManager.authState {
        case .unknown:
            SplashView()
                .transition(.opacity)

        case .unauthenticated:
            AuthFlowView(
                deepLinkResetToken: $deepLinkResetToken,
                deepLinkTeamInviteToken: $deepLinkTeamInviteToken,
                showsRegister: $showsRegister
            )
            .transition(.opacity)

        case .biometricLocked:
            BiometricGateView()
                .transition(.opacity)

        case .authenticated:
            authenticatedLayout
                .transition(.opacity)
        }
    }

    /// Onboarding cover binding. Suppressed under the DEBUG UI-test bypass so the
    /// real tab layout is directly inspectable.
    private var onboardingBinding: Binding<Bool> {
        Binding(
            get: {
                #if DEBUG
                return !hasSeenOnboarding && !SolennixUITestBypass.skipsOnboarding
                #else
                return !hasSeenOnboarding
                #endif
            },
            set: { newValue in hasSeenOnboarding = !newValue }
        )
    }

    // MARK: - Deep Link Handling

    /// Opened from a closed app, the link arrives while the session is still being
    /// restored (or behind Face ID). The route waits in `pendingSpotlightRoute`
    /// until the main layout appears; only a signed-out user has nowhere to go.
    private var canStageRoute: Bool {
        if case .unauthenticated = authManager.authState { return false }
        return true
    }

    private func handleDeepLink(_ url: URL) {
        guard let action = DeepLinkHandler.handle(url) else { return }

        switch action {
        case .resetPassword(let token):
            deepLinkResetToken = token
        case .teamInvite(let token):
            deepLinkTeamInviteToken = token
        case .showEvent(let id):
            // Event/payment deep links need the main layout to navigate into.
            // Mirror the guard used by `.spotlightNavigationRequested`.
            guard canStageRoute else { return }
            pendingSpotlightRoute = .eventDetail(id: id)
        case .showEventPayment(let id):
            guard canStageRoute else { return }
            // Stage the one-shot flag before pushing the route so EventDetailView
            // consumes it in its `.task` right after `loadData`.
            DeepLinkPendingAction.openPaymentEventId = id
            pendingSpotlightRoute = .eventDetail(id: id)
        case .showPublicRequest(let id):
            // #1124 — push / cold-start deep link into request detail (UI #1122).
            guard canStageRoute else { return }
            pendingSpotlightRoute = .publicRequestDetail(id: id)
        }
    }
}

// MARK: - Splash View

/// A minimal splash screen shown while the auth state is being determined.
///
/// Mirrors the `UILaunchScreen` storyboard (Info.plist `UIImageName=SolennixLogoIcon`
/// + `UIColorName=Background`) so the launch frame and the first SwiftUI frame are
/// pixel-identical: the brand logo centered on `Background`. The logo is rendered
/// at its natural device-scaled size (no forced frame) to match the launch screen's
/// intrinsic rendering of the shared `SolennixLogoIcon` asset. A subtle
/// `ProgressView` sits beneath the logo to keep the "determining auth state"
/// affordance while auth resolves, then the whole splash fades out (see the
/// `.transition(.opacity)` + `.animation(value: authManager.authState)` in
/// `authDrivenContent`).
struct SplashView: View {
    var body: some View {
        VStack(spacing: 24) {
            Spacer()

            // Hero: same asset + background as UILaunchScreen → no visible swap.
            Image("SolennixLogoIcon")
                .accessibilityHidden(true)

            ProgressView()
                .controlSize(.regular)
                .tint(SolennixColors.primary)

            Spacer()
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(SolennixColors.background)
    }
}

// MARK: - Preview

#Preview("Authenticated - Compact") {
    let keychain = KeychainHelper.standard
    let auth = AuthManager(keychain: keychain)

    ContentView()
        .environment(auth)
}

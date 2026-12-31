import Foundation

// MARK: - Onboarding Strings

enum OnboardingStrings {
    // MARK: - Navigation Actions
    static var actionSkip: String { FeatureL10n.text("onboarding.action.skip", "Omitir") }
    static var actionNext: String { FeatureL10n.text("onboarding.action.next", "Siguiente") }
    static var actionCreateAccount: String { FeatureL10n.text("onboarding.action.create_account", "Crear cuenta gratis") }
    static var actionSignIn: String { FeatureL10n.text("onboarding.action.sign_in", "Ya tengo cuenta") }

    // MARK: - Page 0: What Solennix does
    static var coreFeaturesTitle: String { FeatureL10n.text("onboarding.core_features.title", "Todo tu negocio de eventos, en un solo lugar") }
    static var coreFeaturesItem1: String { FeatureL10n.text("onboarding.core_features.item1", "Cotizaciones y contratos en PDF") }
    static var coreFeaturesItem2: String { FeatureL10n.text("onboarding.core_features.item2", "Pagos y saldos de cada evento") }
    static var coreFeaturesItem3: String { FeatureL10n.text("onboarding.core_features.item3", "Catálogo e inventario bajo control") }
    static var coreFeaturesItem4: String { FeatureL10n.text("onboarding.core_features.item4", "Calendario y clientes siempre a la mano") }

    // MARK: - Page 1: Get Started (same three steps as the dashboard checklist)
    static var getStartedTitle: String { FeatureL10n.text("onboarding.get_started.title", "Envía tu primera cotización hoy") }
    static var getStartedDescription: String { FeatureL10n.text("onboarding.get_started.description", "Empieza gratis, sin tarjeta.") }
    static var getStartedItem1: String { FeatureL10n.text("onboarding.get_started.item1", "Elige tu rubro y carga productos de ejemplo") }
    static var getStartedItem2: String { FeatureL10n.text("onboarding.get_started.item2", "Arma la cotización y comparte el PDF") }
    static var getStartedItem3: String { FeatureL10n.text("onboarding.get_started.item3", "Cuando te confirmen, conviértela en evento") }

    // MARK: - iPad Brand Panel (shared with Login but grouped here)
    static var brandSubtitle: String { FeatureL10n.text("onboarding.brand.subtitle", "Cada detalle importa") }
    static var brandFeatureEvents: String { FeatureL10n.text("onboarding.brand.feature_events", "Gestiona eventos de principio a fin") }
    static var brandFeatureClients: String { FeatureL10n.text("onboarding.brand.feature_clients", "CRM integrado para tus clientes") }
    static var brandFeatureReports: String { FeatureL10n.text("onboarding.brand.feature_reports", "Reportes financieros en tiempo real") }
}

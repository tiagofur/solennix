import SwiftUI
import SolennixCore
import SolennixDesign
import SolennixNetwork

// MARK: - Starter Catalog Picker

/// "¿A qué te dedicas?" — lets a new organizer load an editable example catalog
/// for their business vertical in one tap. Parity with web `StarterCatalogPicker`.
/// Shown inside the onboarding checklist only while the catalog is empty.
struct StarterCatalogPickerView: View {

    @Environment(\.apiClient) private var apiClient
    @Environment(ToastManager.self) private var toastManager

    /// Called after the catalog was created so the dashboard can refresh counts.
    let onApplied: () -> Void

    @State private var response: StarterCatalogsResponse?
    @State private var selected: String?
    @State private var isApplying = false
    @State private var loadFailed = false

    private func tr(_ key: String, _ value: String) -> String {
        FeatureL10n.text(key, value)
    }

    private var selectedCatalog: StarterCatalog? {
        response?.catalogs.first { $0.vertical == selected }
    }

    var body: some View {
        Group {
            if let response {
                content(response)
            } else if !loadFailed {
                ProgressView()
                    .frame(maxWidth: .infinity)
                    .padding(Spacing.md)
            }
        }
        .task { await load() }
    }

    @ViewBuilder
    private func content(_ response: StarterCatalogsResponse) -> some View {
        VStack(alignment: .leading, spacing: Spacing.sm) {
            HStack(alignment: .top, spacing: Spacing.sm) {
                Image(systemName: "sparkles")
                    .font(.subheadline)
                    .foregroundStyle(SolennixColors.primary)
                VStack(alignment: .leading, spacing: Spacing.xxs) {
                    Text(tr("dashboard.starter.title", "¿A qué te dedicas?"))
                        .font(.subheadline)
                        .fontWeight(.semibold)
                        .foregroundStyle(SolennixColors.text)
                    Text(tr("dashboard.starter.subtitle", "Te cargamos un catálogo de ejemplo para que cotices en minutos. Después lo editas a tu gusto."))
                        .font(.caption)
                        .foregroundStyle(SolennixColors.textSecondary)
                }
            }

            VStack(spacing: Spacing.xs) {
                ForEach(response.catalogs) { catalog in
                    verticalRow(catalog)
                }
            }

            if let catalog = selectedCatalog {
                preview(catalog, pricesIncluded: response.pricesIncluded)
            }

            PremiumButton(
                title: tr("dashboard.starter.apply", "Cargar este catálogo"),
                isLoading: isApplying,
                isDisabled: selected == nil || isApplying,
                icon: "square.and.arrow.down"
            ) {
                Task { await apply() }
            }

            NavigationLink(value: Route.productForm()) {
                Text(tr("dashboard.starter.skip", "Prefiero cargar mis productos"))
                    .font(.caption)
                    .fontWeight(.medium)
                    .foregroundStyle(SolennixColors.primary)
                    .frame(maxWidth: .infinity)
            }
            .buttonStyle(.plain)
        }
        .padding(Spacing.sm)
        .background(SolennixColors.surfaceAlt.opacity(0.5))
        .clipShape(RoundedRectangle(cornerRadius: CornerRadius.md))
    }

    private func verticalRow(_ catalog: StarterCatalog) -> some View {
        let isSelected = selected == catalog.vertical
        return Button {
            selected = catalog.vertical
        } label: {
            HStack(spacing: Spacing.sm) {
                Image(systemName: isSelected ? "largecircle.fill.circle" : "circle")
                    .foregroundStyle(isSelected ? SolennixColors.primary : SolennixColors.textTertiary)
                VStack(alignment: .leading, spacing: Spacing.xxs) {
                    Text(catalog.label)
                        .font(.subheadline)
                        .fontWeight(.medium)
                        .foregroundStyle(SolennixColors.text)
                    Text(catalog.description)
                        .font(.caption)
                        .foregroundStyle(SolennixColors.textSecondary)
                        .multilineTextAlignment(.leading)
                }
                Spacer(minLength: 0)
            }
            .padding(Spacing.sm)
            .background(isSelected ? SolennixColors.primaryLight : SolennixColors.card)
            .clipShape(RoundedRectangle(cornerRadius: CornerRadius.md))
            .overlay(
                RoundedRectangle(cornerRadius: CornerRadius.md)
                    .stroke(isSelected ? SolennixColors.primary : SolennixColors.border, lineWidth: 1)
            )
        }
        .buttonStyle(.plain)
        .accessibilityAddTraits(isSelected ? [.isSelected] : [])
    }

    private func preview(_ catalog: StarterCatalog, pricesIncluded: Bool) -> some View {
        VStack(alignment: .leading, spacing: Spacing.xs) {
            Text(FeatureL10n.format("dashboard.starter.preview", "Se crearán %d productos:", catalog.products.count))
                .font(.caption)
                .foregroundStyle(SolennixColors.textSecondary)
            ForEach(catalog.products, id: \.name) { product in
                HStack {
                    Text(product.name)
                        .font(.caption)
                        .foregroundStyle(SolennixColors.text)
                        .lineLimit(1)
                    Spacer()
                    if pricesIncluded {
                        Text(DashboardFormatting.currencyMXN(product.basePrice))
                            .font(.caption)
                            .foregroundStyle(SolennixColors.textSecondary)
                    }
                }
            }
            Text(pricesIncluded
                 ? tr("dashboard.starter.prices_hint", "Los precios son de referencia: ajústalos a los tuyos desde Productos.")
                 : tr("dashboard.starter.no_prices_hint", "Los productos se crean sin precio: carga los tuyos desde Productos."))
                .font(.caption2)
                .foregroundStyle(SolennixColors.textTertiary)
        }
        .padding(Spacing.sm)
    }

    // MARK: - Actions

    private func load() async {
        guard response == nil else { return }
        do {
            response = try await apiClient.fetchStarterCatalogs()
        } catch {
            // The picker is optional: on failure the checklist still offers
            // the manual "add a product" step.
            loadFailed = true
        }
    }

    private func apply() async {
        guard let selected, !isApplying else { return }
        isApplying = true
        defer { isApplying = false }
        do {
            _ = try await apiClient.applyStarterCatalog(vertical: selected)
            toastManager.show(
                message: tr("dashboard.starter.applied", "Listo: tu catálogo de ejemplo ya está cargado"),
                type: .success
            )
            onApplied()
        } catch {
            toastManager.show(
                message: tr("dashboard.starter.error", "No pudimos cargar el catálogo de ejemplo"),
                type: .error
            )
        }
    }
}

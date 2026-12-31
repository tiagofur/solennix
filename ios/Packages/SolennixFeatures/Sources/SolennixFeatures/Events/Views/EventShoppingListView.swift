import SwiftUI
import SolennixCore
import SolennixDesign
import SolennixNetwork

private func tr(_ key: String, _ value: String) -> String {
    FeatureL10n.text(key, value)
}

// MARK: - Aggregated Ingredient

struct AggregatedIngredient: Identifiable {
    let id: String
    let name: String
    let unit: String
    var quantityRequired: Double
    var unitCost: Double
    var currentStock: Double

    var totalCost: Double { quantityRequired * unitCost }
    var needsToBuy: Bool { quantityRequired > currentStock }
    var toBuyQuantity: Double { max(quantityRequired - currentStock, 0) }
}

// MARK: - Batch Ingredient Response

struct BatchIngredient: Codable {
    let productId: String
    let inventoryId: String
    let ingredientName: String?
    let unit: String?
    let quantityRequired: Double
    let unitCost: Double?
    let type: String?
    let currentStock: Double?
    let inventory: IngredientInventory?

    struct IngredientInventory: Codable {
        let ingredientName: String?
        let unit: String?
        let unitCost: Double?
        let currentStock: Double?
    }
}

// MARK: - Event Shopping List View

public struct EventShoppingListView: View {

    let eventId: String

    @State private var viewModel: EventDetailViewModel
    @State private var ingredients: [AggregatedIngredient] = []
    @State private var isLoadingIngredients = false

    private let apiClient: APIClient

    public init(eventId: String, apiClient: APIClient) {
        self.eventId = eventId
        self.apiClient = apiClient
        self._viewModel = State(initialValue: EventDetailViewModel(apiClient: apiClient))
    }

    public var body: some View {
        Group {
            if (viewModel.isLoading && viewModel.event == nil) || isLoadingIngredients {
                ProgressView(tr("events.shopping.loading", "Cargando lista de compras..."))
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else if let event = viewModel.event {
                content(event)
            } else {
                ContentUnavailableView {
                    Label(tr("common.error", "Error"), systemImage: "exclamationmark.triangle")
                } description: {
                    Text(viewModel.errorMessage ?? tr("events.shopping.load_error_fallback", "No se pudo cargar"))
                }
            }
        }
        .background(SolennixColors.surfaceGrouped)
        .navigationTitle(tr("events.shopping.title", "Lista de Compras"))
        .navigationBarTitleDisplayMode(.inline)
        .task {
            await viewModel.loadData(eventId: eventId)
            await loadIngredients()
        }
    }

    private func content(_ event: Event) -> some View {
        ScrollView {
            VStack(spacing: Spacing.lg) {
                // Header info
                VStack(spacing: Spacing.xs) {
                    Text(tr("events.shopping.supplies_list", "LISTA DE INSUMOS"))
                        .font(.caption)
                        .fontWeight(.black)
                        .foregroundStyle(SolennixColors.textTertiary)
                        .textCase(.uppercase)

                    Text(event.serviceType)
                        .font(.headline)
                        .foregroundStyle(SolennixColors.text)

                    Text(formatDate(event.eventDate))
                        .font(.caption)
                        .foregroundStyle(SolennixColors.textSecondary)
                }
                .frame(maxWidth: .infinity)
                .padding(Spacing.lg)
                .solennixCard(border: false)

                // Summary stats
                let purchaseSupplies = viewModel.supplies.filter { $0.source == .purchase }
                if !ingredients.isEmpty || !purchaseSupplies.isEmpty {
                    let needToBuy = ingredients.filter { $0.needsToBuy }
                    let toBuyCount = needToBuy.count + purchaseSupplies.count
                    let totalCost = Self.estimatedCost(ingredients: ingredients, supplies: viewModel.supplies)

                    HStack(spacing: Spacing.md) {
                        statBadge(
                            value: "\(ingredients.count)",
                            label: tr("events.shopping.stat_ingredients", "Ingredientes"),
                            color: SolennixColors.primary
                        )
                        statBadge(
                            value: "\(toBuyCount)",
                            label: tr("events.shopping.stat_to_buy", "Por Comprar"),
                            color: toBuyCount == 0 ? SolennixColors.success : SolennixColors.error
                        )
                        statBadge(
                            value: totalCost.asMoney,
                            label: tr("events.shopping.stat_estimated_cost", "Costo Est."),
                            color: SolennixColors.warning
                        )
                    }
                }

                // Ingredients from products
                if !ingredients.isEmpty {
                    VStack(alignment: .leading, spacing: Spacing.sm) {
                        Text(tr("events.shopping.ingredients_label", "Ingredientes de Productos"))
                            .font(.headline)
                            .foregroundStyle(SolennixColors.text)
                            .padding(.horizontal, Spacing.xs)

                        ForEach(ingredients) { ingredient in
                            ingredientRow(ingredient)
                        }
                    }
                }

                // Per-event supplies (purchase)
                if !purchaseSupplies.isEmpty {
                    VStack(alignment: .leading, spacing: Spacing.sm) {
                        Text(tr("events.shopping.purchase_new", "Insumos por Evento — Compra Nueva"))
                            .font(.headline)
                            .foregroundStyle(SolennixColors.text)
                            .padding(.horizontal, Spacing.xs)

                        ForEach(purchaseSupplies) { supply in
                            HStack {
                                VStack(alignment: .leading, spacing: 2) {
                                    Text(supply.supplyName ?? tr("events.shopping.supply_fallback", "Insumo"))
                                        .font(.body)
                                        .fontWeight(.medium)
                                        .foregroundStyle(SolennixColors.text)

                                    Text(FeatureL10n.format("events.shopping.qty_units", "%@ unidades", formatQuantity(supply.quantity)))
                                        .font(.caption)
                                        .foregroundStyle(SolennixColors.textSecondary)
                                }

                                Spacer()

                                Text((supply.quantity * supply.unitCost).asMoney)
                                    .font(.body)
                                    .fontWeight(.bold)
                                    .foregroundStyle(SolennixColors.warning)
                            }
                            .padding(Spacing.md)
                            .solennixCard(radius: CornerRadius.md, border: false)
                        }
                    }
                }

                // Per-event supplies (stock)
                let stockSupplies = viewModel.supplies.filter { $0.source == .stock }
                if !stockSupplies.isEmpty {
                    VStack(alignment: .leading, spacing: Spacing.sm) {
                        Text(tr("events.shopping.from_stock", "Insumos por Evento — Del Stock"))
                            .font(.headline)
                            .foregroundStyle(SolennixColors.text)
                            .padding(.horizontal, Spacing.xs)

                        ForEach(stockSupplies) { supply in
                            HStack {
                                Text(supply.supplyName ?? tr("events.shopping.supply_fallback", "Insumo"))
                                    .font(.body)
                                    .fontWeight(.medium)
                                    .foregroundStyle(SolennixColors.text)

                                Spacer()

                                Text("x\(formatQuantity(supply.quantity))")
                                    .font(.subheadline)
                                    .fontWeight(.medium)
                                    .foregroundStyle(SolennixColors.success)
                            }
                            .padding(Spacing.md)
                            .solennixCard(radius: CornerRadius.md, shadow: false, border: false)
                        }
                    }
                }

                if ingredients.isEmpty && viewModel.supplies.isEmpty {
                    ContentUnavailableView {
                        Label(tr("events.shopping.empty_title", "Sin Compras"), systemImage: "cart")
                    } description: {
                        Text(tr("events.shopping.empty_message", "Este evento no requiere compras adicionales"))
                    }
                }
            }
            .padding(.horizontal, Spacing.md)
            .padding(.vertical, Spacing.lg)
        }
    }

    private func ingredientRow(_ ingredient: AggregatedIngredient) -> some View {
        HStack {
            VStack(alignment: .leading, spacing: 2) {
                Text(ingredient.name)
                    .font(.body)
                    .fontWeight(.medium)
                    .foregroundStyle(SolennixColors.text)

                HStack(spacing: Spacing.sm) {
                    Text(FeatureL10n.format("events.shopping.required_qty", "Necesario: %1$@ %2$@", formatQuantity(ingredient.quantityRequired), ingredient.unit))
                        .font(.caption)
                        .foregroundStyle(SolennixColors.textSecondary)

                    Text(FeatureL10n.format("events.shopping.stock_qty", "Stock: %@", formatQuantity(ingredient.currentStock)))
                        .font(.caption)
                        .foregroundStyle(ingredient.needsToBuy ? SolennixColors.error : SolennixColors.success)
                }
            }

            Spacer()

            if ingredient.needsToBuy {
                VStack(alignment: .trailing, spacing: 2) {
                    Text(tr("events.shopping.buy", "Comprar"))
                        .font(.caption2)
                        .fontWeight(.bold)
                        .foregroundStyle(SolennixColors.error)

                    Text(formatQuantity(ingredient.toBuyQuantity))
                        .font(.subheadline)
                        .fontWeight(.bold)
                        .foregroundStyle(SolennixColors.error)
                }
                .padding(.horizontal, Spacing.sm)
                .padding(.vertical, Spacing.xs)
                .background(SolennixColors.errorBg)
                .clipShape(RoundedRectangle(cornerRadius: CornerRadius.md))
            } else {
                Image(systemName: "checkmark.circle.fill")
                    .font(.title3)
                    .foregroundStyle(SolennixColors.success)
            }
        }
        .padding(Spacing.md)
        .background(ingredient.needsToBuy ? SolennixColors.errorBg.opacity(0.3) : SolennixColors.card)
        .clipShape(RoundedRectangle(cornerRadius: CornerRadius.md))
        .shadowSm()
    }

    private func statBadge(value: String, label: String, color: Color) -> some View {
        VStack(spacing: 2) {
            Text(value)
                .font(.caption)
                .fontWeight(.bold)
                .foregroundStyle(color)
                .lineLimit(1)
                .minimumScaleFactor(0.6)

            Text(label)
                .font(.caption2)
                .foregroundStyle(SolennixColors.textSecondary)
        }
        .frame(maxWidth: .infinity)
        .padding(.vertical, Spacing.md)
        .background(color.opacity(0.1))
        .clipShape(RoundedRectangle(cornerRadius: CornerRadius.md))
    }

    // MARK: - Load Ingredients

    @MainActor
    private func loadIngredients() async {
        let productIds = viewModel.products.map { $0.productId }
        guard !productIds.isEmpty else { return }

        isLoadingIngredients = true

        do {
            let body = AnyCodable(["product_ids": productIds])
            let batchIngredients: [BatchIngredient] = try await apiClient.post(Endpoint.batchIngredients, body: body)

            let productQuantities = Dictionary(
                viewModel.products.map { ($0.productId, $0.quantity) },
                uniquingKeysWith: { _, last in last }
            )

            ingredients = Self.aggregate(batchIngredients, productQuantities: productQuantities)
        } catch {
            // Non-fatal: ingredients are supplementary info
        }

        isLoadingIngredients = false
    }

    /// What is left to buy: missing ingredients plus the supplies bought for the event.
    static func estimatedCost(ingredients: [AggregatedIngredient], supplies: [EventSupply]) -> Double {
        ingredients.reduce(0) { $0 + $1.toBuyQuantity * $1.unitCost }
            + supplies.filter { $0.source == .purchase }.reduce(0) { $0 + $1.quantity * $1.unitCost }
    }

    static func aggregate(
        _ batchIngredients: [BatchIngredient],
        productQuantities: [String: Double]
    ) -> [AggregatedIngredient] {
        var aggregated: [String: AggregatedIngredient] = [:]

        for ing in batchIngredients {
            guard ing.type == "ingredient" else { continue }
            let key = ing.inventoryId
            let required = ing.quantityRequired * (productQuantities[ing.productId] ?? 0)

            if var existing = aggregated[key] {
                existing.quantityRequired += required
                aggregated[key] = existing
            } else {
                aggregated[key] = AggregatedIngredient(
                    id: key,
                    name: ing.ingredientName ?? ing.inventory?.ingredientName ?? tr("events.shopping.supply_fallback", "Insumo"),
                    unit: ing.unit ?? ing.inventory?.unit ?? "",
                    quantityRequired: required,
                    unitCost: ing.unitCost ?? ing.inventory?.unitCost ?? 0,
                    currentStock: ing.currentStock ?? ing.inventory?.currentStock ?? 0
                )
            }
        }

        return Array(aggregated.values).sorted { $0.needsToBuy && !$1.needsToBuy }
    }

    // MARK: - Helpers

    private func formatDate(_ dateString: String) -> String {
        guard let date = Date.fromServerDay(dateString) else { return dateString }
        // UTC display formatter — parse/display timezone must match to avoid day shift.
        let day = date.formattedServerDayTemplate("EEEEdMMMMyyyy", locale: FeatureL10n.locale)
        return day.prefix(1).uppercased() + day.dropFirst()
    }

    private func formatQuantity(_ value: Double) -> String {
        value.truncatingRemainder(dividingBy: 1) == 0
            ? String(format: "%.0f", value)
            : String(format: "%.2f", value)
    }
}

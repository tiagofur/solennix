import Foundation
import Observation
import SolennixCore
import SolennixNetwork

// MARK: - Inventory Form Request Body

private struct InventoryFormBody: Encodable {
    let ingredientName: String
    let type: String
    let currentStock: Double
    let minimumStock: Double
    let unit: String
    let unitCost: Double?
}

// MARK: - Inventory Form View Model

@Observable
public final class InventoryFormViewModel {

    // MARK: - Form State

    public var ingredientName: String = ""
    public var type: InventoryType = .ingredient
    public var currentStock: Double = 0
    public var minimumStock: Double = 0
    public var unit: String = InventoryStrings.unitDefault
    public var unitCost: Double?

    // MARK: - UI State

    public var isLoading: Bool = false
    public var isSaving: Bool = false
    public var errorMessage: String?
    /// Set when the record being edited did not load. Saving is blocked until a retry works.
    public private(set) var loadError: String?

    // MARK: - Haptic Counters (observed by InventoryFormView via .sensoryFeedback)

    /// Incremented on successful save — triggers `.sensoryFeedback(.success, trigger:)`.
    public var saveSuccessCounter: Int = 0
    /// Incremented on save error — triggers `.sensoryFeedback(.error, trigger:)`.
    public var saveErrorCounter: Int = 0

    // MARK: - Dirty State

    private var initialIngredientName: String = ""
    private var initialType: InventoryType = .ingredient
    private var initialCurrentStock: Double = 0
    private var initialMinimumStock: Double = 0
    private var initialUnit: String = InventoryStrings.unitDefault
    private var initialUnitCost: Double? = nil

    /// True when any field differs from its loaded (or default) initial value.
    public var isDirty: Bool {
        ingredientName != initialIngredientName
            || type != initialType
            || currentStock != initialCurrentStock
            || minimumStock != initialMinimumStock
            || unit != initialUnit
            || unitCost != initialUnitCost
    }

    // MARK: - Validation

    public var nameError: String?
    public var stockError: String?

    /// Pure computed validity check — does NOT mutate error props (fix #9: avoids re-render loop).
    /// Call `validateForm()` explicitly on save or field commit to surface inline error messages.
    public var isValid: Bool {
        let nameOk = ingredientName.trimmingCharacters(in: .whitespacesAndNewlines).count >= 2
        let stockOk = currentStock >= 0 && minimumStock >= 0 && (unitCost == nil || (unitCost ?? 0) >= 0)
        return loadError == nil && nameOk && stockOk
    }

    // MARK: - Unit Options

    public static var unitGroups: [(String, [String])] {
        [
            (InventoryStrings.weightGroup, ["kg", "g", "oz", "lb"]),
            (InventoryStrings.volumeGroup, ["L", "ml", "galon"]),
            (InventoryStrings.countGroup, ["piezas", "unidades", "docenas", "porciones"])
        ]
    }

    // MARK: - Mode

    public let itemId: String?
    public var isEditing: Bool { itemId != nil }

    // MARK: - Dependencies

    private let apiClient: APIClient

    // MARK: - Init

    public init(apiClient: APIClient, itemId: String? = nil) {
        self.apiClient = apiClient
        self.itemId = itemId
    }

    // MARK: - Load Data

    @MainActor
    public func loadData() async {
        guard let id = itemId else { return }

        isLoading = true
        errorMessage = nil
        loadError = nil

        do {
            let item: InventoryItem = try await apiClient.get(Endpoint.inventoryItem(id))
            populateForm(from: item)
        } catch {
            loadError = mapError(error)
        }

        isLoading = false
    }

    private func populateForm(from item: InventoryItem) {
        ingredientName = item.ingredientName
        type = item.type
        currentStock = item.currentStock
        minimumStock = item.minimumStock
        unit = item.unit
        unitCost = item.unitCost
        // Snapshot initial values so isDirty can compare
        initialIngredientName = ingredientName
        initialType = type
        initialCurrentStock = currentStock
        initialMinimumStock = minimumStock
        initialUnit = unit
        initialUnitCost = unitCost
    }

    // MARK: - Validation

    @discardableResult
    public func validateForm() -> Bool {
        nameError = nil
        stockError = nil

        if ingredientName.trimmingCharacters(in: .whitespacesAndNewlines).count < 2 {
            nameError = InventoryStrings.validationNameMin
        }

        if currentStock < 0 {
            stockError = InventoryStrings.validationStockNegative
        }

        if minimumStock < 0 {
            stockError = InventoryStrings.validationMinimumNegative
        }

        if let cost = unitCost, cost < 0 {
            stockError = InventoryStrings.validationCostNegative
        }

        return nameError == nil && stockError == nil
    }

    // MARK: - Save

    @MainActor
    public func save() async -> Bool {
        guard loadError == nil, validateForm() else { return false }

        isSaving = true
        errorMessage = nil

        do {
            let body = InventoryFormBody(
                ingredientName: ingredientName.trimmingCharacters(in: .whitespacesAndNewlines),
                type: type.rawValue,
                currentStock: currentStock,
                minimumStock: minimumStock,
                unit: unit,
                unitCost: unitCost
            )

            if isEditing, let id = itemId {
                let _: InventoryItem = try await apiClient.put(Endpoint.inventoryItem(id), body: body)
            } else {
                let _: InventoryItem = try await apiClient.post(Endpoint.inventory, body: body)
            }

            saveSuccessCounter &+= 1
            isSaving = false
            return true
        } catch {
            errorMessage = mapError(error)
            saveErrorCounter &+= 1
            isSaving = false
            return false
        }
    }

    // MARK: - Error Mapping

    private func mapError(_ error: Error) -> String {
        if let apiError = error as? APIError {
            return apiError.errorDescription ?? InventoryStrings.unexpectedError
        }
        return InventoryStrings.unexpectedRetryError
    }
}

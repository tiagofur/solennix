import Foundation
import Observation
import PhotosUI
import SwiftUI
import SolennixCore
import SolennixNetwork

// MARK: - Product Form Request Bodies

private struct ProductBody: Encodable {
    let name: String
    let category: String
    let basePrice: Double
    let isActive: Bool
    let showOnPublicProfile: Bool
    let isFeatured: Bool
    let imageUrl: String?
    let staffTeamId: String?
}

private struct RecipeIngredientBody: Encodable {
    let inventoryId: String
    let quantityRequired: Double
    let capacity: Double?
    let bringToEvent: Bool?
}

private struct RecipeIngredientsWrapper: Encodable {
    let ingredients: [RecipeIngredientBody]
}

private struct StatusResponse: Decodable {
    let status: String
}

private struct RecipeSnapshot: Equatable {
    let inventoryId: String
    let quantityRequired: Double
}

// MARK: - Recipe Item

public struct RecipeItem: Identifiable, Hashable {
    public let id: String
    public var inventoryId: String
    public var quantityRequired: Double
    public var inventoryName: String?
    public var unit: String?
    public var type: InventoryType
    /// Not editable here, but the save replaces the whole recipe, so both must be sent back.
    public let capacity: Double?
    public let bringToEvent: Bool?

    public init(
        id: String = UUID().uuidString,
        inventoryId: String = "",
        quantityRequired: Double = 1,
        inventoryName: String? = nil,
        unit: String? = nil,
        type: InventoryType = .ingredient,
        capacity: Double? = nil,
        bringToEvent: Bool? = nil
    ) {
        self.id = id
        self.inventoryId = inventoryId
        self.quantityRequired = quantityRequired
        self.inventoryName = inventoryName
        self.unit = unit
        self.type = type
        self.capacity = capacity
        self.bringToEvent = bringToEvent
    }
}

// MARK: - Product Form View Model

@Observable
public final class ProductFormViewModel {

    // MARK: - Form State

    public var name: String = ""
    public var category: String = ""
    public var basePrice: Double = 0
    public var isActive: Bool = true
    /// Show this product on the organizer public profile. New products default
    /// to visible; no plan cap applies.
    public var showOnPublicProfile: Bool = true
    /// Highlight this service (sorts first on the public profile). Orthogonal to
    /// showOnPublicProfile (visibility vs. hierarchy). No plan cap.
    public var isFeatured: Bool = false
    public var imageUrl: String?
    public var selectedPhoto: PhotosPickerItem?
    public var localImageData: Data?

    // MARK: - Staff Team (Ola 3)

    /// Team opcional que se expande en staff al agregar el producto a un evento.
    public var staffTeamId: String?
    public var availableStaffTeams: [StaffTeam] = []

    // MARK: - Recipe

    public var ingredients: [RecipeItem] = []
    public var equipment: [RecipeItem] = []
    public var supplies: [RecipeItem] = []

    /// The save replaces the whole stored recipe, so an edit may only send it once it has loaded.
    public private(set) var isRecipeLoaded: Bool
    public private(set) var isRecipeLoading: Bool = false
    private var isProductLoaded: Bool = false

    // MARK: - Inventory Items (for pickers)

    public var inventoryItems: [InventoryItem] = []

    public var ingredientInventoryItems: [InventoryItem] {
        inventoryItems.filter { $0.type == .ingredient }
    }

    public var equipmentInventoryItems: [InventoryItem] {
        inventoryItems.filter { $0.type == .equipment }
    }

    public var supplyInventoryItems: [InventoryItem] {
        inventoryItems.filter { $0.type == .supply }
    }

    // MARK: - Categories

    public var existingCategories: [String] = []
    public var showCategoryPicker: Bool = false
    public var customCategory: String = ""

    // MARK: - UI State

    public var isLoading: Bool = false
    public var isSaving: Bool = false
    public var errorMessage: String?
    /// Set when the record being edited did not load. Saving is blocked until a retry works.
    public private(set) var loadError: String?
    public var planLimitMessage: String?

    // MARK: - Haptic Counters (observed by ProductFormView via .sensoryFeedback)

    /// Incremented on successful save — triggers `.sensoryFeedback(.success, trigger:)`.
    public var saveSuccessCounter: Int = 0
    /// Incremented on save error — triggers `.sensoryFeedback(.error, trigger:)`.
    public var saveErrorCounter: Int = 0

    // MARK: - Dirty State

    private var initialName: String = ""
    private var initialCategory: String = ""
    private var initialBasePrice: Double = 0
    private var initialIsActive: Bool = true
    private var initialShowOnPublicProfile: Bool = true
    private var initialIsFeatured: Bool = false
    private var initialStaffTeamId: String?
    private var initialRecipeSnapshot: [RecipeSnapshot] = []

    /// True when any core field, recipe, or local image differs from its loaded (or default) initial value.
    public var isDirty: Bool {
        name != initialName
            || category != initialCategory
            || basePrice != initialBasePrice
            || isActive != initialIsActive
            || showOnPublicProfile != initialShowOnPublicProfile
            || isFeatured != initialIsFeatured
            || staffTeamId != initialStaffTeamId
            || localImageData != nil
            || currentRecipeSnapshot != initialRecipeSnapshot
    }

    private var currentRecipeSnapshot: [RecipeSnapshot] {
        (ingredients + equipment + supplies).map { RecipeSnapshot(inventoryId: $0.inventoryId, quantityRequired: $0.quantityRequired) }
    }

    // MARK: - Validation

    public var nameError: String?
    public var categoryError: String?

    /// Pure computed validity check — does NOT mutate error props (avoids re-render loop).
    /// Call `validateForm()` explicitly on save or field commit to surface inline error messages.
    public var isValid: Bool {
        let nameOk = name.trimmingCharacters(in: .whitespacesAndNewlines).count >= 2
        let categoryOk = !category.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        return loadError == nil && nameOk && categoryOk
    }

    // MARK: - Mode

    public let productId: String?
    public var isEditing: Bool { productId != nil }

    // MARK: - Dependencies

    private let apiClient: APIClient

    // MARK: - Init

    public init(apiClient: APIClient, productId: String? = nil) {
        self.apiClient = apiClient
        self.productId = productId
        self.isRecipeLoaded = productId == nil
    }

    // MARK: - Load Data

    @MainActor
    public func loadData() async {
        isLoading = true
        errorMessage = nil
        loadError = nil

        do {
            // Load inventory (non-blocking: if it fails, continue with empty list)
            do {
                let inventory: [InventoryItem] = try await apiClient.getAll(Endpoint.inventory)
                inventoryItems = inventory
            } catch {
                // Inventory sync failed (e.g. expired token), continue with empty list
                inventoryItems = []
            }

            // Load existing products for the category picker.
            let products: [Product] = try await apiClient.getAll(Endpoint.products)

            // Extract unique categories
            let cats = Set(products.map { $0.category }.filter { !$0.isEmpty })
            existingCategories = Array(cats).sorted()

            // Load staff teams (non-blocking: fallback to empty list)
            do {
                availableStaffTeams = try await apiClient.listStaffTeams()
            } catch {
                availableStaffTeams = []
            }

            // If editing, load product data
            if let id = productId {
                let product: Product = try await apiClient.get(Endpoint.product(id))
                populateForm(from: product)
                isProductLoaded = true

                await loadRecipe(id)
            }
        } catch {
            if isEditing, !isProductLoaded {
                loadError = mapError(error)
            } else {
                errorMessage = mapError(error)
            }
        }

        isLoading = false
    }

    /// Retries what failed to load without touching fields the user may have edited meanwhile.
    @MainActor
    public func retryRecipeLoad() async {
        guard let id = productId, !isRecipeLoaded, !isRecipeLoading else { return }

        isRecipeLoading = true
        if isProductLoaded {
            await loadRecipe(id)
        } else {
            await loadData()
        }
        isRecipeLoading = false
    }

    @MainActor
    private func loadRecipe(_ id: String) async {
        do {
            let productIngredients: [ProductIngredient] = try await apiClient.get(Endpoint.productIngredients(id))
            populateRecipe(from: productIngredients)
            isRecipeLoaded = true
        } catch {
            // isRecipeLoaded stays false: the form offers a retry and the save skips the recipe.
        }
    }

    private func populateForm(from product: Product) {
        name = product.name
        category = product.category
        basePrice = product.basePrice
        isActive = product.isActive
        showOnPublicProfile = product.showOnPublicProfile
        isFeatured = product.isFeatured
        imageUrl = product.imageUrl
        staffTeamId = product.staffTeamId
        // Snapshot initial values so isDirty can compare
        initialName = name
        initialCategory = category
        initialBasePrice = basePrice
        initialIsActive = isActive
        initialShowOnPublicProfile = showOnPublicProfile
        initialIsFeatured = isFeatured
        initialStaffTeamId = staffTeamId
    }

    private func populateRecipe(from productIngredients: [ProductIngredient]) {
        ingredients = []
        equipment = []
        supplies = []

        for pi in productIngredients {
            let item = RecipeItem(
                id: pi.id,
                inventoryId: pi.inventoryId,
                quantityRequired: pi.quantityRequired,
                inventoryName: pi.ingredientName,
                unit: pi.unit,
                type: pi.type ?? .ingredient,
                capacity: pi.capacity,
                bringToEvent: pi.bringToEvent
            )

            switch item.type {
            case .ingredient:
                ingredients.append(item)
            case .equipment:
                equipment.append(item)
            case .supply:
                supplies.append(item)
            }
        }
        // Snapshot recipe so isDirty can detect ingredient/equipment/supply changes
        initialRecipeSnapshot = currentRecipeSnapshot
    }

    // MARK: - Validation

    @discardableResult
    public func validateForm() -> Bool {
        nameError = nil
        categoryError = nil

        if name.trimmingCharacters(in: .whitespacesAndNewlines).count < 2 {
            nameError = ProductStrings.validationNameMin
        }

        if category.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            categoryError = ProductStrings.validationCategoryRequired
        }

        return nameError == nil && categoryError == nil
    }

    // MARK: - Recipe Management

    public func addIngredient() {
        ingredients.append(RecipeItem(type: .ingredient))
    }

    public func addEquipment() {
        equipment.append(RecipeItem(type: .equipment))
    }

    public func addSupply() {
        supplies.append(RecipeItem(type: .supply))
    }

    public func removeIngredient(at index: Int) {
        guard index < ingredients.count else { return }
        ingredients.remove(at: index)
    }

    public func removeEquipment(at index: Int) {
        guard index < equipment.count else { return }
        equipment.remove(at: index)
    }

    public func removeSupply(at index: Int) {
        guard index < supplies.count else { return }
        supplies.remove(at: index)
    }

    public func updateIngredient(at index: Int, inventoryId: String) {
        guard index < ingredients.count else { return }
        ingredients[index].inventoryId = inventoryId
        if let inv = inventoryItems.first(where: { $0.id == inventoryId }) {
            ingredients[index].inventoryName = inv.ingredientName
            ingredients[index].unit = inv.unit
        }
    }

    public func updateEquipment(at index: Int, inventoryId: String) {
        guard index < equipment.count else { return }
        equipment[index].inventoryId = inventoryId
        if let inv = inventoryItems.first(where: { $0.id == inventoryId }) {
            equipment[index].inventoryName = inv.ingredientName
            equipment[index].unit = inv.unit
        }
    }

    public func updateSupply(at index: Int, inventoryId: String) {
        guard index < supplies.count else { return }
        supplies[index].inventoryId = inventoryId
        if let inv = inventoryItems.first(where: { $0.id == inventoryId }) {
            supplies[index].inventoryName = inv.ingredientName
            supplies[index].unit = inv.unit
        }
    }

    // MARK: - Category Selection

    public func selectCategory(_ cat: String) {
        category = cat
        showCategoryPicker = false
    }

    public func selectCustomCategory() {
        let trimmed = customCategory.trimmingCharacters(in: .whitespacesAndNewlines)
        if !trimmed.isEmpty {
            category = trimmed
            customCategory = ""
            showCategoryPicker = false
        }
    }

    // MARK: - Photo Handling

    @MainActor
    public func handlePhotoSelection() async {
        guard let item = selectedPhoto else { return }

        do {
            if let data = try await item.loadTransferable(type: Data.self) {
                localImageData = data
            }
        } catch {
            errorMessage = ProductStrings.imageLoadError
        }

        // Clear selection to allow re-selecting the same photo
        selectedPhoto = nil
    }

    // MARK: - Save

    @MainActor
    public func save() async -> Bool {
        guard loadError == nil, validateForm() else { return false }

        isSaving = true
        errorMessage = nil

        do {
            // Upload image if new local image selected
            var finalImageUrl = imageUrl
            if let imageData = localImageData {
                let uploadResult = try await apiClient.upload(
                    Endpoint.uploadImage,
                    data: imageData,
                    filename: "product.jpg"
                )
                finalImageUrl = uploadResult.url
            }

            // Prepare product data
            let productData = ProductBody(
                name: name.trimmingCharacters(in: .whitespacesAndNewlines),
                category: category.trimmingCharacters(in: .whitespacesAndNewlines),
                basePrice: basePrice,
                isActive: isActive,
                showOnPublicProfile: showOnPublicProfile,
                isFeatured: isFeatured,
                imageUrl: finalImageUrl,
                staffTeamId: staffTeamId
            )

            // Prepare recipe data. Read together with the rows: a retry may finish while the product saves.
            let canSaveRecipe = isRecipeLoaded
            let allRecipeItems = ingredients + equipment + supplies
            let validRecipeItems = allRecipeItems.filter { !$0.inventoryId.isEmpty }
            let recipeData = validRecipeItems.map { item in
                RecipeIngredientBody(
                    inventoryId: item.inventoryId,
                    quantityRequired: item.quantityRequired,
                    capacity: item.capacity,
                    bringToEvent: item.bringToEvent
                )
            }

            if isEditing, let id = productId {
                // Update existing product
                let _: Product = try await apiClient.put(Endpoint.product(id), body: productData)

                // Update recipe
                if canSaveRecipe {
                    let recipeBody = RecipeIngredientsWrapper(ingredients: recipeData)
                    let _: StatusResponse = try await apiClient.put(
                        Endpoint.productIngredients(id),
                        body: recipeBody
                    )
                }
            } else {
                // Create new product
                let newProduct: Product = try await apiClient.post(Endpoint.products, body: productData)

                // Add recipe if any
                if !validRecipeItems.isEmpty {
                    let recipeBody = RecipeIngredientsWrapper(ingredients: recipeData)
                    let _: StatusResponse = try await apiClient.put(
                        Endpoint.productIngredients(newProduct.id),
                        body: recipeBody
                    )
                }
            }

            saveSuccessCounter &+= 1
            isSaving = false
            return true
        } catch let error as APIError {
            saveErrorCounter &+= 1
            isSaving = false
            if case .planLimitExceeded(let message, _, _, _) = error {
                planLimitMessage = message
            } else {
                errorMessage = mapError(error)
            }
            return false
        } catch {
            saveErrorCounter &+= 1
            errorMessage = mapError(error)
            isSaving = false
            return false
        }
    }

    // MARK: - Error Mapping

    private func mapError(_ error: Error) -> String {
        if let apiError = error as? APIError {
            return apiError.errorDescription ?? ProductStrings.unexpectedError
        }
        return ProductStrings.unexpectedRetryError
    }
}

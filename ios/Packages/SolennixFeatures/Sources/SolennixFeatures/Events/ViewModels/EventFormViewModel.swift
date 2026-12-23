import Foundation
import Observation
import SolennixCore
import SolennixNetwork

// MARK: - Local Model Structs

public struct SelectedProduct: Identifiable, Hashable {
    public let id = UUID()
    public var productId: String
    public var product: Product?
    public var quantity: Double
    public var unitPrice: Double
    public var discount: Double

    public init(productId: String, product: Product? = nil, quantity: Double = 1, unitPrice: Double = 0, discount: Double = 0) {
        self.productId = productId
        self.product = product
        self.quantity = quantity
        self.unitPrice = unitPrice
        self.discount = discount
    }
}

public struct SelectedExtra: Identifiable, Hashable {
    public let id = UUID()
    public var description: String
    public var cost: Double
    public var price: Double
    public var excludeUtility: Bool
    public var includeInChecklist: Bool

    public init(description: String = "", cost: Double = 0, price: Double = 0, excludeUtility: Bool = false, includeInChecklist: Bool = true) {
        self.description = description
        self.cost = cost
        self.price = price
        self.excludeUtility = excludeUtility
        self.includeInChecklist = includeInChecklist
    }
}

public struct SelectedEquipmentItem: Identifiable, Hashable {
    public let id = UUID()
    public var inventoryId: String
    public var name: String
    public var quantity: Int
    public var notes: String

    public init(inventoryId: String, name: String = "", quantity: Int = 1, notes: String = "") {
        self.inventoryId = inventoryId
        self.name = name
        self.quantity = quantity
        self.notes = notes
    }
}

public struct SelectedSupplyItem: Identifiable, Hashable {
    public let id = UUID()
    public var inventoryId: String
    public var name: String
    public var quantity: Double
    public var unitCost: Double
    public var source: SupplySource
    public var excludeCost: Bool

    public init(inventoryId: String, name: String = "", quantity: Double = 1, unitCost: Double = 0, source: SupplySource = .stock, excludeCost: Bool = false) {
        self.inventoryId = inventoryId
        self.name = name
        self.quantity = quantity
        self.unitCost = unitCost
        self.source = source
        self.excludeCost = excludeCost
    }
}

public struct FormEquipmentConflict: Identifiable, Hashable, Codable {
    public let id: String
    public let equipmentName: String
    public let conflictDate: String
    public let eventName: String
}

/// Sugerencia de equipo desde el backend. Campos alineados con el JSON
/// (`ingredient_name`, `current_stock`, etc.) + snake_case strategy del
/// APIClient. Antes tenía `inventoryId`/`name`/`suggestedQty` que no
/// matcheaban el payload — el decode fallaba silencioso y la lista siempre
/// venía vacía, por eso el usuario no veía las sugerencias.
public struct FormEquipmentSuggestion: Identifiable, Hashable, Codable {
    public let id: String
    public let ingredientName: String
    public let currentStock: Double
    public let unit: String
    public let type: String
    public let suggestedQuantity: Double
}

public struct FormSupplySuggestion: Identifiable, Hashable, Codable {
    public let id: String
    public let ingredientName: String
    public let currentStock: Double
    public let unit: String
    public let unitCost: Double
    public let suggestedQuantity: Double
}

// MARK: - Selected Staff Assignment

/// Asignacion de staff tal como se usa dentro del form (costo por evento).
/// Se envia en el body de `PUT /api/events/{id}/items` bajo la key `staff`.
public struct SelectedStaffAssignment: Identifiable, Hashable {
    public let id = UUID()
    public var staffId: String
    public var staffName: String
    public var staffRoleLabel: String?
    public var feeAmount: Double
    public var roleOverride: String
    public var notes: String

    // MARK: - Ola 1 (turnos + estado)

    /// Inicio del turno como `Date` local. Se serializa a ISO8601 UTC en el body.
    /// Nil = no se capturo turno.
    public var shiftStart: Date?
    /// Fin del turno como `Date` local. Si `shiftEnd <= shiftStart` el turno
    /// cruza medianoche — la serializacion empuja el end +1 dia antes de
    /// enviarlo al backend, que tiene un CHECK `shift_end > shift_start`.
    public var shiftEnd: Date?
    /// Status tipado. Default `.confirmed` — coherente con el fallback del backend.
    public var status: AssignmentStatus

    public init(
        staffId: String,
        staffName: String = "",
        staffRoleLabel: String? = nil,
        feeAmount: Double = 0,
        roleOverride: String = "",
        notes: String = "",
        shiftStart: Date? = nil,
        shiftEnd: Date? = nil,
        status: AssignmentStatus = .confirmed
    ) {
        self.staffId = staffId
        self.staffName = staffName
        self.staffRoleLabel = staffRoleLabel
        self.feeAmount = feeAmount
        self.roleOverride = roleOverride
        self.notes = notes
        self.shiftStart = shiftStart
        self.shiftEnd = shiftEnd
        self.status = status
    }
}

// MARK: - Event Form View Model

@Observable
public final class EventFormViewModel {

    // MARK: - Form State

    public var clientId: String = ""
    public var clientName: String = ""
    /// UTC-midnight calendar day (see the timezone contract below).
    public var eventDate: Date = Date.localDayAsServerDay()
    public var startTime: Date?
    public var endTime: Date?
    public var serviceType: String = ""
    public var numPeople: Int = 1
    public var status: EventStatus = .quoted
    public var discount: Double = 0
    public var discountType: DiscountType = .percent
    public var taxRate: Double = 16
    public var requiresInvoice: Bool = false
    public var depositPercent: Double = 50
    public var cancellationDays: Double = 3
    public var refundPercent: Double = 50
    public var location: String = ""
    public var city: String = ""
    public var notes: String = ""

    // MARK: - Data State

    public var clients: [Client] = []
    public var products: [Product] = []
    public var selectedProducts: [SelectedProduct] = []
    public var extras: [SelectedExtra] = []
    public var equipmentInventory: [InventoryItem] = []
    public var selectedEquipment: [SelectedEquipmentItem] = []
    public var equipmentAvailability: [EquipmentAvailability] = []
    public var supplyInventory: [InventoryItem] = []
    public var selectedSupplies: [SelectedSupplyItem] = []
    public var equipmentConflicts: [FormEquipmentConflict] = []
    public var equipmentSuggestions: [FormEquipmentSuggestion] = []
    public var supplySuggestions: [FormSupplySuggestion] = []

    /// Cache local de costos unitarios por producto (calculado sumando
    /// ingredients × unitCost). Se popula cuando el usuario llega al Paso 5
    /// o cambia `selectedProducts` — parity con Android (`_productUnitCosts`).
    public var productUnitCosts: [String: Double] = [:]

    // Staff (Personal / Colaboradores)
    public var staff: [Staff] = []
    public var selectedStaff: [SelectedStaffAssignment] = []

    // MARK: - UI State

    public var currentStep: Int = 1
    public var isLoading: Bool = false
    public var isSaving: Bool = false
    public var errorMessage: String?
    public var planLimitMessage: String?

    // MARK: - Dirty-State Snapshot
    //
    // Replaces the fragile onChange/markDirty/resetDirty machinery.
    // A snapshot is taken once after loadInitialData (create mode) and once
    // after loadEventForEditing (edit mode). isDirty is a pure computed
    // comparison — no race between resetDirty() and onChange watchers.

    /// Stable signature for a collection item: id + quantity + price.
    struct ItemSignature: Equatable {
        let id: String
        let quantity: Double
        let price: Double
        /// Extra per-type fields folded into the dirty signature so that editing
        /// (e.g.) an extra's description or a staff member's shift — without
        /// touching price — still marks the form dirty.
        var detail: String = ""
    }

    struct FormSnapshot: Equatable {
        var clientId: String
        var serviceType: String
        var eventDate: Date
        var startTime: Date?
        var endTime: Date?
        var numPeople: Int
        var notes: String
        var location: String
        var city: String
        var status: EventStatus
        var requiresInvoice: Bool
        var taxRate: Double
        var depositPercent: Double
        var cancellationDays: Double
        var refundPercent: Double
        var discount: Double
        var discountType: DiscountType
        var products: [ItemSignature]
        var extras: [ItemSignature]
        var staff: [ItemSignature]
        var equipment: [ItemSignature]
        var supplies: [ItemSignature]
    }

    /// Snapshot taken once after load. Nil until the first load completes.
    var formSnapshot: FormSnapshot?

    /// True iff the current form state differs from the post-load snapshot.
    /// Pure computed — no side effects, no race conditions.
    public var isDirty: Bool {
        // A converted quote exists nowhere else until the event is saved.
        if startedFromQuote { return true }
        guard let snap = formSnapshot else { return false }
        return currentSnapshot != snap
    }

    var currentSnapshot: FormSnapshot {
        FormSnapshot(
            clientId: clientId,
            serviceType: serviceType,
            eventDate: eventDate,
            startTime: startTime,
            endTime: endTime,
            numPeople: numPeople,
            notes: notes,
            location: location,
            city: city,
            status: status,
            requiresInvoice: requiresInvoice,
            taxRate: taxRate,
            depositPercent: depositPercent,
            cancellationDays: cancellationDays,
            refundPercent: refundPercent,
            discount: discount,
            discountType: discountType,
            products: selectedProducts.map { ItemSignature(id: $0.productId, quantity: $0.quantity, price: $0.unitPrice) },
            extras: extras.map {
                ItemSignature(
                    id: $0.id.uuidString,
                    quantity: 1,
                    price: $0.price,
                    detail: "\($0.description)|\($0.cost)|\($0.excludeUtility)|\($0.includeInChecklist)"
                )
            },
            staff: selectedStaff.map {
                ItemSignature(
                    id: $0.staffId,
                    quantity: $0.feeAmount,
                    price: $0.feeAmount,
                    detail: "\($0.staffRoleLabel ?? "")|\($0.roleOverride)|\($0.notes)|\($0.shiftStart?.timeIntervalSince1970 ?? -1)|\($0.shiftEnd?.timeIntervalSince1970 ?? -1)|\($0.status)"
                )
            },
            equipment: selectedEquipment.map {
                ItemSignature(id: $0.inventoryId, quantity: Double($0.quantity), price: 0, detail: $0.notes)
            },
            supplies: selectedSupplies.map { ItemSignature(id: $0.inventoryId, quantity: $0.quantity, price: $0.unitCost) }
        )
    }

    /// Takes a snapshot of the current form state. Called at the end of both
    /// loadInitialData and loadEventForEditing, after all fields are populated.
    func takeSnapshot() {
        formSnapshot = currentSnapshot
    }

    // MARK: - Edit Mode

    public var isEdit: Bool = false
    public var editId: String?

    /// Server day ("yyyy-MM-dd") the edited event already had. Keeping it is
    /// always allowed, even when the day was blocked afterwards.
    var originalEventDay: String?

    /// Totals of an edited event that has a price but no products or extras to
    /// compute it from. See `keepsStoredTotals`.
    var storedTotals: StoredTotals?

    struct StoredTotals: Equatable {
        let total: Double
        let taxAmount: Double
    }

    /// True while the event still has no lines: its stored total must be kept,
    /// because computing it from nothing would overwrite it with zero.
    var keepsStoredTotals: Bool {
        storedTotals != nil && selectedProducts.isEmpty && extras.isEmpty
    }

    /// The event being edited could not be loaded, so saving would overwrite it
    /// with an incomplete form.
    var editLoadFailed = false

    /// Line kinds that failed to load. They are left out of the save so the
    /// server keeps what it has.
    var unloadedItemKeys: Set<String> = []

    /// Event created by a save whose lines failed and that could not be rolled
    /// back. The next save updates it instead of creating another one.
    var createdEventId: String?

    // MARK: - Dependencies

    public let apiClient: APIClient

    /// Widget/offline cache. Injected by the host view via `setCacheManager`
    /// (same pattern as `EventListViewModel`/`EventDetailViewModel`). When set,
    /// `save()` mirrors the created/updated event into SwiftData before posting
    /// `.solennixEventUpdated` so the widget reflects it immediately instead of
    /// waiting for the background refresh (#804).
    private var cacheManager: CacheManager?

    /// Single event-mutation surface (ADR-2). Every create/edit fans out to the
    /// system calendar through this repository instead of hitting `APIClient`
    /// directly (ADR-9 rewire). The `save()` call routes here; non-event
    /// `apiClient` usage (staff teams, conflict/suggestion lookups) stays put.
    public let eventRepository: any EventRepository

    /// Pending background tasks stored so they can be cancelled on deinit,
    /// preventing dangling async work from outliving the view model.
    var pendingTasks: [Task<Void, Never>] = []

    func tr(_ key: String, _ defaultValue: String) -> String {
        FeatureL10n.text(key, defaultValue)
    }

    // MARK: - Prefill Support (Duplicate Event)

    struct PrefillData {
        let event: Event
        let products: [EventProduct]
        let extras: [EventExtra]
        let equipment: [EventEquipment]
        let supplies: [EventSupply]
    }

    var pendingPrefill: PrefillData?
    var startedFromQuote = false

    /// Client and day (local) a new event starts with, when opened from a client or
    /// from a day of the calendar.
    public var initialClientId: String?
    public var initialDay: Date?

    /// Queues event data to be applied after initial data loads.
    /// Date is NOT copied — user picks a new one. Payments are NOT copied.
    public func prefill(
        from event: Event,
        products: [EventProduct] = [],
        extras: [EventExtra] = [],
        equipment: [EventEquipment] = [],
        supplies: [EventSupply] = []
    ) {
        pendingPrefill = PrefillData(event: event, products: products, extras: extras, equipment: equipment, supplies: supplies)
    }

    func applyPrefillData(_ data: PrefillData) {
        let event = data.event
        clientId = event.clientId
        clientName = clients.first(where: { $0.id == event.clientId })?.name ?? ""
        serviceType = event.serviceType
        startTime = Self.time(fromServer: event.startTime)
        endTime = Self.time(fromServer: event.endTime)
        numPeople = event.numPeople
        discount = event.discount
        discountType = event.discountType
        taxRate = event.taxRate
        requiresInvoice = event.requiresInvoice
        location = event.location ?? ""
        city = event.city ?? ""
        notes = event.notes ?? ""
        depositPercent = event.depositPercent ?? 50
        cancellationDays = event.cancellationDays ?? 3
        refundPercent = event.refundPercent ?? 50
        status = .quoted

        selectedProducts = data.products.map { ep in
            SelectedProduct(
                productId: ep.productId,
                product: products.first(where: { $0.id == ep.productId }),
                quantity: ep.quantity,
                unitPrice: ep.unitPrice,
                discount: ep.discount
            )
        }
        extras = data.extras.map { ee in
            SelectedExtra(description: ee.description, cost: ee.cost, price: ee.price, excludeUtility: ee.excludeUtility, includeInChecklist: ee.includeInChecklist)
        }
        selectedEquipment = data.equipment.map { eq in
            SelectedEquipmentItem(inventoryId: eq.inventoryId, name: eq.equipmentName ?? "", quantity: eq.quantity, notes: eq.notes ?? "")
        }
        selectedSupplies = data.supplies.map { s in
            SelectedSupplyItem(inventoryId: s.inventoryId, name: s.supplyName ?? "", quantity: s.quantity, unitCost: s.unitCost, source: s.source, excludeCost: s.excludeCost)
        }
    }

    /// Hour of day from a server time ("17:00:00" or "17:00"), as today's local time.
    static func time(fromServer value: String?) -> Date? {
        let parts = (value ?? "").split(separator: ":").compactMap { Int($0) }
        guard parts.count >= 2 else { return nil }
        return Calendar.current.date(bySettingHour: parts[0], minute: parts[1], second: 0, of: Date())
    }

    // MARK: - Init

    /// - Parameters:
    ///   - apiClient: concrete network client, kept for non-event lookups
    ///     (staff teams, equipment conflicts/suggestions) which stay on
    ///     `APIClient` per ADR-9 ("non-event APIClient usage stays as-is").
    ///   - eventRepository: the mutation boundary. When `nil`, a production
    ///     default (`EventKitSyncService` + `UserDefaults` identity store, sync
    ///     OFF until opt-in) is wired so existing `init(apiClient:)` call sites
    ///     keep compiling AND route mutations through the repository boundary.
    ///     Tests inject a mock-backed repository.
    public init(apiClient: APIClient, eventRepository: (any EventRepository)? = nil) {
        self.apiClient = apiClient
        self.eventRepository = eventRepository ?? DefaultEventRepository.makeDefault(eventAPI: apiClient)
    }

    /// Set the cache manager so event mutations mirror into the widget cache.
    public func setCacheManager(_ manager: CacheManager?) {
        self.cacheManager = manager
    }

    /// Mirrors a saved event into the widget cache. Called from `save()` (in
    /// `EventFormViewModel+Save`) BEFORE posting `.solennixEventUpdated` so the
    /// widget reflects the create/edit on the next `syncAll()` (#804). Keeps
    /// `cacheManager` private: the `+Save` extension lives in a separate file
    /// and cannot access a `private` stored property directly.
    @MainActor
    func mirrorEventToCache(_ event: Event) {
        try? cacheManager?.upsertCachedEvent(event)
    }

    deinit {
        pendingTasks.forEach { $0.cancel() }
    }

    // MARK: - Blocked-Date Picker (unavailable dates)
    //
    // Cross-platform parity (Android `EventFormViewModel.kt` / Web `EventForm.tsx`):
    // surface blocked/unavailable dates DURING selection and intercept invalid
    // saves client-side. Reuses the events-list grid infra
    // (`CalendarMonthBuilder` + `CalendarGridView`'s blocked-cell rendering).
    //
    // Timezone contract (ADR-1): `eventDate` is UTC-midnight (parsed via
    // `Date.fromServerDay`, saved via a UTC-pinned formatter). Grid cells are
    // LOCAL-midnight. The grid↔eventDate mapping uses a DAY-STRING ROUNDTRIP
    // (local POSIX "yyyy-MM-dd" → `fromServerDay` UTC), NEVER
    // `±secondsFromGMT` arithmetic (DST-unsafe, asymmetric with
    // `isDateBlocked`). The save guard compares `Date.utcDayFormatter` on
    // `eventDate` against the server ranges (ADR-4) so the guard and the grid
    // always agree on the same calendar day.

    /// Blocked/unavailable date ranges for the picker + save guard. Populated
    /// by `loadUnavailableDates()` (window -1/+12 months, mirrors Android).
    public var unavailableDates: [UnavailableDate] = []

    /// Inline warning shown below the date button when the selected day falls
    /// inside a blocked range. `nil` when the day is clean.
    public var dateUnavailableWarning: String?

    /// The month the picker grid is showing (anchored to month start). Month
    /// navigation mutates ONLY this (ADR-5) — it must NOT clear `eventDate`.
    public var currentMonth: Date = {
        let now = Date()
        return Calendar.current.date(from: Calendar.current.dateComponents([.year, .month], from: now)) ?? now
    }()

    /// DEVICE-local POSIX formatter (NO UTC pin). Mirrors
    /// `EventListViewModel.gridApiDateFormatter`: every grid cell `Date` is
    /// LOCAL-midnight, so a local formatter yields the correct yyyy-MM-dd key
    /// in every timezone. Used by `isDateBlocked` and `selectPickerDay` so the
    /// grid and the TZ roundtrip stay symmetric.
    private static let pickerGridApiDateFormatter: DateFormatter = {
        let f = DateFormatter()
        f.locale = Locale(identifier: "en_US_POSIX")
        f.dateFormat = "yyyy-MM-dd"
        return f
    }()

    private static let pickerMonthFormatter: DateFormatter = {
        let f = DateFormatter()
        f.locale = FeatureL10n.locale
        f.setLocalizedDateFormatFromTemplate("MMMM yyyy")
        return f
    }()

    /// The LOCAL-midnight `Date` the picker grid should highlight, derived from
    /// `eventDate` via the UTC day string (ADR-1 reverse map). Named
    /// `pickerSelectedDay` (NOT `selectedDay`) to avoid any collision with
    /// `EventListViewModel.selectedDay`.
    public var pickerSelectedDay: Date {
        // eventDate is UTC-midnight; take its UTC yyyy-MM-dd and rebuild a
        // LOCAL-midnight Date so it matches the grid's local-midnight cells.
        let dayStr = Date.utcDayFormatter.string(from: eventDate)
        let parts = dayStr.split(separator: "-").compactMap { Int($0) }
        guard parts.count == 3 else {
            return Calendar.current.startOfDay(for: eventDate)
        }
        var dc = DateComponents()
        dc.year = parts[0]
        dc.month = parts[1]
        dc.day = parts[2]
        return Calendar.current.date(from: dc) ?? Calendar.current.startOfDay(for: eventDate)
    }

    /// Day cells for the picker grid, built by the shared
    /// `CalendarMonthBuilder` (DRY with the events list).
    public var pickerDaysInMonth: [DateDay] {
        CalendarMonthBuilder.daysInMonth(month: currentMonth, selected: pickerSelectedDay)
    }

    /// Localized month title for the picker header, e.g. "Marzo de 2026".
    public var pickerMonthTitle: String {
        let formatter = Self.pickerMonthFormatter
        if formatter.locale != FeatureL10n.locale {
            formatter.locale = FeatureL10n.locale
        }
        let original = formatter.string(from: currentMonth)
        guard !original.isEmpty else { return "" }
        return original.prefix(1).uppercased() + original.dropFirst()
    }

    /// True when a LOCAL grid cell falls inside any `UnavailableDate` range.
    /// Uses the LOCAL POSIX formatter because grid cells are local-midnight
    /// (same contract as `EventListViewModel.isDateBlocked`).
    public func isDateBlocked(_ date: Date) -> Bool {
        let dateStr = Self.pickerGridApiDateFormatter.string(from: date)
        return unavailableDates.contains { $0.startDate <= dateStr && dateStr <= $0.endDate }
    }

    /// The `UnavailableDate` entry covering a given day, if any. Compares the
    /// UTC day string of `eventDate` (ADR-4) — `eventDate` is UTC-midnight, so
    /// a UTC formatter is the correct key. Used by the save guard.
    public func unavailableDateFor(_ date: Date) -> UnavailableDate? {
        let dateStr = Date.utcDayFormatter.string(from: date)
        return unavailableDates.first { $0.startDate <= dateStr && dateStr <= $0.endDate }
    }

    /// Fetches unavailable dates with a -1/+12 month window (mirrors Android;
    /// wider than the list's -6/+6 so far-future blocked dates show in the
    /// picker). Fault-isolated: a fetch failure leaves `unavailableDates`
    /// empty and the form fully usable (spec: non-critical).
    @MainActor
    public func loadUnavailableDates() async {
        let now = Date()
        let calendar = Calendar.current
        guard let startDate = calendar.date(byAdding: .month, value: -1, to: now),
              let endDate = calendar.date(byAdding: .month, value: 12, to: now)
        else { return }

        let startStr = Self.pickerGridApiDateFormatter.string(from: startDate)
        let endStr = Self.pickerGridApiDateFormatter.string(from: endDate)

        if let fetched: [UnavailableDate] = try? await apiClient.getAll(
            Endpoint.unavailableDates,
            params: ["start": startStr, "end": endStr]
        ) {
            unavailableDates = fetched
        }
    }

    /// Sets/clears the inline `dateUnavailableWarning` for a given day (passed
    /// as `eventDate` — UTC-midnight). With a reason → reason variant; without
    /// → plain variant. Mirrors Android's `checkDateAvailability`.
    @MainActor
    public func checkDateAvailability(_ date: Date) {
        guard let entry = unavailableDateFor(date) else {
            dateUnavailableWarning = nil
            return
        }
        if let reason = entry.reason, !reason.isEmpty {
            let template = tr(
                "events.form.general.date_blocked_warning_reason",
                "Esta fecha está marcada como no disponible (%@)."
            )
            dateUnavailableWarning = String(format: template, reason)
        } else {
            dateUnavailableWarning = tr(
                "events.form.general.date_blocked_warning",
                "Esta fecha está marcada como no disponible."
            )
        }
    }

    /// Disable-select + maps a tapped grid cell to `eventDate` (Android #696
    /// parity). Blocked days are NOT selectable in the FORM picker: if the
    /// tapped cell is blocked (`isDateBlocked`, LOCAL day string — symmetric
    /// with the grid's red-tint/strikethrough rendering), this is a NO-OP and
    /// returns `false`; the caller (`EventFormDatePickerSheet.onSelectDate`)
    /// plays an error haptic and leaves `eventDate`/`pickerSelectedDay`
    /// unchanged. The shared `CalendarGridView` itself is NOT modified — only
    /// the form picker's handler decides selectability (the events list still
    /// taps blocked days to manage them). The inline warning + the `save()`
    /// guard remain as secondary defense.
    ///
    /// Non-blocked taps map via the day-string roundtrip (ADR-1) and refresh
    /// the inline warning. `@discardableResult` keeps existing call sites that
    /// ignore the outcome compiling.
    @discardableResult
    @MainActor
    public func selectPickerDay(_ day: Date) -> Bool {
        // Disable-select: blocked day is not selectable in the form picker.
        if isDateBlocked(day) {
            return false
        }
        let dayStr = Self.pickerGridApiDateFormatter.string(from: day)
        if let mapped = Date.fromServerDay(dayStr) {
            eventDate = mapped
        }
        checkDateAvailability(eventDate)
        return true
    }

    /// New-event default auto-skip (Android #696 parity). After
    /// `loadUnavailableDates()` resolves in CREATE mode, if the default
    /// `eventDate` (today) is blocked, advance day-by-day (cap 365) to the
    /// first non-blocked day. EDIT mode is exempt — an existing event keeps
    /// its date even when blocked (the inline warning + save guard still
    /// defend). Comparison uses the UTC day string (`unavailableDateFor`,
    /// ADR-4) so the skip stays in sync with the save guard; the day step
    /// uses a UTC-pinned calendar so `eventDate` stays on UTC-midnight
    /// boundaries (no DST drift — a local calendar could add 23/25h across a
    /// DST boundary and silently shift the day string). If the whole 365-day
    /// window is blocked (or a fetch gap), `eventDate` is left unchanged and
    /// the secondary defenses (warning + save guard) apply.
    @MainActor
    func advancePastBlockedDefaultIfNeeded() {
        guard !isEdit else { return }
        guard unavailableDateFor(eventDate) != nil else { return }

        var utcCal = Calendar(identifier: .gregorian)
        utcCal.timeZone = TimeZone(secondsFromGMT: 0)!
        var candidate = eventDate
        for _ in 0..<365 {
            guard let next = utcCal.date(byAdding: .day, value: 1, to: candidate) else { break }
            candidate = next
            if unavailableDateFor(candidate) == nil {
                eventDate = candidate
                return
            }
        }
        // 365-day window exhausted: keep eventDate; secondary defenses apply.
    }

    /// Month navigation for the picker (ADR-5): mutates `currentMonth` ONLY.
    /// Unlike `EventListViewModel`'s nav, this must NOT clear `eventDate` —
    /// the form's selected date is independent of which month is visible.
    public func goToPreviousMonth() {
        currentMonth = Calendar.current.date(byAdding: .month, value: -1, to: currentMonth) ?? currentMonth
    }

    public func goToNextMonth() {
        currentMonth = Calendar.current.date(byAdding: .month, value: 1, to: currentMonth) ?? currentMonth
    }

    public func goToToday() {
        let now = Date()
        currentMonth = Calendar.current.date(from: Calendar.current.dateComponents([.year, .month], from: now)) ?? now
    }

    // MARK: - Computed Properties
    //
    // Financial accessors delegate to `financialResult` (EventFinancials.compute()),
    // the single source of truth shared with EventFinancesDetailView and
    // QuickQuoteViewModel. Previously this file reimplemented the same formula
    // (subtotal/discount/tax/total) by hand, which drifted silently whenever
    // EventFinancials changed. See EventFormViewModel+Profitability.swift for the
    // canonical computation; values here are read-only projections of it.

    public var productsSubtotal: Double { financialResult.productsSubtotal }

    /// Sum of ALL extras (normal + pass-through). Not a field on
    /// `EventFinancials.Result`, so derived from its two extras subtotals.
    public var extrasSubtotal: Double {
        financialResult.normalExtrasSubtotal + financialResult.passThroughExtrasSubtotal
    }

    public var normalExtrasSubtotal: Double { financialResult.normalExtrasSubtotal }

    public var passThroughExtrasSubtotal: Double { financialResult.passThroughExtrasSubtotal }

    public var subtotal: Double { productsSubtotal + extrasSubtotal }

    public var discountableBase: Double { financialResult.discountableBase }

    public var discountAmount: Double { financialResult.discountAmount }

    public var afterDiscount: Double { financialResult.afterDiscount }

    public var taxAmount: Double {
        keepsStoredTotals ? (storedTotals?.taxAmount ?? 0) : financialResult.taxAmount
    }

    public var total: Double {
        keepsStoredTotals ? (storedTotals?.total ?? 0) : financialResult.total
    }

    public var depositAmount: Double {
        total * depositPercent / 100
    }

    /// What step 1 still needs before moving on, or nil when it is complete.
    public var step1MissingMessage: String? {
        if clientId.isEmpty {
            return tr("events.form.missing.client", "Elige un cliente para continuar.")
        }
        if serviceType.trimmingCharacters(in: .whitespacesAndNewlines).count < 2 {
            return tr("events.form.missing.service", "Escribe el tipo de evento para continuar.")
        }
        if numPeople < 1 {
            return tr("events.form.missing.people", "Indica el número de personas para continuar.")
        }
        return nil
    }

    public var isStep1Valid: Bool {
        !clientId.isEmpty
        && serviceType.trimmingCharacters(in: .whitespacesAndNewlines).count >= 2
        && numPeople >= 1
    }

    public var suppliesCost: Double {
        selectedSupplies.filter { !$0.excludeCost }.reduce(0) { $0 + ($1.quantity * $1.unitCost) }
    }
}

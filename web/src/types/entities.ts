// Application-level entity types.
//
// FUENTE DE VERDAD: contracts/openapi.yaml (v1.0, freezeado en SUPER_PLAN
// Wave 1 T-02). Los tipos se regeneran automáticamente desde el spec en
// src/types/api.ts vía `npm run openapi:types` (corre en prebuild/check).
//
// Este archivo re-exporta los schemas del contrato bajo nombres
// idiomáticos y declara extensiones LOCALES solo para:
//   1. Campos JOIN que el backend adjunta pero aún no declara en el spec
//      (por ej. EventEquipment.equipment_name, ProductIngredient.inventory)
//   2. Tipos `*Insert` / `*Update` derivados que el Web usa para requests
//      de creación/edición (no están en el spec).
//
// Cuando el backend actualice el spec, borrá acá lo que ya esté declarado
// en components['schemas']. Cualquier divergencia entre lo que el código
// Web asume y lo que el spec dice es un bug: siempre gana el spec.

import type { components } from './api';

export type Json =
    | string
    | number
    | boolean
    | null
    | { [key: string]: Json | undefined }
    | Json[]

// ===== User =====
// Plan ladder aligned with backend/Stripe/RevenueCat: basic · pro · business.
// 'premium' is a legacy DB value retained by migration 040 for pre-existing
// rows; treat it as a paid-tier alias of 'pro' in UI (never render the word
// "Premium"). See engram memory 'Plan label parity: use Pro everywhere'.
export type User = components['schemas']['User']

export type UserInsert = Omit<User, 'id' | 'created_at' | 'updated_at' | 'role'>
export type UserUpdate = Partial<UserInsert>

// ===== Client =====
export type Client = components['schemas']['Client']

export type ClientInsert =
    Omit<Client, 'id' | 'user_id' | 'created_at' | 'updated_at' | 'email' | 'address' | 'city' | 'notes' | 'photo_url' | 'total_events' | 'total_spent'> & {
        email?: string | null
        address?: string | null
        city?: string | null
        notes?: string | null
        photo_url?: string | null
        total_events?: number | null
        total_spent?: number | null
    }
export type ClientUpdate = Partial<Omit<Client, 'id' | 'user_id' | 'created_at' | 'updated_at'>>

// ===== Event =====
export type Event = components['schemas']['Event']

export type EventInsert =
    Omit<Event, 'id' | 'user_id' | 'created_at' | 'updated_at' | 'client' | 'start_time' | 'end_time' | 'location' | 'city' | 'deposit_percent' | 'cancellation_days' | 'refund_percent' | 'notes' | 'photos' | 'currency'> & {
        start_time?: string | null
        end_time?: string | null
        location?: string | null
        city?: string | null
        deposit_percent?: number | null
        cancellation_days?: number | null
        refund_percent?: number | null
        notes?: string | null
        photos?: string | null
        currency?: string | null
    }
export type EventUpdate = Partial<Omit<Event, 'id' | 'user_id' | 'created_at' | 'updated_at' | 'client'>>

// ===== Product =====
// Spec declara la shape básica. `staff_team_id` (Ola 3) es un FK opcional
// que el backend ya persiste pero aún no está formalizado en el spec — se
// extiende localmente hasta que openapi lo incluya. Cuando un Product con
// staff_team_id se agrega a un evento, el cliente expande los miembros del
// equipo como asignaciones de staff (snapshot at add-time, ver EventForm).
type ProductSchema = components['schemas']['Product']
export type Product = ProductSchema & {
    staff_team_id?: string | null
}

export type ProductInsert =
    Omit<Product, 'id' | 'user_id' | 'created_at' | 'updated_at' | 'recipe' | 'is_active' | 'image_url' | 'staff_team_id'> & {
        recipe?: string | null
        is_active?: boolean
        image_url?: string | null
        staff_team_id?: string | null
    }
export type ProductUpdate = Partial<Omit<Product, 'id' | 'user_id' | 'created_at' | 'updated_at'>>

// ===== Inventory Item =====
export type InventoryItem = components['schemas']['InventoryItem']

export type InventoryItemInsert = Omit<InventoryItem, 'id' | 'user_id' | 'last_updated'>
export type InventoryItemUpdate = Partial<InventoryItemInsert>

// ===== Event Product =====
// Alias to the contract type — EventProduct already has the `product_name`
// join field declared in the spec (fixed as part of Fase 2).
export type EventProduct = components['schemas']['EventProduct']

export type EventProductInsert = Omit<EventProduct, 'id' | 'created_at' | 'product_name'>
export type EventProductUpdate = Partial<EventProductInsert>

// ===== Event Extra =====
export type EventExtra = components['schemas']['EventExtra']

export type EventExtraInsert = Omit<EventExtra, 'id' | 'created_at'>
export type EventExtraUpdate = Partial<EventExtraInsert>

// ===== Event Equipment =====
// Spec declares the core shape; `equipment_name`, `unit` y `current_stock`
// son joins del backend no documentados en el spec. Se mantienen acá como
// extensiones opcionales hasta que el spec los formalice.
type EventEquipmentSchema = components['schemas']['EventEquipment']
export type EventEquipment = EventEquipmentSchema & {
    equipment_name?: string
    unit?: string
    current_stock?: number
}

export type EventEquipmentInsert = Omit<EventEquipmentSchema, 'id' | 'created_at'>

// ===== Equipment Suggestion =====
export type EquipmentSuggestion = components['schemas']['EquipmentSuggestion']

// ===== Equipment Conflict =====
// El spec declara `conflict_type` como string abierto; el Web lo quiere
// tipado a un union. Se aplica el narrow acá, asumiendo que el backend
// sólo devuelve esos 3 valores (verificar si aparece uno nuevo).
type EquipmentConflictSchema = components['schemas']['EquipmentConflict']
export type EquipmentConflict = Omit<EquipmentConflictSchema, 'conflict_type'> & {
    conflict_type: 'overlap' | 'insufficient_gap' | 'full_day'
}

// ===== Event Supply =====
// Mismo patrón que EventEquipment: joins locales sobre el schema del spec.
type EventSupplySchema = components['schemas']['EventSupply']
export type EventSupply = EventSupplySchema & {
    supply_name?: string
    unit?: string
    current_stock?: number
}

export type EventSupplyInsert = Omit<EventSupplySchema, 'id' | 'created_at'>

// ===== Supply Suggestion =====
export type SupplySuggestion = components['schemas']['SupplySuggestion']

// ===== Product Ingredient =====
// Spec declara la shape básica; el backend también devuelve un `inventory`
// nested con datos del InventoryItem joined. Tipado acá para consumer
// convenience — debería moverse al spec del backend en algún momento.
type ProductIngredientSchema = components['schemas']['ProductIngredient']
export type ProductIngredient = ProductIngredientSchema

export type ProductIngredientInsert = Omit<ProductIngredient, 'id' | 'created_at'>
export type ProductIngredientUpdate = Partial<ProductIngredientInsert>

// ===== Payment =====
export type Payment = components['schemas']['Payment']

export type PaymentInsert = Omit<Payment, 'id' | 'user_id' | 'created_at'>
export type PaymentUpdate = Partial<PaymentInsert>

// ===== Staff (Personal / Colaboradores) =====
// Hasta que el spec openapi incluya Staff/EventStaff declaramos las shapes
// localmente. Alinea 1:1 con backend/internal/models/models.go::Staff.
export interface Staff {
    id: string
    user_id: string
    name: string
    role_label?: string | null
    phone?: string | null
    email?: string | null
    notes?: string | null
    notification_email_opt_in: boolean
    // Phase 3 hook — poblado cuando el organizer invita al colaborador a
    // registrarse (tiers Pro/Business). Phase 1 siempre es null/undefined.
    invited_user_id?: string | null
    invite_status?: 'pending' | 'accepted' | 'revoked' | 'expired' | null
    created_at: string
    updated_at: string
}

export interface StaffLimitsResponse {
    used: number
    max: number | null
    unlimited: boolean
    plan: string
}

export type StaffInsert = Omit<Staff, 'id' | 'user_id' | 'created_at' | 'updated_at'>
export type StaffUpdate = Partial<StaffInsert>

export interface StaffInviteResponse {
    invite_id: string
    staff_id: string
    email: string
    status: 'pending' | 'accepted' | 'revoked' | 'expired'
    target_role: 'team_member' | 'assistant'
    accept_url: string
    expires_at: string
    created_at: string
}

// Status de una asignación Staff↔Evento. Default backend: 'confirmed'.
// En writes: null/omit = preservar el valor actual en upsert.
export type AssignmentStatus = 'pending' | 'confirmed' | 'declined' | 'cancelled'

export interface StaffAttendanceSummary {
    total: number
    confirmed: number
    pending: number
    declined: number
    cancelled: number
}

// EventStaff: asignación de un Staff a un evento.
export interface EventStaff {
    id: string
    event_id: string
    staff_id: string
    offer_group_id?: string | null
    offer_slots?: number | null
    fee_amount?: number | null
    role_override?: string | null
    notes?: string | null
    notification_sent_at?: string | null
    notification_last_result?: string | null
    // Ola 1 — ventana de turno (UTC) y estado de confirmación.
    shift_start?: string | null
    shift_end?: string | null
    status?: AssignmentStatus | null
    created_at: string

    // Joined desde staff
    staff_name?: string
    staff_role_label?: string
    staff_phone?: string
    staff_email?: string
}

// Shape del body request al asignar staff en /api/events/{id}/items.
// No se envía id/created_at/notification_*; el backend los maneja.
export interface EventStaffAssignment {
    staff_id: string
    fee_amount?: number | null
    role_override?: string | null
    notes?: string | null
    shift_start?: string | null
    shift_end?: string | null
    status?: AssignmentStatus | null
}

// ===== Staff Teams (Ola 2) =====
// Backend: /api/staff/teams. Los teams son agrupaciones nombradas de
// colaboradores que pueden block-asignarse a eventos con un solo click.
// Alinea 1:1 con backend/internal/models/models.go::StaffTeam /
// StaffTeamMember. `members` llega en GetByID/Create/Update; `member_count`
// llega en ListTeams.
export interface StaffTeamMember {
    team_id: string
    staff_id: string
    is_lead: boolean
    position: number
    created_at: string
    // Joined desde staff
    staff_name?: string | null
    staff_role_label?: string | null
    staff_phone?: string | null
    staff_email?: string | null
}

export interface StaffTeam {
    id: string
    user_id: string
    name: string
    role_label?: string | null
    notes?: string | null
    created_at: string
    updated_at: string
    members?: StaffTeamMember[]
    member_count?: number | null
}

// Miembro del equipo tal como se envía al backend en create/update.
// El backend deduplica por staff_id y respeta `position` para ordenar.
export interface StaffTeamMemberInput {
    staff_id: string
    is_lead?: boolean
    position?: number
}

// Body del POST /api/staff/teams.
export interface StaffTeamInsert {
    name: string
    role_label?: string | null
    notes?: string | null
    members?: StaffTeamMemberInput[]
}

// Body del PUT /api/staff/teams/{id} — reemplaza miembros atómicamente.
export type StaffTeamUpdate = Partial<StaffTeamInsert>;

// ===== Staff Availability (Ola 1) =====
// GET /api/staff/availability?date=YYYY-MM-DD | ?start=...&end=...
// Solo devuelve staff CON asignaciones en la ventana pedida.
export interface StaffAvailabilityAssignment {
    event_id: string
    event_name: string
    event_date: string // YYYY-MM-DD
    shift_start?: string | null
    shift_end?: string | null
    status: AssignmentStatus
}

export interface StaffAvailability {
    staff_id: string
    staff_name: string
    assignments: StaffAvailabilityAssignment[]
}

export type AssignmentPortalResponse = 'accept' | 'decline'

/** Team-member execution checklist progress (per assignment). */
export interface ExecutionChecklist {
    arrival: boolean
    materials: boolean
    closing: boolean
}

/** Server-backed execution state for a team-member assignment (#875).
 *  Replaces the former device-only localStorage persistence. */
export interface AssignmentExecutionState {
    checklist: ExecutionChecklist
    quick_note: string
}

export interface TeamMemberAssignment {
    event_staff_id: string
    event_id: string
    event_name: string
    event_date: string
    staff_id: string
    status: AssignmentStatus
    location?: string | null
    city?: string | null
    contact_name?: string | null
    contact_phone?: string | null
    organizer_notes?: string | null
    fee_amount?: number | null
    role_override?: string | null
    notes?: string | null
    shift_start?: string | null
    shift_end?: string | null
    offer_group_id?: string | null
    offer_slots?: number | null
    notification_last_result?: string | null
    notification_sent_at?: string | null
}

export interface AssignmentResponseOutcome {
    event_staff_id: string
    final_status: AssignmentStatus
    seats_remaining: number
    auto_declined_count: number
}

export interface TeamMemberChangeEvent {
    id: string
    event_id: string
    event_staff_id: string
    event_name: string
    event_date: string
    change_type: 'assignment_added' | 'assignment_removed' | 'location_changed' | 'role_changed' | 'shift_changed' | 'status_changed' | string
    field_name: string
    old_value?: string | null
    new_value?: string | null
    occurred_at: string
    read_at?: string | null
}

export interface TeamTimelineMarkReadResponse {
    updated: number
}

// ===== Pagination =====
// Wrapper genérico — el spec declara PaginatedXxxResponse concretos por
// entidad. El Web usa PaginatedResponse<T> genéricamente para reutilizar
// lógica de paginación. Es una capa del Web, no del contrato.
export interface PaginatedResponse<T> {
    data: T[]
    total: number
    page: number
    limit: number
    total_pages: number
}

export interface PaginationParams {
    page?: number
    limit?: number
    sort?: string
    order?: 'asc' | 'desc'
    search?: string
}

/** Events also accept `sort: 'upcoming'`, resolved against the user's local day. */
export interface EventPaginationParams extends PaginationParams {
    today?: string
}


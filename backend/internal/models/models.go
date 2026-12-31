package models

import (
	"strings"
	"time"

	"github.com/google/uuid"
)

// NormalizePlan maps historical and cross-platform plan aliases to stable tier keys.
//
// Mapping:
//
//	"gratis" | "free" | "basic" | "plan_basic" → "basic"
//	"pro"    | "plan_pro" | "premium"           → "pro"
//	"business" | "plan_business" | "enterprise" → "business"
//
// Default: the input value lowercased and trimmed (pass-through for already-stable
// keys and unknown values). The handlers package previously defaulted unknown values
// to "pro"; that was dropped in favor of pass-through so repository queries can
// distinguish truly unknown plan strings from well-known ones.
func NormalizePlan(plan string) string {
	switch strings.ToLower(strings.TrimSpace(plan)) {
	case "gratis", "free", "basic", "plan_basic":
		return "basic"
	case "pro", "plan_pro", "premium":
		return "pro"
	case "business", "plan_business", "enterprise":
		return "business"
	default:
		return strings.ToLower(strings.TrimSpace(plan))
	}
}

type User struct {
	ID                      uuid.UUID  `json:"id"`
	Email                   string     `json:"email"`
	PasswordHash            string     `json:"-"` // Never expose in JSON
	AccountStatus           string     `json:"account_status"`
	BlockedAt               *time.Time `json:"blocked_at,omitempty"`
	BlockedReason           *string    `json:"blocked_reason,omitempty"`
	BlockedBy               *uuid.UUID `json:"blocked_by,omitempty"`
	DeletionEligibleAt      *time.Time `json:"deletion_eligible_at,omitempty"`
	DeletedAt               *time.Time `json:"deleted_at,omitempty"`
	EmailVerifiedAt         *time.Time `json:"email_verified_at,omitempty"`
	EmailVerificationSentAt *time.Time `json:"email_verification_sent_at,omitempty"`
	EmailVerificationHash   *string    `json:"-"`
	EmailVerificationExpiry *time.Time `json:"-"`
	Name                    string     `json:"name"`
	BusinessName            *string    `json:"business_name,omitempty"`
	LogoURL                 *string    `json:"logo_url,omitempty"`
	CoverURL                *string    `json:"cover_url,omitempty"`
	BrandColor              *string    `json:"brand_color,omitempty"`
	ShowBusinessNameInPdf   *bool      `json:"show_business_name_in_pdf,omitempty"`
	DefaultDepositPercent   *float64   `json:"default_deposit_percent,omitempty"`
	DefaultCancellationDays *float64   `json:"default_cancellation_days,omitempty"`
	DefaultRefundPercent    *float64   `json:"default_refund_percent,omitempty"`
	ContractTemplate        *string    `json:"contract_template,omitempty"`
	// Notification preferences
	EmailPaymentReceipt      *bool `json:"email_payment_receipt,omitempty"`
	EmailEventReminder       *bool `json:"email_event_reminder,omitempty"`
	EmailSubscriptionUpdates *bool `json:"email_subscription_updates,omitempty"`
	EmailWeeklySummary       *bool `json:"email_weekly_summary,omitempty"`
	EmailMarketing           *bool `json:"email_marketing,omitempty"`
	PushEnabled              *bool `json:"push_enabled,omitempty"`
	PushEventReminder        *bool `json:"push_event_reminder,omitempty"`
	PushPaymentReceived      *bool `json:"push_payment_received,omitempty"`
	// i18n: user's preferred language for emails and notifications ('es' | 'en')
	PreferredLanguage string `json:"preferred_language"`
	DefaultCurrency   string `json:"default_currency"`
	// DocumentLanguage is the language of the PDFs for clients ('es' | 'en').
	// Nil until the user chooses: the documents then follow PreferredLanguage.
	DocumentLanguage *string `json:"document_language"`
	Plan             string  `json:"plan"`
	Role             string  `json:"role"`
	// PublicSlug is the opt-in share handle for /u/:slug (users.public_slug).
	PublicSlug       *string    `json:"public_slug,omitempty"`
	StripeCustomerID *string    `json:"-"` // Never expose provider IDs in JSON
	GoogleUserID     *string    `json:"-"`
	AppleUserID      *string    `json:"-"`
	PlanExpiresAt    *time.Time `json:"plan_expires_at,omitempty"`
	LastActiveAt     *time.Time `json:"last_active_at,omitempty"`
	// LastLoginAt is set only on successful credential/OAuth login (not API activity).
	LastLoginAt             *time.Time `json:"last_login_at,omitempty"`
	RegistrationPlatform    string     `json:"registration_platform"`
	InactivityStage         int        `json:"inactivity_stage"`
	InactivityWarningSentAt *time.Time `json:"inactivity_warning_sent_at,omitempty"`
	CreatedAt               time.Time  `json:"created_at"`
	UpdatedAt               time.Time  `json:"updated_at"`
}

type Client struct {
	ID             uuid.UUID `json:"id"`
	UserID         uuid.UUID `json:"user_id"`
	Name           string    `json:"name"`
	Phone          string    `json:"phone"`
	Email          *string   `json:"email,omitempty"`
	Address        *string   `json:"address,omitempty"`
	City           *string   `json:"city,omitempty"`
	Notes          *string   `json:"notes,omitempty"`
	PhotoURL       *string   `json:"photo_url,omitempty"`
	TotalEvents    int       `json:"total_events"`
	TotalSpent     float64   `json:"total_spent"`
	PendingBalance *float64  `json:"pending_balance,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type Event struct {
	ID               uuid.UUID `json:"id"`
	UserID           uuid.UUID `json:"user_id"`
	ClientID         uuid.UUID `json:"client_id"`
	EventDate        string    `json:"event_date"` // DATE as string "YYYY-MM-DD"
	StartTime        *string   `json:"start_time,omitempty"`
	EndTime          *string   `json:"end_time,omitempty"`
	ServiceType      string    `json:"service_type"`
	NumPeople        int       `json:"num_people"`
	Status           string    `json:"status"`
	Discount         float64   `json:"discount"`
	DiscountType     string    `json:"discount_type"` // 'percent' | 'fixed'
	RequiresInvoice  bool      `json:"requires_invoice"`
	TaxRate          float64   `json:"tax_rate"`
	TaxAmount        float64   `json:"tax_amount"`
	TotalAmount      float64   `json:"total_amount"`
	Location         *string   `json:"location,omitempty"`
	City             *string   `json:"city,omitempty"`
	DepositPercent   *float64  `json:"deposit_percent,omitempty"`
	CancellationDays *float64  `json:"cancellation_days,omitempty"`
	RefundPercent    *float64  `json:"refund_percent,omitempty"`
	Notes            *string   `json:"notes,omitempty"`
	Photos           *string   `json:"photos,omitempty"` // JSONB stored as string (array of URLs)
	Currency         string    `json:"currency"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`

	// Joined data (populated by queries with joins)
	Client *Client `json:"client,omitempty"`
}

type Product struct {
	ID        uuid.UUID `json:"id"`
	UserID    uuid.UUID `json:"user_id"`
	Name      string    `json:"name"`
	Category  string    `json:"category"`
	BasePrice float64   `json:"base_price"`
	Recipe    *string   `json:"recipe,omitempty"`    // JSONB stored as string
	ImageURL  *string   `json:"image_url,omitempty"` // Product image URL
	IsActive  bool      `json:"is_active"`
	// ShowOnPublicProfile controls opt-in visibility on the organizer public page.
	// Default false; Free plan is capped at 3 true flags (enforced in PR4 handlers).
	ShowOnPublicProfile bool `json:"show_on_public_profile"`
	// IsFeatured marks a service as highlighted/priority. Orthogonal to
	// ShowOnPublicProfile (visibility vs. hierarchy): featured services sort
	// first on the public profile. No plan cap.
	IsFeatured bool `json:"is_featured"`
	// StaffTeamID (Ola 3) optionally binds a product to a staff team. When the
	// client adds this product to an event, the UI expands the team's members
	// into event_staff rows so the organizer can sell "servicio de meseros"
	// as a line item with internal staff cost tracking. Coexists with Recipe.
	StaffTeamID *uuid.UUID `json:"staff_team_id,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

type InventoryItem struct {
	ID             uuid.UUID `json:"id"`
	UserID         uuid.UUID `json:"user_id"`
	IngredientName string    `json:"ingredient_name"`
	CurrentStock   float64   `json:"current_stock"`
	MinimumStock   float64   `json:"minimum_stock"`
	Unit           string    `json:"unit"`
	UnitCost       *float64  `json:"unit_cost,omitempty"`
	Type           string    `json:"type"`
	LastUpdated    time.Time `json:"last_updated"`
}

type EventProduct struct {
	ID         uuid.UUID `json:"id"`
	EventID    uuid.UUID `json:"event_id"`
	ProductID  uuid.UUID `json:"product_id"`
	Quantity   float64   `json:"quantity"`
	UnitPrice  float64   `json:"unit_price"`
	Discount   float64   `json:"discount"`
	TotalPrice float64   `json:"total_price"` // Generated column
	CreatedAt  time.Time `json:"created_at"`

	// Joined data
	ProductName *string `json:"product_name,omitempty"`
}

type EventExtra struct {
	ID                 uuid.UUID `json:"id"`
	EventID            uuid.UUID `json:"event_id"`
	Description        string    `json:"description"`
	Cost               float64   `json:"cost"`
	Price              float64   `json:"price"`
	ExcludeUtility     bool      `json:"exclude_utility"`
	IncludeInChecklist bool      `json:"include_in_checklist"`
	CreatedAt          time.Time `json:"created_at"`
}

type EventEquipment struct {
	ID            uuid.UUID `json:"id"`
	EventID       uuid.UUID `json:"event_id"`
	InventoryID   uuid.UUID `json:"inventory_id"`
	Quantity      int       `json:"quantity"`
	Notes         *string   `json:"notes,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
	EquipmentName *string   `json:"equipment_name,omitempty"`
	Unit          *string   `json:"unit,omitempty"`
	CurrentStock  *float64  `json:"current_stock,omitempty"`
}

// EquipmentSuggestion is returned by the suggestions endpoint.
// SuggestedQty is already calculated: ceil(product_qty / capacity) if capacity is set,
// or quantity_required otherwise, summed across all products in the event.
type EquipmentSuggestion struct {
	ID             uuid.UUID `json:"id"`
	IngredientName string    `json:"ingredient_name"`
	CurrentStock   float64   `json:"current_stock"`
	Unit           string    `json:"unit"`
	Type           string    `json:"type"`
	SuggestedQty   int       `json:"suggested_quantity"`
}

type EquipmentConflict struct {
	InventoryID   uuid.UUID `json:"inventory_id"`
	EquipmentName string    `json:"equipment_name"`
	EventID       uuid.UUID `json:"conflicting_event_id"`
	EventDate     string    `json:"event_date"`
	StartTime     *string   `json:"start_time,omitempty"`
	EndTime       *string   `json:"end_time,omitempty"`
	ServiceType   string    `json:"service_type"`
	ClientName    *string   `json:"client_name,omitempty"`
	ConflictType  string    `json:"conflict_type"`
}

type ProductIngredient struct {
	ID               uuid.UUID `json:"id"`
	ProductID        uuid.UUID `json:"product_id"`
	InventoryID      uuid.UUID `json:"inventory_id"`
	QuantityRequired float64   `json:"quantity_required"`
	// Capacity applies only to equipment: how many product units one piece handles.
	// nil = fixed quantity (use quantity_required as-is); non-nil = ceil(event_qty / capacity).
	Capacity *float64 `json:"capacity,omitempty"`
	// BringToEvent indicates this ingredient should be transported to the event venue.
	// Equipment items always travel regardless of this flag.
	BringToEvent bool      `json:"bring_to_event"`
	CreatedAt    time.Time `json:"created_at"`

	// Joined data from inventory
	IngredientName *string  `json:"ingredient_name,omitempty"`
	Unit           *string  `json:"unit,omitempty"`
	UnitCost       *float64 `json:"unit_cost,omitempty"`
	Type           *string  `json:"type,omitempty"`
	CurrentStock   *float64 `json:"current_stock,omitempty"`
}

type Payment struct {
	ID            uuid.UUID `json:"id"`
	EventID       uuid.UUID `json:"event_id"`
	UserID        uuid.UUID `json:"user_id"`
	Amount        float64   `json:"amount"`
	PaymentDate   string    `json:"payment_date"` // DATE as string
	PaymentMethod string    `json:"payment_method"`
	Notes         *string   `json:"notes,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

// Subscription represents a SaaS subscription from any provider (Stripe/Apple/Google).
type Subscription struct {
	ID                  uuid.UUID  `json:"id"`
	UserID              uuid.UUID  `json:"user_id"`
	Provider            string     `json:"provider"` // 'stripe' | 'apple' | 'google'
	ProviderSubID       *string    `json:"provider_subscription_id,omitempty"`
	RevenueCatAppUserID *string    `json:"revenuecat_app_user_id,omitempty"`
	Plan                string     `json:"plan"`   // 'basic' | 'pro'
	Status              string     `json:"status"` // 'active' | 'past_due' | 'canceled' | 'trialing'
	CurrentPeriodStart  *time.Time `json:"current_period_start,omitempty"`
	CurrentPeriodEnd    *time.Time `json:"current_period_end,omitempty"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

type EventSupply struct {
	ID          uuid.UUID `json:"id"`
	EventID     uuid.UUID `json:"event_id"`
	InventoryID uuid.UUID `json:"inventory_id"`
	Quantity    float64   `json:"quantity"`
	UnitCost    float64   `json:"unit_cost"`
	Source      string    `json:"source"`       // 'stock' | 'purchase'
	ExcludeCost bool      `json:"exclude_cost"` // true = don't count in event total
	CreatedAt   time.Time `json:"created_at"`

	// Joined data from inventory
	SupplyName   *string  `json:"supply_name,omitempty"`
	Unit         *string  `json:"unit,omitempty"`
	CurrentStock *float64 `json:"current_stock,omitempty"`
}

// SupplySuggestion is returned by the supply suggestions endpoint.
// SuggestedQty is the sum of quantity_required across all products that use this supply.
// Unlike ingredients, supply quantities are fixed per event (not scaled by product quantity).
type SupplySuggestion struct {
	ID             uuid.UUID `json:"id"`
	IngredientName string    `json:"ingredient_name"`
	CurrentStock   float64   `json:"current_stock"`
	Unit           string    `json:"unit"`
	UnitCost       float64   `json:"unit_cost"`
	SuggestedQty   float64   `json:"suggested_quantity"`
}

type UnavailableDate struct {
	ID        uuid.UUID `json:"id"`
	UserID    uuid.UUID `json:"user_id"`
	StartDate string    `json:"start_date"`           // DATE as string
	EndDate   string    `json:"end_date"`             // DATE as string
	StartTime *string   `json:"start_time,omitempty"` // HH:MM
	EndTime   *string   `json:"end_time,omitempty"`   // HH:MM
	Reason    *string   `json:"reason,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// EventPhoto represents a photo attached to an event
type EventPhoto struct {
	ID           uuid.UUID `json:"id"`
	URL          string    `json:"url"`
	ThumbnailURL *string   `json:"thumbnail_url,omitempty"`
	Caption      *string   `json:"caption,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

// AuditLog represents an entry in the audit trail.
type AuditLog struct {
	ID           uuid.UUID  `json:"id"`
	UserID       uuid.UUID  `json:"user_id"`
	Action       string     `json:"action"`
	ResourceType string     `json:"resource_type"`
	ResourceID   *uuid.UUID `json:"resource_id,omitempty"`
	Details      *string    `json:"details,omitempty"`
	IPAddress    *string    `json:"ip_address,omitempty"`
	UserAgent    *string    `json:"user_agent,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
}

// DeviceToken represents a device registered for push notifications
type DeviceToken struct {
	ID        uuid.UUID `json:"id"`
	UserID    uuid.UUID `json:"user_id"`
	Token     string    `json:"token"`
	Platform  string    `json:"platform"` // 'ios' | 'android' | 'web'
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// UserPlatform represents the platform usage stats for a user
type UserPlatform struct {
	UserID           uuid.UUID `json:"user_id"`
	Platform         string    `json:"platform"`
	InteractionCount int       `json:"interaction_count"`
	LastUsedAt       time.Time `json:"last_used_at"`
}

// LiveActivityToken represents an iOS Live Activity push token bound to an event.
// Used to send remote updates to a running Activity (Dynamic Island / lock screen)
// without requiring the app to be in the foreground.
type LiveActivityToken struct {
	ID        uuid.UUID  `json:"id"`
	UserID    uuid.UUID  `json:"user_id"`
	EventID   uuid.UUID  `json:"event_id"`
	PushToken string     `json:"push_token"`
	CreatedAt time.Time  `json:"created_at"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

// Staff represents a collaborator (photographer, DJ, waiter, coordinator, etc.)
// that the organizer keeps in their contact list and assigns to events.
// Ownership is per user (multi-tenant). Phase 1 is pure CRM; Phase 2 adds
// email notifications on assignment; Phase 3 (Business tier) lets the
// collaborator log in via invited_user_id and see their assigned events.
type Staff struct {
	ID                     uuid.UUID  `json:"id"`
	UserID                 uuid.UUID  `json:"user_id"`
	Name                   string     `json:"name"`
	RoleLabel              *string    `json:"role_label,omitempty"`
	Phone                  *string    `json:"phone,omitempty"`
	Email                  *string    `json:"email,omitempty"`
	Notes                  *string    `json:"notes,omitempty"`
	NotificationEmailOptIn bool       `json:"notification_email_opt_in"`
	InvitedUserID          *uuid.UUID `json:"invited_user_id,omitempty"`
	InviteStatus           *string    `json:"invite_status,omitempty"`
	CreatedAt              time.Time  `json:"created_at"`
	UpdatedAt              time.Time  `json:"updated_at"`
}

// StaffInvite tracks invitation lifecycle for Phase 3 (team member portal).
// A pending invite is represented by a one-time token hash + expiry and is
// scoped to the organizer (owner_user_id) and the target staff row.
type StaffInvite struct {
	ID          uuid.UUID  `json:"id"`
	StaffID     uuid.UUID  `json:"staff_id"`
	OwnerUserID uuid.UUID  `json:"owner_user_id"`
	Email       string     `json:"email"`
	TargetRole  string     `json:"target_role"` // "team_member" | "assistant"
	TokenHash   string     `json:"-"`
	Status      string     `json:"status"` // "pending" | "accepted" | "revoked" | "expired"
	ExpiresAt   time.Time  `json:"expires_at"`
	ConsumedAt  *time.Time `json:"consumed_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// AssignmentStatus values for EventStaff.Status.
const (
	AssignmentStatusPending   = "pending"
	AssignmentStatusConfirmed = "confirmed"
	AssignmentStatusDeclined  = "declined"
	AssignmentStatusCancelled = "cancelled"
)

// EventStaff is the assignment of a Staff row to an Event. Fee is per-assignment
// because the same person may charge differently per event. NotificationSentAt
// and NotificationLastResult are Phase 2 tracking columns (dedup + outcome).
// ShiftStart/End and Status are Ola 1 operational fields (shift window + RSVP).
type EventStaff struct {
	ID           uuid.UUID  `json:"id"`
	EventID      uuid.UUID  `json:"event_id"`
	StaffID      uuid.UUID  `json:"staff_id"`
	OfferGroupID *uuid.UUID `json:"offer_group_id,omitempty"`
	OfferSlots   *int       `json:"offer_slots,omitempty"`
	FeeAmount    *float64   `json:"fee_amount,omitempty"`
	RoleOverride *string    `json:"role_override,omitempty"`
	Notes        *string    `json:"notes,omitempty"`
	ShiftStart   *time.Time `json:"shift_start,omitempty"`
	ShiftEnd     *time.Time `json:"shift_end,omitempty"`
	// Status is a pointer so an omitted field in the payload is distinguishable
	// from an empty string. UPSERT uses COALESCE to preserve the stored status
	// when clients (e.g. older app versions) don't send the field at all.
	Status                 *string    `json:"status,omitempty"`
	NotificationSentAt     *time.Time `json:"notification_sent_at,omitempty"`
	NotificationLastResult *string    `json:"notification_last_result,omitempty"`
	CreatedAt              time.Time  `json:"created_at"`

	// Joined from staff
	StaffName      *string `json:"staff_name,omitempty"`
	StaffRoleLabel *string `json:"staff_role_label,omitempty"`
	StaffPhone     *string `json:"staff_phone,omitempty"`
	StaffEmail     *string `json:"staff_email,omitempty"`
}

// StaffAttendanceSummary aggregates the attendance and RSVP status of staff on an event.
type StaffAttendanceSummary struct {
	Total     int `json:"total"`
	Confirmed int `json:"confirmed"`
	Pending   int `json:"pending"`
	Declined  int `json:"declined"`
	Cancelled int `json:"cancelled"`
}

// ComputeAttendanceSummary tallies status counts across a slice of EventStaff assignments.
func ComputeAttendanceSummary(staff []EventStaff) StaffAttendanceSummary {
	summary := StaffAttendanceSummary{Total: len(staff)}
	for _, s := range staff {
		status := "pending"
		if s.Status != nil && *s.Status != "" {
			status = *s.Status
		}
		switch status {
		case "confirmed":
			summary.Confirmed++
		case "declined":
			summary.Declined++
		case "cancelled":
			summary.Cancelled++
		case "pending":
			summary.Pending++
		default:
			summary.Pending++
		}
	}
	return summary
}

// StaffTeam is a named group of staff (e.g. "Meseros Plata", "Cuadrilla de
// montaje") so the organizer can assign the whole crew to an event in one
// click. Members are populated by GetByID; MemberCount by list queries for
// cheap display. RoleLabel is the default role applied to each expanded
// assignment when role_override is blank.
type StaffTeam struct {
	ID          uuid.UUID         `json:"id"`
	UserID      uuid.UUID         `json:"user_id"`
	Name        string            `json:"name"`
	RoleLabel   *string           `json:"role_label,omitempty"`
	Notes       *string           `json:"notes,omitempty"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`
	Members     []StaffTeamMember `json:"members,omitempty"`
	MemberCount *int              `json:"member_count,omitempty"`
}

// StaffTeamMember is the junction between a team and a staff row. Carries no
// fee/status — those belong on event_staff per assignment so the same team can
// be assigned to multiple events with different costs/RSVPs.
type StaffTeamMember struct {
	TeamID    uuid.UUID `json:"team_id"`
	StaffID   uuid.UUID `json:"staff_id"`
	IsLead    bool      `json:"is_lead"`
	Position  int       `json:"position"`
	CreatedAt time.Time `json:"created_at"`

	// Joined from staff for display convenience
	StaffName      *string `json:"staff_name,omitempty"`
	StaffRoleLabel *string `json:"staff_role_label,omitempty"`
	StaffPhone     *string `json:"staff_phone,omitempty"`
	StaffEmail     *string `json:"staff_email,omitempty"`
}

// EventPublicLink is a shareable, revocable token that opens a read-only
// portal (PRD/12 feature A) for the end client of an event — the person who
// hired the organizer. Generated AFTER the event exists so the client can watch
// timeline, payment status, etc.
//
// One event may have many rows here (history of rotated tokens). Only one
// row with status='active' exists at a time — enforced by a partial unique
// index in migration 041 plus application-layer revoke-before-insert logic.
type EventPublicLink struct {
	ID        uuid.UUID  `json:"id"`
	EventID   uuid.UUID  `json:"event_id"`
	UserID    uuid.UUID  `json:"user_id"`
	Token     string     `json:"token"`
	Status    string     `json:"status"` // "active" | "revoked" | "expired"
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	RevokedAt *time.Time `json:"revoked_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	URL       string     `json:"url,omitempty"` // Computed, not stored
}

// PaymentSubmission represents a client's transfer payment submission from the public portal.
// Organizers review and approve (creating a Payment row) or reject with notes.
type PaymentSubmission struct {
	ID              uuid.UUID  `json:"id"`
	EventID         uuid.UUID  `json:"event_id"`
	ClientID        uuid.UUID  `json:"client_id"`
	UserID          uuid.UUID  `json:"user_id"` // Organizer (event owner)
	Amount          float64    `json:"amount"`
	TransferRef     *string    `json:"transfer_ref,omitempty"`     // Bank transfer reference / confirmation number
	ReceiptFileURL  *string    `json:"receipt_file_url,omitempty"` // S3 or CDN path to receipt photo
	Status          string     `json:"status"`                     // "pending" | "approved" | "rejected"
	SubmittedAt     time.Time  `json:"submitted_at"`
	ReviewedBy      *uuid.UUID `json:"reviewed_by,omitempty"` // Organizer who approved/rejected
	ReviewedAt      *time.Time `json:"reviewed_at,omitempty"`
	RejectionReason *string    `json:"rejection_reason,omitempty"`
	LinkedPaymentID *uuid.UUID `json:"linked_payment_id,omitempty"` // Payment row created on approval
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`

	// Joined data (populated by queries with joins)
	ClientName *string `json:"client_name,omitempty"`
	EventLabel *string `json:"event_label,omitempty"`
}

// EventReviewRequest stores a one-time token sent to the client after an event
// so they can submit a post-event review without authentication.
type EventReviewRequest struct {
	ID            uuid.UUID  `json:"id"`
	EventID       uuid.UUID  `json:"event_id"`
	UserID        uuid.UUID  `json:"user_id"`
	ClientID      uuid.UUID  `json:"client_id"`
	Token         string     `json:"token"`
	ClientName    *string    `json:"client_name,omitempty"`
	ClientEmail   string     `json:"client_email"`
	SentAt        time.Time  `json:"sent_at"`
	ExpiresAt     *time.Time `json:"expires_at,omitempty"`
	SubmittedAt   *time.Time `json:"submitted_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
	EventDate     *string    `json:"event_date,omitempty"`
	EventLabel    *string    `json:"event_label,omitempty"`
	OrganizerName *string    `json:"organizer_name,omitempty"`
}

// EventReview represents a post-event testimonial left by the client.
type EventReview struct {
	ID                uuid.UUID  `json:"id"`
	EventID           uuid.UUID  `json:"event_id"`
	UserID            uuid.UUID  `json:"user_id"`
	ClientID          uuid.UUID  `json:"client_id"`
	ReviewRequestID   *uuid.UUID `json:"review_request_id,omitempty"`
	Rating            int        `json:"rating"`
	Comment           *string    `json:"comment,omitempty"`
	Visibility        string     `json:"visibility"` // "private" | "public"
	OrganizerResponse *string    `json:"organizer_response,omitempty"`
	RespondedAt       *time.Time `json:"responded_at,omitempty"`
	SubmittedAt       time.Time  `json:"submitted_at"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`

	// Joined data for organizer and public views.
	ClientName    *string `json:"client_name,omitempty"`
	EventLabel    *string `json:"event_label,omitempty"`
	OrganizerName *string `json:"organizer_name,omitempty"`
	PublicSlug    *string `json:"public_slug,omitempty"`
}

// Publication status for directory listing moderation (#1130).
const (
	PublicationUnpublished   = "unpublished"
	PublicationPendingReview = "pending_review"
	PublicationPublished     = "published"
	PublicationRejected      = "rejected"
)

// OrganizerPublicProfile is the 1:1 public-profile config for an organizer (auth Settings).
type OrganizerPublicProfile struct {
	UserID          uuid.UUID         `json:"user_id"`
	IsEnabled       bool              `json:"is_enabled"`
	Headline        *string           `json:"headline,omitempty"`
	ContactType     *string           `json:"contact_type,omitempty"` // phone|whatsapp|email|url
	ContactValue    *string           `json:"contact_value,omitempty"`
	City            *string           `json:"city,omitempty"`
	Region          *string           `json:"region,omitempty"`
	Country         *string           `json:"country,omitempty"`
	Latitude        *float64          `json:"latitude,omitempty"` // directory-ready; populated by geocoding (#1127)
	Longitude       *float64          `json:"longitude,omitempty"`
	ServiceRadiusKm *float64          `json:"service_radius_km,omitempty"` // coverage radius for geo-search (#1127); null = no limit
	ShowPrices      bool              `json:"show_prices"`
	ShowServices    bool              `json:"show_services"`
	ShowReviews     bool              `json:"show_reviews"`
	ShowPortfolio   bool              `json:"show_portfolio"`
	ShowContact     bool              `json:"show_contact"`
	ShowPackages    bool              `json:"show_packages"`
	ShowFaq         bool              `json:"show_faq"`
	ShowPolicies    bool              `json:"show_policies"`
	Socials         map[string]string `json:"socials,omitempty"`
	About           *string           `json:"about,omitempty"`
	ServiceAreas    []string          `json:"service_areas,omitempty"`
	MinGuests       *int              `json:"min_guests,omitempty"`
	MaxGuests       *int              `json:"max_guests,omitempty"`
	EventTypes      []string          `json:"event_types,omitempty"`
	ResponseTime    *string           `json:"response_time,omitempty"`
	Languages       []string          `json:"languages,omitempty"`
	// PublicationStatus gates directory appearance (#1130). Independent of is_enabled
	// (/u/:slug). Values: unpublished | pending_review | published | rejected.
	PublicationStatus          string     `json:"publication_status"`
	PublicationRejectionReason *string    `json:"publication_rejection_reason,omitempty"`
	PublicationReviewedAt      *time.Time `json:"publication_reviewed_at,omitempty"`
	PublicationReviewedBy      *uuid.UUID `json:"publication_reviewed_by,omitempty"`
	PublicationSubmittedAt     *time.Time `json:"publication_submitted_at,omitempty"`
	PublicationSpamFlag        bool       `json:"publication_spam_flag"`
	// PublicSlug is denormalized from users.public_slug for Settings convenience.
	PublicSlug *string   `json:"public_slug,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// OrganizerPublicPortfolioItem is a Pro+ curated portfolio row (max 6 per organizer).
type OrganizerPublicPortfolioItem struct {
	ID           uuid.UUID  `json:"id"`
	UserID       uuid.UUID  `json:"user_id"`
	EventID      *uuid.UUID `json:"event_id,omitempty"`
	Title        string     `json:"title"`
	EventDate    *string    `json:"event_date,omitempty"` // DATE "YYYY-MM-DD"
	PhotoURL     string     `json:"photo_url"`
	ThumbnailURL *string    `json:"thumbnail_url,omitempty"`
	SortOrder    int        `json:"sort_order"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

// PublicReview is the sanitized public testimonial DTO (never full EventReview / PII).
type PublicReview struct {
	Rating            int       `json:"rating"`
	Comment           *string   `json:"comment,omitempty"`
	SubmittedAt       time.Time `json:"submitted_at"`
	OrganizerResponse *string   `json:"organizer_response,omitempty"`
	DisplayName       string    `json:"display_name"` // server: "A." or "Verified client"
	EventLabel        *string   `json:"event_label,omitempty"`
}

// PublicLocation is the public-safe structured location (no lat/lng in v1 JSON).
type PublicLocation struct {
	City    *string `json:"city,omitempty"`
	Region  *string `json:"region,omitempty"`
	Country *string `json:"country,omitempty"`
}

// PublicContact is a single public contact channel.
type PublicContact struct {
	Type  string `json:"type"` // phone|whatsapp|email|url
	Value string `json:"value"`
}

// PublicProfileService is a product projected onto the public profile.
type PublicProfileService struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	Category   string    `json:"category"`
	ImageURL   *string   `json:"image_url,omitempty"`
	BasePrice  *float64  `json:"base_price,omitempty"` // only when show_prices=true
	IsFeatured bool      `json:"is_featured"`
}

// PublicPortfolioItem is the public-safe portfolio projection (no user_id/event_id).
type PublicPortfolioItem struct {
	ID           uuid.UUID `json:"id"`
	Title        string    `json:"title"`
	EventDate    *string   `json:"event_date,omitempty"`
	PhotoURL     string    `json:"photo_url"`
	ThumbnailURL *string   `json:"thumbnail_url,omitempty"`
	SortOrder    int       `json:"sort_order"`
}

// PackagePricingUnit multiplies a package line by guests or once per event.
type PackagePricingUnit string

const (
	PackagePricingPerGuest PackagePricingUnit = "per_guest"
	PackagePricingPerEvent PackagePricingUnit = "per_event"
)

// OrganizerPublicPackageItem links a catalog product into a package.
type OrganizerPublicPackageItem struct {
	ID          uuid.UUID          `json:"id"`
	PackageID   uuid.UUID          `json:"package_id"`
	ProductID   uuid.UUID          `json:"product_id"`
	PricingUnit PackagePricingUnit `json:"pricing_unit"`
	SortOrder   int                `json:"sort_order"`
	// Name/UnitPrice filled when joined to products for API responses.
	Name      string   `json:"name,omitempty"`
	UnitPrice *float64 `json:"unit_price,omitempty"`
}

// OrganizerPublicPackageDiscountTier is a guest-count % discount tier (max 3 per package).
type OrganizerPublicPackageDiscountTier struct {
	ID              uuid.UUID `json:"id"`
	PackageID       uuid.UUID `json:"package_id"`
	FromGuests      int       `json:"from_guests"`
	DiscountPercent float64   `json:"discount_percent"`
}

// OrganizerPublicPackage is a curated package/combo for the public profile.
type OrganizerPublicPackage struct {
	ID            uuid.UUID                            `json:"id"`
	UserID        uuid.UUID                            `json:"-"`
	Title         string                               `json:"title"`
	Description   *string                              `json:"description,omitempty"`
	FromPrice     *float64                             `json:"from_price,omitempty"` // legacy manual floor; optional when items present
	Inclusions    []string                             `json:"inclusions,omitempty"` // legacy free-text; optional when items present
	ImageURL      *string                              `json:"image_url,omitempty"`
	IsFeatured    bool                                 `json:"is_featured"`
	SortOrder     int                                  `json:"sort_order"`
	MinGuests     *int                                 `json:"min_guests,omitempty"`
	Items         []OrganizerPublicPackageItem         `json:"items,omitempty"`
	DiscountTiers []OrganizerPublicPackageDiscountTier `json:"discount_tiers,omitempty"`
	CreatedAt     time.Time                            `json:"created_at"`
	UpdatedAt     time.Time                            `json:"updated_at"`
}

// PublicPackageItem is the public-safe package line with live unit price.
type PublicPackageItem struct {
	ProductID   uuid.UUID          `json:"product_id"`
	Name        string             `json:"name"`
	UnitPrice   float64            `json:"unit_price"`
	PricingUnit PackagePricingUnit `json:"pricing_unit"`
	SortOrder   int                `json:"sort_order"`
}

// PublicPackageDiscountTier is a public guest-count discount tier.
type PublicPackageDiscountTier struct {
	FromGuests      int     `json:"from_guests"`
	DiscountPercent float64 `json:"discount_percent"`
}

// PublicPackage is the public-safe package projection (no user_id).
// When Items is non-empty, clients recalculate totals from catalog unit prices.
type PublicPackage struct {
	ID            uuid.UUID                   `json:"id"`
	Title         string                      `json:"title"`
	Description   *string                     `json:"description,omitempty"`
	FromPrice     *float64                    `json:"from_price,omitempty"`
	Inclusions    []string                    `json:"inclusions,omitempty"`
	ImageURL      *string                     `json:"image_url,omitempty"`
	IsFeatured    bool                        `json:"is_featured"`
	SortOrder     int                         `json:"sort_order"`
	MinGuests     *int                        `json:"min_guests,omitempty"`
	Items         []PublicPackageItem         `json:"items,omitempty"`
	DiscountTiers []PublicPackageDiscountTier `json:"discount_tiers,omitempty"`
}

// PackageQuoteSnapshot is frozen at public request submit (convert-to-event fidelity).
type PackageQuoteSnapshot struct {
	PackageID         string                     `json:"package_id"`
	PackageTitle      string                     `json:"package_title"`
	GuestCount        int                        `json:"guest_count"`
	MinGuests         *int                       `json:"min_guests,omitempty"`
	Lines             []PackageQuoteSnapshotLine `json:"lines"`
	Subtotal          float64                    `json:"subtotal"`
	DiscountPercent   float64                    `json:"discount_percent"`
	DiscountAmount    float64                    `json:"discount_amount"`
	Total             float64                    `json:"total"`
	AppliedFromGuests *int                       `json:"applied_from_guests,omitempty"`
	Currency          string                     `json:"currency"`
}

// PackageQuoteSnapshotLine is one frozen line of a package quote.
type PackageQuoteSnapshotLine struct {
	ProductID   string  `json:"product_id"`
	Name        string  `json:"name"`
	UnitPrice   float64 `json:"unit_price"`
	PricingUnit string  `json:"pricing_unit"`
	Quantity    int     `json:"quantity"`
	LineTotal   float64 `json:"line_total"`
}

// OrganizerPublicFaqItem is an organizer-authored FAQ entry.
type OrganizerPublicFaqItem struct {
	ID        uuid.UUID `json:"id"`
	UserID    uuid.UUID `json:"-"`
	Question  string    `json:"question"`
	Answer    string    `json:"answer"`
	SortOrder int       `json:"sort_order"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// PublicFaqItem is the public-safe FAQ projection (no user_id).
type PublicFaqItem struct {
	ID        uuid.UUID `json:"id"`
	Question  string    `json:"question"`
	Answer    string    `json:"answer"`
	SortOrder int       `json:"sort_order"`
}

// PublicPolicies are the organizer's default commercial terms shown publicly.
type PublicPolicies struct {
	DepositPercent   *float64 `json:"deposit_percent,omitempty"`
	CancellationDays *int     `json:"cancellation_days,omitempty"`
	RefundPercent    *float64 `json:"refund_percent,omitempty"`
}

// PortfolioCandidatePhoto is a public-safe event photo for portfolio picker UI.
// Never includes client PII.
type PortfolioCandidatePhoto struct {
	ID           uuid.UUID `json:"id"`
	URL          string    `json:"url"`
	ThumbnailURL *string   `json:"thumbnail_url,omitempty"`
}

// PortfolioCandidateEvent is a sanitized event eligible for portfolio selection.
// Intentionally omits client_id, client name/phone, and any other PII.
type PortfolioCandidateEvent struct {
	ID          uuid.UUID                 `json:"id"`
	ServiceType string                    `json:"service_type"`
	EventDate   string                    `json:"event_date"` // YYYY-MM-DD
	City        *string                   `json:"city,omitempty"`
	Photos      []PortfolioCandidatePhoto `json:"photos"`
}

// PublicOrganizerProfile is the plan-aware aggregate public GET response.
// Free: basic fields + ≤3 services; omit reviews/portfolio/socials.
// Pro+: honor section toggles; portfolio ≤6; base_price only if show_prices.
type PublicOrganizerProfile struct {
	Slug             string                 `json:"slug"`
	BusinessName     string                 `json:"business_name,omitempty"`
	ShowBusinessName bool                   `json:"show_business_name"`
	LogoURL          *string                `json:"logo_url,omitempty"`
	CoverURL         *string                `json:"cover_url,omitempty"`
	BrandColor       *string                `json:"brand_color,omitempty"`
	Headline         *string                `json:"headline,omitempty"`
	About            *string                `json:"about,omitempty"`
	ServiceAreas     []string               `json:"service_areas,omitempty"`
	MinGuests        *int                   `json:"min_guests,omitempty"`
	MaxGuests        *int                   `json:"max_guests,omitempty"`
	EventTypes       []string               `json:"event_types,omitempty"`
	ResponseTime     *string                `json:"response_time,omitempty"`
	Languages        []string               `json:"languages,omitempty"`
	Location         *PublicLocation        `json:"location,omitempty"`
	Contact          *PublicContact         `json:"contact,omitempty"`
	Services         []PublicProfileService `json:"services,omitempty"`
	Reviews          []PublicReview         `json:"reviews,omitempty"`
	Portfolio        []PublicPortfolioItem  `json:"portfolio,omitempty"`
	Socials          map[string]string      `json:"socials,omitempty"`
	// Commercial sections (Issue #1081).
	Packages []PublicPackage `json:"packages,omitempty"`
	Faq      []PublicFaqItem `json:"faq,omitempty"`
	Policies *PublicPolicies `json:"policies,omitempty"`
	// Social-proof aggregates.
	EventsCompleted int      `json:"events_completed"`
	AverageRating   *float64 `json:"average_rating,omitempty"`
	ReviewsCount    *int     `json:"reviews_count,omitempty"`
}

// PublicOrganizerCard is the lightweight projection used by the public
// directory listing (#1116). It deliberately omits services[]/reviews/portfolio/
// faq/packages — those live on the full profile at /{slug}. The card minimizes
// payload and query cost for paginated directory browsing.
type PublicOrganizerCard struct {
	Slug              string   `json:"slug"`
	BusinessName      string   `json:"business_name,omitempty"`
	Headline          *string  `json:"headline,omitempty"`
	City              *string  `json:"city,omitempty"`
	Country           *string  `json:"country,omitempty"`
	CoverURL          *string  `json:"cover_url,omitempty"`
	LogoURL           *string  `json:"logo_url,omitempty"`
	PrimaryEventTypes []string `json:"primary_event_types,omitempty"`
	AverageRating     *float64 `json:"average_rating,omitempty"`
	ReviewsCount      *int     `json:"reviews_count,omitempty"`
	IsFeatured        bool     `json:"is_featured"`
	ResponseTime      *string  `json:"response_time,omitempty"`
}

// RequestStatus is the lifecycle state of a PublicRequest.
//
// Transitions (validated in PublicRequestService, enforced by DB CHECK):
//
//	pending      -> info_requested | responded | declined_provider | expired
//	info_requested -> pending
//	responded    -> accepted_by_client | declined_client | booked | expired
//	accepted_by_client -> booked | expired
//	any non-terminal -> expired (job, after 14d inactivity)
type RequestStatus string

const (
	RequestStatusPending          RequestStatus = "pending"
	RequestStatusInfoRequested    RequestStatus = "info_requested"
	RequestStatusResponded        RequestStatus = "responded"
	RequestStatusAcceptedByClient RequestStatus = "accepted_by_client"
	RequestStatusDeclinedProvider RequestStatus = "declined_provider"
	RequestStatusDeclinedClient   RequestStatus = "declined_client"
	RequestStatusBooked           RequestStatus = "booked"
	RequestStatusExpired          RequestStatus = "expired"
)

// IsTerminal reports whether the status is a final state (no further transitions).
func (s RequestStatus) IsTerminal() bool {
	switch s {
	case RequestStatusDeclinedProvider, RequestStatusDeclinedClient,
		RequestStatusBooked, RequestStatusExpired:
		return true
	}
	return false
}

// SubmitMode controls what happens when a visitor submits a PublicRequest
// (from a shared link or profile CTA). Profile CTA is always standard.
type SubmitMode string

const (
	SubmitModeStandard  SubmitMode = "standard"
	SubmitModeAutoQuote SubmitMode = "auto_quote"
	SubmitModeAutoEvent SubmitMode = "auto_event"
)

// RequestSource is how the visitor entered the quote-request flow.
type RequestSource string

const (
	RequestSourcePublicProfile RequestSource = "public_profile"
	RequestSourceSharedLink    RequestSource = "shared_link"
)

// PublicRequestLinkStatus is the lifecycle of a shareable request link.
type PublicRequestLinkStatus string

const (
	PublicRequestLinkActive  PublicRequestLinkStatus = "active"
	PublicRequestLinkUsed    PublicRequestLinkStatus = "used"
	PublicRequestLinkExpired PublicRequestLinkStatus = "expired"
	PublicRequestLinkRevoked PublicRequestLinkStatus = "revoked"
)

// PublicRequestLink is a provider-generated shareable URL for quote requests.
// Canonical shareable link primitive for Solicitudes (replaces former EventFormLink).
type PublicRequestLink struct {
	ID              uuid.UUID               `json:"id"`
	OrganizerUserID uuid.UUID               `json:"organizer_user_id"`
	Token           string                  `json:"token"`
	Label            *string                 `json:"label,omitempty"`
	DefaultEventType *string                 `json:"default_event_type,omitempty"`
	Status           PublicRequestLinkStatus `json:"status"`
	SubmitMode      SubmitMode              `json:"submit_mode"`
	MaxUses         *int                    `json:"max_uses,omitempty"` // nil = unlimited
	UseCount        int                     `json:"use_count"`
	ExpiresAt       *time.Time              `json:"expires_at,omitempty"` // nil = no expiry
	CreatedAt       time.Time               `json:"created_at"`
	UpdatedAt       time.Time               `json:"updated_at"`
	URL             string                  `json:"url,omitempty"` // computed, not stored
}

// PublicRequestServiceSnapshot captures a service the visitor selected at
// submission time. Stored as a JSONB snapshot in PublicRequest.Services so the
// historical quote survives catalog changes (price edits, product deletion).
type PublicRequestServiceSnapshot struct {
	ProductID  uuid.UUID `json:"product_id"`
	Name       string    `json:"name"`
	Price      *float64  `json:"price,omitempty"` // unit price at snapshot time
	Qty        int       `json:"qty,omitempty"`   // defaults to 1 when 0/absent
	IsFeatured bool      `json:"is_featured,omitempty"`
}

// SnapshotQty returns qty defaulting to 1 when unset (legacy rows).
func (s PublicRequestServiceSnapshot) SnapshotQty() int {
	if s.Qty <= 0 {
		return 1
	}
	return s.Qty
}

// RequestDateConflict summarizes calendar collisions on an active request's event_date.
type RequestDateConflict struct {
	EventsCount       int     `json:"events_count"`
	IsUnavailable     bool    `json:"is_unavailable"`
	UnavailableReason *string `json:"unavailable_reason,omitempty"`
}

// PublicRequest is a structured quote request submitted by an unauthenticated
// visitor (contact_email) to an organizer's public profile or shared link.
// The visitor acts on their own request via client_token (no account, NG1).
type PublicRequest struct {
	ID              uuid.UUID                      `json:"id"`
	OrganizerUserID uuid.UUID                      `json:"-"`
	ClientToken     uuid.UUID                      `json:"-"`
	ContactEmail    string                         `json:"contact_email"`
	ContactName     *string                        `json:"contact_name,omitempty"`
	ContactPhone    *string                        `json:"contact_phone,omitempty"`
	EventType       *string                        `json:"event_type,omitempty"`
	EventDate       *string                        `json:"event_date,omitempty"`
	Location        *string                        `json:"location,omitempty"`
	City            *string                        `json:"city,omitempty"`
	GuestCount      *int                           `json:"guest_count,omitempty"`
	Budget          *float64                       `json:"budget,omitempty"`
	Currency        string                         `json:"currency"`
	Services        []PublicRequestServiceSnapshot `json:"services"`
	Message         *string                        `json:"message,omitempty"`
	// PackageQuote is set when the visitor requested a structured package quote.
	PackageQuote     *PackageQuoteSnapshot `json:"package_quote,omitempty"`
	Status           RequestStatus         `json:"status"`
	Source           RequestSource         `json:"source"`
	LinkID           *uuid.UUID            `json:"link_id,omitempty"`
	SubmitMode       SubmitMode            `json:"submit_mode"`
	IsRead           bool                  `json:"is_read"`
	EventID          *uuid.UUID           `json:"event_id,omitempty"`
	DateConflict     *RequestDateConflict `json:"date_conflict,omitempty"`
	DeclinedReason   *string              `json:"declined_reason,omitempty"`
	LastStatusChange time.Time             `json:"last_status_change"`
	CreatedAt        time.Time             `json:"created_at"`
	UpdatedAt        time.Time             `json:"updated_at"`
}

// PublicResponse is a quote the organizer sends in reply to a PublicRequest.
type PublicResponse struct {
	ID              uuid.UUID `json:"id"`
	RequestID       uuid.UUID `json:"request_id"`
	OrganizerUserID uuid.UUID `json:"-"`
	QuoteAmount     float64   `json:"quote_amount"`
	Currency        string    `json:"currency"`
	Inclusions      []string  `json:"inclusions"`
	ValidUntil      *string   `json:"valid_until,omitempty"`
	Message         *string   `json:"message,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
}

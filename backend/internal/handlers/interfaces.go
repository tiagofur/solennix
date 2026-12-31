package handlers

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/stripe/stripe-go/v81"
	"github.com/tiagofur/solennix-backend/internal/models"
	"github.com/tiagofur/solennix-backend/internal/repository"
)

// FullUserRepository is the complete interface for user repo operations used across handlers.
type FullUserRepository interface {
	UserRepository // existing: GetByID, UpdatePlanAndStripeID, UpdatePlanByStripeCustomerID
	GetByEmail(ctx context.Context, email string) (*models.User, error)
	Create(ctx context.Context, user *models.User) error
	AcceptStaffInvite(ctx context.Context, tokenHash, passwordHash string) (*models.User, error)
	Update(ctx context.Context, id uuid.UUID, name, businessName, logoURL, coverURL, brandColor *string, showBusinessNameInPdf *bool, depositPercent, cancellationDays, refundPercent *float64, contractTemplate *string, emailPaymentReceipt, emailEventReminder, emailSubscriptionUpdates, emailWeeklySummary, emailMarketing, pushEnabled, pushEventReminder, pushPaymentReceived *bool, preferredLanguage, defaultCurrency, documentLanguage *string) (*models.User, error)
	UpdatePassword(ctx context.Context, userID uuid.UUID, passwordHash string) error
	SetEmailVerificationToken(ctx context.Context, userID uuid.UUID, tokenHash string, sentAt, expiresAt time.Time) error
	VerifyEmailByTokenHash(ctx context.Context, tokenHash string) (*models.User, error)
	// OAuth methods
	GetByGoogleUserID(ctx context.Context, googleUserID string) (*models.User, error)
	GetByAppleUserID(ctx context.Context, appleUserID string) (*models.User, error)
	CreateWithOAuth(ctx context.Context, user *models.User) error
	LinkGoogleAccount(ctx context.Context, userID uuid.UUID, googleUserID string) error
	LinkAppleAccount(ctx context.Context, userID uuid.UUID, appleUserID string) error
	UpdateLastActiveAt(ctx context.Context, id uuid.UUID) error
	UpdateLastLoginAt(ctx context.Context, id uuid.UUID) error
	DeleteOwnAccount(ctx context.Context, id uuid.UUID) error
	CancelPendingDeletion(ctx context.Context, id uuid.UUID) error
}

// RefreshTokenRepository defines refresh token family operations for token rotation.
type RefreshTokenRepository interface {
	Store(ctx context.Context, userID, familyID uuid.UUID, tokenHash string, expiresAt time.Time) error
	Consume(ctx context.Context, tokenHash string) (uuid.UUID, uuid.UUID, error)
	RevokeFamily(ctx context.Context, familyID uuid.UUID) error
	RevokeAllForUser(ctx context.Context, userID uuid.UUID) error
}

// FullEventRepository is the complete interface for event repo operations.
type FullEventRepository interface {
	EventRepository // existing: GetByID(id, userID), Update
	GetAll(ctx context.Context, userID uuid.UUID) ([]models.Event, error)
	GetAllPaginated(ctx context.Context, userID uuid.UUID, offset, limit int, sortCol, order string) ([]models.Event, int, error)
	GetUpcomingFirstPaginated(ctx context.Context, userID uuid.UUID, offset, limit int, today string) ([]models.Event, int, error)
	GetByDateRange(ctx context.Context, userID uuid.UUID, start, end string) ([]models.Event, error)
	GetByClientID(ctx context.Context, userID, clientID uuid.UUID) ([]models.Event, error)
	GetUpcoming(ctx context.Context, userID uuid.UUID, limit int) ([]models.Event, error)
	CountCurrentMonth(ctx context.Context, userID uuid.UUID) (int, error)
	Create(ctx context.Context, e *models.Event) error
	Delete(ctx context.Context, id, userID uuid.UUID) error
	UpdateClientStats(ctx context.Context, clientID uuid.UUID) error
	UpdateEventWithSideEffects(ctx context.Context, e *models.Event, oldClientID uuid.UUID, stockTransition bool) error
	GetProducts(ctx context.Context, eventID uuid.UUID) ([]models.EventProduct, error)
	GetExtras(ctx context.Context, eventID uuid.UUID) ([]models.EventExtra, error)
	UpdateEventItems(ctx context.Context, eventID uuid.UUID, products []models.EventProduct, extras []models.EventExtra, equipment *[]models.EventEquipment, supplies *[]models.EventSupply, staff *[]models.EventStaff) error
	GetStaff(ctx context.Context, eventID uuid.UUID) ([]models.EventStaff, error)
	GetStaffPendingNotifications(ctx context.Context, eventID uuid.UUID) ([]repository.StaffPendingNotification, error)
	MarkStaffNotificationResult(ctx context.Context, eventStaffID uuid.UUID, result string) error
	GetEquipment(ctx context.Context, eventID uuid.UUID) ([]models.EventEquipment, error)
	CheckEquipmentConflicts(ctx context.Context, userID uuid.UUID, eventDate string, startTime, endTime *string, inventoryIDs []uuid.UUID, excludeEventID *uuid.UUID) ([]models.EquipmentConflict, error)
	GetEquipmentAvailability(ctx context.Context, userID uuid.UUID, date string, inventoryIDs []uuid.UUID, excludeEventID *uuid.UUID) ([]repository.EquipmentAvailability, error)
	GetEquipmentSuggestionsFromProducts(ctx context.Context, userID uuid.UUID, products []repository.ProductQuantity) ([]models.EquipmentSuggestion, error)
	GetSupplies(ctx context.Context, eventID uuid.UUID) ([]models.EventSupply, error)
	GetSupplySuggestionsFromProducts(ctx context.Context, userID uuid.UUID, products []repository.ProductQuantity) ([]models.SupplySuggestion, error)
	Search(ctx context.Context, userID uuid.UUID, query string) ([]models.Event, error)
	SearchEventsAdvanced(ctx context.Context, userID uuid.UUID, filters repository.EventSearchFilters) ([]models.Event, error)
}

// ClientRepository defines client repo operations.
type ClientRepository interface {
	GetAll(ctx context.Context, userID uuid.UUID) ([]models.Client, error)
	GetAllPaginated(ctx context.Context, userID uuid.UUID, offset, limit int, sortCol, order, search string) ([]models.Client, int, error)
	GetByID(ctx context.Context, id, userID uuid.UUID) (*models.Client, error)
	Create(ctx context.Context, c *models.Client) error
	Update(ctx context.Context, c *models.Client) error
	Delete(ctx context.Context, id, userID uuid.UUID) error
	CountByUserID(ctx context.Context, userID uuid.UUID) (int, error)
	Search(ctx context.Context, userID uuid.UUID, query string) ([]models.Client, error)
}

// StaffRepository defines staff repo operations.
type StaffRepository interface {
	GetAll(ctx context.Context, userID uuid.UUID) ([]models.Staff, error)
	GetAllPaginated(ctx context.Context, userID uuid.UUID, offset, limit int, sortCol, order string) ([]models.Staff, int, error)
	GetByID(ctx context.Context, id, userID uuid.UUID) (*models.Staff, error)
	Create(ctx context.Context, s *models.Staff) error
	Update(ctx context.Context, s *models.Staff) error
	Delete(ctx context.Context, id, userID uuid.UUID) error
	CountByUserID(ctx context.Context, userID uuid.UUID) (int, error)
	Search(ctx context.Context, userID uuid.UUID, query string) ([]models.Staff, error)
	GetAvailability(ctx context.Context, userID uuid.UUID, start, end string) ([]repository.StaffAvailability, error)
	CreateInvite(ctx context.Context, invite *models.StaffInvite) error
	RevokeInvite(ctx context.Context, staffID, ownerUserID uuid.UUID) error
	ListMyAssignments(ctx context.Context, invitedUserID uuid.UUID) ([]repository.TeamMemberAssignment, error)
	RespondToAssignment(ctx context.Context, invitedUserID, eventStaffID uuid.UUID, response string) (*repository.AssignmentResponseOutcome, error)
	GetExecutionState(ctx context.Context, invitedUserID, eventStaffID uuid.UUID) (*repository.AssignmentExecutionState, error)
	UpsertExecutionState(ctx context.Context, invitedUserID, eventStaffID uuid.UUID, state repository.AssignmentExecutionState) (*repository.AssignmentExecutionState, error)
	ListMyTimeline(ctx context.Context, invitedUserID uuid.UUID, unreadOnly bool, limit int) ([]repository.TeamMemberChangeEvent, error)
	MarkTimelineRead(ctx context.Context, invitedUserID uuid.UUID, ids []uuid.UUID) (int64, error)
}

// StaffTeamRepository defines staff team repo operations (Ola 2).
type StaffTeamRepository interface {
	GetAll(ctx context.Context, userID uuid.UUID) ([]models.StaffTeam, error)
	GetByID(ctx context.Context, id, userID uuid.UUID) (*models.StaffTeam, error)
	Create(ctx context.Context, t *models.StaffTeam) error
	Update(ctx context.Context, t *models.StaffTeam) error
	Delete(ctx context.Context, id, userID uuid.UUID) error
	CountByUserID(ctx context.Context, userID uuid.UUID) (int, error)
}

// ProductRepository defines product repo operations.
type ProductRepository interface {
	GetAll(ctx context.Context, userID uuid.UUID) ([]models.Product, error)
	GetAllPaginated(ctx context.Context, userID uuid.UUID, offset, limit int, sortCol, order string) ([]models.Product, int, error)
	GetByID(ctx context.Context, id, userID uuid.UUID) (*models.Product, error)
	Create(ctx context.Context, p *models.Product) error
	Update(ctx context.Context, p *models.Product) error
	Delete(ctx context.Context, id, userID uuid.UUID) error
	CountByUserID(ctx context.Context, userID uuid.UUID) (int, error)
	CountPublicProfile(ctx context.Context, userID uuid.UUID) (int, error)
	GetIngredients(ctx context.Context, productID uuid.UUID) ([]models.ProductIngredient, error)
	UpdateIngredients(ctx context.Context, productID uuid.UUID, ingredients []models.ProductIngredient) error
	GetIngredientsForProducts(ctx context.Context, productIDs []uuid.UUID) ([]models.ProductIngredient, error)
	VerifyOwnership(ctx context.Context, productIDs []uuid.UUID, userID uuid.UUID) error
	Search(ctx context.Context, userID uuid.UUID, query string) ([]models.Product, error)
}

// InventoryRepository defines inventory repo operations.
type InventoryRepository interface {
	GetAll(ctx context.Context, userID uuid.UUID, typeFilter string) ([]models.InventoryItem, error)
	GetAllPaginated(ctx context.Context, userID uuid.UUID, offset, limit int, sortCol, order string, typeFilter string) ([]models.InventoryItem, int, error)
	GetByID(ctx context.Context, id, userID uuid.UUID) (*models.InventoryItem, error)
	Create(ctx context.Context, i *models.InventoryItem) error
	Update(ctx context.Context, i *models.InventoryItem) error
	Delete(ctx context.Context, id, userID uuid.UUID) error
	CountByUserID(ctx context.Context, userID uuid.UUID) (int, error)
	Search(ctx context.Context, userID uuid.UUID, query string) ([]models.InventoryItem, error)
	VerifyOwnership(ctx context.Context, inventoryIDs []uuid.UUID, userID uuid.UUID) error
}

// UnavailableDateRepository defines unavailable date repo operations.
type UnavailableDateRepository interface {
	Create(ctx context.Context, u *models.UnavailableDate) error
	GetByDateRange(ctx context.Context, userID uuid.UUID, start, end string) ([]models.UnavailableDate, error)
	Update(ctx context.Context, u *models.UnavailableDate) error
	Delete(ctx context.Context, id, userID uuid.UUID) error
}

// FullPaymentRepository is the complete interface for payment repo operations.
type FullPaymentRepository interface {
	PaymentRepository // existing: Create
	GetAll(ctx context.Context, userID uuid.UUID) ([]models.Payment, error)
	GetAllPaginated(ctx context.Context, userID uuid.UUID, offset, limit int, sortCol, order string) ([]models.Payment, int, error)
	GetByID(ctx context.Context, id, userID uuid.UUID) (*models.Payment, error)
	GetByEventID(ctx context.Context, userID, eventID uuid.UUID) ([]models.Payment, error)
	GetByDateRange(ctx context.Context, userID uuid.UUID, start, end string) ([]models.Payment, error)
	GetByEventIDs(ctx context.Context, userID uuid.UUID, eventIDs []uuid.UUID) ([]models.Payment, error)
	SumByEventID(ctx context.Context, userID, eventID uuid.UUID) (float64, error)
	Update(ctx context.Context, userID uuid.UUID, p *models.Payment) error
	Delete(ctx context.Context, id, userID uuid.UUID) error
}

// DashboardRepository defines user-scoped dashboard analytics operations.
type DashboardRepository interface {
	GetKPIs(ctx context.Context, userID uuid.UUID) (*repository.DashboardKPIs, error)
	GetRevenueChart(ctx context.Context, userID uuid.UUID, period string) ([]repository.RevenueDataPoint, error)
	GetEventsByStatus(ctx context.Context, userID uuid.UUID, scope string) ([]repository.EventStatusCount, error)
	GetTopClients(ctx context.Context, userID uuid.UUID, limit int) ([]repository.TopClient, error)
	GetProductDemand(ctx context.Context, userID uuid.UUID) ([]repository.ProductDemandItem, error)
	GetForecast(ctx context.Context, userID uuid.UUID) ([]repository.ForecastDataPoint, error)
	GetSummary(ctx context.Context, userID uuid.UUID) (*repository.DashboardSummary, error)
	GetAttention(ctx context.Context, userID uuid.UUID) ([]repository.AttentionItem, error)
}

// AuditRepository defines audit log repo operations.
type AuditRepository interface {
	Create(ctx context.Context, log *models.AuditLog) error
	GetByUser(ctx context.Context, userID uuid.UUID, offset, limit int) ([]models.AuditLog, int, error)
	GetByResource(ctx context.Context, userID uuid.UUID, resourceType string, resourceID uuid.UUID) ([]models.AuditLog, error)
	GetAll(ctx context.Context, offset, limit int) ([]models.AuditLog, int, error)
}

// AdminRepository defines admin repo operations.
type AdminRepository interface {
	GetPlatformStats(ctx context.Context) (*repository.PlatformStats, error)
	GetAllUsers(ctx context.Context, accountType string) ([]repository.AdminUser, error)
	GetAllUsersPage(ctx context.Context, opts repository.AdminUserListOpts) ([]repository.AdminUser, int, error)
	GetUserByID(ctx context.Context, id uuid.UUID) (*repository.AdminUser, error)
	BlockUser(ctx context.Context, id, adminID uuid.UUID, reason string) error
	DeleteBlockedUserIfEligible(ctx context.Context, id uuid.UUID) error
	UpdateUserPlan(ctx context.Context, id uuid.UUID, plan string, expiresAt *time.Time) error
	HasActiveSubscription(ctx context.Context, userID uuid.UUID) (bool, error)
	GetSubscriptionOverview(ctx context.Context) (*repository.SubscriptionOverview, error)
	ExpireGiftedPlans(ctx context.Context) (int, error)
	GetInactiveUsers(ctx context.Context, days int) ([]repository.AdminUser, error)
	GetUsersWithZeroResources(ctx context.Context) ([]repository.AdminUser, error)
	VerifyUserEmail(ctx context.Context, id uuid.UUID) error
}

// StripeService defines the subset of Stripe operations used by handlers.
// This allows mocking for testing.
type StripeService interface {
	NewCheckoutSession(params *stripe.CheckoutSessionParams) (*stripe.CheckoutSession, error)
	GetCheckoutSession(id string, params *stripe.CheckoutSessionParams) (*stripe.CheckoutSession, error)
	NewBillingPortalSession(params *stripe.BillingPortalSessionParams) (*stripe.BillingPortalSession, error)
	GetSubscription(id string, params *stripe.SubscriptionParams) (*stripe.Subscription, error)
}

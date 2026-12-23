package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tiagofur/solennix-backend/internal/bizday"
	"github.com/tiagofur/solennix-backend/internal/i18n"
	"github.com/tiagofur/solennix-backend/internal/models"
	"github.com/tiagofur/solennix-backend/internal/planlimit"
	"github.com/tiagofur/solennix-backend/internal/repository"
)

// PublicRequestNotifier is optional push fan-out after a visitor submits a
// request (#1124). Implementations must not block for long; the service fires
// it asynchronously after a successful Create.
type PublicRequestNotifier interface {
	SendPublicRequestCreated(ctx context.Context, organizerUserID uuid.UUID, req *models.PublicRequest) error
}

type PublicRequestService struct {
	requestRepo    PublicRequestStore
	linkRepo       PublicRequestLinkStore
	profileRepo    PublicProfileLookup
	productRepo    PublicProductLookup
	userSlugLookup PublicUserSlugLookup
	userLookup     PublicUserPlanLookup
	pool           *pgxpool.Pool
	pendingCap     int // max pending requests per organizer before 429 (PRD §3.4)
	notifier       PublicRequestNotifier
}

// PublicRequestStore is the subset of *repository.PublicRequestRepo the service
// uses. Extracted as interface for testability (mock in unit tests).
type PublicRequestStore interface {
	Create(ctx context.Context, req *models.PublicRequest) error
	CreateTx(ctx context.Context, tx pgx.Tx, req *models.PublicRequest) error
	GetByID(ctx context.Context, id, organizerUserID uuid.UUID) (*models.PublicRequest, error)
	GetByIDAndToken(ctx context.Context, id uuid.UUID, clientToken uuid.UUID) (*models.PublicRequest, error)
	UpdateStatus(ctx context.Context, id, organizerUserID uuid.UUID, newStatus models.RequestStatus, declinedReason *string) error
	UpdateStatusTx(ctx context.Context, tx pgx.Tx, id, organizerUserID uuid.UUID, newStatus models.RequestStatus, declinedReason *string) error
	SetEventID(ctx context.Context, id, organizerUserID, eventID uuid.UUID) error
	SetEventIDTx(ctx context.Context, tx pgx.Tx, id, organizerUserID, eventID uuid.UUID) error
	MarkRead(ctx context.Context, id, organizerUserID uuid.UUID) error
	CountPendingByOrganizer(ctx context.Context, organizerUserID uuid.UUID) (int, error)
	CreateResponse(ctx context.Context, resp *models.PublicResponse) error
	CreateResponseTx(ctx context.Context, tx pgx.Tx, resp *models.PublicResponse) error
	ExpireStale(ctx context.Context, inactiveDays int) (int, error)
}

// PublicRequestLinkStore is the subset of *repository.PublicRequestLinkRepo used
// by create-from-link flows.
type PublicRequestLinkStore interface {
	GetByToken(ctx context.Context, token string) (*models.PublicRequestLink, error)
	IncrementUseTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) error
	ExpireStale(ctx context.Context) (int, error)
}

type PublicProfileLookup interface {
	GetByUserID(ctx context.Context, userID uuid.UUID) (*models.OrganizerPublicProfile, error)
	// ListPackagesByUserID is optional for package quote snapshots (may be unimplemented in mocks).
	ListPackagesByUserID(ctx context.Context, userID uuid.UUID) ([]models.OrganizerPublicPackage, error)
}

type PublicProductLookup interface {
	ListPublicProfileServices(ctx context.Context, userID uuid.UUID) ([]models.Product, error)
	ListActiveForPublicProfileSettings(ctx context.Context, userID uuid.UUID) ([]models.Product, error)
}

type PublicUserSlugLookup interface {
	GetByPublicSlug(ctx context.Context, slug string) (*models.User, error)
}

// PublicUserPlanLookup is the subset of *repository.UserRepo used to enforce
// basic-plan limits on request conversion.
type PublicUserPlanLookup interface {
	GetByID(ctx context.Context, userID uuid.UUID) (*models.User, error)
}

// NewPublicRequestService wires the service with its dependencies.
// pendingCap defaults to DefaultPendingRequestCap if <= 0.
// linkRepo may be nil only if CreateFromLink is never called.
func NewPublicRequestService(
	requestRepo PublicRequestStore,
	profileRepo PublicProfileLookup,
	productRepo PublicProductLookup,
	userSlugLookup PublicUserSlugLookup,
	pool *pgxpool.Pool,
	pendingCap int,
) *PublicRequestService {
	if pendingCap <= 0 {
		pendingCap = DefaultPendingRequestCap
	}
	return &PublicRequestService{
		requestRepo:    requestRepo,
		profileRepo:    profileRepo,
		productRepo:    productRepo,
		userSlugLookup: userSlugLookup,
		pool:           pool,
		pendingCap:     pendingCap,
	}
}

// SetUserLookup wires the user repository so conversion can enforce basic-plan
// limits (events/month + clients). Optional: nil skips the gate (unit tests
// that never convert for real); production always wires it in main.go.
func (s *PublicRequestService) SetUserLookup(lookup PublicUserPlanLookup) {
	s.userLookup = lookup
}

// SetLinkRepo wires public request link persistence (CreateFromLink + expire job).
func (s *PublicRequestService) SetLinkRepo(repo PublicRequestLinkStore) {
	s.linkRepo = repo
}

// SetNotifier wires push notifications for new public requests (#1124).
// Safe to call with nil (disables notify).
func (s *PublicRequestService) SetNotifier(n PublicRequestNotifier) {
	s.notifier = n
}

// DefaultPendingRequestCap is the soft cap of pending requests per organizer
// before a new one is rejected with 429 (anti-spam, PRD §3.4).
const DefaultPendingRequestCap = 100

// Domain errors. The handler maps these to HTTP statuses.
var (
	// ErrPublicProfileDisabled: organizer has no public profile or it's disabled → 404.
	ErrPublicProfileDisabled = errors.New("public profile not available")
	// ErrInvalidServices: one or more requested services are not public/active → 400.
	ErrInvalidServices = errors.New("one or more selected services are not available")
	// ErrPendingCapExceeded: organizer inbox full of pending requests → 429.
	ErrPendingCapExceeded = errors.New("organizer inbox is full")
	// ErrRequestNotFound: request missing or belongs to another organizer → 404.
	ErrRequestNotFound = errors.New("public request not found")
	// ErrInvalidTransition: status transition not allowed from current state → 409.
	ErrInvalidTransition = errors.New("invalid status transition for this request")
	// ErrAlreadyConverted: request already linked to an event → 409 (idempotent).
	ErrAlreadyConverted = errors.New("request already converted to an event")
	// ErrLinkInvalid: shared link expired, used, revoked, or maxed out → 410.
	ErrLinkInvalid = errors.New("request link is not usable")
	// ErrLinkNotFound: token never existed → 404.
	ErrLinkNotFound = errors.New("request link not found")
	// ErrValidation: field validation failed → 400 (message via fmt.Errorf wrap).
	ErrValidation = errors.New("validation failed")
	// errConvertGateFailed wraps plan-gate infrastructure failures (lock,
	// count, user lookup). Callers use it to tell "gate could not verify" apart
	// from real conversion failures: manual convert surfaces it as 500, while
	// auto_event falls back to a pending request so the lead is never lost.
	errConvertGateFailed = errors.New("convert plan gate failed")
)

// PlanLimitError reports a basic-plan scale limit reached while converting a
// public request. The handler maps it to the standard 403 plan_limit_exceeded
// payload so all clients show the same upgrade prompt they already render for
// CRUD limits.
type PlanLimitError struct {
	Resource string // "events" | "clients" — matches writePlanLimitError types
	Current  int
	Limit    int
}

func (e *PlanLimitError) Error() string {
	return fmt.Sprintf("plan limit reached: %s %d/%d", e.Resource, e.Current, e.Limit)
}

// CreatePublicRequestInput is the validated payload for creating a request
// (profile CTA or shared link).
type CreatePublicRequestInput struct {
	OrganizerSlug string
	ContactEmail  string
	ContactName   *string
	ContactPhone  *string
	EventType     *string
	EventDate     *string
	Location      *string
	City          *string
	GuestCount    *int
	Budget        *float64
	Currency      string
	// ServiceIDs is the legacy flat list (qty defaults to 1). Prefer Services.
	ServiceIDs []uuid.UUID
	// Services carries product_id + qty (unified form body).
	Services []ServiceSelection
	Message  *string
	// PackageID when set builds a live quote and freezes package_quote on the request.
	PackageID *uuid.UUID
}

// selectionsFromInput merges Services and ServiceIDs into ServiceSelection list.
func selectionsFromInput(in CreatePublicRequestInput) []ServiceSelection {
	if len(in.Services) > 0 {
		return in.Services
	}
	out := make([]ServiceSelection, 0, len(in.ServiceIDs))
	for _, id := range in.ServiceIDs {
		out = append(out, ServiceSelection{ProductID: id, Qty: 1})
	}
	return out
}

// CreatePublicRequest is the profile CTA path (backward-compatible name).
// Equivalent to CreateFromProfile.
func (s *PublicRequestService) CreatePublicRequest(ctx context.Context, in CreatePublicRequestInput) (*models.PublicRequest, error) {
	return s.CreateFromProfile(ctx, in)
}

// CreateFromProfile validates the organizer profile + services, enforces the
// pending cap, persists the request as pending/standard, and returns it.
func (s *PublicRequestService) CreateFromProfile(ctx context.Context, in CreatePublicRequestInput) (*models.PublicRequest, error) {
	user, err := s.userSlugLookup.GetByPublicSlug(ctx, in.OrganizerSlug)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrPublicProfileDisabled
		}
		return nil, fmt.Errorf("resolve organizer slug: %w", err)
	}

	profile, err := s.profileRepo.GetByUserID(ctx, user.ID)
	if err != nil {
		if errors.Is(err, repository.ErrPublicProfileNotFound) {
			return nil, ErrPublicProfileDisabled
		}
		return nil, fmt.Errorf("lookup public profile: %w", err)
	}
	if !profile.IsEnabled {
		return nil, ErrPublicProfileDisabled
	}

	// Profile CTA: email is primary required field (visitor status page).
	if trimSpace(in.ContactEmail) == "" {
		return nil, fmt.Errorf("%w: contact_email is required", ErrValidation)
	}

	catalog, err := s.resolveCatalog(ctx, user.ID, CatalogEntryPublicProfile, true)
	if err != nil {
		return nil, err
	}
	snapshot, err := BuildServicesSnapshotFromCatalog(catalog, selectionsFromInput(in))
	if err != nil {
		return nil, err
	}

	var packageQuote *models.PackageQuoteSnapshot
	if in.PackageID != nil && s.profileRepo != nil {
		pkgSnap, svcSnap, err := s.buildPackageQuoteSnapshot(ctx, user.ID, *in.PackageID, in.GuestCount, in.Currency)
		if err != nil {
			return nil, err
		}
		packageQuote = pkgSnap
		// Prefer package line items as the services snapshot for convert-to-event.
		if len(svcSnap) > 0 {
			snapshot = svcSnap
		}
	}

	if err := s.enforcePendingCap(ctx, user.ID); err != nil {
		return nil, err
	}

	currency := in.Currency
	if currency == "" {
		currency = "MXN"
	}
	req := &models.PublicRequest{
		OrganizerUserID: user.ID,
		ContactEmail:    in.ContactEmail,
		ContactName:     in.ContactName,
		ContactPhone:    in.ContactPhone,
		EventType:       in.EventType,
		EventDate:       in.EventDate,
		Location:        in.Location,
		City:            in.City,
		GuestCount:      in.GuestCount,
		Budget:          in.Budget,
		Currency:        currency,
		Services:        snapshot,
		Message:         in.Message,
		PackageQuote:    packageQuote,
		Status:          models.RequestStatusPending,
		Source:          models.RequestSourcePublicProfile,
		SubmitMode:      models.SubmitModeStandard,
	}
	if err := s.requestRepo.Create(ctx, req); err != nil {
		return nil, fmt.Errorf("create public request: %w", err)
	}

	s.notifyAsync(user.ID, req)
	return req, nil
}

// buildPackageQuoteSnapshot loads the package with live catalog prices and freezes a quote.
func (s *PublicRequestService) buildPackageQuoteSnapshot(
	ctx context.Context,
	organizerUserID, packageID uuid.UUID,
	guestCount *int,
	currency string,
) (*models.PackageQuoteSnapshot, []models.PublicRequestServiceSnapshot, error) {
	pkgs, err := s.profileRepo.ListPackagesByUserID(ctx, organizerUserID)
	if err != nil {
		return nil, nil, fmt.Errorf("list packages for quote: %w", err)
	}
	var pkg *models.OrganizerPublicPackage
	for i := range pkgs {
		if pkgs[i].ID == packageID {
			pkg = &pkgs[i]
			break
		}
	}
	if pkg == nil {
		return nil, nil, fmt.Errorf("%w: package not found", ErrValidation)
	}
	if len(pkg.Items) == 0 {
		return nil, nil, fmt.Errorf("%w: package has no catalog items", ErrValidation)
	}
	guests := 1
	if guestCount != nil && *guestCount > 0 {
		guests = *guestCount
	}

	lines := make([]PackageQuoteLineInput, 0, len(pkg.Items))
	for _, it := range pkg.Items {
		price := 0.0
		if it.UnitPrice != nil {
			price = *it.UnitPrice
		}
		name := it.Name
		if name == "" {
			name = "Item"
		}
		lines = append(lines, PackageQuoteLineInput{
			ProductID:   it.ProductID.String(),
			Name:        name,
			UnitPrice:   price,
			PricingUnit: PricingUnit(it.PricingUnit),
		})
	}
	tiers := make([]PackageDiscountTierInput, 0, len(pkg.DiscountTiers))
	for _, t := range pkg.DiscountTiers {
		tiers = append(tiers, PackageDiscountTierInput{
			FromGuests:      t.FromGuests,
			DiscountPercent: t.DiscountPercent,
		})
	}

	quote, ok := CalculatePackageQuote(pkg.ID.String(), pkg.Title, currency, guests, pkg.MinGuests, lines, tiers)
	if !ok {
		return nil, nil, fmt.Errorf("%w: guest count below package minimum", ErrValidation)
	}

	snap := &models.PackageQuoteSnapshot{
		PackageID:         quote.PackageID,
		PackageTitle:      quote.PackageTitle,
		GuestCount:        quote.GuestCount,
		MinGuests:         quote.MinGuests,
		Subtotal:          quote.Subtotal,
		DiscountPercent:   quote.DiscountPercent,
		DiscountAmount:    quote.DiscountAmount,
		Total:             quote.Total,
		AppliedFromGuests: quote.AppliedFromGuests,
		Currency:          quote.Currency,
	}
	svcSnap := make([]models.PublicRequestServiceSnapshot, 0, len(quote.Lines))
	for _, ln := range quote.Lines {
		snap.Lines = append(snap.Lines, models.PackageQuoteSnapshotLine{
			ProductID:   ln.ProductID,
			Name:        ln.Name,
			UnitPrice:   ln.UnitPrice,
			PricingUnit: ln.PricingUnit,
			Quantity:    ln.Quantity,
			LineTotal:   ln.LineTotal,
		})
		pid, err := uuid.Parse(ln.ProductID)
		if err != nil {
			continue
		}
		price := ln.UnitPrice
		svcSnap = append(svcSnap, models.PublicRequestServiceSnapshot{
			ProductID: pid,
			Name:      ln.Name,
			Price:     &price,
			Qty:       ln.Quantity,
		})
	}
	return snap, svcSnap, nil
}

// CreateFromLink resolves a shared link token and creates a request applying
// the link's submit_mode (standard | auto_quote | auto_event).
func (s *PublicRequestService) CreateFromLink(ctx context.Context, token string, in CreatePublicRequestInput) (*models.PublicRequest, error) {
	if s.linkRepo == nil {
		return nil, fmt.Errorf("link repo not configured")
	}
	link, err := s.linkRepo.GetByToken(ctx, token)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrLinkNotFound
		}
		return nil, fmt.Errorf("get request link: %w", err)
	}
	if !IsRequestLinkUsable(link, time.Now().UTC()) {
		return nil, ErrLinkInvalid
	}

	// Contact rule: email or phone.
	if msg := ValidateContactRule(in.ContactEmail, in.ContactPhone); msg != "" {
		return nil, fmt.Errorf("%w: %s", ErrValidation, msg)
	}
	if link.SubmitMode == models.SubmitModeAutoEvent {
		if msg := ValidateAutoEventFields(in.ContactName, in.ContactPhone, in.EventDate, in.EventType, in.GuestCount); msg != "" {
			return nil, fmt.Errorf("%w: %s", ErrValidation, msg)
		}
	}

	// Catalog: if profile enabled → public items; else full active catalog.
	profileEnabled := false
	profile, err := s.profileRepo.GetByUserID(ctx, link.OrganizerUserID)
	if err == nil && profile != nil && profile.IsEnabled {
		profileEnabled = true
	} else if err != nil && !errors.Is(err, repository.ErrPublicProfileNotFound) && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("lookup public profile: %w", err)
	}

	catalog, err := s.resolveCatalog(ctx, link.OrganizerUserID, CatalogEntrySharedLink, profileEnabled)
	if err != nil {
		return nil, err
	}
	snapshot, err := BuildServicesSnapshotFromCatalog(catalog, selectionsFromInput(in))
	if err != nil {
		return nil, err
	}

	if err := s.enforcePendingCap(ctx, link.OrganizerUserID); err != nil {
		return nil, err
	}

	currency := in.Currency
	if currency == "" {
		currency = "MXN"
	}
	linkID := link.ID
	req := &models.PublicRequest{
		OrganizerUserID: link.OrganizerUserID,
		ContactEmail:    in.ContactEmail,
		ContactName:     in.ContactName,
		ContactPhone:    in.ContactPhone,
		EventType:       in.EventType,
		EventDate:       in.EventDate,
		Location:        in.Location,
		City:            in.City,
		GuestCount:      in.GuestCount,
		Budget:          in.Budget,
		Currency:        currency,
		Services:        snapshot,
		Message:         in.Message,
		Status:          models.RequestStatusPending,
		Source:          models.RequestSourceSharedLink,
		LinkID:          &linkID,
		SubmitMode:      link.SubmitMode,
	}

	if s.pool == nil {
		// Unit-test path without DB: create only (no auto modes / use increment).
		if err := s.requestRepo.Create(ctx, req); err != nil {
			return nil, fmt.Errorf("create public request: %w", err)
		}
		s.notifyAsync(link.OrganizerUserID, req)
		return req, nil
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	if err := s.requestRepo.CreateTx(ctx, tx, req); err != nil {
		return nil, fmt.Errorf("create public request: %w", err)
	}

	switch link.SubmitMode {
	case models.SubmitModeStandard:
		// pending already set
	case models.SubmitModeAutoQuote:
		if err := s.applyAutoQuoteTx(ctx, tx, req); err != nil {
			return nil, err
		}
	case models.SubmitModeAutoEvent:
		// Plan-gated: falls back to a pending request when the organizer is
		// at their basic-plan limits, so the visitor submission never fails.
		if _, err := s.autoEventConvertTx(ctx, tx, req); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("%w: unknown submit_mode %q", ErrValidation, link.SubmitMode)
	}

	if err := s.linkRepo.IncrementUseTx(ctx, tx, link.ID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrLinkInvalid
		}
		return nil, fmt.Errorf("increment link use: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit create-from-link: %w", err)
	}

	s.notifyAsync(link.OrganizerUserID, req)
	return req, nil
}

func (s *PublicRequestService) applyAutoQuoteTx(ctx context.Context, tx pgx.Tx, req *models.PublicRequest) error {
	amount := SumSnapshotQuote(req.Services)
	resp := &models.PublicResponse{
		RequestID:       req.ID,
		OrganizerUserID: req.OrganizerUserID,
		QuoteAmount:     amount,
		Currency:        req.Currency,
		Inclusions:      SnapshotInclusionNames(req.Services),
	}
	if err := s.requestRepo.CreateResponseTx(ctx, tx, resp); err != nil {
		return fmt.Errorf("auto_quote create response: %w", err)
	}
	if err := s.requestRepo.UpdateStatusTx(ctx, tx, req.ID, req.OrganizerUserID, models.RequestStatusResponded, nil); err != nil {
		return fmt.Errorf("auto_quote update status: %w", err)
	}
	req.Status = models.RequestStatusResponded
	return nil
}

// resolveCatalog implements design D4.
func (s *PublicRequestService) resolveCatalog(ctx context.Context, organizerUserID uuid.UUID, entry CatalogEntry, profileEnabled bool) ([]models.Product, error) {
	switch entry {
	case CatalogEntryPublicProfile:
		// Caller already required profile enabled.
		products, err := s.productRepo.ListPublicProfileServices(ctx, organizerUserID)
		if err != nil {
			return nil, fmt.Errorf("list public services: %w", err)
		}
		return products, nil
	case CatalogEntrySharedLink:
		if profileEnabled {
			products, err := s.productRepo.ListPublicProfileServices(ctx, organizerUserID)
			if err != nil {
				return nil, fmt.Errorf("list public services: %w", err)
			}
			return products, nil
		}
		products, err := s.productRepo.ListActiveForPublicProfileSettings(ctx, organizerUserID)
		if err != nil {
			return nil, fmt.Errorf("list active products: %w", err)
		}
		return products, nil
	default:
		return nil, fmt.Errorf("unknown catalog entry: %s", entry)
	}
}

func (s *PublicRequestService) enforcePendingCap(ctx context.Context, organizerUserID uuid.UUID) error {
	pending, err := s.requestRepo.CountPendingByOrganizer(ctx, organizerUserID)
	if err != nil {
		return fmt.Errorf("count pending requests: %w", err)
	}
	if pending >= s.pendingCap {
		return ErrPendingCapExceeded
	}
	return nil
}

func (s *PublicRequestService) notifyAsync(organizerID uuid.UUID, req *models.PublicRequest) {
	if s.notifier == nil {
		return
	}
	created := *req
	go func() {
		nctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := s.notifier.SendPublicRequestCreated(nctx, organizerID, &created); err != nil {
			slog.WarnContext(nctx, "public_request: push notify failed",
				"error", err,
				"request_id", created.ID,
				"organizer_user_id", organizerID,
			)
		}
	}()
}

// buildServicesSnapshot is kept for older call sites / tests; uses public catalog only.
func (s *PublicRequestService) buildServicesSnapshot(ctx context.Context, organizerUserID uuid.UUID, serviceIDs []uuid.UUID) ([]models.PublicRequestServiceSnapshot, error) {
	sels := make([]ServiceSelection, 0, len(serviceIDs))
	for _, id := range serviceIDs {
		sels = append(sels, ServiceSelection{ProductID: id, Qty: 1})
	}
	catalog, err := s.productRepo.ListPublicProfileServices(ctx, organizerUserID)
	if err != nil {
		return nil, fmt.Errorf("list public services: %w", err)
	}
	return BuildServicesSnapshotFromCatalog(catalog, sels)
}

// validTransitions defines the state machine. Each current status maps to the
// set of statuses it may move to. Enforced by the service (the DB CHECK only
// validates the value, not the transition).
var validTransitions = map[models.RequestStatus]map[models.RequestStatus]bool{
	models.RequestStatusPending: {
		models.RequestStatusInfoRequested:    true,
		models.RequestStatusResponded:        true,
		models.RequestStatusDeclinedProvider: true,
	},
	models.RequestStatusInfoRequested: {
		models.RequestStatusPending: true,
	},
	models.RequestStatusResponded: {
		models.RequestStatusAcceptedByClient: true,
		models.RequestStatusDeclinedClient:   true,
		models.RequestStatusBooked:           true,
	},
	models.RequestStatusAcceptedByClient: {
		models.RequestStatusBooked: true,
	},
}

// canTransition reports whether from→to is a service-allowed transition.
// The expiration job (ExpireStale) bypasses this (terminal-bound from any state).
func canTransition(from, to models.RequestStatus) bool {
	allowed, ok := validTransitions[from]
	if !ok {
		return false
	}
	return allowed[to]
}

// Respond records the organizer's quote and transitions the request to "responded".
func (s *PublicRequestService) Respond(ctx context.Context, requestID, organizerUserID uuid.UUID, resp *models.PublicResponse) error {
	req, err := s.requestRepo.GetByID(ctx, requestID, organizerUserID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrRequestNotFound
		}
		return err
	}
	if !canTransition(req.Status, models.RequestStatusResponded) {
		return ErrInvalidTransition
	}
	resp.RequestID = req.ID
	resp.OrganizerUserID = organizerUserID
	if err := s.requestRepo.CreateResponse(ctx, resp); err != nil {
		return fmt.Errorf("create response: %w", err)
	}
	return s.requestRepo.UpdateStatus(ctx, requestID, organizerUserID, models.RequestStatusResponded, nil)
}

// RequestInfo transitions pending → info_requested (organizer asks for clarification).
func (s *PublicRequestService) RequestInfo(ctx context.Context, requestID, organizerUserID uuid.UUID) error {
	req, err := s.requestRepo.GetByID(ctx, requestID, organizerUserID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrRequestNotFound
		}
		return err
	}
	if !canTransition(req.Status, models.RequestStatusInfoRequested) {
		return ErrInvalidTransition
	}
	return s.requestRepo.UpdateStatus(ctx, requestID, organizerUserID, models.RequestStatusInfoRequested, nil)
}

// Decline transitions pending → declined_provider with an optional reason.
func (s *PublicRequestService) Decline(ctx context.Context, requestID, organizerUserID uuid.UUID, reason *string) error {
	req, err := s.requestRepo.GetByID(ctx, requestID, organizerUserID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrRequestNotFound
		}
		return err
	}
	if !canTransition(req.Status, models.RequestStatusDeclinedProvider) {
		return ErrInvalidTransition
	}
	return s.requestRepo.UpdateStatus(ctx, requestID, organizerUserID, models.RequestStatusDeclinedProvider, reason)
}

// MarkRead flags the request as read (no state-machine constraint).
func (s *PublicRequestService) MarkRead(ctx context.Context, requestID, organizerUserID uuid.UUID) error {
	if err := s.requestRepo.MarkRead(ctx, requestID, organizerUserID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrRequestNotFound
		}
		return err
	}
	return nil
}

// ClientAction lets the visitor (identified by client_token) accept or decline
// a request that the organizer has responded to. action is "accept" | "decline".
func (s *PublicRequestService) ClientAction(ctx context.Context, requestID uuid.UUID, clientToken uuid.UUID, action string) error {
	req, err := s.requestRepo.GetByIDAndToken(ctx, requestID, clientToken)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrRequestNotFound
		}
		return err
	}
	var target models.RequestStatus
	switch action {
	case "accept":
		target = models.RequestStatusAcceptedByClient
	case "decline":
		target = models.RequestStatusDeclinedClient
	default:
		return fmt.Errorf("invalid client action: %q", action)
	}
	if !canTransition(req.Status, target) {
		return ErrInvalidTransition
	}
	return s.requestRepo.UpdateStatus(ctx, requestID, req.OrganizerUserID, target, nil)
}

// ConvertDetails holds the optional event data an organizer supplies when
// converting a request that arrived without it.
type ConvertDetails struct {
	EventDate  *string
	GuestCount *int
}

func (d ConvertDetails) validate() error {
	if d.EventDate != nil {
		if _, err := time.Parse("2006-01-02", *d.EventDate); err != nil {
			return fmt.Errorf("%w: event_date must be YYYY-MM-DD", ErrValidation)
		}
	}
	if d.GuestCount != nil && *d.GuestCount < 1 {
		return fmt.Errorf("%w: guest_count must be at least 1", ErrValidation)
	}
	return nil
}

func (d ConvertDetails) applyTo(req *models.PublicRequest) {
	if d.EventDate != nil {
		req.EventDate = d.EventDate
	}
	if d.GuestCount != nil {
		req.GuestCount = d.GuestCount
	}
}

// ConvertToEvent creates a Client + Event(status=quoted) from the request,
// reusing the convert transactional helpers. Idempotent: if the request
// already has an event_id, returns ErrAlreadyConverted.
//
// Field mapping (design D8): phone, guest_count→num_people, city, snapshot qty,
// notes include source.
//
// details carries what the organizer filled in when the visitor left the date
// or the guest count empty; it wins over the request's own values.
func (s *PublicRequestService) ConvertToEvent(ctx context.Context, requestID, organizerUserID uuid.UUID, details ConvertDetails) (*uuid.UUID, error) {
	if err := details.validate(); err != nil {
		return nil, err
	}
	req, err := s.requestRepo.GetByID(ctx, requestID, organizerUserID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrRequestNotFound
		}
		return nil, err
	}
	if req.EventID != nil {
		return req.EventID, ErrAlreadyConverted
	}

	// Allow 1-click conversion from any active pre-booked status.
	// Terminal states (booked, declined_*, expired) are rejected.
	if req.Status != models.RequestStatusPending &&
		req.Status != models.RequestStatusInfoRequested &&
		req.Status != models.RequestStatusResponded &&
		req.Status != models.RequestStatusAcceptedByClient {
		return nil, ErrInvalidTransition
	}

	details.applyTo(req)

	if s.pool == nil {
		return nil, fmt.Errorf("pool required for convert")
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	eventID, err := s.convertToEventInTx(ctx, tx, req)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit convert tx: %w", err)
	}
	return eventID, nil
}

// enforceConvertPlanLimits blocks basic-plan organizers from converting when
// they already sit at the events-per-month or client scale limits, under the
// same advisory locks the CRUD handlers use. Paid plans and a nil lookup
// (unit tests that never convert for real) pass through. Infrastructure
// failures are wrapped with errConvertGateFailed so callers can tell "gate
// could not verify" apart from real conversion failures.
// Returns the organizer it loaded (nil without a lookup) so the conversion can
// reuse it instead of querying again.
func (s *PublicRequestService) enforceConvertPlanLimits(ctx context.Context, tx pgx.Tx, userID uuid.UUID) (*models.User, error) {
	if s.userLookup == nil {
		return nil, nil
	}
	user, err := s.userLookup.GetByID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("%w: fetch user: %w", errConvertGateFailed, err)
	}
	if models.NormalizePlan(user.Plan) != "basic" {
		return user, nil
	}
	if count, err := planlimit.CheckTx(ctx, tx, userID, planlimit.ResourceEvents, planlimit.BasicEventLimit, planlimit.EventCountSQL); err != nil {
		if errors.Is(err, planlimit.ErrLimitReached) {
			return nil, &PlanLimitError{Resource: planlimit.ResourceEvents, Current: count, Limit: planlimit.BasicEventLimit}
		}
		return nil, fmt.Errorf("%w: count events: %w", errConvertGateFailed, err)
	}
	if count, err := planlimit.CheckTx(ctx, tx, userID, planlimit.ResourceClients, planlimit.BasicClientLimit, planlimit.ClientCountSQL); err != nil {
		if errors.Is(err, planlimit.ErrLimitReached) {
			return nil, &PlanLimitError{Resource: planlimit.ResourceClients, Current: count, Limit: planlimit.BasicClientLimit}
		}
		return nil, fmt.Errorf("%w: count clients: %w", errConvertGateFailed, err)
	}
	return user, nil
}

// autoEventConvertTx converts for auto_event links. When the organizer hits
// a basic-plan limit (or the gate cannot verify it), it falls back to the
// pending request instead of failing the visitor's submission: the lead
// stays in the organizer's inbox for manual conversion after upgrading.
// Returns fellBack=true when no event was created.
func (s *PublicRequestService) autoEventConvertTx(ctx context.Context, tx pgx.Tx, req *models.PublicRequest) (bool, error) {
	_, err := s.convertToEventInTx(ctx, tx, req)
	if err == nil {
		return false, nil
	}
	var ple *PlanLimitError
	if errors.As(err, &ple) || errors.Is(err, errConvertGateFailed) {
		slog.WarnContext(ctx, "public_request: auto_event fell back to pending (organizer at plan limit)",
			"organizer_user_id", req.OrganizerUserID, "request_id", req.ID, "error", err)
		return true, nil
	}
	return false, err
}

// convertToEventInTx creates Client + Event + products and marks request booked.
// Used by manual ConvertToEvent and auto_event submit_mode.
func (s *PublicRequestService) convertToEventInTx(ctx context.Context, tx pgx.Tx, req *models.PublicRequest) (*uuid.UUID, error) {
	organizer, err := s.enforceConvertPlanLimits(ctx, tx, req.OrganizerUserID)
	if err != nil {
		return nil, err
	}
	locale := i18n.DefaultLocale
	if organizer != nil {
		locale = organizer.PreferredLanguage
	}
	clientEmail := req.ContactEmail
	var emailPtr *string
	if trimSpace(clientEmail) != "" {
		emailPtr = &clientEmail
	}
	phone := ""
	if req.ContactPhone != nil {
		phone = *req.ContactPhone
	}
	client := &models.Client{
		UserID: req.OrganizerUserID,
		Name:   clientNameFromRequest(req),
		Phone:  phone,
		Email:  emailPtr,
		City:   req.City,
	}
	if err := repository.CreateClientTx(ctx, tx, client); err != nil {
		return nil, fmt.Errorf("create client: %w", err)
	}

	notes := ConvertNotes(req.Source, req.Message)
	numPeople := 0
	if req.GuestCount != nil {
		numPeople = *req.GuestCount
	}
	eventDate := strings.TrimSpace(derefString(req.EventDate))
	if eventDate == "" {
		eventDate = bizday.Today()
	}
	event := &models.Event{
		UserID:      req.OrganizerUserID,
		ClientID:    client.ID,
		EventDate:   eventDate,
		ServiceType: eventTypeLabel(locale, derefString(req.EventType)),
		NumPeople:   numPeople,
		Status:      "quoted",
		TotalAmount: 0,
		Location:    req.Location,
		City:        req.City,
		Notes:       &notes,
	}
	if err := repository.CreateEventTx(ctx, tx, event); err != nil {
		return nil, fmt.Errorf("create event: %w", err)
	}

	if len(req.Services) > 0 {
		products := make([]models.EventProduct, 0, len(req.Services))
		for _, svc := range req.Services {
			price := 0.0
			if svc.Price != nil {
				price = *svc.Price
			}
			products = append(products, models.EventProduct{
				EventID:   event.ID,
				ProductID: svc.ProductID,
				Quantity:  float64(svc.SnapshotQty()),
				UnitPrice: price,
				Discount:  0,
			})
		}
		if err := repository.CreateEventProductsTx(ctx, tx, event.ID, products); err != nil {
			return nil, fmt.Errorf("create event products: %w", err)
		}
	}

	if err := repository.UpdateClientStatsTx(ctx, tx, client.ID); err != nil {
		slog.WarnContext(ctx, "public_request: update client stats failed", "error", err)
	}

	if err := s.requestRepo.SetEventIDTx(ctx, tx, req.ID, req.OrganizerUserID, event.ID); err != nil {
		return nil, fmt.Errorf("link event to request: %w", err)
	}
	req.EventID = &event.ID
	req.Status = models.RequestStatusBooked
	return &event.ID, nil
}

// ExpireStale is invoked by the daily job to mark requests past the inactivity
// threshold as expired. Bypasses the state machine (terminal target).
func (s *PublicRequestService) ExpireStale(ctx context.Context) (int, error) {
	n, err := s.requestRepo.ExpireStale(ctx, DefaultExpiryDays)
	if err != nil {
		return 0, fmt.Errorf("expire stale requests: %w", err)
	}
	return n, nil
}

// ExpireStaleLinks marks active links past expires_at as expired (hourly job).
func (s *PublicRequestService) ExpireStaleLinks(ctx context.Context) (int, error) {
	if s.linkRepo == nil {
		return 0, nil
	}
	n, err := s.linkRepo.ExpireStale(ctx)
	if err != nil {
		return 0, fmt.Errorf("expire stale request links: %w", err)
	}
	return n, nil
}

// DefaultExpiryDays is the inactivity window after which a request is expired.
const DefaultExpiryDays = 14

// --- helpers ---

func derefString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// eventTypeLabel turns an event type key sent by the public request form into
// the text shown as the event's title, quote and contract. Anything that is not
// a known key is free text and is returned unchanged.
func eventTypeLabel(locale, eventType string) string {
	switch eventType {
	case "wedding", "birthday", "xv_years", "corporate", "graduation", "other":
		return i18n.T(locale, "event_type."+eventType)
	default:
		return eventType
	}
}

func clientNameFromRequest(req *models.PublicRequest) string {
	if req.ContactName != nil && *req.ContactName != "" {
		return *req.ContactName
	}
	// Fall back to the local part of the contact email.
	email := req.ContactEmail
	for i := 0; i < len(email); i++ {
		if email[i] == '@' {
			return email[:i]
		}
	}
	if email != "" {
		return email
	}
	if req.ContactPhone != nil && *req.ContactPhone != "" {
		return *req.ContactPhone
	}
	return "Cliente"
}

// Compile-time guard: ensure *repository.PublicRequestRepo satisfies the store
// interface. Catches signature drift at build time.
var _ PublicRequestStore = (*repository.PublicRequestRepo)(nil)
var _ PublicRequestLinkStore = (*repository.PublicRequestLinkRepo)(nil)

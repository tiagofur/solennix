package handlers

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"github.com/tiagofur/solennix-backend/internal/i18n"
	"github.com/tiagofur/solennix-backend/internal/middleware"
	"github.com/tiagofur/solennix-backend/internal/models"
	"github.com/tiagofur/solennix-backend/internal/repository"
	"github.com/tiagofur/solennix-backend/internal/services"
)

// StarterCatalogApplier persists a starter catalog. Implemented by
// repository.OnboardingRepo.
type StarterCatalogApplier interface {
	ApplyStarterCatalog(ctx context.Context, userID uuid.UUID, vertical string, products []models.Product) ([]models.Product, error)
}

// onboardingUserFetcher loads the organizer (currency, language, role).
type onboardingUserFetcher interface {
	GetByID(ctx context.Context, id uuid.UUID) (*models.User, error)
}

// OnboardingHandler serves the starter-catalog onboarding step: pick a
// business vertical and load a small, editable example catalog.
type OnboardingHandler struct {
	applier StarterCatalogApplier
	users   onboardingUserFetcher
}

func NewOnboardingHandler(applier StarterCatalogApplier, users onboardingUserFetcher) *OnboardingHandler {
	return &OnboardingHandler{applier: applier, users: users}
}

func onboardingLocale(r *http.Request, user *models.User) string {
	if locale := i18n.LocaleFromContext(r.Context()); locale != "" {
		return locale
	}
	if user != nil && user.PreferredLanguage != "" {
		return i18n.NormalizeLocale(user.PreferredLanguage)
	}
	return i18n.NormalizeLocale(i18n.LocaleFromRequest(r))
}

// organizerOnly rejects team-member / assistant accounts: they work on the
// organizer's catalog and must not seed their own.
func organizerOnly(user *models.User) bool {
	return user.Role == "" || user.Role == "user" || user.Role == "admin"
}

// ListStarterCatalogs handles GET /api/onboarding/starter-catalogs.
func (h *OnboardingHandler) ListStarterCatalogs(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	user, err := h.users.GetByID(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load user")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"currency":        user.DefaultCurrency,
		"prices_included": services.StarterPricesApply(user.DefaultCurrency),
		"catalogs":        services.StarterCatalogs(onboardingLocale(r, user), user.DefaultCurrency),
	})
}

type applyStarterCatalogRequest struct {
	Vertical string `json:"vertical"`
}

// ApplyStarterCatalog handles POST /api/onboarding/starter-catalog.
// Body: {"vertical": "catering" | "decoration" | "kids_party" | "wedding_planner" | "general"}.
// 201 with the created products; 409 when the catalog already has items.
func (h *OnboardingHandler) ApplyStarterCatalog(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r.Context())
	var req applyStarterCatalogRequest
	if err := decodeJSON(w, r, &req); err != nil {
		if !isRequestBodyTooLarge(err) {
			writeError(w, http.StatusBadRequest, "Invalid request body")
		}
		return
	}

	user, err := h.users.GetByID(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load user")
		return
	}
	if !organizerOnly(user) {
		writeError(w, http.StatusForbidden, "Only the organizer account can load a starter catalog")
		return
	}

	catalog, ok := services.StarterCatalogFor(services.StarterVertical(req.Vertical), onboardingLocale(r, user), user.DefaultCurrency)
	if !ok {
		writeError(w, http.StatusBadRequest, "Unknown vertical")
		return
	}

	products := make([]models.Product, 0, len(catalog.Products))
	for _, p := range catalog.Products {
		products = append(products, models.Product{Name: p.Name, Category: p.Category, BasePrice: p.BasePrice, IsActive: true})
	}

	created, err := h.applier.ApplyStarterCatalog(r.Context(), userID, req.Vertical, products)
	if err != nil {
		if errors.Is(err, repository.ErrCatalogNotEmpty) {
			writeError(w, http.StatusConflict, "Your catalog already has items")
			return
		}
		slog.Error("Failed to apply starter catalog", "user_id", userID, "vertical", req.Vertical, "error", err)
		writeError(w, http.StatusInternalServerError, "Failed to load starter catalog")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"vertical": req.Vertical,
		"products": created,
	})
}

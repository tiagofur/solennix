package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tiagofur/solennix-backend/internal/i18n"
	"github.com/tiagofur/solennix-backend/internal/middleware"
	"github.com/tiagofur/solennix-backend/internal/models"
	"github.com/tiagofur/solennix-backend/internal/repository"
)

type fakeStarterApplier struct {
	err      error
	vertical string
	products []models.Product
}

func (f *fakeStarterApplier) ApplyStarterCatalog(_ context.Context, _ uuid.UUID, vertical string, products []models.Product) ([]models.Product, error) {
	f.vertical, f.products = vertical, products
	if f.err != nil {
		return nil, f.err
	}
	return products, nil
}

type fakeOnboardingUsers struct{ user *models.User }

func (f *fakeOnboardingUsers) GetByID(context.Context, uuid.UUID) (*models.User, error) {
	return f.user, nil
}

func onboardingRequest(method, path, body, locale string, userID uuid.UUID) *http.Request {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	ctx := context.WithValue(req.Context(), middleware.UserIDKey, userID)
	if locale != "" {
		ctx = i18n.WithLocale(ctx, locale)
	}
	return req.WithContext(ctx)
}

func TestListStarterCatalogs_LocalizedWithCurrencyRules(t *testing.T) {
	user := &models.User{ID: uuid.New(), Role: "user", DefaultCurrency: "COP"}
	h := NewOnboardingHandler(&fakeStarterApplier{}, &fakeOnboardingUsers{user: user})

	rr := httptest.NewRecorder()
	h.ListStarterCatalogs(rr, onboardingRequest(http.MethodGet, "/api/v1/onboarding/starter-catalogs", "", "en", user.ID))
	require.Equal(t, http.StatusOK, rr.Code)

	var resp struct {
		Currency       string `json:"currency"`
		PricesIncluded bool   `json:"prices_included"`
		Catalogs       []struct {
			Vertical string `json:"vertical"`
			Label    string `json:"label"`
			Products []struct {
				Name      string  `json:"name"`
				BasePrice float64 `json:"base_price"`
			} `json:"products"`
		} `json:"catalogs"`
	}
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "COP", resp.Currency)
	assert.False(t, resp.PricesIncluded)
	require.Len(t, resp.Catalogs, 5)
	assert.Equal(t, "Catering", resp.Catalogs[0].Label)
	for _, c := range resp.Catalogs {
		for _, p := range c.Products {
			assert.Zero(t, p.BasePrice, "non-MXN currencies get no invented prices")
		}
	}
}

func TestApplyStarterCatalog(t *testing.T) {
	tests := []struct {
		name       string
		role       string
		body       string
		applierErr error
		wantStatus int
		wantCalled bool
	}{
		{"applies known vertical", "user", `{"vertical":"catering"}`, nil, http.StatusCreated, true},
		{"unknown vertical", "user", `{"vertical":"nope"}`, nil, http.StatusBadRequest, false},
		{"bad json", "user", `{`, nil, http.StatusBadRequest, false},
		{"team member cannot seed", "team_member", `{"vertical":"catering"}`, nil, http.StatusForbidden, false},
		{"catalog not empty", "user", `{"vertical":"general"}`, repository.ErrCatalogNotEmpty, http.StatusConflict, true},
		{"store failure", "user", `{"vertical":"general"}`, errors.New("boom"), http.StatusInternalServerError, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			user := &models.User{ID: uuid.New(), Role: tc.role, DefaultCurrency: "MXN"}
			applier := &fakeStarterApplier{err: tc.applierErr}
			h := NewOnboardingHandler(applier, &fakeOnboardingUsers{user: user})

			rr := httptest.NewRecorder()
			h.ApplyStarterCatalog(rr, onboardingRequest(http.MethodPost, "/api/v1/onboarding/starter-catalog", tc.body, "es", user.ID))

			assert.Equal(t, tc.wantStatus, rr.Code)
			if tc.wantCalled {
				assert.NotEmpty(t, applier.products)
			} else {
				assert.Empty(t, applier.products)
			}
			if tc.wantStatus == http.StatusCreated {
				assert.Equal(t, "catering", applier.vertical)
				assert.Equal(t, "Taquiza (por persona)", applier.products[1].Name)
				assert.Equal(t, float64(220), applier.products[1].BasePrice)
			}
		})
	}
}

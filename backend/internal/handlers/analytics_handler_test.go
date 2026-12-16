package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tiagofur/solennix-backend/internal/middleware"
	"github.com/tiagofur/solennix-backend/internal/repository"
)

type productEventCall struct {
	userID   uuid.UUID
	name     string
	platform string
}

type fakeAnalyticsStore struct {
	calls     []productEventCall
	recordErr error
	report    *repository.ActivationReport
	reportErr error
	weeks     int
}

func (f *fakeAnalyticsStore) RecordProductEvent(_ context.Context, userID uuid.UUID, name, platform string) error {
	f.calls = append(f.calls, productEventCall{userID, name, platform})
	return f.recordErr
}

func (f *fakeAnalyticsStore) GetActivationReport(_ context.Context, weeks int, _ time.Time) (*repository.ActivationReport, error) {
	f.weeks = weeks
	return f.report, f.reportErr
}

func analyticsEventRequest(body string, userID uuid.UUID) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/api/analytics/events", strings.NewReader(body))
	req.Header.Set("X-Client-Platform", "ios")
	return req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, userID))
}

func TestRecordProductEvent_StoresAllowlistedName(t *testing.T) {
	store := &fakeAnalyticsStore{}
	h := NewAnalyticsHandler(store)
	userID := uuid.New()

	rec := httptest.NewRecorder()
	h.RecordEvent(rec, analyticsEventRequest(`{"name":"quote_shared"}`, userID))

	assert.Equal(t, http.StatusNoContent, rec.Code)
	require.Len(t, store.calls, 1)
	assert.Equal(t, productEventCall{userID, "quote_shared", "ios"}, store.calls[0])
}

func TestRecordProductEvent_IgnoresUnknownOrMalformed(t *testing.T) {
	for _, body := range []string{`{"name":"page_view"}`, `{"name":""}`, `not json`, ``} {
		store := &fakeAnalyticsStore{}
		rec := httptest.NewRecorder()
		NewAnalyticsHandler(store).RecordEvent(rec, analyticsEventRequest(body, uuid.New()))
		assert.Equal(t, http.StatusNoContent, rec.Code, body)
		assert.Empty(t, store.calls, body)
	}
}

func TestRecordProductEvent_StoreErrorStillNoContent(t *testing.T) {
	store := &fakeAnalyticsStore{recordErr: errors.New("db down")}
	rec := httptest.NewRecorder()
	NewAnalyticsHandler(store).RecordEvent(rec, analyticsEventRequest(`{"name":"quick_quote_exported"}`, uuid.New()))
	assert.Equal(t, http.StatusNoContent, rec.Code)
}

func TestGetActivation_DefaultsAndValidatesWeeks(t *testing.T) {
	one := 1
	store := &fakeAnalyticsStore{report: &repository.ActivationReport{
		Funnel:     repository.ActivationFunnel{WindowDays: 30, Registered: 4, SharedWithin7d: 1},
		ByVertical: []repository.ActivationByVertical{{Vertical: "catering", Registered: 2}},
		Cohorts:    []repository.ActivationCohort{{WeekStart: "2026-12-07", Size: 3, Active: []*int{&one, nil}}},
	}}
	h := NewAnalyticsHandler(store)

	rec := httptest.NewRecorder()
	h.GetActivation(rec, httptest.NewRequest(http.MethodGet, "/api/admin/analytics/activation", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, 8, store.weeks)

	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	funnel := body["funnel"].(map[string]any)
	assert.EqualValues(t, 4, funnel["registered"])
	assert.EqualValues(t, 1, funnel["shared_within_7d"])
	cohort := body["cohorts"].([]any)[0].(map[string]any)
	assert.Equal(t, []any{float64(1), nil}, cohort["active"])

	rec = httptest.NewRecorder()
	h.GetActivation(rec, httptest.NewRequest(http.MethodGet, "/api/admin/analytics/activation?weeks=4", nil))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, 4, store.weeks)

	for _, q := range []string{"0", "13", "abc"} {
		rec = httptest.NewRecorder()
		h.GetActivation(rec, httptest.NewRequest(http.MethodGet, "/api/admin/analytics/activation?weeks="+q, nil))
		assert.Equal(t, http.StatusBadRequest, rec.Code, q)
	}
}

func TestGetActivation_StoreError(t *testing.T) {
	store := &fakeAnalyticsStore{reportErr: errors.New("boom")}
	rec := httptest.NewRecorder()
	NewAnalyticsHandler(store).GetActivation(rec, httptest.NewRequest(http.MethodGet, "/api/admin/analytics/activation", nil))
	assert.Equal(t, http.StatusInternalServerError, rec.Code)
}

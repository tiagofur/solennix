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

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tiagofur/solennix-backend/internal/middleware"
	"github.com/tiagofur/solennix-backend/internal/models"
	"github.com/tiagofur/solennix-backend/internal/repository"
	"github.com/tiagofur/solennix-backend/internal/services"
)

type fakeUnlockStore struct {
	count      int
	countSince time.Time
	createErr  error
	created    []string
	listStatus string
	reviewErr  error
	reviewed   *repository.AdminUnlockRequest
	reviewArgs struct {
		id, adminID uuid.UUID
		approve     bool
		notes       *string
	}
}

func (f *fakeUnlockStore) CountSince(_ context.Context, _ uuid.UUID, since time.Time) (int, error) {
	f.countSince = since
	return f.count, nil
}

func (f *fakeUnlockStore) CreatePending(_ context.Context, userID uuid.UUID, reason string) (*repository.UnlockRequest, error) {
	if f.createErr != nil {
		return nil, f.createErr
	}
	f.created = append(f.created, reason)
	return &repository.UnlockRequest{ID: uuid.New(), UserID: userID, Reason: reason, Status: repository.UnlockRequestStatusPendingReview, CreatedAt: time.Now()}, nil
}

func (f *fakeUnlockStore) List(_ context.Context, status string, _, _ int) ([]repository.AdminUnlockRequest, error) {
	f.listStatus = status
	return []repository.AdminUnlockRequest{}, nil
}

func (f *fakeUnlockStore) Review(_ context.Context, id, adminID uuid.UUID, approve bool, notes *string) (*repository.AdminUnlockRequest, error) {
	f.reviewArgs.id, f.reviewArgs.adminID, f.reviewArgs.approve, f.reviewArgs.notes = id, adminID, approve, notes
	return f.reviewed, f.reviewErr
}

type fakeUnlockUsers struct{ user *models.User }

func (f fakeUnlockUsers) GetByID(_ context.Context, _ uuid.UUID) (*models.User, error) {
	if f.user == nil {
		return nil, repository.ErrUserNotFound
	}
	return f.user, nil
}

type notifyCall struct {
	email, name, locale string
	approved            bool
}

type fakeUnlockNotifier struct{ calls []notifyCall }

func (f *fakeUnlockNotifier) SendUnlockRequestResultLocalized(email, userName string, approved bool, locale string) error {
	f.calls = append(f.calls, notifyCall{email, userName, locale, approved})
	return errors.New("resend down") // a failed email must not fail the review
}

const validReason = "Uso la cuenta para mi negocio de banquetes, no envie spam."

func newUnlockFixture(t *testing.T, user *models.User) (*UnlockRequestHandler, *fakeUnlockStore, *fakeUnlockNotifier, *services.AuthService) {
	t.Helper()
	auth := services.NewAuthService("test-secret-key-32bytes-minimum!!", 1)
	store := &fakeUnlockStore{}
	notifier := &fakeUnlockNotifier{}
	return NewUnlockRequestHandler(store, fakeUnlockUsers{user}, auth, notifier), store, notifier, auth
}

func postUnlock(h *UnlockRequestHandler, token, reason string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(map[string]string{"token": token, "reason": reason})
	rec := httptest.NewRecorder()
	h.Create(rec, httptest.NewRequest(http.MethodPost, "/api/auth/unlock-request", strings.NewReader(string(body))))
	return rec
}

func blockedUser() *models.User {
	return &models.User{ID: uuid.New(), Email: "b@test.dev", Name: "B", AccountStatus: repository.AccountStatusBlocked}
}

func errorCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var resp map[string]string
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	return resp["code"]
}

func TestUnlockRequestCreate_StoresPendingRequest(t *testing.T) {
	user := blockedUser()
	h, store, _, auth := newUnlockFixture(t, user)
	token, _ := auth.GenerateUnlockRequestToken(user.ID, user.Email)

	rec := postUnlock(h, token, "  "+validReason+"  ")

	assert.Equal(t, http.StatusCreated, rec.Code)
	assert.Equal(t, []string{validReason}, store.created, "reason is trimmed")
	assert.Contains(t, rec.Body.String(), `"status":"pending_review"`)
	assert.WithinDuration(t, time.Now().Add(-UnlockRequestWindow), store.countSince, time.Minute)
}

func TestUnlockRequestCreate_Rejections(t *testing.T) {
	cases := []struct {
		name     string
		user     *models.User
		token    func(auth *services.AuthService, u *models.User) string
		reason   string
		setup    func(s *fakeUnlockStore)
		wantCode int
		wantErr  string
	}{
		{
			name: "access token is not accepted",
			user: blockedUser(),
			token: func(a *services.AuthService, u *models.User) string {
				p, _ := a.GenerateTokenPair(u.ID, u.Email)
				return p.AccessToken
			},
			reason: validReason, wantCode: http.StatusUnauthorized, wantErr: "invalid_token",
		},
		{
			name:   "reason too short",
			user:   blockedUser(),
			reason: "ayuda", wantCode: http.StatusBadRequest, wantErr: "invalid_reason",
		},
		{
			name:   "reason too long",
			user:   blockedUser(),
			reason: strings.Repeat("a", UnlockRequestMaxReasonChars+1), wantCode: http.StatusBadRequest, wantErr: "invalid_reason",
		},
		{
			name:   "account no longer blocked",
			user:   &models.User{ID: uuid.New(), AccountStatus: repository.AccountStatusActive},
			reason: validReason, wantCode: http.StatusConflict, wantErr: "account_not_blocked",
		},
		{
			name:   "per-user cap reached",
			user:   blockedUser(),
			reason: validReason, setup: func(s *fakeUnlockStore) { s.count = UnlockRequestMaxPerWindow },
			wantCode: http.StatusTooManyRequests, wantErr: "too_many_requests",
		},
		{
			name:   "one already pending",
			user:   blockedUser(),
			reason: validReason, setup: func(s *fakeUnlockStore) { s.createErr = repository.ErrUnlockRequestAlreadyPending },
			wantCode: http.StatusConflict, wantErr: "already_pending",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, store, _, auth := newUnlockFixture(t, tc.user)
			if tc.setup != nil {
				tc.setup(store)
			}
			token, _ := auth.GenerateUnlockRequestToken(tc.user.ID, tc.user.Email)
			if tc.token != nil {
				token = tc.token(auth, tc.user)
			}

			rec := postUnlock(h, token, tc.reason)

			assert.Equal(t, tc.wantCode, rec.Code)
			assert.Equal(t, tc.wantErr, errorCode(t, rec))
			assert.Empty(t, store.created)
		})
	}
}

func adminReviewRequest(id string, body string, adminID uuid.UUID) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/api/admin/unlock-requests/"+id+"/approve", strings.NewReader(body))
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", id)
	ctx := context.WithValue(req.Context(), chi.RouteCtxKey, rctx)
	return req.WithContext(context.WithValue(ctx, middleware.UserIDKey, adminID))
}

func TestUnlockRequestReview_ApproveNotifiesUser(t *testing.T) {
	h, store, notifier, _ := newUnlockFixture(t, nil)
	reqID, adminID := uuid.New(), uuid.New()
	store.reviewed = &repository.AdminUnlockRequest{
		UnlockRequest:     repository.UnlockRequest{ID: reqID, UserID: uuid.New(), Status: repository.UnlockRequestStatusApproved},
		UserEmail:         "b@test.dev",
		UserName:          "B",
		UserPreferredLang: "en",
	}

	rec := httptest.NewRecorder()
	h.Approve(rec, adminReviewRequest(reqID.String(), `{"notes":"  verificado  "}`, adminID))

	assert.Equal(t, http.StatusOK, rec.Code, "email failure must not fail the review")
	assert.True(t, store.reviewArgs.approve)
	assert.Equal(t, reqID, store.reviewArgs.id)
	assert.Equal(t, adminID, store.reviewArgs.adminID)
	require.NotNil(t, store.reviewArgs.notes)
	assert.Equal(t, "verificado", *store.reviewArgs.notes)
	assert.Equal(t, []notifyCall{{"b@test.dev", "B", "en", true}}, notifier.calls)
}

func TestUnlockRequestReview_RejectWithoutBody(t *testing.T) {
	h, store, notifier, _ := newUnlockFixture(t, nil)
	reqID := uuid.New()
	store.reviewed = &repository.AdminUnlockRequest{UnlockRequest: repository.UnlockRequest{ID: reqID, UserID: uuid.New()}, UserEmail: "b@test.dev"}

	rec := httptest.NewRecorder()
	h.Reject(rec, adminReviewRequest(reqID.String(), "", uuid.New()))

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.False(t, store.reviewArgs.approve)
	assert.Nil(t, store.reviewArgs.notes)
	require.Len(t, notifier.calls, 1)
	assert.False(t, notifier.calls[0].approved)
}

func TestUnlockRequestReview_Errors(t *testing.T) {
	for _, tc := range []struct {
		err  error
		code int
	}{
		{repository.ErrUnlockRequestNotFound, http.StatusNotFound},
		{repository.ErrUnlockRequestNotPending, http.StatusConflict},
		{errors.New("db down"), http.StatusInternalServerError},
	} {
		h, store, notifier, _ := newUnlockFixture(t, nil)
		store.reviewErr = tc.err
		rec := httptest.NewRecorder()
		h.Approve(rec, adminReviewRequest(uuid.New().String(), "", uuid.New()))
		assert.Equal(t, tc.code, rec.Code, tc.err.Error())
		assert.Empty(t, notifier.calls, "no email when the review did not happen")
	}
}

func TestUnlockRequestList_StatusFilter(t *testing.T) {
	h, store, _, _ := newUnlockFixture(t, nil)

	rec := httptest.NewRecorder()
	h.List(rec, httptest.NewRequest(http.MethodGet, "/api/admin/unlock-requests", nil))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, repository.UnlockRequestStatusPendingReview, store.listStatus)
	assert.JSONEq(t, `{"data":[]}`, rec.Body.String())

	rec = httptest.NewRecorder()
	h.List(rec, httptest.NewRequest(http.MethodGet, "/api/admin/unlock-requests?status=approved", nil))
	assert.Equal(t, repository.UnlockRequestStatusApproved, store.listStatus)

	rec = httptest.NewRecorder()
	h.List(rec, httptest.NewRequest(http.MethodGet, "/api/admin/unlock-requests?status=bogus", nil))
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

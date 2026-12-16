package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/tiagofur/solennix-backend/internal/models"
	"github.com/tiagofur/solennix-backend/internal/services"
)

// --- portal view tracking ---

type fakeViewRecorder struct {
	notify bool
	calls  chan uuid.UUID
}

func (f *fakeViewRecorder) RecordView(_ context.Context, linkID, _ uuid.UUID, grace, throttle time.Duration) (bool, error) {
	f.calls <- linkID
	return f.notify, nil
}

type fakeViewNotifier struct {
	calls chan string
}

func (f *fakeViewNotifier) NotifyPortalViewed(_ context.Context, _ uuid.UUID, event models.Event, clientName string) error {
	f.calls <- event.ServiceType + "|" + clientName
	return nil
}

func setupPortalViewHandler(t *testing.T, notify bool) (*EventPublicLinkHandler, *fakeViewRecorder, *fakeViewNotifier, *models.EventPublicLink) {
	t.Helper()
	userID, eventID, clientID := uuid.New(), uuid.New(), uuid.New()
	linkRepo := new(MockEventPublicLinkRepo)
	eventRepo := new(MockFullEventRepo)
	clientRepo := new(MockClientRepo)
	userRepo := new(MockFullUserRepo)
	paymentRepo := new(MockFullPaymentRepo)

	link := activePublicLink(eventID, userID)
	link.ID = uuid.New()
	linkRepo.On("GetByToken", mock.Anything, "viewtoken").Return(link, nil)
	eventRepo.On("GetByID", mock.Anything, eventID, userID).Return(&models.Event{ID: eventID, UserID: userID, ClientID: clientID, ServiceType: "Boda"}, nil)
	userRepo.On("GetByID", mock.Anything, userID).Return(&models.User{ID: userID}, nil)
	clientRepo.On("GetByID", mock.Anything, clientID, userID).Return(&models.Client{ID: clientID, Name: "María"}, nil)
	paymentRepo.On("GetByEventID", mock.Anything, userID, eventID).Return([]models.Payment{}, nil)

	rec := &fakeViewRecorder{notify: notify, calls: make(chan uuid.UUID, 1)}
	not := &fakeViewNotifier{calls: make(chan string, 1)}
	h := newPublicLinkHandler(linkRepo, eventRepo, clientRepo, userRepo, paymentRepo).WithPortalViewTracking(rec, not)
	return h, rec, not, link
}

func TestGetPortalData_RecordsViewAndNotifiesOrganizerWhenDue(t *testing.T) {
	h, rec, not, link := setupPortalViewHandler(t, true)

	rr := httptest.NewRecorder()
	h.GetPortalData(rr, makePublicReqWithTokenParam(http.MethodGet, "/api/public/events/viewtoken", "viewtoken", ""))
	require.Equal(t, http.StatusOK, rr.Code)

	select {
	case id := <-rec.calls:
		assert.Equal(t, link.ID, id)
	case <-time.After(2 * time.Second):
		t.Fatal("view was not recorded")
	}
	select {
	case got := <-not.calls:
		assert.Equal(t, "Boda|María", got)
	case <-time.After(2 * time.Second):
		t.Fatal("organizer was not notified")
	}
}

func TestGetPortalData_RecordsViewWithoutNotifyingWhenThrottled(t *testing.T) {
	h, rec, not, _ := setupPortalViewHandler(t, false)

	rr := httptest.NewRecorder()
	h.GetPortalData(rr, makePublicReqWithTokenParam(http.MethodGet, "/api/public/events/viewtoken", "viewtoken", ""))
	require.Equal(t, http.StatusOK, rr.Code)

	select {
	case <-rec.calls:
	case <-time.After(2 * time.Second):
		t.Fatal("view was not recorded")
	}
	select {
	case <-not.calls:
		t.Fatal("organizer must not be notified when throttled")
	case <-time.After(100 * time.Millisecond):
	}
}

// --- email unsubscribe ---

type fakeUnsubscriber struct{ users []uuid.UUID }

func (f *fakeUnsubscriber) UnsubscribeLifecycle(_ context.Context, userID uuid.UUID) error {
	f.users = append(f.users, userID)
	return nil
}

func TestEmailUnsubscribe(t *testing.T) {
	secret := strings.Repeat("k", 32)
	user := uuid.New()
	valid := services.LifecycleUnsubscribeToken(secret, user)

	tests := []struct {
		name       string
		body       string
		wantStatus int
		wantCalled bool
	}{
		{"valid link", `{"u":"` + user.String() + `","t":"` + valid + `"}`, http.StatusOK, true},
		{"forged token", `{"u":"` + user.String() + `","t":"deadbeef"}`, http.StatusBadRequest, false},
		{"token of another user", `{"u":"` + uuid.New().String() + `","t":"` + valid + `"}`, http.StatusBadRequest, false},
		{"bad uuid", `{"u":"nope","t":"` + valid + `"}`, http.StatusBadRequest, false},
		{"bad json", `{`, http.StatusBadRequest, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			unsub := &fakeUnsubscriber{}
			h := NewEmailUnsubscribeHandler(unsub, secret)
			req := httptest.NewRequest(http.MethodPost, "/api/v1/public/email/unsubscribe", strings.NewReader(tc.body))
			rr := httptest.NewRecorder()
			h.Unsubscribe(rr, req)
			assert.Equal(t, tc.wantStatus, rr.Code)
			if tc.wantCalled {
				assert.Equal(t, []uuid.UUID{user}, unsub.users)
			} else {
				assert.Empty(t, unsub.users)
			}
		})
	}
}

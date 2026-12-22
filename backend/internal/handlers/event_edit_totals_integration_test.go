package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/tiagofur/solennix-backend/internal/repository"
)

// Pins the call order the clients rely on to change the lines of an existing
// event: event data without totals, then the lines, then the totals.
func TestEditEventLinesIntegration_TotalsGoAfterItems(t *testing.T) {
	pool := openHandlersTestPool(t)
	defer pool.Close()
	resetHandlersTestDB(t, pool)

	userID := seedHandlersUser(t, pool, "edit.totals@test.dev")
	clientID := seedIDORClient(t, pool, userID, "Client")
	eventID := seedIDOREvent(t, pool, userID, clientID, "2027-03-10")
	h := newIDORCRUDHandler(t, pool)

	put := func(call http.HandlerFunc, path, body string, want int) {
		t.Helper()
		req := idorReq(http.MethodPut, path, body, userID)
		rr := httptest.NewRecorder()
		call(rr, withURLParamHandler(req, "id", eventID.String()))
		if rr.Code != want {
			t.Fatalf("PUT %s %s: status=%d, want %d, body=%s", path, body, rr.Code, want, rr.Body.String())
		}
	}
	event, items := "/api/events/"+eventID.String(), "/api/events/"+eventID.String()+"/items"
	extra := func(price string) string {
		return `{"products":[],"extras":[{"description":"Flete","cost":0,"price":` + price + `}]}`
	}

	// Without lines any total is accepted, and a partial update keeps it.
	put(h.UpdateEvent, event, `{"status":"quoted","discount":0,"requires_invoice":false,"tax_amount":0,"total_amount":1000}`, http.StatusOK)
	put(h.UpdateEvent, event, `{"num_people":80}`, http.StatusOK)

	put(h.UpdateEventItems, items, extra("1000"), http.StatusOK)
	put(h.UpdateEvent, event, `{"total_amount":2000}`, http.StatusBadRequest)

	put(h.UpdateEvent, event, `{"num_people":90}`, http.StatusOK)
	put(h.UpdateEventItems, items, extra("2000"), http.StatusOK)
	put(h.UpdateEvent, event, `{"status":"quoted","tax_amount":0,"total_amount":2000}`, http.StatusOK)

	saved, err := repository.NewEventRepo(pool).GetByID(t.Context(), eventID, userID)
	if err != nil {
		t.Fatalf("GetByID() error = %v", err)
	}
	if saved.TotalAmount != 2000 || saved.NumPeople != 90 {
		t.Fatalf("saved total=%.2f people=%d, want 2000.00 and 90", saved.TotalAmount, saved.NumPeople)
	}
}

package router

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// With the real repositories: a missing record and a record of another account
// are 404, and a query that the database refuses is 500.
func TestRecordEndpoints_MissingRecordAndDatabaseFailure(t *testing.T) {
	e := newIdempotencyEnv(t)
	token, clientID, eventID := e.account("pro")
	other, _, _ := e.account("pro")
	send := func(token, method, path, body string) int {
		req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		rr := httptest.NewRecorder()
		e.h.ServeHTTP(rr, req)
		return rr.Code
	}

	// Payments go before events, and events before clients: deletions cascade.
	for _, rec := range []struct{ path, table, body, id string }{
		{"/payments", "payments", fmt.Sprintf(`{"event_id":%q,"amount":100,"payment_date":"2030-01-01","payment_method":"cash"}`, eventID), ""},
		{"/events", "events", eventBody(clientID, "2030-01-10"), eventID},
		{"/clients", "clients", `{"name":"A","phone":"5551111"}`, clientID},
		{"/products", "products", `{"name":"P","category":"main","base_price":10}`, ""},
		{"/inventory", "inventory", `{"ingredient_name":"I","current_stock":1,"minimum_stock":1,"unit":"kg","type":"ingredient"}`, ""},
		{"/staff", "staff", `{"name":"S"}`, ""},
		{"/unavailable-dates", "unavailable_dates", `{"start_date":"2031-01-01","end_date":"2031-01-02"}`, ""},
	} {
		t.Run(rec.table, func(t *testing.T) {
			e.t = t
			if rec.id == "" {
				res := e.post(token, "", rec.path, rec.body)
				e.wantStatus(res, http.StatusCreated)
				rec.id = extractID(t, res.Body.Bytes())
			}
			methods := []string{http.MethodGet, http.MethodPut, http.MethodDelete}
			if rec.path == "/unavailable-dates" {
				methods = methods[1:] // It has no detail endpoint.
				// Other dates, or the update is refused for overlapping the stored ones.
				rec.body = `{"start_date":"2031-02-01","end_date":"2031-02-02"}`
			}
			check := func(what, token, id string, want int) {
				t.Helper()
				for _, method := range methods {
					if got := send(token, method, rec.path+"/"+id, rec.body); got != want {
						t.Errorf("%s: %s = %d, want %d", what, method, got, want)
					}
				}
			}
			check("missing record", token, uuid.NewString(), http.StatusNotFound)
			check("record of another account", other, rec.id, http.StatusNotFound)

			rename := func(from, to string) {
				t.Helper()
				if _, err := e.pool.Exec(context.Background(), "ALTER TABLE "+from+" RENAME TO "+to); err != nil {
					t.Fatal(err)
				}
			}
			rename(rec.table, rec.table+"_off")
			func() {
				defer rename(rec.table+"_off", rec.table)
				check("database failure", token, rec.id, http.StatusInternalServerError)
			}()

			if got := send(token, http.MethodDelete, rec.path+"/"+rec.id, ""); got != http.StatusNoContent {
				t.Fatalf("delete = %d, want 204", got)
			}
			check("deleted record", token, rec.id, http.StatusNotFound)
		})
	}
}

package router

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tiagofur/solennix-backend/internal/config"
	"github.com/tiagofur/solennix-backend/internal/handlers"
	"github.com/tiagofur/solennix-backend/internal/models"
	"github.com/tiagofur/solennix-backend/internal/repository"
	"github.com/tiagofur/solennix-backend/internal/services"
)

type channelAuditLogger chan *models.AuditLog

func (c channelAuditLogger) Create(_ context.Context, log *models.AuditLog) error {
	c <- log
	return nil
}

type idempotencyEnv struct {
	t     *testing.T
	pool  *pgxpool.Pool
	h     http.Handler
	auth  *services.AuthService
	audit channelAuditLogger
}

func newIdempotencyEnv(t *testing.T) *idempotencyEnv {
	t.Helper()
	pool := openRouterTestPool(t)
	t.Cleanup(pool.Close)
	resetRouterTestDB(t, pool)

	authService := services.NewAuthService("test-secret", 24)
	userRepo := repository.NewUserRepo(pool)
	unavailRepo := repository.NewUnavailableDateRepo(pool)
	crud := handlers.NewCRUDHandler(repository.NewClientRepo(pool), repository.NewEventRepo(pool), repository.NewProductRepo(pool),
		repository.NewInventoryRepo(pool), repository.NewPaymentRepo(pool), userRepo, unavailRepo)
	crud.SetPool(pool)
	staff := handlers.NewStaffHandler(repository.NewStaffRepo(pool), userRepo)
	staff.SetPool(pool)
	audit := make(channelAuditLogger, 1000)
	h := New(handlers.NewAuthHandler(userRepo, authService, nil, &config.Config{}), crud, &handlers.SubscriptionHandler{}, &handlers.SearchHandler{},
		&handlers.EventPaymentHandler{}, handlers.NewUploadHandler(t.TempDir(), nil), &handlers.AdminHandler{}, &handlers.DashboardHandler{},
		&handlers.AuditHandler{}, handlers.NewUnavailableDateHandler(unavailRepo), nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
		staff, handlers.NewStaffTeamHandler(repository.NewStaffTeamRepo(pool)), nil, nil, nil, nil, nil, nil,
		authService, userRepo, audit, pool, nil, t.TempDir(), "development", false)
	return &idempotencyEnv{t: t, pool: pool, h: h, auth: authService, audit: audit}
}

// account creates a user with one client and one event, and returns its token and their ids.
func (e *idempotencyEnv) account(plan string) (token, clientID, eventID string) {
	e.t.Helper()
	email := uuid.NewString() + "@test.dev"
	user := &models.User{Email: email, PasswordHash: "hash", Name: "Idempotency", Plan: plan}
	if err := repository.NewUserRepo(e.pool).Create(context.Background(), user); err != nil {
		e.t.Fatalf("create user: %v", err)
	}
	token = mintAccessToken(e.t, e.auth, e.pool, email)
	res := e.post(token, "", "/clients", `{"name":"Base","phone":"5550000"}`)
	e.wantStatus(res, http.StatusCreated)
	clientID = extractID(e.t, res.Body.Bytes())
	res = e.post(token, "", "/events", eventBody(clientID, "2030-01-10"))
	e.wantStatus(res, http.StatusCreated)
	return token, clientID, extractID(e.t, res.Body.Bytes())
}

func eventBody(clientID, date string) string {
	return fmt.Sprintf(`{"client_id":%q,"event_date":%q,"service_type":"catering","num_people":30,"status":"quoted","total_amount":1000,"tax_rate":0,"deposit_percent":50}`, clientID, date)
}

func (e *idempotencyEnv) post(token, key, path, body string) *httptest.ResponseRecorder {
	if !strings.HasPrefix(path, "/api") {
		path = "/api/v1" + path
	}
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("X-Idempotency-Key", key)
	}
	rr := httptest.NewRecorder()
	e.h.ServeHTTP(rr, req)
	return rr
}

func (e *idempotencyEnv) count(table string) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), "SELECT COUNT(*) FROM "+table).Scan(&n); err != nil {
		e.t.Fatalf("count %s: %v", table, err)
	}
	return n
}

func (e *idempotencyEnv) wantStatus(res *httptest.ResponseRecorder, want int) {
	e.t.Helper()
	if res.Code != want {
		e.t.Fatalf("status = %d, want %d, body=%s", res.Code, want, res.Body.String())
	}
}

func (e *idempotencyEnv) wantReplay(first, again *httptest.ResponseRecorder) {
	e.t.Helper()
	e.wantStatus(again, first.Code)
	if again.Body.String() != first.Body.String() {
		e.t.Fatalf("replayed body = %s, want %s", again.Body.String(), first.Body.String())
	}
	if again.Header().Get("Idempotency-Replayed") != "true" {
		e.t.Fatal("replayed answer has no Idempotency-Replayed header")
	}
	if got, want := again.Header().Get("Content-Type"), first.Header().Get("Content-Type"); got != want {
		e.t.Fatalf("replayed Content-Type = %q, want %q", got, want)
	}
}

// Every covered endpoint, on a plan with limits and on one without them (they
// insert through different code): repeated and simultaneous copies create one record.
func TestIdempotency_EveryCoveredEndpointCreatesOnce(t *testing.T) {
	e := newIdempotencyEnv(t)
	endpoints := []struct{ path, table, sequential, simultaneous string }{
		{"/clients", "clients", `{"name":"A & B <ñ>","phone":"5551111"}`, `{"name":"C","phone":"5552222"}`},
		{"/events", "events", "", ""},
		{"/products", "products", `{"name":"P1","category":"main","base_price":10.50,"is_active":true}`, `{"name":"P2","category":"main","base_price":20,"is_active":true}`},
		{"/inventory", "inventory", `{"ingredient_name":"I1","current_stock":1,"minimum_stock":1,"unit":"kg","type":"ingredient"}`, `{"ingredient_name":"I2","current_stock":1,"minimum_stock":1,"unit":"kg","type":"ingredient"}`},
		{"/payments", "payments", "", ""},
		{"/unavailable-dates", "unavailable_dates", `{"start_date":"2031-01-01","end_date":"2031-01-02"}`, `{"start_date":"2031-02-01","end_date":"2031-02-02"}`},
		{"/staff", "staff", `{"name":"S1"}`, `{"name":"S2"}`},
		{"/staff/teams", "staff_teams", `{"name":"T1"}`, `{"name":"T2"}`},
	}
	for _, plan := range []string{"basic", "business"} {
		token, clientID, eventID := e.account(plan)
		for _, ep := range endpoints {
			switch ep.path {
			case "/events":
				ep.sequential, ep.simultaneous = eventBody(clientID, "2030-02-01"), eventBody(clientID, "2030-02-02")
			case "/payments":
				ep.sequential = fmt.Sprintf(`{"event_id":%q,"amount":100,"payment_date":"2030-01-01","payment_method":"cash"}`, eventID)
				ep.simultaneous = fmt.Sprintf(`{"event_id":%q,"amount":500,"payment_date":"2030-01-01","payment_method":"cash"}`, eventID)
			}
			t.Run(plan+ep.path, func(t *testing.T) {
				e.t = t
				before := e.count(ep.table)
				key := uuid.NewString()
				first := e.post(token, key, ep.path, ep.sequential)
				e.wantStatus(first, http.StatusCreated)
				if first.Header().Get("Idempotency-Replayed") != "" {
					t.Fatal("the first answer is marked as replayed")
				}
				e.wantReplay(first, e.post(token, key, ep.path, ep.sequential))
				if got := e.count(ep.table) - before; got != 1 {
					t.Fatalf("repeated request created %d records, want 1", got)
				}

				if plan == "basic" && ep.path == "/staff" {
					// The plan has one seat: free it for the simultaneous copies.
					if _, err := e.pool.Exec(context.Background(), "DELETE FROM staff"); err != nil {
						t.Fatal(err)
					}
				}
				before = e.count(ep.table)
				e.sendTogether(token, uuid.NewString(), ep.path, ep.simultaneous)
				if got := e.count(ep.table) - before; got != 1 {
					t.Fatalf("simultaneous copies created %d records, want 1", got)
				}
			})
		}
	}
}

// sendTogether sends 8 copies at once and checks that all get the same 201.
func (e *idempotencyEnv) sendTogether(token, key, path, body string) {
	e.t.Helper()
	results := make([]*httptest.ResponseRecorder, 8)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range results {
		wg.Go(func() {
			<-start
			results[i] = e.post(token, key, path, body)
		})
	}
	close(start)
	wg.Wait()
	created := 0
	for _, res := range results {
		e.wantStatus(res, http.StatusCreated)
		if res.Body.String() != results[0].Body.String() {
			e.t.Fatalf("copies got different answers: %s / %s", res.Body.String(), results[0].Body.String())
		}
		if res.Header().Get("Idempotency-Replayed") == "" {
			created++
		}
	}
	if created != 1 {
		e.t.Fatalf("%d copies say they created the record, want 1", created)
	}
}

func TestIdempotency_KeysBelongToTheAccount(t *testing.T) {
	e := newIdempotencyEnv(t)
	tokenA, _, _ := e.account("pro")
	tokenB, _, _ := e.account("pro")
	before := e.count("clients")
	a := e.post(tokenA, "same-key", "/clients", `{"name":"Secret of A","phone":"5551111"}`)
	b := e.post(tokenB, "same-key", "/clients", `{"name":"B","phone":"5552222"}`)
	e.wantStatus(a, http.StatusCreated)
	e.wantStatus(b, http.StatusCreated)
	if strings.Contains(b.Body.String(), "Secret of A") || b.Header().Get("Idempotency-Replayed") != "" {
		t.Fatalf("account B got the answer of account A: %s", b.Body.String())
	}
	if got := e.count("clients") - before; got != 2 {
		t.Fatalf("created %d clients, want 2", got)
	}
}

func TestIdempotency_FailedAttemptCanBeRetried(t *testing.T) {
	e := newIdempotencyEnv(t)
	token, clientID, _ := e.account("pro")
	block := e.post(token, "", "/unavailable-dates", `{"start_date":"2030-03-01","end_date":"2030-03-01"}`)
	e.wantStatus(block, http.StatusCreated)

	e.wantStatus(e.post(token, "k1", "/events", eventBody(clientID, "2030-03-01")), http.StatusBadRequest)
	if _, err := e.pool.Exec(context.Background(), "DELETE FROM unavailable_dates"); err != nil {
		t.Fatal(err)
	}
	e.wantStatus(e.post(token, "k1", "/events", eventBody(clientID, "2030-03-01")), http.StatusCreated)

	// The body can also be corrected.
	e.wantStatus(e.post(token, "k2", "/clients", `{"name":""}`), http.StatusBadRequest)
	e.wantStatus(e.post(token, "k2", "/clients", `{"name":"Fixed","phone":"5551111"}`), http.StatusCreated)

	// A failure while storing the key undoes the record too.
	if _, err := e.pool.Exec(context.Background(), "ALTER TABLE idempotency_keys ADD CONSTRAINT test_reject CHECK (key <> 'k3')"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = e.pool.Exec(context.Background(), "ALTER TABLE idempotency_keys DROP CONSTRAINT IF EXISTS test_reject")
	})
	before := e.count("clients")
	e.wantStatus(e.post(token, "k3", "/clients", `{"name":"Undone","phone":"5551111"}`), http.StatusInternalServerError)
	if got := e.count("clients"); got != before {
		t.Fatalf("the failed attempt left %d records", got-before)
	}
}

func TestIdempotency_SameKeyForAnotherRequestIsRefused(t *testing.T) {
	e := newIdempotencyEnv(t)
	token, _, _ := e.account("pro")
	first := e.post(token, "k", "/clients", `{"name":"Ana","phone":"5551111"}`)
	e.wantStatus(first, http.StatusCreated)
	clients, inventory := e.count("clients"), e.count("inventory")

	e.wantStatus(e.post(token, "k", "/clients", `{"name":"Eva","phone":"5551111"}`), http.StatusUnprocessableEntity)
	e.wantStatus(e.post(token, "k", "/inventory", `{"name":"Ana","phone":"5551111"}`), http.StatusUnprocessableEntity)
	if e.count("clients") != clients || e.count("inventory") != inventory {
		t.Fatal("a refused request created a record")
	}

	// Field order, spaces and the old /api prefix do not make it another request.
	e.wantReplay(first, e.post(token, "k", "/api/clients", `{ "phone": "5551111", "name": "Ana" }`))
}

func TestIdempotency_RequestsWithoutKeyAreNotDeduplicated(t *testing.T) {
	e := newIdempotencyEnv(t)
	token, _, _ := e.account("pro")
	before := e.count("clients")
	for range 2 {
		e.wantStatus(e.post(token, "", "/clients", `{"name":"Ana","phone":"5551111"}`), http.StatusCreated)
	}
	if got := e.count("clients") - before; got != 2 {
		t.Fatalf("created %d clients, want 2", got)
	}
	if got := e.count("idempotency_keys"); got != 0 {
		t.Fatalf("stored %d keys, want 0", got)
	}
}

func TestIdempotency_ReplayAfterDeleteIsNotAudited(t *testing.T) {
	e := newIdempotencyEnv(t)
	token, _, _ := e.account("pro")
	first := e.post(token, "k", "/clients", `{"name":"Ana","phone":"5551111"}`)
	e.wantStatus(first, http.StatusCreated)
	for range 3 { // Client and event of the account, and this client.
		select {
		case <-e.audit:
		case <-time.After(5 * time.Second):
			t.Fatal("a create was not audited")
		}
	}
	if _, err := e.pool.Exec(context.Background(), "DELETE FROM clients WHERE id = $1", extractID(t, first.Body.Bytes())); err != nil {
		t.Fatal(err)
	}
	before := e.count("clients")
	e.wantReplay(first, e.post(token, "k", "/clients", `{"name":"Ana","phone":"5551111"}`))
	if e.count("clients") != before {
		t.Fatal("the deleted record was created again")
	}
	select {
	case log := <-e.audit:
		t.Fatalf("the repeated request was audited as %s %s", log.Action, log.ResourceType)
	case <-time.After(200 * time.Millisecond):
	}
}

func TestIdempotency_KeysExpireAfterRetention(t *testing.T) {
	e := newIdempotencyEnv(t)
	token, _, _ := e.account("pro")
	for _, key := range []string{"old", "recent"} {
		e.wantStatus(e.post(token, key, "/clients", `{"name":"Ana","phone":"5551111"}`), http.StatusCreated)
	}
	if _, err := e.pool.Exec(context.Background(), `UPDATE idempotency_keys
		SET created_at = NOW() - CASE key WHEN 'old' THEN INTERVAL '30 days 1 hour' ELSE INTERVAL '29 days 23 hours' END`); err != nil {
		t.Fatal(err)
	}
	deleted, err := repository.NewIdempotencyRepo(e.pool).DeleteExpired(context.Background())
	if err != nil || deleted != 1 {
		t.Fatalf("DeleteExpired() = %d, %v, want 1", deleted, err)
	}
	var left string
	if err := e.pool.QueryRow(context.Background(), "SELECT key FROM idempotency_keys").Scan(&left); err != nil || left != "recent" {
		t.Fatalf("key left = %q, %v, want recent", left, err)
	}
}

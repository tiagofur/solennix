package handlers

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/mock"
	"github.com/tiagofur/solennix-backend/internal/models"
	"github.com/tiagofur/solennix-backend/internal/services"
)

// Clients take a 404 as "this record was deleted", so every endpoint that works
// on one record must keep a missing record apart from a failed query.
func TestRecordEndpoints_OnlyAMissingRecordIsNotFound(t *testing.T) {
	const (
		client    = `{"name":"A","phone":"5551111"}`
		event     = `{"client_id":"7b0e5a0e-5f6c-4f0e-9f57-0c8f6d1f3a11","event_date":"2030-01-01","service_type":"x","num_people":10,"status":"quoted","total_amount":10}`
		product   = `{"name":"P","category":"c","base_price":1}`
		inventory = `{"ingredient_name":"i","current_stock":1,"minimum_stock":1,"unit":"kg","type":"ingredient"}`
		payment   = `{"event_id":"7b0e5a0e-5f6c-4f0e-9f57-0c8f6d1f3a11","amount":10,"payment_date":"2030-01-01","payment_method":"cash"}`
	)
	type crudCall = func(*CRUDHandler, http.ResponseWriter, *http.Request)
	// crud builds a handler whose reads, updates and deletes of a record all fail with err.
	crud := func(call crudCall) func(error, http.ResponseWriter, *http.Request) {
		return func(err error, w http.ResponseWriter, r *http.Request) {
			clients, events, products := new(MockClientRepo), new(MockFullEventRepo), new(MockProductRepo)
			items, payments := new(MockInventoryRepo), new(MockFullPaymentRepo)
			for _, m := range []*mock.Mock{&clients.Mock, &events.Mock, &products.Mock, &items.Mock, &payments.Mock} {
				m.On("GetByID", mock.Anything, mock.Anything, mock.Anything).Return(nil, err)
				m.On("Update", mock.Anything, mock.Anything).Return(err)
				m.On("Delete", mock.Anything, mock.Anything, mock.Anything).Return(err)
				m.On("VerifyOwnership", mock.Anything, mock.Anything, mock.Anything).Return(err)
			}
			payments.On("Update", mock.Anything, mock.Anything, mock.Anything).Return(err)
			call(newTestHandler(clients, events, products, items, payments, new(MockFullUserRepo)), w, r)
		}
	}
	staff := func(call func(*StaffHandler, http.ResponseWriter, *http.Request)) func(error, http.ResponseWriter, *http.Request) {
		return func(err error, w http.ResponseWriter, r *http.Request) {
			repo, users := new(MockStaffRepo), new(MockFullUserRepo)
			users.On("GetByID", mock.Anything, mock.Anything).Return(&models.User{Plan: "pro", Role: "organizer"}, nil)
			repo.On("GetByID", mock.Anything, mock.Anything, mock.Anything).Return(nil, err)
			repo.On("Update", mock.Anything, mock.Anything).Return(err)
			repo.On("Delete", mock.Anything, mock.Anything, mock.Anything).Return(err)
			h := NewStaffHandler(repo, users)
			h.SetInviteSupport(services.NewAuthService("test-secret", 24), nil, "https://app.test")
			call(h, w, r)
		}
	}
	date := func(call func(*UnavailableDateHandler, http.ResponseWriter, *http.Request)) func(error, http.ResponseWriter, *http.Request) {
		return func(err error, w http.ResponseWriter, r *http.Request) {
			repo := new(MockUnavailableDateRepo)
			repo.On("GetByDateRange", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return([]models.UnavailableDate{}, nil)
			repo.On("Update", mock.Anything, mock.Anything).Return(err)
			repo.On("Delete", mock.Anything, mock.Anything, mock.Anything).Return(err)
			call(NewUnavailableDateHandler(repo), w, r)
		}
	}

	id := uuid.NewString()
	for name, tc := range map[string]struct {
		body    string
		call    func(error, http.ResponseWriter, *http.Request)
		missing int // answer for a missing record; 404 when unset
	}{
		"GetClient":                {call: crud((*CRUDHandler).GetClient)},
		"UpdateClient":             {body: client, call: crud((*CRUDHandler).UpdateClient)},
		"DeleteClient":             {call: crud((*CRUDHandler).DeleteClient)},
		"GetEvent":                 {call: crud((*CRUDHandler).GetEvent)},
		"CreateEvent":              {body: event, call: crud((*CRUDHandler).CreateEvent)},
		"UpdateEvent":              {body: event, call: crud((*CRUDHandler).UpdateEvent)},
		"DeleteEvent":              {call: crud((*CRUDHandler).DeleteEvent)},
		"GetEventProducts":         {call: crud((*CRUDHandler).GetEventProducts)},
		"GetEventExtras":           {call: crud((*CRUDHandler).GetEventExtras)},
		"GetEventFinancials":       {call: crud((*CRUDHandler).GetEventFinancials)},
		"UpdateEventItems":         {body: `{}`, call: crud((*CRUDHandler).UpdateEventItems)},
		"GetEventStaff":            {call: crud((*CRUDHandler).GetEventStaff)},
		"GetEventStaffSummary":     {call: crud((*CRUDHandler).GetEventStaffSummary)},
		"GetEventEquipment":        {call: crud((*CRUDHandler).GetEventEquipment)},
		"GetEventSupplies":         {call: crud((*CRUDHandler).GetEventSupplies)},
		"GetEventPhotos":           {call: crud((*CRUDHandler).GetEventPhotos)},
		"AddEventPhoto":            {body: `{"url":"x"}`, call: crud((*CRUDHandler).AddEventPhoto)},
		"DeleteEventPhoto":         {call: crud((*CRUDHandler).DeleteEventPhoto)},
		"GetProduct":               {call: crud((*CRUDHandler).GetProduct)},
		"UpdateProduct":            {body: product, call: crud((*CRUDHandler).UpdateProduct)},
		"DeleteProduct":            {call: crud((*CRUDHandler).DeleteProduct)},
		"GetProductIngredients":    {call: crud((*CRUDHandler).GetProductIngredients)},
		"UpdateProductIngredients": {body: `{"ingredients":[]}`, call: crud((*CRUDHandler).UpdateProductIngredients)},
		"GetBatchIngredients":      {body: `{"product_ids":["` + id + `"]}`, call: crud((*CRUDHandler).GetBatchProductIngredients)},
		"GetInventoryItem":         {call: crud((*CRUDHandler).GetInventoryItem)},
		"UpdateInventoryItem":      {body: inventory, call: crud((*CRUDHandler).UpdateInventoryItem)},
		"DeleteInventoryItem":      {call: crud((*CRUDHandler).DeleteInventoryItem)},
		"GetPayment":               {call: crud((*CRUDHandler).GetPayment)},
		"CreatePayment":            {body: payment, call: crud((*CRUDHandler).CreatePayment)},
		"UpdatePayment":            {body: payment, call: crud((*CRUDHandler).UpdatePayment)},
		"DeletePayment":            {call: crud((*CRUDHandler).DeletePayment)},
		"GetStaff":                 {call: staff((*StaffHandler).GetStaff)},
		"UpdateStaff":              {body: `{"name":"S"}`, call: staff((*StaffHandler).UpdateStaff)},
		"DeleteStaff":              {call: staff((*StaffHandler).DeleteStaff)},
		"InviteStaffUser":          {body: `{}`, call: staff((*StaffHandler).InviteStaffUser)},
		"RevokeStaffInvite":        {call: staff((*StaffHandler).RevokeStaffInvite)},
		"UpdateUnavailableDate":    {body: `{"start_date":"2030-01-01","end_date":"2030-01-02"}`, call: date((*UnavailableDateHandler).UpdateUnavailableDate)},
		"DeleteUnavailableDate":    {call: date((*UnavailableDateHandler).DeleteUnavailableDate)},
		// The product exists here; what may be missing is an item of its recipe.
		"UpdateProductIngredients/items": {
			body: `{"ingredients":[{"inventory_id":"` + id + `","quantity_required":1}]}`,
			call: func(err error, w http.ResponseWriter, r *http.Request) {
				products, items := new(MockProductRepo), new(MockInventoryRepo)
				products.On("GetByID", mock.Anything, mock.Anything, mock.Anything).Return(&models.Product{}, nil)
				items.On("VerifyOwnership", mock.Anything, mock.Anything, mock.Anything).Return(err)
				newTestHandler(new(MockClientRepo), new(MockFullEventRepo), products, items, new(MockFullPaymentRepo), new(MockFullUserRepo)).UpdateProductIngredients(w, r)
			},
			missing: http.StatusBadRequest,
		},
		"UpdateEvent/update": {body: `{"notes":"x"}`, call: func(err error, w http.ResponseWriter, r *http.Request) {
			events := new(MockFullEventRepo)
			events.On("GetByID", mock.Anything, mock.Anything, mock.Anything).Return(&models.Event{ClientID: uuid.New(), EventDate: "2030-01-01", ServiceType: "x", NumPeople: 10, Status: "quoted", TotalAmount: 10}, nil)
			events.On("UpdateEventWithSideEffects", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(err)
			newTestHandler(new(MockClientRepo), events, new(MockProductRepo), new(MockInventoryRepo), new(MockFullPaymentRepo), new(MockFullUserRepo)).UpdateEvent(w, r)
		}},
		"AddEventPhoto/update":    {body: `{"url":"https://x.test/a.jpg"}`, call: failedPhotoUpdate((*CRUDHandler).AddEventPhoto, "[]")},
		"DeleteEventPhoto/update": {call: failedPhotoUpdate((*CRUDHandler).DeleteEventPhoto, `[{"id":"`+id+`","url":"x"}]`)},
		// The event exists when it is read and the deletion itself fails.
		"DeleteEvent/delete": {call: func(err error, w http.ResponseWriter, r *http.Request) {
			events := new(MockFullEventRepo)
			events.On("GetByID", mock.Anything, mock.Anything, mock.Anything).Return(&models.Event{}, nil)
			events.On("Delete", mock.Anything, mock.Anything, mock.Anything).Return(err)
			newTestHandler(new(MockClientRepo), events, new(MockProductRepo), new(MockInventoryRepo), new(MockFullPaymentRepo), new(MockFullUserRepo)).DeleteEvent(w, r)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			missing := tc.missing
			if missing == 0 {
				missing = http.StatusNotFound
			}
			for _, c := range []struct {
				err  error
				want int
			}{
				{fmt.Errorf("record not found: %w", pgx.ErrNoRows), missing},
				{fmt.Errorf("record not found: %w", errTest), http.StatusInternalServerError},
			} {
				rr := httptest.NewRecorder()
				tc.call(c.err, rr, twoParamsReq(http.MethodPost, "/", tc.body, id, id, uuid.New()))
				if rr.Code != c.want {
					t.Errorf("error %q: status = %d, want %d, body=%s", c.err, rr.Code, c.want, rr.Body.String())
				}
				if strings.Contains(rr.Body.String(), c.err.Error()) {
					t.Errorf("the answer shows the internal error: %s", rr.Body.String())
				}
			}
		})
	}
}

// failedPhotoUpdate finds the event, and saving its photos fails.
func failedPhotoUpdate(call func(*CRUDHandler, http.ResponseWriter, *http.Request), photos string) func(error, http.ResponseWriter, *http.Request) {
	return func(err error, w http.ResponseWriter, r *http.Request) {
		events := new(MockFullEventRepo)
		events.On("GetByID", mock.Anything, mock.Anything, mock.Anything).Return(&models.Event{Photos: &photos}, nil)
		events.On("Update", mock.Anything, mock.Anything).Return(err)
		users := new(MockFullUserRepo)
		users.On("GetByID", mock.Anything, mock.Anything).Return(&models.User{Plan: "pro"}, nil)
		call(newTestHandler(new(MockClientRepo), events, new(MockProductRepo), new(MockInventoryRepo), new(MockFullPaymentRepo), users), w, r)
	}
}

// The product or event exists, and the database refuses to save its lines.
func TestSubResourceWrites_DatabaseFailureIsAGeneric500(t *testing.T) {
	dbErr := &pgconn.PgError{Code: "42P01", Message: "relation secret_table does not exist"}
	id := uuid.NewString()

	products, items := new(MockProductRepo), new(MockInventoryRepo)
	products.On("GetByID", mock.Anything, mock.Anything, mock.Anything).Return(&models.Product{}, nil)
	products.On("UpdateIngredients", mock.Anything, mock.Anything, mock.Anything).Return(dbErr)
	items.On("VerifyOwnership", mock.Anything, mock.Anything, mock.Anything).Return(nil)
	events := new(MockFullEventRepo)
	events.On("GetByID", mock.Anything, mock.Anything, mock.Anything).Return(&models.Event{}, nil)
	events.On("UpdateEventItems", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(dbErr)
	h := newTestHandler(new(MockClientRepo), events, products, items, new(MockFullPaymentRepo), new(MockFullUserRepo))

	for name, tc := range map[string]struct {
		body string
		call http.HandlerFunc
	}{
		"UpdateProductIngredients": {`{"ingredients":[]}`, h.UpdateProductIngredients},
		"UpdateEventItems":         {`{"products":[],"extras":[]}`, h.UpdateEventItems},
	} {
		t.Run(name, func(t *testing.T) {
			rr := httptest.NewRecorder()
			tc.call(rr, makeReqWithIDParam(http.MethodPut, "/", tc.body, id, uuid.New()))
			if rr.Code != http.StatusInternalServerError || strings.Contains(rr.Body.String(), "secret_table") {
				t.Fatalf("got %d %s, want a generic 500", rr.Code, rr.Body.String())
			}
		})
	}
}

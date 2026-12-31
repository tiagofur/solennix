package pdf

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tiagofur/solennix-backend/internal/models"
)

func TestFormatDateAcceptsTimestamps(t *testing.T) {
	for _, value := range []string{"2026-05-01", "2026-05-01T00:00:00Z"} {
		if got := FormatDate(value, "es"); got != "1 de mayo de 2026" {
			t.Errorf("FormatDate(%q) = %q", value, got)
		}
	}
}

func TestTableRowsAdvanceAndBreakPages(t *testing.T) {
	doc, err := NewPDFDoc("", "Negocio", true, nil)
	if err != nil {
		t.Fatal(err)
	}
	doc.AddPage()
	headers := []string{"Fecha", "Monto"}
	widths := []float64{ContentWidth / 2, ContentWidth / 2}
	y := drawTableHeader(doc, doc.DrawSectionHeader(MarginTop, "Pagos"), headers, widths)
	for range 60 {
		cells := []string{"1 de mayo de 2026", "$10.00"}
		before, page := y, doc.PageNo()
		y = ensureTableSpace(doc, y, cells, headers, widths)
		y = drawTableRow(doc, y, cells, widths)
		if doc.PageNo() == page && y <= before {
			t.Fatalf("row did not advance: %v -> %v", before, y)
		}
	}
	if doc.PageNo() != 2 {
		t.Errorf("pages = %d, want 2", doc.PageNo())
	}
}

// TestSampleDocuments renders every table-based document. Set PDF_SAMPLE_DIR to
// keep the files and look at them.
func TestSampleDocuments(t *testing.T) {
	text := func(s string) *string { return &s }
	event := models.Event{ServiceType: "Boda", EventDate: "2026-05-01T00:00:00Z", NumPeople: 120, TotalAmount: 11600,
		Discount: 10, DiscountType: "percent", RequiresInvoice: true, TaxRate: 16}
	profile := &models.User{BusinessName: text("Eventos de Prueba")}
	client := &models.Client{Name: "Ana López", Phone: "5550000000"}
	products := []models.EventProduct{
		{ProductName: text("Banquete completo de tres tiempos con servicio de meseros y bebidas incluidas"), Quantity: 120, UnitPrice: 85},
		{ProductName: text("Mesa de postres"), Quantity: 1, UnitPrice: 1000, Discount: 50},
	}
	extras := []models.EventExtra{{Description: "Transporte", Price: 500, IncludeInChecklist: true}}
	documents := map[string]func() ([]byte, error){
		"budget": func() ([]byte, error) {
			return GenerateBudget(BudgetData{Event: event, Client: client, Profile: profile, Products: products, Extras: extras})
		},
		"invoice": func() ([]byte, error) {
			return GenerateInvoice(InvoiceData{Event: event, Client: client, Profile: profile, Products: products, Extras: extras})
		},
		"payments": func() ([]byte, error) {
			return GeneratePaymentReport(PaymentReportData{Event: event, Client: client, Profile: profile, Payments: []models.Payment{
				{PaymentDate: "2026-04-01", PaymentMethod: "cash", Amount: 5000, Notes: text("Anticipo")},
				{PaymentDate: "2026-04-15", PaymentMethod: "transfer", Amount: 1.5},
			}})
		},
		"shopping": func() ([]byte, error) {
			return GenerateShoppingList(ShoppingListData{Event: event, Client: client, Profile: profile, Ingredients: []models.ProductIngredient{
				{IngredientName: text("Harina"), Unit: text("kg"), QuantityRequired: 12.5},
				{IngredientName: text("Velas"), Unit: text("pieza"), QuantityRequired: 300},
			}})
		},
		"checklist": func() ([]byte, error) {
			return GenerateChecklist(ChecklistData{Event: event, Client: client, Profile: profile, Products: products, Extras: extras,
				Equipment: []models.EventEquipment{{EquipmentName: text("Horno"), Quantity: 2}},
				Supplies:  []models.EventSupply{{SupplyName: text("Velas"), Unit: text("pieza"), Quantity: 300}}})
		},
		"equipment": func() ([]byte, error) {
			return GenerateEquipmentList(EquipmentListData{Event: event, Client: client, Profile: profile,
				Equipment: []models.EventEquipment{{EquipmentName: text("Horno"), Quantity: 2}}})
		},
	}
	for name, generate := range documents {
		t.Run(name, func(t *testing.T) {
			data, err := generate()
			if err != nil || len(data) == 0 {
				t.Fatalf("generate: %d bytes, %v", len(data), err)
			}
			if dir := os.Getenv("PDF_SAMPLE_DIR"); dir != "" {
				if err := os.WriteFile(filepath.Join(dir, name+".pdf"), data, 0o600); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

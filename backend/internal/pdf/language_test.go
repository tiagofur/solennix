package pdf

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/go-pdf/fpdf"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tiagofur/solennix-backend/internal/bizday"
	"github.com/tiagofur/solennix-backend/internal/models"
)

var updateGolden = flag.Bool("update-pdf-golden", false, "rewrite testdata/*.txt with the current PDF text")

const customTemplate = "[client_name] / [event_date] / [event_services_list] / [event_total_amount]"

// languageDocuments builds one document per case, together covering every label
// the package can print.
func languageDocuments(language string) map[string]func() ([]byte, error) {
	event := sampleEvent()
	event.TaxAmount = 100
	bare := models.Event{EventDate: "2026-01-02", DiscountType: "fixed", Discount: 5}
	client := sampleClient()
	profile := func(plan string, template *string) *models.User {
		p := sampleProfile()
		p.PreferredLanguage, p.Plan, p.ContractTemplate = language, plan, template
		return p
	}
	user := profile("basic", nil)
	anonymous := &models.User{PreferredLanguage: language}
	products := append(sampleProducts(), models.EventProduct{Quantity: 3, UnitPrice: 10})
	extras := []models.EventExtra{{Description: "Transporte", Price: 500, IncludeInChecklist: true}}
	equipment := []models.EventEquipment{{Quantity: 2}, {EquipmentName: strPtr("Horno"), Unit: strPtr("set"), Notes: strPtr("frágil"), Quantity: 1}}
	supplies := []models.EventSupply{{Quantity: 3}, {SupplyName: strPtr("Velas"), Unit: strPtr("pieza"), Quantity: 300}}
	var payments []models.Payment
	for _, method := range []string{"cash", "transfer", "card", "check", "other", "deposit", "credit", "crypto"} {
		payments = append(payments, models.Payment{PaymentDate: "2026-04-01", PaymentMethod: method, Amount: 100, Notes: strPtr("Anticipo")})
	}
	manyProducts := make([]models.EventProduct, 40)

	return map[string]func() ([]byte, error){
		"budget": func() ([]byte, error) {
			return GenerateBudget(BudgetData{Event: event, Client: client, Profile: user, Products: products, Extras: extras})
		},
		"budget_empty": func() ([]byte, error) { return GenerateBudget(BudgetData{Event: bare, Profile: anonymous}) },
		"budget_two_pages": func() ([]byte, error) {
			return GenerateBudget(BudgetData{Event: bare, Profile: anonymous, Products: manyProducts})
		},
		"invoice": func() ([]byte, error) {
			return GenerateInvoice(InvoiceData{Event: event, Client: client, Profile: user, Products: products, Extras: extras})
		},
		"invoice_empty": func() ([]byte, error) { return GenerateInvoice(InvoiceData{Event: bare, Profile: anonymous}) },
		"payments": func() ([]byte, error) {
			return GeneratePaymentReport(PaymentReportData{Event: event, Client: client, Profile: user, Payments: payments})
		},
		"payments_empty": func() ([]byte, error) {
			return GeneratePaymentReport(PaymentReportData{Event: bare, Profile: anonymous})
		},
		"shopping": func() ([]byte, error) {
			return GenerateShoppingList(ShoppingListData{Event: event, Client: client, Profile: user,
				Ingredients: []models.ProductIngredient{{IngredientName: strPtr("Harina"), Unit: strPtr("kg"), QuantityRequired: 12.5}}})
		},
		"shopping_empty": func() ([]byte, error) {
			return GenerateShoppingList(ShoppingListData{Event: bare, Profile: anonymous})
		},
		"checklist": func() ([]byte, error) {
			return GenerateChecklist(ChecklistData{Event: event, Client: client, Profile: user, Products: products, Extras: extras,
				Equipment: equipment, Supplies: supplies})
		},
		"equipment": func() ([]byte, error) {
			return GenerateEquipmentList(EquipmentListData{Event: event, Client: client, Profile: user, Equipment: equipment})
		},
		"equipment_empty": func() ([]byte, error) {
			return GenerateEquipmentList(EquipmentListData{Event: bare, Profile: anonymous})
		},
		"contract_custom": func() ([]byte, error) {
			return GenerateContract(ContractData{Event: event, Client: client, Profile: profile("pro", strPtr(customTemplate)), Products: products})
		},
		"contract_custom_no_client": func() ([]byte, error) {
			return GenerateContract(ContractData{Event: event, Profile: profile("pro", strPtr("Texto propio"))})
		},
		"contract_default": func() ([]byte, error) {
			return GenerateContract(ContractData{Event: event, Client: client, Profile: user, Products: products, Payments: payments})
		},
	}
}

var (
	pdfShownText  = regexp.MustCompile(`(?s)\(((?:\\.|[^\\()])*)\) ?Tj`)
	pdfTextEscape = strings.NewReplacer(`\\`, `\`, `\(`, `(`, `\)`, `)`, `\r`, "\r")
)

// shownText returns every string drawn in an uncompressed PDF, one per line.
func shownText(t *testing.T, data []byte) string {
	t.Helper()
	var out strings.Builder
	for _, match := range pdfShownText.FindAllSubmatch(data, -1) {
		raw := pdfTextEscape.Replace(string(match[1]))
		require.Zero(t, len(raw)%2, "text is not UTF-16")
		units := make([]uint16, 0, len(raw)/2)
		for i := 0; i < len(raw); i += 2 {
			units = append(units, uint16(raw[i])<<8|uint16(raw[i+1]))
		}
		out.WriteString(string(utf16.Decode(units)) + "\n")
	}
	return out.String()
}

func useUncompressedPDF(t *testing.T) {
	t.Helper()
	fpdf.SetDefaultCompression(false)
	t.Cleanup(func() { fpdf.SetDefaultCompression(true) })
}

// TestDocumentLanguage compares the text of every document with testdata/<language>.
// The Spanish files were recorded before the documents were translated.
func TestDocumentLanguage(t *testing.T) {
	useUncompressedPDF(t)
	for _, language := range []string{"es", "en"} {
		for name, generate := range languageDocuments(language) {
			t.Run(language+"/"+name, func(t *testing.T) {
				data, err := generate()
				require.NoError(t, err)
				if dir := os.Getenv("PDF_SAMPLE_DIR"); dir != "" {
					require.NoError(t, os.WriteFile(filepath.Join(dir, fmt.Sprintf("%s_%s.pdf", language, name)), data, 0o600))
				}
				got := strings.ReplaceAll(shownText(t, data), todayIn(language), "<today>")
				require.NotEmpty(t, got)
				golden := filepath.Join("testdata", language, name+".txt")
				if *updateGolden {
					require.NoError(t, os.MkdirAll(filepath.Dir(golden), 0o755))
					require.NoError(t, os.WriteFile(golden, []byte(got), 0o600))
				}
				want, err := os.ReadFile(golden)
				require.NoError(t, err)
				assert.Equal(t, string(want), got)
			})
		}
	}
}

func todayIn(language string) string { return FormatDate(bizday.Today(), language) }

func TestDocumentLocale(t *testing.T) {
	for language, want := range map[string]string{"en": "en", "en-US": "en", "es": "es", "": "es", "pt": "es"} {
		assert.Equal(t, want, DocumentLocale(&models.User{PreferredLanguage: language}), language)
	}
	assert.Equal(t, "es", DocumentLocale(nil))
	assert.Equal(t, "es", DocumentLocale(&models.User{PreferredLanguage: "en", DocumentLanguage: strPtr("es")}))
	assert.Equal(t, "en", DocumentLocale(&models.User{PreferredLanguage: "es", DocumentLanguage: strPtr("en")}))
}

// TestContractLanguageFollowsTemplate covers English accounts whose saved template
// is a copy of the Spanish default: the apps save their own copy, with small
// differences, when the user changes any contract setting.
func TestContractLanguageFollowsTemplate(t *testing.T) {
	useUncompressedPDF(t)
	webCopy := strings.Replace(DefaultContractTemplate, "Servicios contratados", "Servicio contratados", 1)
	androidCopy := strings.Replace(webCopy, "] días de", "] dias de", 1)
	require.NotEqual(t, webCopy, androidCopy)
	lastClause := DefaultContractTemplate[strings.Index(DefaultContractTemplate, "Novena."):]

	tests := []struct{ name, template, title string }{
		{"ios copy", DefaultContractTemplate, "Contrato de Servicios"},
		{"web copy", webCopy, "Contrato de Servicios"},
		{"android copy", androidCopy, "Contrato de Servicios"},
		{"windows line endings", strings.ReplaceAll(webCopy, "\n", "\r\n"), "Contrato de Servicios"},
		{"canonical tokens and bold", strings.ReplaceAll(strings.ReplaceAll(webCopy, "[Tipo de servicio]", "[event_service_type]"), "Primera.", "**Primera.**"), "Contrato de Servicios"},
		{"mostly rewritten", "Cláusula propia.\n\n" + lastClause, "Contrato de Servicios"},
		{"own English text", "The Client, [client_name], agrees to pay [event_total_amount] on [event_date].", "Service Agreement"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			profile := sampleProfile()
			profile.PreferredLanguage, profile.Plan, profile.ContractTemplate = "en", "pro", &tt.template
			data, err := GenerateContract(ContractData{Event: sampleEvent(), Client: sampleClient(), Profile: profile})
			require.NoError(t, err)

			text := shownText(t, data)
			assert.Contains(t, text, tt.title)
			if tt.title == "Service Agreement" {
				assert.Contains(t, text, "SERVICE PROVIDER")
				assert.Contains(t, text, "June 15, 2026")
				return
			}
			assert.Contains(t, text, "EL PROVEEDOR")
			assert.NotContains(t, text, "June")
			assert.NotContains(t, text, "Agreement")
		})
	}
}

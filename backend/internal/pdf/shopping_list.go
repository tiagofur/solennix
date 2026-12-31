package pdf

import (
	"fmt"

	"github.com/tiagofur/solennix-backend/internal/models"
)

// ShoppingListData holds all data needed to generate a Shopping List PDF.
// Ingredients holds the event supplies plus the recipe ingredients of its products,
// with their inventory names and units.
type ShoppingListData struct {
	Event       models.Event
	Client      *models.Client
	Profile     *models.User
	Ingredients []models.ProductIngredient // supply/ingredient items to bring
	LogoBytes   []byte
}

// GenerateShoppingList creates a Lista de Insumos PDF and returns the raw bytes.
func GenerateShoppingList(data ShoppingListData) ([]byte, error) {
	showName := data.Profile.ShowBusinessNameInPdf == nil || *data.Profile.ShowBusinessNameInPdf
	businessName := ""
	if data.Profile.BusinessName != nil {
		businessName = *data.Profile.BusinessName
	}
	brandColor := ""
	if data.Profile.BrandColor != nil {
		brandColor = *data.Profile.BrandColor
	}

	doc, err := NewPDFDoc(brandColor, businessName, showName, data.LogoBytes)
	if err != nil {
		return nil, fmt.Errorf("create PDF: %w", err)
	}
	doc.Locale = DocumentLocale(data.Profile)

	doc.AddPage()
	y := doc.DrawHeader(doc.t(titleShoppingList))

	// ── Event Info ──
	clientName := doc.t(labelNotAvailable)
	if data.Client != nil {
		clientName = data.Client.Name
	}
	leftItems := [][2]string{
		{doc.t(labelClient), clientName},
		{doc.t(labelEvent), data.Event.ServiceType},
	}
	rightItems := [][2]string{
		{doc.t(labelDate), FormatDate(data.Event.EventDate, doc.Locale)},
		{doc.t(labelGuests), fmt.Sprintf("%d", data.Event.NumPeople)},
	}
	y = doc.DrawInfoGrid(y, leftItems, rightItems)
	y += 5

	// ── Ingredients Table ──
	y = doc.DrawSectionHeader(y, doc.t(labelSuppliesNeeded))

	colWidths := []float64{ContentWidth * 0.50, ContentWidth * 0.25, ContentWidth * 0.25}
	headers := []string{doc.t(labelIngredientSupply), doc.t(labelQuantity), doc.t(labelUnit)}
	y = drawTableHeader(doc, y, headers, colWidths, 2)

	if len(data.Ingredients) > 0 {
		for _, ing := range data.Ingredients {
			name := "—"
			if ing.IngredientName != nil {
				name = *ing.IngredientName
			}
			unit := "—"
			if ing.Unit != nil {
				unit = *ing.Unit
			}

			cells := []string{
				name,
				fmt.Sprintf("%.2f", ing.QuantityRequired),
				unit,
			}
			y = ensureTableSpace(doc, y, cells, headers, colWidths, 2)
			y = drawTableRow(doc, y, cells, colWidths)
		}
	} else {
		doc.SetFont(FontDejaVuSans, "", 9)
		doc.SetTextColorSecondary()
		doc.Text(MarginLeft, y, doc.t(labelNoSuppliesInEvent))
		y += 8
	}

	doc.DrawFooterText(doc.t(labelGeneratedBy))
	return doc.Output()
}

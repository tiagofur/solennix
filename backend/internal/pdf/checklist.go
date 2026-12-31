package pdf

import (
	"fmt"

	"github.com/tiagofur/solennix-backend/internal/models"
)

// ChecklistData holds all data needed to generate a Checklist PDF.
type ChecklistData struct {
	Event     models.Event
	Client    *models.Client
	Profile   *models.User
	Products  []models.EventProduct
	Extras    []models.EventExtra
	Equipment []models.EventEquipment // items to bring (type = equipment)
	Supplies  []models.EventSupply    // consumables to prepare
	LogoBytes []byte
}

// GenerateChecklist creates a Checklist de Carga PDF and returns the raw bytes.
func GenerateChecklist(data ChecklistData) ([]byte, error) {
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
	y := doc.DrawHeader(doc.t(titleChecklist))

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

	// ── Productos y Servicios ──
	if len(data.Products) > 0 || len(data.Extras) > 0 {
		y = doc.DrawSectionHeader(y, doc.t(labelProductsServices))
		colW := []float64{ContentWidth * 0.07, ContentWidth * 0.63, ContentWidth * 0.30}
		headers := []string{"✓", doc.t(labelDescription), doc.t(labelQuantity)}
		y = drawTableHeader(doc, y, headers, colW, 1)

		for _, p := range data.Products {
			name := doc.t(labelProduct)
			if p.ProductName != nil {
				name = *p.ProductName
			}
			cells := []string{"☐", name, fmt.Sprintf("%.0f", p.Quantity)}
			y = ensureTableSpace(doc, y, cells, headers, colW, 1)
			y = drawTableRow(doc, y, cells, colW)
		}
		for _, e := range data.Extras {
			if e.IncludeInChecklist {
				cells := []string{"☐", e.Description, "1"}
				y = ensureTableSpace(doc, y, cells, headers, colW, 1)
				y = drawTableRow(doc, y, cells, colW)
			}
		}
		y += 3
	}

	// ── Equipo ──
	if len(data.Equipment) > 0 {
		y = doc.EnsureSpace(y, 20)
		y = doc.DrawSectionHeader(y, doc.t(labelEquipment))
		colW := []float64{ContentWidth * 0.07, ContentWidth * 0.63, ContentWidth * 0.30}
		headers := []string{"✓", doc.t(labelItem), doc.t(labelQuantity)}
		y = drawTableHeader(doc, y, headers, colW, 1)

		for _, eq := range data.Equipment {
			name := doc.t(labelEquipment)
			if eq.EquipmentName != nil {
				name = *eq.EquipmentName
			}
			cells := []string{"☐", name, fmt.Sprintf("%d", eq.Quantity)}
			y = ensureTableSpace(doc, y, cells, headers, colW, 1)
			y = drawTableRow(doc, y, cells, colW)
		}
		y += 3
	}

	// ── Insumos ──
	if len(data.Supplies) > 0 {
		y = doc.EnsureSpace(y, 20)
		y = doc.DrawSectionHeader(y, doc.t(labelSupplies))
		colW := []float64{ContentWidth * 0.07, ContentWidth * 0.63, ContentWidth * 0.30}
		headers := []string{"✓", doc.t(labelSupply), doc.t(labelQuantityAndUnit)}
		y = drawTableHeader(doc, y, headers, colW, 1)

		for _, s := range data.Supplies {
			name := doc.t(labelSupply)
			if s.SupplyName != nil {
				name = *s.SupplyName
			}
			unit := ""
			if s.Unit != nil {
				unit = " " + *s.Unit
			}
			cells := []string{"☐", name, fmt.Sprintf("%.2f%s", s.Quantity, unit)}
			y = ensureTableSpace(doc, y, cells, headers, colW, 1)
			y = drawTableRow(doc, y, cells, colW)
		}
	}

	doc.DrawFooterText(doc.t(labelGeneratedBy))
	return doc.Output()
}

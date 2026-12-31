package pdf

import (
	"fmt"

	"github.com/tiagofur/solennix-backend/internal/models"
)

// EquipmentListData holds all data needed to generate an Equipment List PDF.
type EquipmentListData struct {
	Event     models.Event
	Client    *models.Client
	Profile   *models.User
	Equipment []models.EventEquipment
	LogoBytes []byte
}

// GenerateEquipmentList creates a Lista de Equipo PDF and returns the raw bytes.
func GenerateEquipmentList(data EquipmentListData) ([]byte, error) {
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
	y := doc.DrawHeader(doc.t(titleEquipmentList))

	// ── Event Info ──
	clientName := doc.t(labelNotAvailable)
	if data.Client != nil {
		clientName = data.Client.Name
	}
	leftItems := [][2]string{
		{doc.t(labelClient), clientName},
		{doc.t(labelEvent), data.Event.ServiceType},
	}

	location := doc.t(labelToBeDefined)
	if data.Event.Location != nil && *data.Event.Location != "" {
		location = *data.Event.Location
	}
	rightItems := [][2]string{
		{doc.t(labelDate), FormatDate(data.Event.EventDate, doc.Locale)},
		{doc.t(labelPlace), location},
	}
	y = doc.DrawInfoGrid(y, leftItems, rightItems)
	y += 5

	// ── Equipment Table ──
	y = doc.DrawSectionHeader(y, doc.t(labelEquipmentToBring))

	colWidths := []float64{ContentWidth * 0.07, ContentWidth * 0.53, ContentWidth * 0.20, ContentWidth * 0.20}
	headers := []string{"✓", doc.t(labelItem), doc.t(labelQuantityShort), doc.t(labelUnit)}
	y = drawTableHeader(doc, y, headers, colWidths, 1, 3)

	if len(data.Equipment) > 0 {
		for _, eq := range data.Equipment {
			name := doc.t(labelEquipment)
			if eq.EquipmentName != nil {
				name = *eq.EquipmentName
			}
			unit := doc.t(labelPieceUnit)
			if eq.Unit != nil && *eq.Unit != "" {
				unit = *eq.Unit
			}

			notes := ""
			if eq.Notes != nil && *eq.Notes != "" {
				notes = " (" + *eq.Notes + ")"
			}

			cells := []string{
				"☐",
				name + notes,
				fmt.Sprintf("%d", eq.Quantity),
				unit,
			}
			y = ensureTableSpace(doc, y, cells, headers, colWidths, 1, 3)
			y = drawTableRow(doc, y, cells, colWidths)
		}
	} else {
		doc.SetFont(FontDejaVuSans, "", 9)
		doc.SetTextColorSecondary()
		doc.Text(MarginLeft, y, doc.t(labelNoEquipment))
		y += 8
	}

	doc.DrawFooterText(doc.t(labelGeneratedBy))
	return doc.Output()
}

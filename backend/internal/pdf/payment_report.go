package pdf

import (
	"fmt"

	"github.com/tiagofur/solennix-backend/internal/models"
)

// PaymentReportData holds all data needed to generate a Payment Report PDF.
type PaymentReportData struct {
	Event     models.Event
	Client    *models.Client
	Profile   *models.User
	Payments  []models.Payment
	LogoBytes []byte
}

// GeneratePaymentReport creates a Reporte de Pagos PDF and returns the raw bytes.
func GeneratePaymentReport(data PaymentReportData) ([]byte, error) {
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
	y := doc.DrawHeader(doc.t(titlePaymentReport))

	// ── Client + Event Info Grid ──
	clientName := doc.t(labelNotAvailable)
	if data.Client != nil {
		clientName = data.Client.Name
	}

	eventDate := FormatDate(data.Event.EventDate, doc.Locale)

	leftItems := [][2]string{
		{doc.t(labelClient), clientName},
		{doc.t(labelEvent), data.Event.ServiceType},
	}
	rightItems := [][2]string{
		{doc.t(labelDate), eventDate},
		{doc.t(labelEventTotal), FormatCurrency(data.Event.TotalAmount)},
	}
	y = doc.DrawInfoGrid(y, leftItems, rightItems)
	y += 5

	// ── Payments Table ──
	// 4 columns: Date | Method | Note | Amount
	colWidths := []float64{ContentWidth * 0.20, ContentWidth * 0.25, ContentWidth * 0.30, ContentWidth * 0.25}
	headers := []string{doc.t(labelDate), doc.t(labelMethod), doc.t(labelNote), doc.t(labelAmount)}
	y = drawTableHeader(doc, y, headers, colWidths, 1, 2)

	if len(data.Payments) > 0 {
		for _, p := range data.Payments {
			note := "-"
			if p.Notes != nil && *p.Notes != "" {
				note = *p.Notes
			}

			cells := []string{
				FormatDate(p.PaymentDate, doc.Locale),
				PaymentMethodLabel(p.PaymentMethod, doc.Locale),
				note,
				FormatCurrency(p.Amount),
			}
			y = ensureTableSpace(doc, y, cells, headers, colWidths, 1, 2)
			y = drawTableRow(doc, y, cells, colWidths)
		}
	} else {
		doc.SetFont(FontDejaVuSans, "", 9)
		doc.SetTextColorSecondary()
		doc.Text(MarginLeft, y, doc.t(labelNoPayments))
		y += 15
	}

	y += 12

	// ── Summary ──
	totalPaid := 0.0
	for _, p := range data.Payments {
		totalPaid += p.Amount
	}
	balance := data.Event.TotalAmount - totalPaid

	doc.SetFont(FontDejaVuSans, "", 10)
	doc.SetTextColorDefault()

	// Total Pagado (right-aligned)
	paidLabel := doc.t(labelTotalPaid) + ": " + FormatCurrency(totalPaid)
	paidW := doc.GetStringWidth(paidLabel)
	doc.Text(PageWidth-MarginRight-paidW, y, paidLabel)
	y += 8

	// Balance
	doc.SetFont(FontDejaVuSansBold, "", 11)
	if balance > 0 {
		doc.SetTextColor(180, 0, 0) // red
		balLabel := doc.t(labelBalanceDue) + ": " + FormatCurrency(balance)
		balW := doc.GetStringWidth(balLabel)
		doc.Text(PageWidth-MarginRight-balW, y, balLabel)
	} else {
		doc.SetTextColor(0, 150, 0) // green
		balLabel := doc.t(labelCreditOrSettle) + ": " + FormatCurrency(-balance)
		balW := doc.GetStringWidth(balLabel)
		doc.Text(PageWidth-MarginRight-balW, y, balLabel)
	}
	doc.SetTextColorDefault()
	y += 15

	// ── Signature Line ──
	signY := PageHeight - 40
	signCenterX := PageWidth / 2

	doc.SetDrawColor(180, 180, 180)
	doc.SetLineWidth(0.3)
	doc.Line(signCenterX-35, signY, signCenterX+35, signY)

	doc.SetFont(FontDejaVuSans, "", 8)
	doc.SetTextColorSecondary()
	signLabel := doc.t(labelReceivedBy)
	if data.Profile.BusinessName != nil && *data.Profile.BusinessName != "" {
		signLabel = *data.Profile.BusinessName
	}
	labelW := doc.GetStringWidth(signLabel)
	doc.Text(signCenterX-labelW/2, signY+5, signLabel)

	return doc.Output()
}

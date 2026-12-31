package pdf

import (
	"fmt"
	"strings"

	"github.com/tiagofur/solennix-backend/internal/i18n"
	"github.com/tiagofur/solennix-backend/internal/models"
)

// DefaultContractTemplate is the server-owned fallback used for all free users
// and for paid users who have not saved a custom contract template.
const DefaultContractTemplate = `1. El Proveedor es una empresa dedicada a [Tipo de servicio], [Nombre comercial del proveedor], y cuenta con la capacidad para la prestación de dicho servicio.
2. El Cliente: [Nombre del cliente] desea contratar los servicios del Proveedor para el evento que se llevará a cabo el [Fecha del evento], en [Lugar del evento].
3. Servicios contratados: [Servicios del evento]

Por lo tanto, las partes acuerdan las siguientes cláusulas:

CLÁUSULAS:
Primera. Objeto del Contrato
El Proveedor se compromete a prestar los servicios de [Tipo de servicio] para [Número de personas] personas.

Segunda. Horarios de Servicio
El servicio será prestado en el evento en un horario de [Horario del evento].

Tercera. Costo Total/Anticipo
El costo total del servicio contratado será de [Monto total del evento] con un anticipo de [Total pagado].

Cuarta. Condiciones de Pago
El Cliente deberá cubrir un anticipo del [Porcentaje de anticipo]% para reservar la fecha. El resto deberá liquidarse antes del inicio del evento.

Quinta. Condiciones del Servicio
El Cliente se compromete a facilitar un espacio adecuado para la instalación del equipo necesario, que deberá contar con una superficie plana y conexión de luz.

Sexta. Cancelaciones y Reembolsos
En caso de cancelación por parte del Cliente con menos de [Días de cancelación] días de anticipación, no se realizará reembolso del apartado.
Cuando la cancelación se realice dentro del plazo permitido, se reembolsará el [Porcentaje de reembolso]% del apartado.

Octava. Jurisdicción
Para cualquier disputa derivada de este contrato, las partes se someten a la jurisdicción de los tribunales competentes de [Ciudad del contrato].

Novena. Modificaciones
Cualquier modificación a este contrato deberá ser acordada por ambas partes por escrito.

Firmas:
Proveedor: [Nombre del proveedor]
Cliente: [Nombre del cliente]`

// ContractData holds all data needed to generate a Contract PDF.
type ContractData struct {
	Event     models.Event
	Client    *models.Client
	Profile   *models.User
	Products  []models.EventProduct
	Extras    []models.EventExtra
	Payments  []models.Payment
	LogoBytes []byte
}

func stripLegacySignatureSection(text string) string {
	lower := strings.ToLower(text)
	markers := []string{
		"\n\nfirmas:",
		"\nfirmas:",
		"\n\nfirmas :",
		"\nfirmas :",
	}

	cut := len(text)
	for _, marker := range markers {
		idx := strings.Index(lower, marker)
		if idx >= 0 && idx < cut {
			cut = idx
		}
	}

	return strings.TrimSpace(text[:cut])
}

func normalizeTemplatePlan(plan string) string {
	switch strings.ToLower(strings.TrimSpace(plan)) {
	case "gratis", "free", "basic", "plan_basic":
		return "basic"
	case "pro", "plan_pro", "premium":
		return "pro"
	case "business", "plan_business":
		return "business"
	default:
		return strings.ToLower(strings.TrimSpace(plan))
	}
}

func CanUseCustomContractTemplate(plan string) bool {
	switch normalizeTemplatePlan(plan) {
	case "pro", "business", "premium", "enterprise":
		return true
	default:
		return false
	}
}

func effectiveContractTemplate(profile *models.User) string {
	if profile == nil || !CanUseCustomContractTemplate(profile.Plan) || profile.ContractTemplate == nil {
		return DefaultContractTemplate
	}

	template := strings.TrimSpace(*profile.ContractTemplate)
	if template == "" {
		return DefaultContractTemplate
	}
	return template
}

// contractLocale returns the language of the contract's fixed texts and dates.
// The default template only exists in Spanish, so a contract that keeps any of
// its clauses stays in Spanish as a whole instead of mixing two languages.
func contractLocale(template string, profile *models.User) string {
	if keepsDefaultClause(template) {
		return i18n.DefaultLocale
	}
	return DocumentLocale(profile)
}

// keepsDefaultClause reports whether a template still has a sentence of the
// default one. The apps save their own copies of the default, which differ in
// small details, and users edit them, so comparing the whole text is not enough.
func keepsDefaultClause(template string) bool {
	const minClauseLength = 40 // skips headings, which are too short to identify the template
	text := comparableTemplate(template)
	for _, line := range strings.Split(DefaultContractTemplate, "\n") {
		clause := comparableTemplate(line)
		if len(clause) >= minClauseLength && strings.Contains(text, clause) {
			return true
		}
	}
	return false
}

// comparableTemplate removes the differences that do not change the wording:
// token style, bold and italic marks, accents, case and spacing.
func comparableTemplate(template string) string {
	text := tokenRegex.ReplaceAllStringFunc(template, func(match string) string {
		if canonical := resolveCanonicalToken(match[1 : len(match)-1]); canonical != "" {
			return "[" + canonical + "]"
		}
		return match
	})
	return normalizeToken(strings.ReplaceAll(text, "*", ""))
}

// resolveContractBody fills the contract template and returns its text and language.
func resolveContractBody(data ContractData) (string, string) {
	// Use the same item-based total as the quote PDF.
	financialEvent := data.Event
	if len(data.Products) > 0 || len(data.Extras) > 0 {
		fs := ComputeFinancialSummaryFromItems(data.Event, data.Products, data.Extras, 0)
		financialEvent.TotalAmount = fs.TotalAmount
		financialEvent.TaxAmount = fs.TaxAmount
	}

	resolve := func(template string) (string, string) {
		locale := contractLocale(template, data.Profile)
		text := ResolveTokens(template, TokenData{
			Event:    financialEvent,
			Client:   data.Client,
			Profile:  data.Profile,
			Products: data.Products,
			Payments: data.Payments,
			Locale:   locale,
		})
		return stripLegacySignatureSection(text), locale
	}

	body, locale := resolve(effectiveContractTemplate(data.Profile))
	if body == "" {
		body, locale = resolve(DefaultContractTemplate)
	}
	return body, locale
}

// GenerateContract creates a Contrato PDF by resolving template tokens and
// rendering the filled text. Returns the raw bytes.
func GenerateContract(data ContractData) ([]byte, error) {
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

	body, locale := resolveContractBody(data)
	doc.Locale = locale

	doc.AddPage()
	y := doc.DrawHeader(doc.t(titleContract))

	providerName := data.Profile.Name
	if data.Profile.BusinessName != nil && *data.Profile.BusinessName != "" {
		providerName = *data.Profile.BusinessName
	}
	clientName := doc.t(labelClientRole)
	if data.Client != nil && data.Client.Name != "" {
		clientName = data.Client.Name
	}

	// ── Render contract body ──
	doc.SetFont(FontDejaVuSans, "", 9)
	doc.SetTextColorDefault()
	lineH := 5.0
	paragraphs := strings.Split(body, "\n\n")
	for _, paragraph := range paragraphs {
		trimmed := strings.TrimSpace(paragraph)
		if trimmed == "" {
			continue
		}

		approxHeight := float64(strings.Count(trimmed, "\n")+1) * lineH
		if y+approxHeight > PageHeight-60 {
			doc.AddPage()
			y = MarginTop
		}

		doc.SetXY(MarginLeft, y)
		doc.MultiCell(ContentWidth, lineH, trimmed, "", "L", false)
		y = doc.GetY() + 2
	}

	signY := y + 20
	minSignY := PageHeight - 40
	if signY < minSignY {
		signY = minSignY
	}
	if signY > PageHeight-15 {
		doc.AddPage()
		signY = 40
	}

	leftStartX := 20.0
	leftEndX := 80.0
	rightStartX := 130.0
	rightEndX := 190.0
	leftCenterX := (leftStartX + leftEndX) / 2
	rightCenterX := (rightStartX + rightEndX) / 2

	doc.SetDrawColor(180, 180, 180)
	doc.SetLineWidth(0.3)
	doc.Line(leftStartX, signY, leftEndX, signY)
	doc.Line(rightStartX, signY, rightEndX, signY)

	doc.SetFont(FontDejaVuSans, "", 8)
	doc.SetTextColorDefault()
	providerRoleW := doc.GetStringWidth(doc.t(labelProviderRole))
	clientRoleW := doc.GetStringWidth(doc.t(labelClientRole))
	doc.Text(leftCenterX-providerRoleW/2, signY+5, doc.t(labelProviderRole))
	doc.Text(rightCenterX-clientRoleW/2, signY+5, doc.t(labelClientRole))

	doc.SetXY(leftStartX, signY+8)
	doc.MultiCell(leftEndX-leftStartX, 4, providerName, "", "C", false)
	doc.SetXY(rightStartX, signY+8)
	doc.MultiCell(rightEndX-rightStartX, 4, clientName, "", "C", false)

	return doc.Output()
}

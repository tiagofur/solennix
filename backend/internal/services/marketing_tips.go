package services

import (
	"fmt"
	"html"
)

// weeklyTip is one entry of the Friday tips email. Each tip points at one
// concrete feature with a single, specific action.
type weeklyTip struct {
	TitleES, BodyES string
	TitleEN, BodyEN string
}

// weeklyTips rotates by ISO week (see SendMarketingEmails). Add entries freely;
// order is the rotation order.
var weeklyTips = []weeklyTip{
	{
		TitleES: "Entérate cuando tu cliente mira tu propuesta",
		BodyES:  "Comparte el portal del evento por WhatsApp desde el detalle del evento. Te avisamos en el momento en que tu cliente lo abre, para que le escribas cuando está pensando en ti.",
		TitleEN: "Know when your client looks at your proposal",
		BodyEN:  "Share the event portal on WhatsApp from the event detail. We'll let you know the moment your client opens it, so you can follow up while you're top of mind.",
	},
	{
		TitleES: "Cotiza en 2 minutos",
		BodyES:  "Con Cotización rápida armas un presupuesto sin crear el evento completo. Cuando el cliente confirma, lo conviertes en evento con un toque.",
		TitleEN: "Quote in 2 minutes",
		BodyEN:  "Quick quote lets you build an estimate without creating the full event. When the client confirms, turn it into an event in one tap.",
	},
	{
		TitleES: "Nunca más un pago perdido",
		BodyES:  "Registra cada anticipo en el evento. El panel te muestra cuánto te deben esta semana y el portal le muestra al cliente su saldo pendiente.",
		TitleEN: "Never lose track of a payment",
		BodyEN:  "Record every deposit on the event. The dashboard shows what you're owed this week and the portal shows your client their remaining balance.",
	},
	{
		TitleES: "Tu catálogo trabaja por ti",
		BodyES:  "Carga tus paquetes más vendidos una sola vez. La próxima cotización la armas eligiendo productos, con IVA y descuentos calculados solos.",
		TitleEN: "Let your catalog do the work",
		BodyEN:  "Load your best-selling packages once. Your next quote is just picking products, with tax and discounts calculated for you.",
	},
	{
		TitleES: "Evita prometer el mismo equipo dos veces",
		BodyES:  "Asigna mobiliario y equipo del inventario a cada evento: Solennix te avisa si ya está comprometido en otro evento ese día.",
		TitleEN: "Never promise the same equipment twice",
		BodyEN:  "Assign furniture and equipment from inventory to each event: Solennix warns you if it's already booked for another event that day.",
	},
	{
		TitleES: "Recibe consultas mientras duermes",
		BodyES:  "Activa tu perfil público y comparte el link de solicitud en tu Instagram o WhatsApp Business. Las consultas llegan ordenadas a tu bandeja.",
		TitleEN: "Get inquiries while you sleep",
		BodyEN:  "Turn on your public profile and share your request link on Instagram or WhatsApp Business. Inquiries land neatly in your inbox.",
	},
	{
		TitleES: "Tu semana en 30 segundos",
		BodyES:  "Agrega el widget de Solennix a la pantalla de inicio de tu celular: próximos eventos y cobros pendientes sin abrir la app.",
		TitleEN: "Your week in 30 seconds",
		BodyEN:  "Add the Solennix widget to your phone's home screen: upcoming events and pending payments without opening the app.",
	},
	{
		TitleES: "Reseñas que venden",
		BodyES:  "48 horas después de cada evento le pedimos una reseña a tu cliente. Las mejores aparecen en tu perfil público y te ayudan a cerrar la próxima venta.",
		TitleEN: "Reviews that sell",
		BodyEN:  "48 hours after each event we ask your client for a review. The best ones show on your public profile and help close your next sale.",
	},
}

// weeklyTipHTML renders the tip for the given ISO week in the user's language.
func weeklyTipHTML(locale string, isoWeek int) string {
	if len(weeklyTips) == 0 {
		return ""
	}
	idx := isoWeek % len(weeklyTips)
	if idx < 0 {
		idx += len(weeklyTips)
	}
	tip := weeklyTips[idx]
	label, title, body := "💡 Tip de la semana", tip.TitleES, tip.BodyES
	if locale == "en" {
		label, title, body = "💡 Tip of the week", tip.TitleEN, tip.BodyEN
	}
	return fmt.Sprintf(`
	<div class="highlight">
		<p style="margin: 0;"><strong>%s: %s</strong></p>
		<p style="margin: 8px 0 0 0;">%s</p>
	</div>
	`, label, html.EscapeString(title), html.EscapeString(body))
}

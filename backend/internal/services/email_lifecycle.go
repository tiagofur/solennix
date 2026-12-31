package services

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"

	"github.com/google/uuid"
	"github.com/tiagofur/solennix-backend/internal/i18n"
)

// Lifecycle emails (retention): activation drip for new accounts that have not
// created anything yet, re-engagement for active accounts that went quiet, and
// the "your client opened the portal" fallback when no push could be sent.

// LifecycleUnsubscribeToken derives the one-click unsubscribe token for a user.
// It is an HMAC of the user id keyed with the server secret, so it needs no
// storage and cannot be forged for another user.
func LifecycleUnsubscribeToken(secret string, userID uuid.UUID) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("lifecycle-unsubscribe:" + userID.String()))
	return hex.EncodeToString(mac.Sum(nil))[:40]
}

// VerifyLifecycleUnsubscribeToken checks a token in constant time.
func VerifyLifecycleUnsubscribeToken(secret string, userID uuid.UUID, token string) bool {
	expected := LifecycleUnsubscribeToken(secret, userID)
	return hmac.Equal([]byte(expected), []byte(token))
}

func (s *EmailService) lifecycleUnsubscribeLink(userID uuid.UUID) string {
	q := url.Values{}
	q.Set("u", userID.String())
	q.Set("t", LifecycleUnsubscribeToken(s.cfg.JWTSecret, userID))
	return fmt.Sprintf("%s/email/unsubscribe?%s", s.cfg.FrontendURL, q.Encode())
}

// ActivationStep identifies one email of the activation drip.
type ActivationStep int

const (
	ActivationStepFirstQuote ActivationStep = 1 // day 1
	ActivationStepShareLink  ActivationStep = 2 // day 3
	ActivationStepNeedHelp   ActivationStep = 3 // day 7
)

// SendActivationLocalized sends one step of the activation drip.
func (s *EmailService) SendActivationLocalized(email, userName, locale string, userID uuid.UUID, step ActivationStep) error {
	lang := i18n.NormalizeLocale(locale)
	var bodyTpl, subjectKey, ctaPath string
	switch step {
	case ActivationStepFirstQuote:
		bodyTpl, subjectKey, ctaPath = pick(lang, activationFirstQuoteES, activationFirstQuoteEN), "email.activation.first_quote.subject", "/cotizacion-rapida"
	case ActivationStepShareLink:
		bodyTpl, subjectKey, ctaPath = pick(lang, activationShareLinkES, activationShareLinkEN), "email.activation.share_link.subject", "/events/new"
	case ActivationStepNeedHelp:
		bodyTpl, subjectKey, ctaPath = pick(lang, activationNeedHelpES, activationNeedHelpEN), "email.activation.need_help.subject", "/help"
	default:
		return fmt.Errorf("unknown activation step %d", step)
	}
	body := s.renderTemplate(bodyTpl+pick(lang, unsubscribeLineES, unsubscribeLineEN), map[string]any{
		"UserName":        userName,
		"CTALink":         s.cfg.FrontendURL + ctaPath,
		"DashboardLink":   s.cfg.FrontendURL + "/dashboard",
		"UnsubscribeLink": s.lifecycleUnsubscribeLink(userID),
	})
	return s.sendEmail(email, i18n.T(lang, subjectKey), body)
}

// SendReengagementLocalized nudges an organizer who went quiet, using their own
// numbers (upcoming events, open quotes) instead of a generic message.
func (s *EmailService) SendReengagementLocalized(email, userName, locale string, userID uuid.UUID, upcoming, openQuotes int) error {
	lang := i18n.NormalizeLocale(locale)
	subjectKey := "email.reengagement.generic.subject"
	if upcoming > 0 || openQuotes > 0 {
		subjectKey = "email.reengagement.pending.subject"
	}
	body := s.renderTemplate(pick(lang, reengagementES, reengagementEN)+pick(lang, unsubscribeLineES, unsubscribeLineEN), map[string]any{
		"UserName":        userName,
		"Upcoming":        upcoming,
		"OpenQuotes":      openQuotes,
		"HasPending":      upcoming > 0 || openQuotes > 0,
		"DashboardLink":   s.cfg.FrontendURL + "/dashboard",
		"QuickQuoteLink":  s.cfg.FrontendURL + "/cotizacion-rapida",
		"UnsubscribeLink": s.lifecycleUnsubscribeLink(userID),
	})
	return s.sendEmail(email, i18n.T(lang, subjectKey), body)
}

// SendVerificationReminderLocalized reminds an email/password signup that
// never verified their address (and so cannot log in) with a fresh link.
// final marks the last reminder of the sequence.
func (s *EmailService) SendVerificationReminderLocalized(email, userName, locale string, userID uuid.UUID, token string, final bool) error {
	lang := i18n.NormalizeLocale(locale)
	subjectKey := "email.verification_reminder.subject"
	if final {
		subjectKey = "email.verification_reminder.final_subject"
	}
	q := url.Values{}
	q.Set("token", token)
	body := s.renderTemplate(pick(lang, verificationReminderES, verificationReminderEN)+pick(lang, unsubscribeLineES, unsubscribeLineEN), map[string]any{
		"UserName":        userName,
		"VerifyLink":      fmt.Sprintf("%s/verify-email?%s", s.cfg.FrontendURL, q.Encode()),
		"LoginLink":       s.cfg.FrontendURL + "/login",
		"UnsubscribeLink": s.lifecycleUnsubscribeLink(userID),
	})
	return s.sendEmail(email, i18n.T(lang, subjectKey), body)
}

// SendPortalViewedLocalized tells the organizer their client opened the event
// portal. Used only when no push notification could be delivered.
func (s *EmailService) SendPortalViewedLocalized(email, userName, locale, clientName, eventLabel, eventDate string, eventID uuid.UUID) error {
	lang := i18n.NormalizeLocale(locale)
	if clientName == "" {
		clientName = pick(lang, "Tu cliente", "Your client")
	}
	body := s.renderTemplate(pick(lang, portalViewedES, portalViewedEN), map[string]any{
		"UserName":   userName,
		"ClientName": clientName,
		"EventLabel": eventLabel,
		"EventDate":  eventDate,
		"EventLink":  fmt.Sprintf("%s/events/%s/summary", s.cfg.FrontendURL, eventID.String()),
	})
	return s.sendEmail(email, fmt.Sprintf(i18n.T(lang, "email.portal_viewed.subject"), clientName), body)
}

func pick(lang, es, en string) string {
	if lang == "en" {
		return en
	}
	return es
}

// ---------------------------------------------------------------------------
// Templates
// ---------------------------------------------------------------------------

const unsubscribeLineES = `
<p style="font-size: 12px; color: #9ca3af; text-align: center; margin-top: 30px;">¿No quieres recibir estos consejos? <a href="{{.UnsubscribeLink}}" style="color: #9ca3af;">Dejar de recibirlos</a></p>`

const unsubscribeLineEN = `
<p style="font-size: 12px; color: #9ca3af; text-align: center; margin-top: 30px;">Don't want these tips? <a href="{{.UnsubscribeLink}}" style="color: #9ca3af;">Unsubscribe</a></p>`

const activationFirstQuoteES = `
<h2>Tu primera cotización en 2 minutos</h2>
<p>Hola {{.UserName}},</p>
<p>La forma más rápida de ver si Solennix te sirve es mandarle una cotización a un cliente real. No hace falta cargar todo tu catálogo antes:</p>
<div class="highlight">
	<p style="margin: 0;">1. Abre <strong>Cotización rápida</strong>.</p>
	<p style="margin: 6px 0 0 0;">2. Agrega los servicios y el precio.</p>
	<p style="margin: 6px 0 0 0;">3. Descarga el PDF o compártelo por WhatsApp.</p>
</div>
<div style="text-align: center;">
	<a href="{{.CTALink}}" class="button">Crear mi primera cotización</a>
</div>`

const activationFirstQuoteEN = `
<h2>Your first quote in 2 minutes</h2>
<p>Hi {{.UserName}},</p>
<p>The fastest way to see if Solennix works for you is to send a quote to a real client. You don't need to load your whole catalog first:</p>
<div class="highlight">
	<p style="margin: 0;">1. Open <strong>Quick quote</strong>.</p>
	<p style="margin: 6px 0 0 0;">2. Add your services and prices.</p>
	<p style="margin: 6px 0 0 0;">3. Download the PDF or share it on WhatsApp.</p>
</div>
<div style="text-align: center;">
	<a href="{{.CTALink}}" class="button">Create my first quote</a>
</div>`

const activationShareLinkES = `
<h2>Entérate cuando tu cliente mira tu propuesta</h2>
<p>Hola {{.UserName}},</p>
<p>Cuando creas un evento en Solennix puedes compartirle a tu cliente un portal con el resumen, los montos y lo que falta pagar.</p>
<div class="highlight">
	<p style="margin: 0;"><strong>Lo mejor:</strong> te avisamos en el momento en que tu cliente lo abre, así sabes cuándo escribirle.</p>
</div>
<p>Crea tu primer evento, toca <strong>Compartir portal</strong> y mándalo por WhatsApp.</p>
<div style="text-align: center;">
	<a href="{{.CTALink}}" class="button">Crear un evento</a>
</div>`

const activationShareLinkEN = `
<h2>Know when your client looks at your proposal</h2>
<p>Hi {{.UserName}},</p>
<p>When you create an event in Solennix you can share a portal with your client showing the summary, amounts and remaining balance.</p>
<div class="highlight">
	<p style="margin: 0;"><strong>Best part:</strong> we let you know the moment your client opens it, so you know when to follow up.</p>
</div>
<p>Create your first event, tap <strong>Share portal</strong> and send it on WhatsApp.</p>
<div style="text-align: center;">
	<a href="{{.CTALink}}" class="button">Create an event</a>
</div>`

const activationNeedHelpES = `
<h2>¿Te ayudamos a arrancar?</h2>
<p>Hola {{.UserName}},</p>
<p>Vimos que todavía no creaste ningún evento. Si algo no quedó claro o te falta alguna función para tu tipo de negocio, nos encantaría saberlo.</p>
<p>En el centro de ayuda tienes guías cortas para cotizar, registrar pagos y armar tu catálogo.</p>
<div style="text-align: center;">
	<a href="{{.CTALink}}" class="button">Ver guías rápidas</a>
</div>
<p style="text-align: center;"><a href="{{.DashboardLink}}" style="color: #C4A265;">O ir directo a mi panel</a></p>`

const activationNeedHelpEN = `
<h2>Can we help you get started?</h2>
<p>Hi {{.UserName}},</p>
<p>We noticed you haven't created an event yet. If something wasn't clear, or a feature for your kind of business is missing, we'd love to hear it.</p>
<p>The help center has short guides for quoting, recording payments and building your catalog.</p>
<div style="text-align: center;">
	<a href="{{.CTALink}}" class="button">See quick guides</a>
</div>
<p style="text-align: center;"><a href="{{.DashboardLink}}" style="color: #C4A265;">Or go straight to my dashboard</a></p>`

const reengagementES = `
<h2>Tu negocio te espera en Solennix</h2>
<p>Hola {{.UserName}},</p>
{{if .HasPending}}
<div class="highlight">
	{{if .Upcoming}}<p style="margin: 0;">📅 Tienes <strong>{{.Upcoming}}</strong> evento(s) próximos.</p>{{end}}
	{{if .OpenQuotes}}<p style="margin: 6px 0 0 0;">📝 Tienes <strong>{{.OpenQuotes}}</strong> cotización(es) esperando respuesta. Un mensaje a tiempo puede cerrar la venta.</p>{{end}}
</div>
<div style="text-align: center;">
	<a href="{{.DashboardLink}}" class="button">Revisar mis eventos</a>
</div>
{{else}}
<p>¿Tienes una consulta nueva? Arma la cotización en un par de minutos y mándala por WhatsApp con un PDF profesional.</p>
<div style="text-align: center;">
	<a href="{{.QuickQuoteLink}}" class="button">Crear una cotización</a>
</div>
{{end}}`

const reengagementEN = `
<h2>Your business is waiting in Solennix</h2>
<p>Hi {{.UserName}},</p>
{{if .HasPending}}
<div class="highlight">
	{{if .Upcoming}}<p style="margin: 0;">📅 You have <strong>{{.Upcoming}}</strong> upcoming event(s).</p>{{end}}
	{{if .OpenQuotes}}<p style="margin: 6px 0 0 0;">📝 You have <strong>{{.OpenQuotes}}</strong> quote(s) awaiting an answer. A timely follow-up can close the deal.</p>{{end}}
</div>
<div style="text-align: center;">
	<a href="{{.DashboardLink}}" class="button">Review my events</a>
</div>
{{else}}
<p>Got a new inquiry? Put the quote together in a couple of minutes and send a professional PDF on WhatsApp.</p>
<div style="text-align: center;">
	<a href="{{.QuickQuoteLink}}" class="button">Create a quote</a>
</div>
{{end}}`

const portalViewedES = `
<h2>{{.ClientName}} abrió el portal de su evento</h2>
<p>Hola {{.UserName}},</p>
<div class="highlight">
	<p style="margin: 0;"><strong>{{.EventLabel}}</strong></p>
	<p style="margin: 4px 0 0 0; color: #6b7280;">📅 {{.EventDate}}</p>
</div>
<p>Es un buen momento para escribirle: resolver dudas, confirmar la fecha o recordarle el anticipo.</p>
<div style="text-align: center;">
	<a href="{{.EventLink}}" class="button">Ver el evento</a>
</div>`

const portalViewedEN = `
<h2>{{.ClientName}} opened their event portal</h2>
<p>Hi {{.UserName}},</p>
<div class="highlight">
	<p style="margin: 0;"><strong>{{.EventLabel}}</strong></p>
	<p style="margin: 4px 0 0 0; color: #6b7280;">📅 {{.EventDate}}</p>
</div>
<p>Good moment to reach out: answer questions, confirm the date or remind them about the deposit.</p>
<div style="text-align: center;">
	<a href="{{.EventLink}}" class="button">View the event</a>
</div>`

const verificationReminderES = `
<h2>Te falta un paso para entrar a Solennix</h2>
<p>Hola {{.UserName}},</p>
<p>Creaste tu cuenta pero todavía no confirmaste tu correo, y sin eso no puedes iniciar sesión.</p>
<div style="text-align: center;">
	<a href="{{.VerifyLink}}" class="button">Confirmar mi correo</a>
</div>
<p style="font-size: 13px; color: #6b7280;">El enlace vale 72 horas. Si vence, puedes pedir uno nuevo desde <a href="{{.LoginLink}}" style="color: #C4A265;">Iniciar sesión</a> con el botón "Reenviar enlace".</p>
<p style="font-size: 13px; color: #6b7280;">Si no creaste esta cuenta, ignora este mensaje.</p>`

const verificationReminderEN = `
<h2>One step left to get into Solennix</h2>
<p>Hi {{.UserName}},</p>
<p>You created your account but haven't confirmed your email yet, and you can't log in until you do.</p>
<div style="text-align: center;">
	<a href="{{.VerifyLink}}" class="button">Confirm my email</a>
</div>
<p style="font-size: 13px; color: #6b7280;">The link is valid for 72 hours. If it expires, you can request a new one from <a href="{{.LoginLink}}" style="color: #C4A265;">Log in</a> with the "Resend link" button.</p>
<p style="font-size: 13px; color: #6b7280;">If you didn't create this account, ignore this message.</p>`

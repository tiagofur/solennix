package services

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/tiagofur/solennix-backend/internal/models"
)

// portalViewEmailSender is the optional email half of the portal-view
// notification; *EmailService satisfies it. Kept separate from
// NotificationEmailSender so existing fakes do not need to change.
type portalViewEmailSender interface {
	SendPortalViewedLocalized(email, userName, locale, clientName, eventLabel, eventDate string, eventID uuid.UUID) error
}

type portalViewRecipient struct {
	Email            string
	Name             string
	Locale           string
	PushEnabled      bool
	EmailEventPrefOn bool
}

func (s *NotificationService) getPortalViewRecipient(ctx context.Context, userID uuid.UUID) (portalViewRecipient, error) {
	r := portalViewRecipient{Locale: "es", PushEnabled: true, EmailEventPrefOn: true}
	if s.pool == nil {
		return r, fmt.Errorf("notification store not configured")
	}
	err := s.pool.QueryRow(ctx, `
		SELECT email, name, COALESCE(preferred_language, 'es'),
			COALESCE(push_enabled, true), COALESCE(email_event_reminder, true)
		FROM users WHERE id = $1`, userID,
	).Scan(&r.Email, &r.Name, &r.Locale, &r.PushEnabled, &r.EmailEventPrefOn)
	return r, err
}

// portalViewedCopy returns the localized push title/body.
func portalViewedCopy(locale, clientName, eventLabel string) (title, body string) {
	if locale == "en" {
		title = "Your client opened the portal"
		if clientName != "" {
			body = fmt.Sprintf("%s just viewed '%s'. Good moment to follow up.", clientName, eventLabel)
		} else {
			body = fmt.Sprintf("Your client just viewed '%s'. Good moment to follow up.", eventLabel)
		}
		return
	}
	title = "Tu cliente abrió el portal"
	if clientName != "" {
		body = fmt.Sprintf("%s acaba de ver '%s'. Buen momento para escribirle.", clientName, eventLabel)
	} else {
		body = fmt.Sprintf("Tu cliente acaba de ver '%s'. Buen momento para escribirle.", eventLabel)
	}
	return
}

// NotifyPortalViewed tells the organizer that their end client opened the
// shared event portal. Push is the primary channel (gated by push_enabled);
// when no push could be delivered (no devices, or push disabled) it falls back
// to email, gated by email_event_reminder. Throttling lives in the caller
// (EventPublicLinkRepo.RecordView): at most one call per link per day.
func (s *NotificationService) NotifyPortalViewed(ctx context.Context, organizerID uuid.UUID, event models.Event, clientName string) error {
	recipient, err := s.getPortalViewRecipient(ctx, organizerID)
	if err != nil {
		return fmt.Errorf("load portal view recipient: %w", err)
	}

	eventLabel := event.ServiceType
	pushed := false
	if recipient.PushEnabled && s.pushService != nil && s.pushService.IsEnabled() && s.deviceRepo != nil {
		tokens, err := s.deviceRepo.GetByUserID(ctx, organizerID)
		if err != nil {
			slog.Error("Failed to load device tokens for portal view", "user_id", organizerID, "error", err)
		} else if len(tokens) > 0 {
			title, body := portalViewedCopy(recipient.Locale, clientName, eventLabel)
			deeplink := fmt.Sprintf("solennix://event/%s", event.ID.String())
			msg := PushMessage{
				Title: title,
				Body:  body,
				Data: map[string]string{
					"type":      "portal_viewed",
					"event_id":  event.ID.String(),
					"deeplink":  deeplink,
					"deep_link": deeplink,
				},
			}
			failed := s.pushService.SendToTokens(ctx, tokens, msg)
			s.cleanupFailedTokens(ctx, organizerID, failed)
			pushed = len(failed) < len(tokens)
		}
	}
	if pushed || !recipient.EmailEventPrefOn {
		return nil
	}

	sender, ok := s.emailService.(portalViewEmailSender)
	if !ok {
		return nil
	}
	return sender.SendPortalViewedLocalized(recipient.Email, recipient.Name, recipient.Locale, clientName, eventLabel, event.EventDate, event.ID)
}

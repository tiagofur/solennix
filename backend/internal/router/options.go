package router

import "github.com/tiagofur/solennix-backend/internal/handlers"

// Option configures optional routes on New without growing its positional
// parameter list (existing callers and tests keep compiling).
type Option func(*options)

type options struct {
	emailUnsubscribeHandler *handlers.EmailUnsubscribeHandler
	onboardingHandler       *handlers.OnboardingHandler
	analyticsHandler        *handlers.AnalyticsHandler
}

// WithEmailUnsubscribeHandler mounts POST /api/v1/public/email/unsubscribe.
func WithEmailUnsubscribeHandler(h *handlers.EmailUnsubscribeHandler) Option {
	return func(o *options) { o.emailUnsubscribeHandler = h }
}

// WithOnboardingHandler mounts the authenticated starter-catalog routes under
// /api/v1/onboarding.
func WithOnboardingHandler(h *handlers.OnboardingHandler) Option {
	return func(o *options) { o.onboardingHandler = h }
}

// WithAnalyticsHandler mounts POST /api/v1/analytics/events (authenticated
// product-event beacon) and GET /api/v1/admin/analytics/activation.
func WithAnalyticsHandler(h *handlers.AnalyticsHandler) Option {
	return func(o *options) { o.analyticsHandler = h }
}

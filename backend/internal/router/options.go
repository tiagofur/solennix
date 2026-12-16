package router

import "github.com/tiagofur/solennix-backend/internal/handlers"

// Option configures optional routes on New without growing its positional
// parameter list (existing callers and tests keep compiling).
type Option func(*options)

type options struct {
	emailUnsubscribeHandler *handlers.EmailUnsubscribeHandler
	onboardingHandler       *handlers.OnboardingHandler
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

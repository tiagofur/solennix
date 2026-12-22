package config

import (
	"os"
	"strings"
	"testing"
)

func TestLoad_Success(t *testing.T) {
	// Setup
	os.Setenv("DATABASE_URL", "postgres://test")
	os.Setenv("JWT_SECRET", "supersecret-test-key-at-least-32bytes!")
	os.Setenv("PORT", "9090")
	os.Setenv("ENVIRONMENT", "test")
	os.Setenv("RESEND_API_KEY", "re_test")
	os.Setenv("RESEND_FROM_EMAIL", "test@test.dev")
	os.Setenv("FRONTEND_URL", "http://test.com")
	os.Setenv("STRIPE_SECRET_KEY", "sk_test")
	os.Setenv("STRIPE_WEBHOOK_SECRET", "wh_test")
	os.Setenv("STRIPE_PRO_PRICE_ID", "price_test")
	os.Setenv("STRIPE_PORTAL_CONFIG_ID", "bpc_test")
	os.Setenv("REVENUECAT_WEBHOOK_SECRET", "rc_test")
	os.Setenv("UPLOAD_DIR", "/tmp/uploads")
	os.Setenv("JWT_EXPIRY_HOURS", "12")
	os.Setenv("CORS_ALLOWED_ORIGINS", "http://test.com,https://test2.com")
	os.Setenv("USER_RATE_LIMIT_BASIC", "61")
	os.Setenv("USER_RATE_LIMIT_PRO", "201")
	os.Setenv("USER_RATE_LIMIT_BUSINESS", "501")
	os.Setenv("USER_RATE_LIMIT_PREMIUM", "502")

	defer func() {
		os.Clearenv()
	}()

	cfg, err := Load()
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}

	if cfg.Port != "9090" {
		t.Errorf("expected port 9090, got %s", cfg.Port)
	}
	if cfg.Environment != "test" {
		t.Errorf("expected environment test, got %s", cfg.Environment)
	}
	if cfg.DatabaseURL != "postgres://test" {
		t.Errorf("expected dp url postgres://test, got %s", cfg.DatabaseURL)
	}
	if cfg.JWTSecret != "supersecret-test-key-at-least-32bytes!" {
		t.Errorf("expected secret supersecret-test-key-at-least-32bytes!, got %s", cfg.JWTSecret)
	}
	if cfg.ResendAPIKey != "re_test" {
		t.Errorf("expected resend API re_test, got %s", cfg.ResendAPIKey)
	}
	if cfg.ResendFromEmail != "test@test.dev" {
		t.Errorf("expected test@test.dev, got %s", cfg.ResendFromEmail)
	}
	if cfg.FrontendURL != "http://test.com" {
		t.Errorf("expected http://test.com, got %s", cfg.FrontendURL)
	}
	if cfg.StripeSecretKey != "sk_test" {
		t.Errorf("expected sk_test, got %s", cfg.StripeSecretKey)
	}
	if cfg.StripeWebhookSecret != "wh_test" {
		t.Errorf("expected wh_test, got %s", cfg.StripeWebhookSecret)
	}
	if cfg.StripeProPriceID != "price_test" {
		t.Errorf("expected price_test, got %s", cfg.StripeProPriceID)
	}
	if cfg.StripePortalConfigID != "bpc_test" {
		t.Errorf("expected bpc_test, got %s", cfg.StripePortalConfigID)
	}
	if cfg.RevenueCatWebhookSecret != "rc_test" {
		t.Errorf("expected rc_test, got %s", cfg.RevenueCatWebhookSecret)
	}
	if cfg.UploadDir != "/tmp/uploads" {
		t.Errorf("expected /tmp/uploads, got %s", cfg.UploadDir)
	}
	if cfg.JWTExpiryHours != 12 {
		t.Errorf("expected 12 hours, got %d", cfg.JWTExpiryHours)
	}
	if len(cfg.CORSAllowedOrigins) != 2 || cfg.CORSAllowedOrigins[0] != "http://test.com" || cfg.CORSAllowedOrigins[1] != "https://test2.com" {
		t.Errorf("expected CORS allowed origins to be parsed properly, got %v", cfg.CORSAllowedOrigins)
	}
	if cfg.UserRateLimitBasic != 61 {
		t.Errorf("expected USER_RATE_LIMIT_BASIC=61, got %d", cfg.UserRateLimitBasic)
	}
	if cfg.UserRateLimitPro != 201 {
		t.Errorf("expected USER_RATE_LIMIT_PRO=201, got %d", cfg.UserRateLimitPro)
	}
	if cfg.UserRateLimitBusiness != 501 {
		t.Errorf("expected USER_RATE_LIMIT_BUSINESS=501, got %d", cfg.UserRateLimitBusiness)
	}
	if cfg.UserRateLimitPremium != 502 {
		t.Errorf("expected USER_RATE_LIMIT_PREMIUM=502, got %d", cfg.UserRateLimitPremium)
	}
}

func TestLoad_Defaults(t *testing.T) {
	os.Clearenv()
	os.Setenv("DATABASE_URL", "postgres://test")
	os.Setenv("JWT_SECRET", "supersecret-test-key-at-least-32bytes!")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if cfg.Port != "8080" {
		t.Errorf("expected port 8080, got %s", cfg.Port)
	}
	if cfg.Environment != "development" {
		t.Errorf("expected env development, got %s", cfg.Environment)
	}
	if cfg.ResendFromEmail != "Solennix <noreply@solennix.com>" {
		t.Errorf("expected default email, got %s", cfg.ResendFromEmail)
	}
	if cfg.FrontendURL != "http://localhost:5173" {
		t.Errorf("expected default frontend url, got %s", cfg.FrontendURL)
	}
	if cfg.UploadDir != "./uploads" {
		t.Errorf("expected default upload dir, got %s", cfg.UploadDir)
	}
	if cfg.JWTExpiryHours != 24 {
		t.Errorf("expected default expiry 24, got %d", cfg.JWTExpiryHours)
	}
	if len(cfg.CORSAllowedOrigins) != 1 || cfg.CORSAllowedOrigins[0] != "http://localhost:5173" {
		t.Errorf("expected default cors allowed origins, got %v", cfg.CORSAllowedOrigins)
	}
	if cfg.UserRateLimitBasic != 300 || cfg.UserRateLimitPro != 300 || cfg.UserRateLimitBusiness != 500 || cfg.UserRateLimitPremium != 500 {
		t.Errorf("expected default user rate limits 300/300/500/500, got %d/%d/%d/%d", cfg.UserRateLimitBasic, cfg.UserRateLimitPro, cfg.UserRateLimitBusiness, cfg.UserRateLimitPremium)
	}
}

func TestLoad_Errors(t *testing.T) {
	// Missing DATABASE_URL
	os.Clearenv()
	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "DATABASE_URL is required") {
		t.Errorf("expected missing database_url error, got %v", err)
	}

	// Missing JWT_SECRET
	os.Setenv("DATABASE_URL", "postgres://test")
	_, err = Load()
	if err == nil || !strings.Contains(err.Error(), "JWT_SECRET is required") {
		t.Errorf("expected missing jwt_secret error, got %v", err)
	}

	// JWT_SECRET too short
	os.Setenv("JWT_SECRET", "short")
	_, err = Load()
	if err == nil || !strings.Contains(err.Error(), "JWT_SECRET must be at least 32 bytes") {
		t.Errorf("expected JWT_SECRET too short error, got %v", err)
	}

	// Invalid JWT_EXPIRY_HOURS
	os.Setenv("JWT_SECRET", "supersecret-test-key-at-least-32bytes!")
	os.Setenv("JWT_EXPIRY_HOURS", "invalid")
	_, err = Load()
	if err == nil || !strings.Contains(err.Error(), "JWT_EXPIRY_HOURS must be a number") {
		t.Errorf("expected invalid expiry hours error, got %v", err)
	}

	// Invalid USER_RATE_LIMIT_BASIC
	os.Setenv("JWT_EXPIRY_HOURS", "24")
	os.Setenv("USER_RATE_LIMIT_BASIC", "invalid")
	_, err = Load()
	if err == nil || !strings.Contains(err.Error(), "USER_RATE_LIMIT_BASIC must be a number") {
		t.Errorf("expected invalid USER_RATE_LIMIT_BASIC error, got %v", err)
	}

	// Invalid USER_RATE_LIMIT_PRO (<= 0)
	os.Setenv("USER_RATE_LIMIT_BASIC", "60")
	os.Setenv("USER_RATE_LIMIT_PRO", "0")
	_, err = Load()
	if err == nil || !strings.Contains(err.Error(), "USER_RATE_LIMIT_PRO must be > 0") {
		t.Errorf("expected invalid USER_RATE_LIMIT_PRO (>0) error, got %v", err)
	}
}

func TestLoad_GoogleClientIDs(t *testing.T) {
	os.Clearenv()
	os.Setenv("DATABASE_URL", "postgres://test")
	os.Setenv("JWT_SECRET", "supersecret-test-key-at-least-32bytes!")
	os.Setenv("GOOGLE_CLIENT_IDS", "ios-client-id, android-client-id ,web-client-id")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(cfg.GoogleClientIDs) != 3 {
		t.Fatalf("expected 3 Google client IDs, got %d: %v", len(cfg.GoogleClientIDs), cfg.GoogleClientIDs)
	}
	if cfg.GoogleClientIDs[0] != "ios-client-id" {
		t.Errorf("expected ios-client-id, got %s", cfg.GoogleClientIDs[0])
	}
	if cfg.GoogleClientIDs[1] != "android-client-id" {
		t.Errorf("expected android-client-id, got %s", cfg.GoogleClientIDs[1])
	}
	if cfg.GoogleClientIDs[2] != "web-client-id" {
		t.Errorf("expected web-client-id, got %s", cfg.GoogleClientIDs[2])
	}
}

func TestLoad_GoogleClientIDs_Empty(t *testing.T) {
	os.Clearenv()
	os.Setenv("DATABASE_URL", "postgres://test")
	os.Setenv("JWT_SECRET", "supersecret-test-key-at-least-32bytes!")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(cfg.GoogleClientIDs) != 0 {
		t.Errorf("expected no Google client IDs, got %v", cfg.GoogleClientIDs)
	}
}

func TestLoad_GoogleClientIDs_WithEmptyEntries(t *testing.T) {
	os.Clearenv()
	os.Setenv("DATABASE_URL", "postgres://test")
	os.Setenv("JWT_SECRET", "supersecret-test-key-at-least-32bytes!")
	os.Setenv("GOOGLE_CLIENT_IDS", "id1,,id2, ,id3")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(cfg.GoogleClientIDs) != 3 {
		t.Fatalf("expected 3 Google client IDs (empty entries filtered), got %d: %v", len(cfg.GoogleClientIDs), cfg.GoogleClientIDs)
	}
}

func TestLoad_TrustProxy(t *testing.T) {
	os.Clearenv()
	os.Setenv("DATABASE_URL", "postgres://test")
	os.Setenv("JWT_SECRET", "supersecret-test-key-at-least-32bytes!")
	os.Setenv("TRUST_PROXY", "true")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if !cfg.TrustProxy {
		t.Error("expected TrustProxy to be true")
	}
}

func TestLoad_TrustProxy_Default(t *testing.T) {
	os.Clearenv()
	os.Setenv("DATABASE_URL", "postgres://test")
	os.Setenv("JWT_SECRET", "supersecret-test-key-at-least-32bytes!")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if cfg.TrustProxy {
		t.Error("expected TrustProxy to be false by default")
	}
}

func TestLoad_AppleClientIDs(t *testing.T) {
	os.Clearenv()
	os.Setenv("DATABASE_URL", "postgres://test")
	os.Setenv("JWT_SECRET", "supersecret-test-key-at-least-32bytes!")
	os.Setenv("APPLE_CLIENT_IDS", "com.solennix.app, com.solennix.web")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(cfg.AppleClientIDs) != 2 {
		t.Fatalf("expected 2 Apple client IDs, got %d", len(cfg.AppleClientIDs))
	}
	if cfg.AppleClientIDs[0] != "com.solennix.app" {
		t.Errorf("expected com.solennix.app, got %s", cfg.AppleClientIDs[0])
	}
	if cfg.AppleClientIDs[1] != "com.solennix.web" {
		t.Errorf("expected com.solennix.web, got %s", cfg.AppleClientIDs[1])
	}
}

func TestLoad_RevenueCatAPIKey(t *testing.T) {
	os.Clearenv()
	os.Setenv("DATABASE_URL", "postgres://test")
	os.Setenv("JWT_SECRET", "supersecret-test-key-at-least-32bytes!")
	os.Setenv("REVENUECAT_API_KEY", "rc_api_test")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if cfg.RevenueCatAPIKey != "rc_api_test" {
		t.Errorf("expected rc_api_test, got %s", cfg.RevenueCatAPIKey)
	}
}

func TestGetEnv(t *testing.T) {
	os.Clearenv()

	if val := getEnv("TEST_GETENV", "fallback"); val != "fallback" {
		t.Errorf("expected fallback, got %v", val)
	}

	os.Setenv("TEST_GETENV", "value")
	if val := getEnv("TEST_GETENV", "fallback"); val != "value" {
		t.Errorf("expected value, got %v", val)
	}
}

// B1: DefaultTimezone loaded from APP_TIMEZONE with default America/Mexico_City.
func TestLoad_DefaultTimezone(t *testing.T) {
	os.Clearenv()
	os.Setenv("DATABASE_URL", "postgres://test")
	os.Setenv("JWT_SECRET", "supersecret-test-key-at-least-32bytes!")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if cfg.DefaultTimezone != "America/Mexico_City" {
		t.Errorf("expected default timezone America/Mexico_City, got %s", cfg.DefaultTimezone)
	}
}

func TestLoad_DefaultTimezone_Custom(t *testing.T) {
	os.Clearenv()
	os.Setenv("DATABASE_URL", "postgres://test")
	os.Setenv("JWT_SECRET", "supersecret-test-key-at-least-32bytes!")
	os.Setenv("APP_TIMEZONE", "America/New_York")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if cfg.DefaultTimezone != "America/New_York" {
		t.Errorf("expected America/New_York, got %s", cfg.DefaultTimezone)
	}
}

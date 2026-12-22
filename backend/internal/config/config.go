package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	Port        string
	Environment string

	DatabaseURL string

	JWTSecret      string
	JWTExpiryHours int

	CORSAllowedOrigins []string

	ResendAPIKey    string
	ResendFromEmail string
	FrontendURL     string

	TurnstileSecretKey string // Cloudflare Turnstile secret; empty = verification skipped (dev mode)

	StripeSecretKey         string
	StripeWebhookSecret     string
	StripeProPriceID        string
	StripeBusinessPriceID   string // Optional — unlocks Business tier checkout when set
	StripePortalConfigID    string // Billing Portal configuration ID (optional)
	RevenueCatWebhookSecret string // RevenueCat v2 webhook authorization header secret
	RevenueCatAPIKey        string // RevenueCat secret API key for server-to-server calls

	MetricsSolennixToken string // Bearer token for GET /internal/stats (CRM collector); empty = endpoint disabled

	// Google OAuth Client IDs for audience verification
	GoogleClientIDs []string // Allowed Google OAuth client IDs (iOS, Android, Web)

	// Apple Sign In configuration
	AppleClientIDs   []string // Allowed Apple Service IDs/Bundle IDs (iOS, Web)
	AppleTeamID      string   // Apple Team ID
	AppleKeyID       string   // Apple Key ID (for client_secret generation)
	ApplePrivateKey  string   // Apple Private Key (.p8 file content or base64)
	AppleRedirectURI string   // Apple Redirect URI (for REST flow)

	UploadDir                     string // Directory for uploaded files (default: "./uploads")
	StorageProvider               string // "local" or "s3" (default: "local")
	S3Bucket                      string // S3 bucket name
	S3Region                      string // S3 region (default: "us-east-1")
	S3Prefix                      string // S3 key prefix (default: "uploads")
	S3Endpoint                    string // Custom S3 endpoint (for MinIO/DO Spaces)
	S3CDNURL                      string // CDN URL for serving S3 files
	BootstrapAdminEmail           string // Email to automatically promote to admin on startup
	TrustProxy                    bool   // Trust X-Forwarded-For header for client IP (only enable behind a reverse proxy)
	PasswordBreachCheckEnabled    bool   // Enable Have I Been Pwned k-anonymity password breach screening
	PasswordBreachCheckTimeoutSec int    // Timeout in seconds for breach check HTTP requests

	// Authenticated user rate limits (requests per minute by plan)
	UserRateLimitBasic    int
	UserRateLimitPro      int
	UserRateLimitBusiness int
	UserRateLimitPremium  int

	// Push Notifications
	FCMCredentialsJSON string // Firebase service account JSON (base64 or raw)
	APNsKeyPath        string // Path to APNs .p8 key file
	APNsKeyID          string // APNs key ID
	APNsTeamID         string // APNs team ID
	APNsBundleID       string // iOS app bundle ID
	APNsProduction     bool   // true for production APNs, false for sandbox

	// Observability
	SentryDSN              string  // If empty, Sentry is disabled
	SentryTracesSampleRate float64 // 0.0–1.0; default 0.1 in prod, 1.0 in dev

	// Locale
	DefaultTimezone string // IANA timezone for date formatting (default: America/Mexico_City)
}

func Load() (*Config, error) {
	// Load .env file (ignore error if not present, e.g. in production)
	_ = godotenv.Load()

	cfg := &Config{
		Port:                       getEnv("PORT", "8080"),
		Environment:                getEnv("ENVIRONMENT", "development"),
		DatabaseURL:                os.Getenv("DATABASE_URL"),
		JWTSecret:                  os.Getenv("JWT_SECRET"),
		ResendAPIKey:               os.Getenv("RESEND_API_KEY"),
		ResendFromEmail:            getEnv("RESEND_FROM_EMAIL", "Solennix <noreply@solennix.com>"),
		FrontendURL:                getEnv("FRONTEND_URL", "http://localhost:5173"),
		TurnstileSecretKey:         os.Getenv("TURNSTILE_SECRET_KEY"),
		StripeSecretKey:            os.Getenv("STRIPE_SECRET_KEY"),
		StripeWebhookSecret:        os.Getenv("STRIPE_WEBHOOK_SECRET"),
		StripeProPriceID:           os.Getenv("STRIPE_PRO_PRICE_ID"),
		StripeBusinessPriceID:      os.Getenv("STRIPE_BUSINESS_PRICE_ID"),
		StripePortalConfigID:       os.Getenv("STRIPE_PORTAL_CONFIG_ID"),
		RevenueCatWebhookSecret:    os.Getenv("REVENUECAT_WEBHOOK_SECRET"),
		RevenueCatAPIKey:           os.Getenv("REVENUECAT_API_KEY"),
		MetricsSolennixToken:       os.Getenv("METRICS_SOLENNIX_TOKEN"),
		UploadDir:                  getEnv("UPLOAD_DIR", "./uploads"),
		StorageProvider:            getEnv("STORAGE_PROVIDER", "local"),
		AppleTeamID:                os.Getenv("APPLE_TEAM_ID"),
		AppleKeyID:                 os.Getenv("APPLE_KEY_ID"),
		ApplePrivateKey:            os.Getenv("APPLE_PRIVATE_KEY"),
		AppleRedirectURI:           os.Getenv("APPLE_REDIRECT_URI"),
		S3Bucket:                   os.Getenv("S3_BUCKET"),
		S3Region:                   getEnv("S3_REGION", "us-east-1"),
		S3Prefix:                   getEnv("S3_PREFIX", "uploads"),
		S3Endpoint:                 os.Getenv("S3_ENDPOINT"),
		S3CDNURL:                   os.Getenv("S3_CDN_URL"),
		BootstrapAdminEmail:        os.Getenv("BOOTSTRAP_ADMIN_EMAIL"),
		TrustProxy:                 getEnv("TRUST_PROXY", "false") == "true",
		PasswordBreachCheckEnabled: getEnv("PASSWORD_BREACH_CHECK_ENABLED", "false") == "true",
		FCMCredentialsJSON:         os.Getenv("FCM_CREDENTIALS_JSON"),
		APNsKeyPath:                os.Getenv("APNS_KEY_PATH"),
		APNsKeyID:                  os.Getenv("APNS_KEY_ID"),
		APNsTeamID:                 os.Getenv("APNS_TEAM_ID"),
		APNsBundleID:               getEnv("APNS_BUNDLE_ID", "com.creapolis.solennix"),
		APNsProduction:             getEnv("APNS_PRODUCTION", "false") == "true",
		SentryDSN:                  os.Getenv("SENTRY_DSN"),
		DefaultTimezone:            getEnv("APP_TIMEZONE", "America/Mexico_City"),
	}

	sentryRate, err := strconv.ParseFloat(getEnv("SENTRY_TRACES_SAMPLE_RATE", defaultSentryRate(cfg.Environment)), 64)
	if err != nil {
		return nil, fmt.Errorf("SENTRY_TRACES_SAMPLE_RATE must be a number: %w", err)
	}
	cfg.SentryTracesSampleRate = sentryRate

	if cfg.DatabaseURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is required")
	}

	if cfg.JWTSecret == "" {
		return nil, fmt.Errorf("JWT_SECRET is required")
	}

	if len(cfg.JWTSecret) < 32 {
		return nil, fmt.Errorf("JWT_SECRET must be at least 32 bytes for HMAC-SHA256 security")
	}

	jwtExpiry, err := strconv.Atoi(getEnv("JWT_EXPIRY_HOURS", "24"))
	if err != nil {
		return nil, fmt.Errorf("JWT_EXPIRY_HOURS must be a number: %w", err)
	}
	cfg.JWTExpiryHours = jwtExpiry

	cfg.UserRateLimitBasic, err = parsePositiveInt("USER_RATE_LIMIT_BASIC", "300")
	if err != nil {
		return nil, err
	}
	cfg.UserRateLimitPro, err = parsePositiveInt("USER_RATE_LIMIT_PRO", "300")
	if err != nil {
		return nil, err
	}
	cfg.UserRateLimitBusiness, err = parsePositiveInt("USER_RATE_LIMIT_BUSINESS", "500")
	if err != nil {
		return nil, err
	}
	cfg.UserRateLimitPremium, err = parsePositiveInt("USER_RATE_LIMIT_PREMIUM", "500")
	if err != nil {
		return nil, err
	}

	cfg.PasswordBreachCheckTimeoutSec, err = parsePositiveInt("PASSWORD_BREACH_CHECK_TIMEOUT_SEC", "2")
	if err != nil {
		return nil, err
	}

	origins := getEnv("CORS_ALLOWED_ORIGINS", "http://localhost:5173")
	cfg.CORSAllowedOrigins = strings.Split(origins, ",")

	// Parse Google Client IDs (comma-separated: iOS,Android,Web)
	googleIDs := os.Getenv("GOOGLE_CLIENT_IDS")
	if googleIDs != "" {
		for _, id := range strings.Split(googleIDs, ",") {
			id = strings.TrimSpace(id)
			if id != "" {
				cfg.GoogleClientIDs = append(cfg.GoogleClientIDs, id)
			}
		}
	}

	// Parse Apple Client IDs (comma-separated: iOS Bundle ID, Web Service ID)
	appleIDs := os.Getenv("APPLE_CLIENT_IDS")
	if appleIDs != "" {
		for _, id := range strings.Split(appleIDs, ",") {
			id = strings.TrimSpace(id)
			if id != "" {
				cfg.AppleClientIDs = append(cfg.AppleClientIDs, id)
			}
		}
	}

	return cfg, nil
}

func getEnv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}

func defaultSentryRate(env string) string {
	if env == "production" {
		return "0.1"
	}
	return "1.0"
}

func parsePositiveInt(key, fallback string) (int, error) {
	v, err := strconv.Atoi(getEnv(key, fallback))
	if err != nil {
		return 0, fmt.Errorf("%s must be a number: %w", key, err)
	}
	if v <= 0 {
		return 0, fmt.Errorf("%s must be > 0", key)
	}
	return v, nil
}

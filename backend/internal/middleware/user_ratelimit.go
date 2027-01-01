package middleware

import (
	"fmt"
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/tiagofur/solennix-backend/internal/i18n"
)

type userVisitor struct {
	count       int
	windowStart time.Time
	rateLogged  bool
}

// PlanLimits defines rate limits per subscription plan (requests per window).
// This is an anti-abuse guard, not a product limit: every plan must have enough
// headroom for normal use of the apps, which issue several requests per screen.
var PlanLimits = map[string]int{
	"basic":    300, // 300 requests per minute
	"pro":      300, // 300 requests per minute
	"business": 500, // 500 requests per minute
	"premium":  500, // legacy — kept so pre-existing premium rows keep their limits
}

// UserRateLimit creates middleware that limits requests per authenticated user.
// It requires the Auth middleware to have run first (userID in context).
// Plan is fetched from the given PlanResolver.
func UserRateLimit(resolver PlanResolver, window time.Duration) func(http.Handler) http.Handler {
	var mu sync.Mutex
	visitors := make(map[uuid.UUID]*userVisitor)
	done := make(chan struct{})

	// Register cleanup stop function
	stopThis := func() { close(done) }
	stopFuncsMu.Lock()
	allStopFuncs = append(allStopFuncs, stopThis)
	stopFuncsMu.Unlock()

	// Background cleanup of stale entries
	cleanupInterval := RateLimitCleanupInterval
	go func() {
		ticker := time.NewTicker(cleanupInterval)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				mu.Lock()
				now := time.Now()
				for uid, v := range visitors {
					if now.Sub(v.windowStart) > window {
						delete(visitors, uid)
					}
				}
				mu.Unlock()
			}
		}
	}()

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID := GetUserID(r.Context())
			if userID == uuid.Nil {
				// No user context — fall through (IP rate limit still applies)
				next.ServeHTTP(w, r)
				return
			}

			// Get plan for this user
			plan := resolver.GetPlan(r.Context(), userID)
			maxRequests := PlanLimits["basic"] // default
			if limit, ok := PlanLimits[plan]; ok {
				maxRequests = limit
			}

			mu.Lock()
			v, exists := visitors[userID]
			now := time.Now()

			if !exists || now.Sub(v.windowStart) > window {
				visitors[userID] = &userVisitor{count: 1, windowStart: now}
				mu.Unlock()
				w.Header().Set("X-RateLimit-Limit", fmt.Sprintf("%d", maxRequests))
				w.Header().Set("X-RateLimit-Remaining", fmt.Sprintf("%d", maxRequests-1))
				next.ServeHTTP(w, r)
				return
			}

			v.count++
			if v.count > maxRequests {
				shouldLog := !v.rateLogged
				if shouldLog {
					v.rateLogged = true
				}
				mu.Unlock()
				if shouldLog {
					LogSecurityAuditEvent(userID, "rate_limited", "api_request", map[string]any{
						"reason": "user_plan_limit_exceeded",
						"plan":   plan,
						"method": r.Method,
						"path":   r.URL.Path,
					}, extractIP(r), r.UserAgent())
				}
				remaining := time.Until(v.windowStart.Add(window))
				secs := int(math.Ceil(remaining.Seconds()))
				if secs < 1 {
					secs = 1
				}
				w.Header().Set("Retry-After", strconv.Itoa(secs))
				w.Header().Set("X-RateLimit-Limit", fmt.Sprintf("%d", maxRequests))
				w.Header().Set("X-RateLimit-Remaining", "0")
				writeAuthError(w, http.StatusTooManyRequests, i18n.Message(r.Context(), "rate_limit.too_many_requests"))
				return
			}
			remaining := maxRequests - v.count
			mu.Unlock()

			w.Header().Set("X-RateLimit-Limit", fmt.Sprintf("%d", maxRequests))
			w.Header().Set("X-RateLimit-Remaining", fmt.Sprintf("%d", remaining))
			next.ServeHTTP(w, r)
		})
	}
}

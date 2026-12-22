// Package bizday resolves "today" as a calendar day in the business timezone.
//
// Event and payment dates are DATE columns holding the organizer's wall-clock
// day. Comparing them with SQL CURRENT_DATE or time.Now() uses the server's
// timezone (UTC in production), so from 18:00 in Mexico City "today" would
// already be tomorrow. Callers that mean "the organizer's today" must use
// Today and pass it to SQL as a `$n::date` parameter.
package bizday

import (
	"sync/atomic"
	"time"
)

const (
	// DefaultTimezone matches the default of the APP_TIMEZONE setting.
	DefaultTimezone = "America/Mexico_City"

	layout = "2006-01-02"
)

var location atomic.Pointer[time.Location]

func init() {
	loc, err := time.LoadLocation(DefaultTimezone)
	if err != nil {
		loc = time.UTC
	}
	location.Store(loc)
}

// SetLocation configures the business timezone. A nil location is ignored.
func SetLocation(loc *time.Location) {
	if loc != nil {
		location.Store(loc)
	}
}

// Location returns the configured business timezone.
func Location() *time.Location {
	return location.Load()
}

// Today returns the current business day as YYYY-MM-DD.
func Today() string {
	return At(time.Now())
}

// At returns the business day that contains the given instant as YYYY-MM-DD.
func At(instant time.Time) string {
	return instant.In(Location()).Format(layout)
}

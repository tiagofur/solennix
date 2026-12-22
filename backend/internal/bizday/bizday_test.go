package bizday

import (
	"testing"
	"time"
)

func TestAtUsesBusinessTimezone(t *testing.T) {
	tests := []struct {
		name    string
		instant time.Time
		want    string
	}{
		{"noon is the same day in both zones", time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC), "2026-12-21"},
		{"18:00 in Mexico is already tomorrow in UTC", time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC), "2026-12-21"},
		{"last minute of the business day", time.Date(2026, 12, 22, 5, 59, 0, 0, time.UTC), "2026-12-21"},
		{"business midnight", time.Date(2026, 12, 22, 6, 0, 0, 0, time.UTC), "2026-12-22"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := At(tt.instant); got != tt.want {
				t.Fatalf("At(%s) = %s, want %s", tt.instant, got, tt.want)
			}
		})
	}
}

func TestSetLocation(t *testing.T) {
	previous := Location()
	t.Cleanup(func() { SetLocation(previous) })

	SetLocation(time.UTC)
	SetLocation(nil) // ignored
	if got := At(time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)); got != "2026-12-22" {
		t.Fatalf("At() = %s, want 2026-12-22", got)
	}
}

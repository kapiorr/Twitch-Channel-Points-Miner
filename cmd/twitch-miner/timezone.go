package main

import (
	"strings"
	"time"

	"github.com/kWAYTV/twitch-points-miner/internal/ansi"
	"github.com/kWAYTV/twitch-points-miner/internal/logging"
)

// requestedTimezone returns the zone name the config asks for, or "" when it
// leaves the system's time zone in place (unset, blank or "auto").
func requestedTimezone(raw *string) string {
	if raw == nil {
		return ""
	}
	zone := strings.TrimSpace(*raw)
	if zone == "" || strings.EqualFold(zone, "auto") {
		return ""
	}
	return zone
}

// zoneBeforeOverride is the system's time zone while an override is in
// place, so that a reloaded config without one gets it back.
var zoneBeforeOverride *time.Location

func applyTimezoneOverride(raw *string, logger *logging.Logger) {
	zone := requestedTimezone(raw)
	if zone == "" {
		if zoneBeforeOverride != nil {
			time.Local, zoneBeforeOverride = zoneBeforeOverride, nil
		}
		return
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		logger.Errorf("%sTimezone override ignored; falling back to system time: %v%s", ansi.ColorRed, err, ansi.ColorReset)
		return
	}
	if zoneBeforeOverride != nil && time.Local.String() == loc.String() {
		// Already in place: whatever else reads the time zone is left alone.
		return
	}
	if zoneBeforeOverride == nil {
		zoneBeforeOverride = time.Local
	}
	time.Local = loc
}

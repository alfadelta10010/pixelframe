package main

import (
	"fmt"
	"strconv"
	"time"
	_ "time/tzdata" // works even if the system has no time zone files
)

// dimmer picks the brightness for the time of day.
type dimmer struct {
	day, night int           // percent
	from, to   time.Duration // the night, as time since midnight; may pass midnight
	zone       *time.Location
}

// newDimmer reads the optional settings BRIGHTNESS, NIGHT_BRIGHTNESS, NIGHT and TIMEZONE.
func newDimmer(cfg map[string]string, day int) (*dimmer, error) {
	get := func(key, fallback string) string {
		if v := cfg[key]; v != "" {
			return v
		}
		return fallback
	}
	d := new(dimmer)
	for _, v := range []struct {
		key, fallback string
		to            *int
	}{{"BRIGHTNESS", strconv.Itoa(day), &d.day}, {"NIGHT_BRIGHTNESS", "15", &d.night}} {
		n, err := strconv.Atoi(get(v.key, v.fallback))
		if err != nil || n < 1 || n > 100 {
			return nil, fmt.Errorf("%s must be a whole number from 1 to 100", v.key)
		}
		*v.to = n
	}
	var fh, fm, th, tm int
	if n, err := fmt.Sscanf(get("NIGHT", "22:00-08:00"), "%d:%d-%d:%d", &fh, &fm, &th, &tm); n != 4 || err != nil ||
		min(fh, fm, th, tm) < 0 || max(fh, th) > 23 || max(fm, tm) > 59 {
		return nil, fmt.Errorf("NIGHT must look like 22:00-08:00")
	}
	d.from = time.Duration(fh)*time.Hour + time.Duration(fm)*time.Minute
	d.to = time.Duration(th)*time.Hour + time.Duration(tm)*time.Minute
	var err error
	if d.zone, err = time.LoadLocation(get("TIMEZONE", "Europe/Paris")); err != nil {
		return nil, fmt.Errorf("TIMEZONE: %w", err)
	}
	return d, nil
}

func (d *dimmer) at(t time.Time) int {
	t = t.In(d.zone)
	now := time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute
	night := now >= d.from && now < d.to
	if d.from > d.to {
		night = now >= d.from || now < d.to
	}
	if night {
		return d.night
	}
	return d.day
}

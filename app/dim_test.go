package main

import (
	"testing"
	"time"
)

func TestDimmer(t *testing.T) {
	d, err := newDimmer(map[string]string{}, 40)
	if err != nil {
		t.Fatal(err)
	}
	for utc, want := range map[string]int{
		"2026-12-27T20:59:00Z": 40, "2026-12-27T21:00:00Z": 15, "2026-12-28T06:59:00Z": 15, "2026-12-28T07:00:00Z": 40,
		"2027-07-01T19:59:00Z": 40, "2027-07-01T20:00:00Z": 15, "2027-07-01T06:00:00Z": 40, // summer time
	} {
		at, _ := time.Parse(time.RFC3339, utc)
		if got := d.at(at); got != want {
			t.Errorf("%s: %d%%, want %d%%", utc, got, want)
		}
	}
	d, err = newDimmer(map[string]string{"BRIGHTNESS": "60", "NIGHT_BRIGHTNESS": "20", "NIGHT": "01:30-07:00", "TIMEZONE": "UTC"}, 40)
	if err != nil || d.at(time.Unix(0, 0)) != 60 || d.at(time.Unix(2*3600, 0)) != 20 || d.at(time.Unix(7*3600, 0)) != 60 {
		t.Error("own settings", d, err)
	}
	for k, v := range map[string]string{"BRIGHTNESS": "0", "NIGHT_BRIGHTNESS": "x", "NIGHT": "22-8", "TIMEZONE": "Paris"} {
		if _, err := newDimmer(map[string]string{k: v}, 40); err == nil {
			t.Errorf("accepted %s=%s", k, v)
		}
	}
}

package main

import (
	"context"
	"image/color"
	"time"
)

// Display is the LED panel, or a stand-in for tests.
type Display interface {
	Show(*Frame) // blocks until the panel has taken the frame
	Close()
}

var ringColour = map[Mode]color.RGBA{
	Starting:  {55, 55, 55, 0},
	Idle:      {55, 55, 55, 0},
	Offline:   {0, 30, 110, 0}, // blue: no internet
	NeedLogin: {120, 50, 0, 0}, // amber: log in to Spotify again
}

// spin draws the current state until ctx ends. It redraws only while the record turns or the
// state changes; alive is called about once a second as proof that the panel still responds.
func spin(ctx context.Context, d Display, state func() *State, fps, rpm float64, alive func()) {
	r := newRenderer()
	frame := new(Frame)
	tick := time.NewTicker(time.Duration(float64(time.Second) / fps))
	defer tick.Stop()

	var shown *State
	var angle float64
	last := time.Now()
	lastAlive := time.Time{}
	for {
		now := time.Now()
		// A long stall must not make the record jump.
		dt := min(now.Sub(last), 250*time.Millisecond).Seconds()
		last = now

		st := state()
		turning := st.Mode == Record && st.Playing
		if turning {
			angle += 360 * rpm / 60 * dt
			if angle >= 360 {
				angle -= 360
			}
		}
		beat := now.Sub(lastAlive) >= time.Second
		if turning || st != shown {
			switch st.Mode {
			case Record:
				r.record(frame, st.Art, angle)
			case Notice:
				*frame = *st.Picture
			default:
				r.ring(frame, ringColour[st.Mode])
			}
			shown = st
		}
		if turning || st == shown && beat {
			d.Show(frame)
		}
		if beat {
			lastAlive = now
			alive()
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

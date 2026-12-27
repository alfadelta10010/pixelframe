package main

import (
	"context"
	"image/color"
	"log"
	"time"
)

// Display is the LED panel, or a stand-in for tests. Show and Flip return at the panel's next
// refresh, which is what paces the animation.
type Display interface {
	Show(*Frame)
	Load(slot int, f *Frame)   // keeps a frame in panel format; slot must not be the one on show
	Flip(slot int)             // shows a loaded frame at almost no cost
	SetBrightness(percent int) // for frames given to Show and Load from now on
	Close()
}

var ringColour = map[Mode]color.RGBA{
	Starting:  {55, 55, 55, 0},
	Idle:      {55, 55, 55, 0},
	Offline:   {0, 30, 110, 0}, // blue: no internet
	NeedLogin: {120, 50, 0, 0}, // amber: log in to Spotify again
}

// spin draws the current state until ctx ends. A turn of the record is a fixed number of frames,
// one per panel refresh. Each is drawn the first time it is needed and then reused until the cover
// changes, so a turning record costs next to nothing. alive is called about once a second as proof
// that the panel still responds. bright picks the brightness for a state.
func spin(ctx context.Context, d Display, state func() *State, turn int, bright func(*State) int, alive func()) {
	r := newRenderer()
	frame := new(Frame)
	loaded := make([]*Art, turn) // which cover each slot holds
	var shown *State
	var lastAlive time.Time
	slot, level := 0, 0
	for ctx.Err() == nil {
		st := state()
		record := st.Mode == Record
		turning := record && st.Playing
		changed := shown == nil || st.Mode != shown.Mode || st.Art != shown.Art || st.Picture != shown.Picture
		beat := time.Since(lastAlive) >= time.Second
		if beat || changed {
			if b := bright(st); b != level {
				log.Printf("panel: brightness %d%%", b)
				d.SetBrightness(b)
				level, changed = b, true
				clear(loaded) // stored frames hold the old brightness
			}
		}
		switch {
		case record && (turning || changed):
			slot = (slot + 1) % turn // also when paused: the slot on show must not be redrawn
			if loaded[slot] != st.Art {
				r.record(frame, st.Art, 360*float64(slot)/float64(turn))
				d.Load(slot, frame)
				loaded[slot] = st.Art
			}
			d.Flip(slot)
		case record && beat:
			d.Flip(slot)
		case changed || beat:
			if st.Mode == Notice {
				*frame = *st.Picture
			} else if !record {
				r.ring(frame, ringColour[st.Mode])
			}
			d.Show(frame)
		}
		shown = st
		if beat {
			lastAlive = time.Now()
			alive()
		}
		if !turning {
			select {
			case <-ctx.Done():
			case <-time.After(50 * time.Millisecond):
			}
		}
	}
}

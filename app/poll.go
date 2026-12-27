package main

import (
	"context"
	"errors"
	"log"
	"sync/atomic"
	"time"
)

// Mode is what the panel shows when there is no record to spin.
type Mode uint8

const (
	Starting Mode = iota // nothing heard from Spotify yet
	Idle                 // connected, nothing playing
	Offline              // no contact for a while
	NeedLogin
	Record
	Notice // a ready-made picture, such as the setup QR code
)

// State is an immutable snapshot passed from the poller to the display loop.
type State struct {
	Mode    Mode
	Art     *Art
	Playing bool
	Picture *Frame // for Notice
}

const (
	pollPlaying  = 3 * time.Second
	pollIdle     = 5 * time.Second
	pollMaxWait  = time.Minute
	offlineAfter = 90 * time.Second // ride out short Wi-Fi drops without changing the picture
	holdRecord   = 5 * time.Minute  // Spotify forgets a paused song within seconds; keep showing it
)

type source interface {
	Current(context.Context) (*Playing, error)
	Cover(context.Context, string) (*Art, error)
}

type poller struct {
	src      source
	state    *atomic.Pointer[State]
	artURL   string
	art      *Art
	failures int
	lastGood time.Time
	lastSong time.Time // when Spotify last named a song
	lastLog  string
}

// step polls once and returns how long to wait before the next poll.
func (p *poller) step(ctx context.Context) time.Duration {
	now, err := p.src.Current(ctx)
	if err == nil && now != nil && now.ImageURL != p.artURL {
		var art *Art
		if art, err = p.src.Cover(ctx, now.ImageURL); err == nil {
			p.art, p.artURL = art, now.ImageURL
		}
	}
	if err != nil {
		return p.failed(err)
	}
	p.failures, p.lastGood = 0, time.Now()
	if now == nil {
		p.logOnce("nothing playing")
		if p.art != nil && time.Since(p.lastSong) < holdRecord {
			p.state.Store(&State{Mode: Record, Art: p.art})
			return pollIdle
		}
		p.state.Store(&State{Mode: Idle})
		return pollIdle
	}
	p.lastSong = p.lastGood
	if now.Playing {
		p.logOnce("playing")
	} else {
		p.logOnce("paused")
	}
	p.state.Store(&State{Mode: Record, Art: p.art, Playing: now.Playing})
	if !now.Playing {
		return pollIdle
	}
	if now.Left > 0 { // look again right after the track changes
		return min(pollPlaying, now.Left+300*time.Millisecond)
	}
	return pollPlaying
}

func (p *poller) failed(err error) time.Duration {
	var limited retryAfter
	if errors.As(err, &limited) {
		p.logOnce(err.Error())
		return time.Duration(limited)
	}
	p.logOnce("error: " + err.Error())
	if errors.Is(err, errLogin) {
		p.state.Store(&State{Mode: NeedLogin})
		return 10 * time.Second // costs one small file read until a login appears
	}
	if time.Since(p.lastGood) > offlineAfter {
		p.state.Store(&State{Mode: Offline})
	}
	wait := min(pollPlaying<<min(p.failures, 5), pollMaxWait)
	p.failures++
	return wait
}

// logOnce keeps the journal small: repeated states are logged only when they change.
func (p *poller) logOnce(msg string) {
	if msg != p.lastLog {
		p.lastLog = msg
		log.Print("spotify: ", msg)
	}
}

func (p *poller) run(ctx context.Context) {
	p.lastGood = time.Now()
	for {
		wait := p.step(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

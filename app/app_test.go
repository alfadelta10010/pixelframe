package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func quadArt() *Art {
	img := image.NewRGBA(image.Rect(0, 0, 300, 300))
	c := [4]color.RGBA{{250, 0, 0, 255}, {0, 250, 0, 255}, {0, 0, 250, 255}, {250, 250, 0, 255}}
	for y := range 300 {
		for x := range 300 {
			img.SetRGBA(x, y, c[y/150*2+x/150])
		}
	}
	return scaleArt(img)
}

func at(f *Frame, x, y int) [3]byte { o := (y*panel + x) * 3; return [3]byte(f[o : o+3]) }

func TestRecordTurnsClockwise(t *testing.T) {
	r, a, f := newRenderer(), quadArt(), new(Frame)
	red, green, blue := [3]byte{250, 0, 0}, [3]byte{0, 250, 0}, [3]byte{0, 0, 250}
	r.record(f, a, 0)
	if at(f, 18, 18) != red || at(f, 45, 18) != green || at(f, 18, 45) != blue {
		t.Fatalf("0 degrees: %v %v %v", at(f, 18, 18), at(f, 45, 18), at(f, 18, 45))
	}
	if at(f, 0, 0) != [3]byte{} || at(f, 32, 32) != [3]byte{} {
		t.Fatal("corner and spindle hole must be black")
	}
	for _, p := range [][2]int{{1, 31}, {62, 32}, {31, 1}, {32, 62}} { // art reaches the one-LED border
		if c := at(f, p[0], p[1]); max(c[0], c[1], c[2]) < 200 {
			t.Fatalf("dark edge at %v: %v", p, c)
		}
	}
	for i := range panel {
		for _, p := range [][2]int{{0, i}, {63, i}, {i, 0}, {i, 63}} {
			if c := at(f, p[0], p[1]); c != [3]byte{} {
				t.Fatalf("border lit at %v: %v", p, c)
			}
		}
	}
	r.record(f, a, 90)
	if at(f, 45, 18) != red || at(f, 18, 18) != blue {
		t.Fatalf("90 degrees clockwise: top right %v, top left %v", at(f, 45, 18), at(f, 18, 18))
	}
}

func TestRenderAnyAngleAndNoAllocs(t *testing.T) {
	r, a, f := newRenderer(), quadArt(), new(Frame)
	for d := 0.0; d < 360; d += 0.37 {
		r.record(f, a, d)
	}
	if n := testing.AllocsPerRun(50, func() { r.record(f, a, 33) }); n != 0 {
		t.Fatalf("%v allocations per frame", n)
	}
}

func TestScaleOddSizes(t *testing.T) {
	for _, s := range [][2]int{{1, 1}, {64, 64}, {59, 61}, {640, 300}, {299, 640}} {
		img := image.NewYCbCr(image.Rect(0, 0, s[0], s[1]), image.YCbCrSubsampleRatio420)
		for i := range img.Y {
			img.Y[i] = 100
		}
		for i := range img.Cb {
			img.Cb[i], img.Cr[i] = 128, 128
		}
		for _, v := range scaleArt(img) {
			if v != 100 {
				t.Fatalf("%v: got %d", s, v)
			}
		}
	}
}

func TestPickCover(t *testing.T) {
	c := func(w ...int) (r []coverImage) {
		for _, x := range w {
			r = append(r, coverImage{fmt.Sprint(x), x})
		}
		return
	}
	for want, in := range map[string][]coverImage{"300": c(640, 300, 64), "64": c(64), "": nil, "640": c(640), "100": c(64, 100, 30)} {
		if got := pickCover(in); got != want {
			t.Errorf("%v: got %q", in, got)
		}
	}
}

// fake is a small Spotify with switchable behaviour.
type fake struct {
	*httptest.Server
	status  atomic.Int32
	expired atomic.Bool
	grant   atomic.Bool
	tokens  atomic.Int32
	covers  atomic.Int32
}

func newFake(t *testing.T) (*fake, *Spotify) {
	f := &fake{}
	f.status.Store(200)
	var cover bytes.Buffer
	jpeg.Encode(&cover, image.NewGray(image.Rect(0, 0, 300, 300)), nil)
	mux := http.NewServeMux()
	mux.HandleFunc("/api/token", func(w http.ResponseWriter, r *http.Request) {
		f.tokens.Add(1)
		if u, p, _ := r.BasicAuth(); u != "id" || p != "secret" {
			w.WriteHeader(401)
			return
		}
		if f.grant.Load() {
			w.WriteHeader(400)
			io.WriteString(w, `{"error":"invalid_grant"}`)
			return
		}
		f.expired.Store(false)
		io.WriteString(w, `{"access_token":"a","expires_in":3600,"refresh_token":"r2"}`)
	})
	mux.HandleFunc("/v1/me/player/currently-playing", func(w http.ResponseWriter, r *http.Request) {
		if f.expired.Load() || r.Header.Get("Authorization") != "Bearer a" {
			w.WriteHeader(401)
			return
		}
		if s := f.status.Load(); s != 200 {
			w.Header().Set("Retry-After", "7")
			w.WriteHeader(int(s))
			return
		}
		fmt.Fprintf(w, `{"is_playing":true,"progress_ms":1000,"item":{"type":"track","duration_ms":2000,"album":{"images":[{"url":"%s/c.jpg","width":300}]}}}`, f.URL)
	})
	mux.HandleFunc("/c.jpg", func(w http.ResponseWriter, r *http.Request) { f.covers.Add(1); w.Write(cover.Bytes()) })
	f.Server = httptest.NewServer(mux)
	t.Cleanup(f.Close)

	s, err := newSpotify(map[string]string{"SPOTIFY_CLIENT_ID": "id", "SPOTIFY_CLIENT_SECRET": "secret"}, filepath.Join(t.TempDir(), "token.json"))
	if err != nil {
		t.Fatal(err)
	}
	s.accounts, s.api = f.URL, f.URL
	return f, s
}

func TestPollerLifecycle(t *testing.T) {
	f, s := newFake(t)
	var st atomic.Pointer[State]
	p := &poller{src: s, state: &st, lastGood: time.Now()}
	ctx := context.Background()

	p.step(ctx)
	if st.Load().Mode != NeedLogin {
		t.Fatal("without a saved login the frame must ask for one")
	}
	saveToken(s.tokenFile, "r1")
	if wait := p.step(ctx); st.Load().Mode != Record || !st.Load().Playing || wait != 1300*time.Millisecond {
		t.Fatalf("playing: %+v wait %v", st.Load().Mode, wait)
	}
	if b, _ := os.ReadFile(s.tokenFile); string(b) != `{"refresh_token":"r2"}` {
		t.Fatalf("rotated login not saved: %s", b)
	}
	f.expired.Store(true) // access token dies early
	p.step(ctx)
	if st.Load().Mode != Record || f.tokens.Load() != 2 || f.covers.Load() != 1 {
		t.Fatalf("renewal: tokens %d covers %d", f.tokens.Load(), f.covers.Load())
	}
	f.status.Store(429)
	if wait := p.step(ctx); wait != 7*time.Second || st.Load().Mode != Record {
		t.Fatalf("rate limit: wait %v", wait)
	}
	f.status.Store(503)
	var wait time.Duration
	for range 9 {
		wait = p.step(ctx)
	}
	if wait != pollMaxWait || st.Load().Mode != Record {
		t.Fatalf("short outage must keep the picture: %v wait %v", st.Load().Mode, wait)
	}
	p.lastGood = time.Now().Add(-time.Hour)
	p.step(ctx)
	if st.Load().Mode != Offline {
		t.Fatal("long outage must show offline")
	}
	f.status.Store(204)
	p.step(ctx)
	if got := st.Load(); got.Mode != Record || got.Playing || got.Art == nil {
		t.Fatalf("the last record must stay, stopped, for a while: %+v", got.Mode)
	}
	p.lastSong = time.Now().Add(-holdRecord)
	p.step(ctx)
	if st.Load().Mode != Idle {
		t.Fatal("nothing playing for long must show idle")
	}
	f.status.Store(200)
	f.expired.Store(true)
	f.grant.Store(true) // access revoked by the user
	p.step(ctx)
	n := f.tokens.Load()
	p.step(ctx)
	if st.Load().Mode != NeedLogin || f.tokens.Load() != n {
		t.Fatal("a revoked login must be reported and not retried")
	}
	f.grant.Store(false)
	saveToken(s.tokenFile, "r3") // logged in again while running
	p.step(ctx)
	if st.Load().Mode != Record {
		t.Fatal("new login not picked up")
	}
}

func TestLoginByPaste(t *testing.T) {
	_, s := newFake(t)
	s.redirect = "http://127.0.0.1:1/callback" // port cannot be opened, so only pasting works
	in, typed := io.Pipe()
	shown, out := io.Pipe()
	done := make(chan error, 1)
	go func() { done <- s.login(context.Background(), in, out) }()
	go func() {
		buf := make([]byte, 4096)
		var text string
		for !strings.Contains(text, "\n\n2.") && !strings.Contains(text, "2. If") {
			n, _ := shown.Read(buf)
			text += string(buf[:n])
		}
		go io.Copy(io.Discard, shown)
		u, _ := url.Parse(strings.Fields(text[strings.Index(text, s.accounts):])[0])
		io.WriteString(typed, "http://127.0.0.1:1/callback?code=x&state=wrong\n")
		io.WriteString(typed, "http://127.0.0.1:1/callback?code=x&state="+u.Query().Get("state")+"\n")
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("login did not finish")
	}
	if b, _ := os.ReadFile(s.tokenFile); !strings.Contains(string(b), "r2") {
		t.Fatalf("login not saved: %s", b)
	}
}

type fakePanel struct {
	t                  *testing.T
	shown, drawn, last int
	dimmed             []int
	onShow             func(slot int)
}

func (p *fakePanel) Show(*Frame)         { p.shown++; p.last = -1 }
func (p *fakePanel) SetBrightness(b int) { p.dimmed = append(p.dimmed, b) }
func (p *fakePanel) Close()              {}
func (p *fakePanel) Load(slot int, _ *Frame) {
	if slot == p.last {
		p.t.Error("drew into the frame on show")
	}
	p.drawn++
}
func (p *fakePanel) Flip(slot int) {
	p.shown++
	p.last = slot
	if p.onShow != nil {
		p.onShow(slot)
	}
	time.Sleep(time.Millisecond)
}

func TestSpinReusesFrames(t *testing.T) {
	var st atomic.Pointer[State]
	level := 40
	run := func(p *fakePanel) (beats int) {
		ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
		defer cancel()
		spin(ctx, p, st.Load, 10, func(*State) int { return level }, func() { beats++ })
		return
	}
	st.Store(&State{Mode: Idle})
	p := &fakePanel{t: t, last: -1}
	if beats := run(p); p.shown != 1 || p.drawn != 0 || beats != 1 {
		t.Errorf("idle: %d shown, %d drawn, %d beats", p.shown, p.drawn, beats)
	}
	one, two := quadArt(), quadArt()
	st.Store(&State{Mode: Record, Art: one, Playing: true})
	p = &fakePanel{t: t, last: -1}
	p.onShow = func(slot int) {
		switch {
		case p.shown == 35: // a new cover is redrawn once per frame
			st.Store(&State{Mode: Record, Art: two, Playing: true})
		case p.shown == 60: // pausing holds the frame
			st.Store(&State{Mode: Record, Art: two})
		case p.shown == 61:
			t.Error("moved while paused")
		}
	}
	if run(p); p.drawn != 20 || p.shown != 60 {
		t.Errorf("record: %d shown, %d drawn", p.shown, p.drawn)
	}
	p.onShow = nil
	st.Store(&State{Mode: Record, Art: one})
	p.shown, p.drawn = 0, 0
	if run(p); p.drawn != 1 || p.shown != 1 {
		t.Errorf("paused with a new cover: %d shown, %d drawn", p.shown, p.drawn)
	}
}

func TestSpinDimsStoredFrames(t *testing.T) {
	var st atomic.Pointer[State]
	st.Store(&State{Mode: Record, Art: quadArt(), Playing: true})
	level := 40
	p := &fakePanel{t: t, last: -1}
	p.onShow = func(int) {
		if p.shown == 30 {
			level = 15
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 1300*time.Millisecond)
	defer cancel()
	spin(ctx, p, st.Load, 10, func(*State) int { return level }, func() {})
	if p.drawn != 20 || len(p.dimmed) != 2 || p.dimmed[1] != 15 {
		t.Errorf("%d drawn, brightness %v", p.drawn, p.dimmed)
	}
}

func TestReadConfig(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c")
	os.WriteFile(p, []byte("# x\nA=1\n B = \"two=2\" \n"), 0o600)
	c, err := readConfig(p)
	if err != nil || c["A"] != "1" || c["B"] != "two=2" {
		t.Fatal(c, err)
	}
	if _, err := readConfig(p + "no"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}

func BenchmarkRecord(b *testing.B) {
	r, a, f := newRenderer(), quadArt(), new(Frame)
	for i := range b.N {
		r.record(f, a, float64(i))
	}
}

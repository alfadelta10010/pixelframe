// Pixelframe shows the album art playing on Spotify as a spinning record on a 64x64 LED panel.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

const usage = `usage: pixelframe [flags] <command>

  run       show what is playing (needs root for the panel)
  pattern   show a wiring test: red, green / blue, grey, white border (needs root)
  demo      spin a sample record without Spotify (needs root)
  auth      log in to Spotify; run as the service user, not root
  portal    open a setup network when the Wi-Fi has a login page (needs root)
  preview   write sample frames as PNG files into the current directory

flags:
`

type options struct {
	dir, user, mapping, probe              string
	brightness, slowdown, pwmBits, refresh int
	rpm                                    float64
	showRefresh                            bool
}

// turn is the number of frames in one turn of the record.
func (o options) turn() int { return int(float64(o.refresh)*60/o.rpm + 0.5) }

func main() {
	log.SetFlags(0) // journald adds the time
	var o options
	flag.StringVar(&o.dir, "dir", "/var/lib/pixelframe", "folder with config.env and the saved Spotify login")
	flag.StringVar(&o.user, "user", "spotify", "user to switch to once the panel is running")
	flag.StringVar(&o.mapping, "mapping", "adafruit-hat-pwm", "panel wiring; adafruit-hat if GPIO4 and GPIO18 are not joined")
	flag.IntVar(&o.brightness, "brightness", 40, "percent, 1-100")
	flag.IntVar(&o.slowdown, "slowdown", 1, "GPIO slowdown; raise it if the picture glitches")
	flag.IntVar(&o.pwmBits, "pwm-bits", 9, "colour depth, 1-11; lower refreshes faster")
	flag.IntVar(&o.refresh, "refresh", 65, "panel refreshes and record frames per second; keep it below what the Pi can reach, or brightness wavers")
	flag.BoolVar(&o.showRefresh, "show-refresh", false, "print the panel refresh rate")
	flag.Float64Var(&o.rpm, "rpm", 20, "record speed")
	flag.StringVar(&o.probe, "probe", probeURL, "address that answers 204 when the internet is reachable")
	flag.Usage = func() { fmt.Fprint(os.Stderr, usage); flag.PrintDefaults() }
	flag.Parse()
	if flag.NArg() != 1 || o.brightness < 1 || o.brightness > 100 || o.pwmBits < 1 || o.pwmBits > 11 ||
		o.rpm < 1 || o.rpm > 100 || o.slowdown < 1 || o.refresh < 30 || o.refresh > 200 {
		flag.Usage()
		os.Exit(2)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var err error
	switch flag.Arg(0) {
	case "run":
		err = run(ctx, o)
	case "pattern":
		err = pattern(ctx, o)
	case "demo":
		err = demo(ctx, o)
	case "auth":
		err = auth(ctx, o)
	case "portal":
		debug.SetGCPercent(50)
		err = portal(ctx, o.probe)
	case "preview":
		err = preview()
	default:
		flag.Usage()
		os.Exit(2)
	}
	if err != nil && !errors.Is(err, context.Canceled) {
		stop()
		log.Fatal("pixelframe: ", err)
	}
}

func run(ctx context.Context, o options) error {
	debug.SetMemoryLimit(32 << 20) // collect harder instead of growing past this
	debug.SetGCPercent(50)

	cfg, err := readConfig(filepath.Join(o.dir, "config.env"))
	if err != nil {
		return err
	}
	sp, err := newSpotify(cfg, filepath.Join(o.dir, "token.json"))
	if err != nil {
		return err
	}
	dim, err := newDimmer(cfg, o.brightness)
	if err != nil {
		return err
	}
	d, err := openDisplay(o, o.user)
	if err != nil {
		return err
	}
	defer d.Close()

	var state atomic.Pointer[State]
	state.Store(&State{Mode: Starting})
	p := &poller{src: sp, state: &state}
	go p.run(ctx)
	notify("READY=1")
	var notice atomic.Pointer[State]
	go watchNotice(ctx, qrFile, notice.Store)
	current := func() *State {
		if n := notice.Load(); n != nil {
			return n
		}
		return state.Load()
	}
	bright := func(st *State) int {
		if st.Mode == Notice {
			return dim.day // phones must be able to scan the QR code at night too
		}
		return dim.at(time.Now())
	}
	spin(ctx, d, current, o.turn(), bright, func() { notify("WATCHDOG=1") })
	notify("STOPPING=1")
	return nil
}

func pattern(ctx context.Context, o options) error {
	d, err := openDisplay(o, o.user)
	if err != nil {
		return err
	}
	defer d.Close()
	f := new(Frame)
	newRenderer().quadrants(f)
	d.Show(f)
	log.Print("pattern on the panel; Ctrl-C to stop")
	<-ctx.Done()
	return nil
}

func demo(ctx context.Context, o options) error {
	d, err := openDisplay(o, o.user)
	if err != nil {
		return err
	}
	defer d.Close()
	var state atomic.Pointer[State]
	state.Store(&State{Mode: Record, Art: scaleArt(sampleArt()), Playing: true})
	spin(ctx, d, state.Load, o.turn(), func(*State) int { return o.brightness }, func() {})
	return nil
}

func auth(ctx context.Context, o options) error {
	if os.Geteuid() == 0 {
		return fmt.Errorf("run auth as user %s, not root, or the service cannot update the login", o.user)
	}
	cfg, err := readConfig(filepath.Join(o.dir, "config.env"))
	if err != nil {
		return err
	}
	sp, err := newSpotify(cfg, filepath.Join(o.dir, "token.json"))
	if err != nil {
		return err
	}
	if err := sp.login(ctx, os.Stdin, os.Stdout); err != nil {
		return err
	}
	if _, err := sp.Current(ctx); err != nil {
		return fmt.Errorf("logged in, but Spotify refused the first request: %w", err)
	}
	fmt.Println("\nLogged in. The frame picks it up within a few seconds.")
	return nil
}

// readConfig reads KEY=value lines; # starts a comment line and quotes around values are optional.
func readConfig(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	cfg := map[string]string{}
	lines := bufio.NewScanner(f)
	for lines.Scan() {
		line := strings.TrimSpace(lines.Text())
		if line == "" || line[0] == '#' {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("%s: expected KEY=value lines", path)
		}
		v = strings.TrimSpace(v)
		if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
			v = v[1 : len(v)-1]
		}
		cfg[strings.TrimSpace(k)] = v
	}
	return cfg, lines.Err()
}

// notify tells systemd about readiness and liveness; it does nothing outside systemd.
func notify(msg string) {
	path := os.Getenv("NOTIFY_SOCKET")
	if path == "" {
		return
	}
	c, err := net.DialUnix("unixgram", nil, &net.UnixAddr{Name: path, Net: "unixgram"})
	if err != nil {
		return
	}
	defer c.Close()
	c.Write([]byte(msg))
}

// sampleArt stands in for an album cover: four coloured quarters.
func sampleArt() image.Image {
	art := image.NewRGBA(image.Rect(0, 0, 300, 300))
	quad := [4]color.RGBA{{238, 70, 60, 255}, {245, 180, 40, 255}, {35, 150, 235, 255}, {65, 185, 95, 255}}
	for y := range 300 {
		for x := range 300 {
			art.SetRGBA(x, y, quad[y/150*2+x/150])
		}
	}
	return art
}

func preview() error {
	r, a, f := newRenderer(), scaleArt(sampleArt()), new(Frame)
	for _, deg := range []float64{0, 45, 90, 135} {
		r.record(f, a, deg)
		if err := writePNG(fmt.Sprintf("record-%03.0f.png", deg), f); err != nil {
			return err
		}
	}
	for name, m := range map[string]Mode{"idle": Idle, "offline": Offline, "login": NeedLogin} {
		r.ring(f, ringColour[m])
		if err := writePNG(name+".png", f); err != nil {
			return err
		}
	}
	return nil
}

func writePNG(name string, f *Frame) error {
	img := image.NewRGBA(image.Rect(0, 0, panel, panel))
	for i := range panel * panel {
		copy(img.Pix[i*4:], f[i*3:i*3+3])
		img.Pix[i*4+3] = 255
	}
	out, err := os.Create(name)
	if err != nil {
		return err
	}
	if err := png.Encode(out, img); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

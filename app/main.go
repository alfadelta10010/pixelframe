// Pixelframe shows the album art playing on Spotify as a spinning record on a 64x64 LED panel.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync/atomic"
	"syscall"
)

const usage = `usage: pixelframe [flags] <command>

  run       show what is playing (needs root for the panel)
  pattern   show a wiring test: red, green / blue, grey, white border (needs root)
  auth      log in to Spotify; run as the service user, not root

flags:
`

type options struct {
	dir, user, mapping                     string
	brightness, slowdown, pwmBits, refresh int
	fps, rpm                               float64
	showRefresh                            bool
}

func main() {
	log.SetFlags(0) // journald adds the time
	var o options
	flag.StringVar(&o.dir, "dir", "/var/lib/pixelframe", "folder with config.env and the saved Spotify login")
	flag.StringVar(&o.user, "user", "spotify", "user to switch to once the panel is running")
	flag.StringVar(&o.mapping, "mapping", "adafruit-hat", "panel wiring; adafruit-hat-pwm if GPIO4 and GPIO18 are joined")
	flag.IntVar(&o.brightness, "brightness", 50, "percent, 1-100")
	flag.IntVar(&o.slowdown, "slowdown", 1, "GPIO slowdown; raise it if the picture glitches")
	flag.IntVar(&o.pwmBits, "pwm-bits", 9, "colour depth, 1-11; lower refreshes faster")
	flag.IntVar(&o.refresh, "refresh", 100, "panel refresh limit in Hz, 0 = none")
	flag.BoolVar(&o.showRefresh, "show-refresh", false, "print the panel refresh rate")
	flag.Float64Var(&o.fps, "fps", 20, "frames per second while the record turns")
	flag.Float64Var(&o.rpm, "rpm", 20, "record speed")
	flag.Usage = func() { fmt.Fprint(os.Stderr, usage); flag.PrintDefaults() }
	flag.Parse()
	if flag.NArg() != 1 || o.brightness < 1 || o.brightness > 100 || o.pwmBits < 1 || o.pwmBits > 11 ||
		o.fps <= 0 || o.rpm <= 0 || o.slowdown < 1 || o.refresh < 0 {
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
	case "auth":
		err = auth(ctx, o)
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
	spin(ctx, d, &state, o.fps, o.rpm, func() { notify("WATCHDOG=1") })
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

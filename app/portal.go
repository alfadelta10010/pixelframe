package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"rsc.io/qr"
)

// Wi-Fi with a login page: the page must see the login come from this Pi. While such a page
// blocks us, the Pi opens its own small network and passes a phone's traffic on through its own
// address, so logging in on the phone logs in the Pi. The panel shows a QR code to join.
// If the page is a plain name and password form, the phone gets the Pi's own form instead, and
// the Pi can save the answer and log in by itself from then on.

const (
	setupSSID   = "pixelframe"
	setupSubnet = "10.77.0.1/24"
	setupIface  = "ap0"
	formAddr    = "10.77.0.1:8077"
	uplink      = "wlan0"
	portalRun   = "/run/pixelframe-portal"
	portalState = "/var/lib/pixelframe-portal"
	dnsConf     = "/etc/NetworkManager/dnsmasq-shared.d/pixelframe.conf"
	probeURL    = "http://connectivitycheck.gstatic.com/generate_204"
)

var qrFile = filepath.Join(portalRun, "qr")

type reach uint8

const (
	unreachable reach = iota
	captive
	online
)

// probe asks for a page that always answers 204; a login page answers something else.
// dns lists the servers to ask, or is empty for the system's own resolver.
func probe(ctx context.Context, url string, dns []string) reach {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return unreachable
	}
	res, err := webClient(dns).Do(req)
	if err != nil {
		return unreachable
	}
	defer res.Body.Close()
	io.CopyN(io.Discard, res.Body, 4096)
	switch {
	case res.StatusCode == http.StatusNoContent:
		return online
	case res.StatusCode < 400, res.StatusCode == http.StatusNetworkAuthenticationRequired:
		return captive
	}
	return unreachable
}

// gate decides when the setup network opens and closes, so that one odd answer changes nothing.
type gate struct {
	open            bool
	captive, online int
	lost            int
}

// next takes one probe result and reports whether the setup network should be open.
func (g *gate) next(r reach) bool {
	switch r {
	case captive:
		g.captive, g.online, g.lost = g.captive+1, 0, 0
	case online:
		g.captive, g.online, g.lost = 0, g.online+1, 0
	default:
		g.captive, g.online, g.lost = 0, 0, g.lost+1
	}
	if !g.open && g.captive >= 2 {
		g.open = true
	} else if g.open && (g.online >= 2 || g.lost >= 12) {
		g.open = false
	}
	return g.open
}

func portal(ctx context.Context, url string) error {
	if os.Geteuid() != 0 {
		return errors.New("portal needs root to open the setup network")
	}
	pass, err := setupPassword(filepath.Join(portalState, "password"))
	if err != nil {
		return err
	}
	closeSetup() // leftovers of an earlier crash
	defer closeSetup()
	notify("READY=1")

	var g gate
	var tail reviver
	auto := &autoLogin{probe: url, file: filepath.Join(portalState, "login.json"), page: filepath.Join(portalState, "page.html")}
	stopForm := func() {}
	defer func() { stopForm() }()
	up := false
	for {
		var dns []string
		r := probe(ctx, url, nil)
		if r == unreachable {
			// The system resolver may not work behind a login page; ask the network's own.
			if own := uplinkDNS(ctx); len(own) > 0 {
				if r = probe(ctx, url, own); r != unreachable {
					dns = own
				}
			}
		}
		if r == captive && auto.retry(ctx, uplinkSSID(ctx), dns) {
			r = online
		}
		if ctx.Err() != nil {
			return nil
		}
		want := g.next(r)
		if want && !up {
			log.Print("portal: this Wi-Fi wants a login; opening network ", setupSSID)
			if err := openSetup(ctx, pass); err != nil {
				log.Print("portal: ", err)
				closeSetup()
				g = gate{}
			} else {
				up = true
				stopForm = offerForm(ctx, auto, dns)
			}
		} else if !want && up {
			log.Print("portal: closing network ", setupSSID)
			stopForm()
			stopForm = func() {}
			closeSetup()
			up = false
		}
		wait := 10 * time.Second
		if r == online && !up {
			wait = time.Minute
			if tail.due(tailnetLost(ctx, tailscaleSocket)) {
				log.Print("portal: Tailscale is stuck offline; restarting it")
				if _, err := command(ctx, "systemctl", "try-restart", "tailscaled"); err != nil {
					log.Print("portal: ", err)
				}
			}
		}
		notify("WATCHDOG=1")
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(wait):
		}
	}
}

// offerForm shows phones the Pi's own login form if it can fill in the network's page. Otherwise
// phones reach that page directly.
func offerForm(ctx context.Context, auto *autoLogin, dns []string) (stop func()) {
	auto.mu.Lock()
	_, err := auto.find(ctx, dns)
	auto.mu.Unlock()
	if err != nil {
		log.Print("portal: leaving the login page to the phone: ", err)
		return func() {}
	}
	form := &phoneForm{auto: auto, ssid: uplinkSSID(ctx), dns: dns, ctx: ctx, done: passPhones}
	stop, err = form.serve(formAddr)
	if err == nil {
		_, err = command(ctx, "nft", "add table ip pixelframe; "+
			"add chain ip pixelframe phone { type nat hook prerouting priority -110; }; "+
			"add rule ip pixelframe phone iifname "+setupIface+" tcp dport 80 redirect to :8077")
		if err != nil {
			stop()
		}
	}
	if err != nil {
		log.Print("portal: ", err)
		return func() {}
	}
	return stop
}

// passPhones stops sending phones to the Pi's form.
func passPhones() { command(context.Background(), "nft", "delete table ip pixelframe") }

func openSetup(ctx context.Context, pass string) error {
	link, err := command(ctx, "iw", "dev", uplink, "link")
	if err != nil {
		return err
	}
	ch, err := channelOf(link)
	if err != nil {
		return err
	}
	// Phones must use this network's own name servers, or its login page may not be found.
	conf := ""
	if dns := uplinkDNS(ctx); len(dns) > 0 {
		conf = "no-resolv\n"
		for _, s := range dns {
			conf += "server=" + s + "\n"
		}
	}
	if err := os.MkdirAll(filepath.Dir(dnsConf), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(dnsConf, []byte(conf), 0o644); err != nil {
		return err
	}
	for _, args := range [][]string{
		{"iw", "dev", uplink, "interface", "add", setupIface, "type", "__ap"},
		{"nmcli", "dev", "set", setupIface, "managed", "yes"},
		// The radio has one channel at a time, so the setup network shares the uplink's.
		{"nmcli", "con", "add", "save", "no", "type", "wifi", "ifname", setupIface, "con-name", setupIface,
			"autoconnect", "no", "ssid", setupSSID, "802-11-wireless.mode", "ap",
			"802-11-wireless.band", "bg", "802-11-wireless.channel", strconv.Itoa(ch),
			"wifi-sec.key-mgmt", "wpa-psk", "wifi-sec.proto", "rsn", "wifi-sec.pairwise", "ccmp",
			"wifi-sec.pmf", "disable", "wifi-sec.psk", pass,
			"ipv4.method", "shared", "ipv4.addresses", setupSubnet, "ipv6.method", "disabled"},
		{"nmcli", "--wait", "25", "con", "up", setupIface},
	} {
		if _, err := command(ctx, args...); err != nil {
			return err
		}
	}
	return os.WriteFile(qrFile, []byte("WIFI:T:WPA;S:"+setupSSID+";P:"+pass+";;"), 0o644)
}

// closeSetup removes everything openSetup made; it is safe to call when nothing is there.
func closeSetup() {
	ctx := context.Background()
	os.Remove(qrFile)
	os.Remove(dnsConf)
	passPhones()
	command(ctx, "nmcli", "con", "delete", setupIface)
	command(ctx, "iw", "dev", setupIface, "del")
}

func command(ctx context.Context, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, args[0], args[1:]...).CombinedOutput()
	if err != nil {
		// Not the arguments: they can hold the password.
		return "", fmt.Errorf("%s %s: %w: %s", args[0], args[1], err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

func uplinkDNS(ctx context.Context) []string {
	out, err := command(ctx, "nmcli", "-g", "IP4.DNS", "dev", "show", uplink)
	if err != nil {
		return nil
	}
	return parseDNS(out)
}

func parseDNS(out string) []string {
	var dns []string
	for _, s := range strings.FieldsFunc(out, func(r rune) bool { return r == '|' || r == ' ' || r == '\n' }) {
		if net.ParseIP(s) != nil {
			dns = append(dns, s)
		}
	}
	return dns
}

var ssidLine = regexp.MustCompile(`(?m)^\s*SSID: (.+)$`)

// uplinkSSID names the Wi-Fi in use, or is empty.
func uplinkSSID(ctx context.Context) string {
	link, _ := command(ctx, "iw", "dev", uplink, "link")
	if m := ssidLine.FindStringSubmatch(link); m != nil {
		return m[1]
	}
	return ""
}

var freqLine = regexp.MustCompile(`freq: (\d+)`)

// channelOf reads the 2.4 GHz channel from `iw dev wlan0 link`.
func channelOf(link string) (int, error) {
	m := freqLine.FindStringSubmatch(link)
	if m == nil {
		return 0, errors.New("not connected to a Wi-Fi network")
	}
	f, _ := strconv.Atoi(m[1])
	if ch := (f - 2407) / 5; ch >= 1 && ch <= 13 {
		return ch, nil
	}
	return 0, fmt.Errorf("no setup channel for %d MHz", f)
}

// setupPassword returns the setup network's password, made up once per device.
func setupPassword(path string) (string, error) {
	if b, err := os.ReadFile(path); err == nil && len(strings.TrimSpace(string(b))) >= 8 {
		return strings.TrimSpace(string(b)), nil
	}
	pass := strings.ToLower(rand.Text()[:10])
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	return pass, os.WriteFile(path, []byte(pass+"\n"), 0o600)
}

// qrFrame draws text as a QR code with 2x2 LEDs per module, lit background, dark modules.
func qrFrame(text string) (*Frame, error) {
	code, err := qr.Encode(text, qr.M)
	if err != nil {
		return nil, err
	}
	margin := (panel - 2*code.Size) / 2
	if margin < 2 {
		return nil, errors.New("QR code does not fit the panel")
	}
	f := new(Frame)
	for y := range panel {
		for x := range panel {
			mx, my := x-margin, y-margin
			if mx >= 0 && my >= 0 && code.Black(mx/2, my/2) {
				continue
			}
			o := (y*panel + x) * 3
			f[o], f[o+1], f[o+2] = 150, 150, 150
		}
	}
	return f, nil
}

// watchNotice hands the QR code to the display loop while the portal service asks for it.
func watchNotice(ctx context.Context, path string, set func(*State)) {
	shown := ""
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for {
		b, _ := os.ReadFile(path) // absent most of the time
		if text := string(b); text != shown {
			shown = text
			if f, err := qrFrame(text); text != "" && err == nil {
				set(&State{Mode: Notice, Picture: f})
			} else {
				set(nil)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

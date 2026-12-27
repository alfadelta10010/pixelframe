package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"time"
)

// Wi-Fi with a login page: the page must see the login come from this Pi. While such a page
// blocks us, the Pi opens its own small network and passes a phone's traffic on through its own
// address, so logging in on the phone logs in the Pi. The panel shows a QR code to join.

const (
	setupSSID   = "pixelframe"
	setupSubnet = "10.77.0.1/24"
	setupIface  = "ap0"
	uplink      = "wlan0"
	portalRun   = "/run/pixelframe-portal"
	portalState = "/var/lib/pixelframe-portal"
	dnsConf     = "/etc/NetworkManager/dnsmasq-shared.d/pixelframe.conf"
	probeURL    = "http://connectivitycheck.gstatic.com/generate_204"
)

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
	dialer := &net.Dialer{}
	if len(dns) > 0 {
		dialer.Resolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, network, net.JoinHostPort(dns[0], "53"))
		}}
	}
	client := http.Client{
		Transport:     &http.Transport{DialContext: dialer.DialContext, DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return unreachable
	}
	res, err := client.Do(req)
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

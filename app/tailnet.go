package main

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"time"
)

// After a network change Tailscale starts several secure connections at once. Next to the panel
// the Zero is too slow for that: they time out, and it tries again without end. A fresh start
// connects in about 20 seconds, so the portal service restarts Tailscale when it stays stuck.

const tailscaleSocket = "/run/tailscale/tailscaled.sock"

// tailnetLost reports whether Tailscale is running but cut off from its servers. It is false
// when Tailscale is absent, logged out or not answering.
func tailnetLost(ctx context.Context, socket string) bool {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	client := http.Client{Transport: &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, "unix", socket)
		},
	}}
	req, err := http.NewRequestWithContext(ctx, "GET", "http://local-tailscaled.sock/localapi/v0/status?peers=false", nil)
	if err != nil {
		return false
	}
	res, err := client.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	var status struct {
		BackendState string
		Self         *struct{ Online bool }
	}
	if res.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(res.Body, maxJSON)).Decode(&status) != nil {
		return false
	}
	return status.BackendState == "Running" && status.Self != nil && !status.Self.Online
}

// reviver decides when a restart is due, with a pause after each so that an outage on
// Tailscale's side does not cause one every minute.
type reviver struct{ lost, pause int }

func (r *reviver) due(lost bool) bool {
	if r.pause > 0 {
		r.pause--
		return false
	}
	if !lost {
		r.lost = 0
		return false
	}
	if r.lost++; r.lost < 2 {
		return false
	}
	r.lost, r.pause = 0, 5
	return true
}

package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func TestProbe(t *testing.T) {
	status := 204
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if status == 302 {
			w.Header().Set("Location", "/login")
		}
		w.WriteHeader(status)
	}))
	for s, want := range map[int]reach{204: online, 200: captive, 302: captive, 511: captive, 503: unreachable, 404: unreachable} {
		status = s
		if got := probe(context.Background(), srv.URL, nil); got != want {
			t.Errorf("status %d: got %d, want %d", s, got, want)
		}
	}
	srv.Close()
	if got := probe(context.Background(), srv.URL, nil); got != unreachable {
		t.Errorf("closed server: got %d", got)
	}
}

func TestGate(t *testing.T) {
	var g gate
	step := func(r reach, want bool) {
		t.Helper()
		if g.next(r) != want {
			t.Fatalf("after %d: open is %v", r, !want)
		}
	}
	step(captive, false) // one odd answer is not enough
	step(online, false)
	step(captive, false)
	step(captive, true)
	step(online, true)
	step(captive, true) // login not finished
	step(online, true)
	step(online, false)
	step(captive, false)
	step(captive, true)
	for range 11 {
		step(unreachable, true)
	}
	step(unreachable, false) // the Wi-Fi itself is gone
}

func TestParseNetworkTools(t *testing.T) {
	if got := parseDNS("192.168.1.1 | 1.1.1.1\n"); !slices.Equal(got, []string{"192.168.1.1", "1.1.1.1"}) {
		t.Error(got)
	}
	if ch, err := channelOf("Connected to aa\n\tSSID: x\n\tfreq: 2447.0\n"); ch != 8 || err != nil {
		t.Error(ch, err)
	}
	if _, err := channelOf("Not connected.\n"); err == nil {
		t.Error("accepted no link")
	}
}

package main

import (
	"context"
	"net/http"
	"net/http/httptest"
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

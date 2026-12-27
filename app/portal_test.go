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

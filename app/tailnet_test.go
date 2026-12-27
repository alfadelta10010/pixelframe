package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"testing"
)

func TestTailnetLost(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "s")
	if tailnetLost(context.Background(), socket) {
		t.Error("lost without Tailscale installed")
	}
	l, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	reply := ""
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/localapi/v0/status" {
			t.Error(r.URL)
		}
		io.WriteString(w, reply)
	})}
	go srv.Serve(l)
	defer srv.Close()
	for body, want := range map[string]bool{
		`{"BackendState":"Running","Self":{"Online":false}}`:    true,
		`{"BackendState":"Running","Self":{"Online":true}}`:     false,
		`{"BackendState":"NeedsLogin","Self":{"Online":false}}`: false,
		`{"BackendState":"Running"}`:                            false,
		`oops`:                                                  false,
	} {
		reply = body
		if got := tailnetLost(context.Background(), socket); got != want {
			t.Errorf("%s: got %v", body, got)
		}
	}
}

func TestReviver(t *testing.T) {
	var r reviver
	for i, step := range []struct{ lost, want bool }{
		{true, false}, {false, false}, {true, false}, {true, true}, // two in a row
		{true, false}, {true, false}, {true, false}, {true, false}, {true, false}, // pause
		{true, false}, {true, true},
	} {
		if got := r.due(step.lost); got != step.want {
			t.Fatalf("step %d: got %v", i, got)
		}
	}
}

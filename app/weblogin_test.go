package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

// fakeGate behaves like a FortiGate firewall: every page leads to its login form until the
// right name and password arrive with the session code.
type fakeGate struct {
	*httptest.Server
	in    atomic.Bool
	posts atomic.Int32
}

func newGate(t *testing.T, script bool) *fakeGate {
	g := &fakeGate{}
	var code atomic.Int32
	g.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		form := func(note string) {
			fmt.Fprintf(w, `<html><body><h1>%s</h1><FORM action="/" method="post">
<input type="hidden" name="4Tredir" value="http://x/?a=1&amp;b=2"><input type=hidden name=magic value='m%d'>
<input name="username" id="ft_un"><br><input name="password" type="password" autocomplete="off">
<input type="submit" value="Continue"></FORM></body></html>`, note, code.Load())
		}
		switch {
		case r.Method == "POST":
			g.posts.Add(1)
			if r.FormValue("magic") == fmt.Sprintf("m%d", code.Load()) && r.FormValue("4Tredir") == "http://x/?a=1&b=2" &&
				r.FormValue("username") == "ann" && r.FormValue("password") == "p&ss w=rd é" {
				g.in.Store(true)
				http.Redirect(w, r, "/keepalive?1", http.StatusSeeOther)
				return
			}
			form("Authentication Failed")
		case r.URL.Path == "/fgtauth":
			code.Add(1)
			form("Authentication Required")
		case g.in.Load():
			w.WriteHeader(204)
		case script:
			fmt.Fprintf(w, `<html><body><script language="JavaScript">window.location="%s/fgtauth?60cf";</script></body></html>`, g.URL)
		default:
			http.Redirect(w, r, "/fgtauth?60cf", http.StatusSeeOther)
		}
	}))
	t.Cleanup(g.Close)
	return g
}

func TestWebLogin(t *testing.T) {
	ctx := context.Background()
	for _, script := range []bool{false, true} {
		g := newGate(t, script)
		p, err := findLogin(ctx, g.URL+"/generate_204", nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := p.submit(ctx, "ann", "wrong"); !errors.Is(err, errRefused) || g.in.Load() {
			t.Fatal("wrong password:", err)
		}
		if err := p.submit(ctx, "ann", "p&ss w=rd é"); err != nil || !g.in.Load() {
			t.Fatal("right password:", err)
		}
		if probe(ctx, g.URL, nil) != online {
			t.Fatal("not online after the login")
		}
	}
}

func TestWebLoginLeavesOtherPages(t *testing.T) {
	for _, page := range []string{
		`<p>Welcome</p><a href="/ok">Accept</a>`,
		`<form method="post"><input name="u"><input type="password" name="p"><input name="sms"></form>`,
		`<form method="post" action="http://other.example/"><input name="u"><input type="password" name="p"></form>`,
		`<form><input name="u"><input type="password" name="p"></form>`, // would put the password in the address
		`<script>location.href="/"</script>`,
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, page) }))
		if _, err := findLogin(context.Background(), srv.URL, nil); err == nil {
			t.Error("accepted", page)
		}
		srv.Close()
	}
}

func TestSavedLogin(t *testing.T) {
	path := filepath.Join(t.TempDir(), "login.json")
	if loadLogin(path).fits("flat", &loginPage{host: "h:1000"}) {
		t.Fatal("fits without a saved login")
	}
	l := &savedLogin{"flat", "h:1000", "ann", "p"}
	if err := l.save(path); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(path); st.Mode().Perm() != 0o600 {
		t.Error("readable by others")
	}
	got := loadLogin(path)
	if !got.fits("flat", &loginPage{host: "h:1000"}) || got.fits("cafe", &loginPage{host: "h:1000"}) || got.fits("flat", &loginPage{host: "evil:1000"}) {
		t.Error("sent to the wrong place", got)
	}
}

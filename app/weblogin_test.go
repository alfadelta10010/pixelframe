package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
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

func TestPhoneFormThenAutomaticLogin(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	g := newGate(t, false)
	auto := &autoLogin{probe: g.URL + "/generate_204", file: filepath.Join(dir, "login.json"), page: filepath.Join(dir, "page.html")}
	released := 0
	form := &phoneForm{auto: auto, ssid: "flat <b>", ctx: ctx, done: func() { released++ }}
	send := func(v url.Values) string {
		w, method := httptest.NewRecorder(), "POST"
		if v == nil {
			method = "GET"
		}
		r := httptest.NewRequest(method, "http://captive.apple.com/hotspot-detect.html", strings.NewReader(v.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		form.ServeHTTP(w, r)
		return w.Body.String()
	}
	if s := send(nil); !strings.Contains(s, "flat &lt;b&gt;") || strings.Contains(s, "%!") {
		t.Fatal(s)
	}
	if s := send(url.Values{"user": {"ann"}, "pass": {"no"}, "save": {"1"}}); !strings.Contains(s, "refused") || loadLogin(auto.file) != nil || released != 0 {
		t.Fatal("wrong password:", s)
	}
	good := url.Values{"user": {"ann"}, "pass": {"p&ss w=rd é"}}
	if s := send(good); !strings.Contains(s, "not saved") || loadLogin(auto.file) != nil || released != 1 {
		t.Fatal("without saving:", s)
	}
	g.in.Store(false)
	if auto.retry(ctx, "flat <b>", nil) {
		t.Fatal("logged in with nothing saved")
	}
	good.Set("save", "1")
	if s := send(good); !strings.Contains(s, "by itself") {
		t.Fatal("saving:", s)
	}
	if b, _ := os.ReadFile(auto.page); !strings.Contains(string(b), "magic") || strings.Contains(string(b), "p&ss") {
		t.Fatal("page copy:", string(b))
	}

	g.in.Store(false) // thrown out
	posts := g.posts.Load()
	if auto.retry(ctx, "cafe", nil) || g.posts.Load() != posts {
		t.Fatal("login sent on another Wi-Fi")
	}
	if !auto.retry(ctx, "flat <b>", nil) || !g.in.Load() {
		t.Fatal("no automatic login")
	}

	g.in.Store(false) // the password was changed
	(&savedLogin{"flat <b>", loadLogin(auto.file).Host, "ann", "old"}).save(auto.file)
	posts = g.posts.Load()
	if auto.retry(ctx, "flat <b>", nil) || auto.retry(ctx, "flat <b>", nil) || g.posts.Load() != posts+1 {
		t.Fatal("a refused login must wait before the next try")
	}
	auto.fails = 50
	auto.next = time.Time{}
	auto.retry(ctx, "flat <b>", nil)
	if d := time.Until(auto.next); d < 14*time.Minute || d > 15*time.Minute {
		t.Fatal("wait", d)
	}
}

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html"
	"log"
	"net"
	"net/http"
	"os"
	"sync"
	"time"
)

// autoLogin fills in the Wi-Fi's login page: from a phone's form the first time, and from the
// saved name and password after that.
type autoLogin struct {
	probe      string
	file, page string // saved login; copy of the last login page, for finding faults

	mu    sync.Mutex // the phone's form and the main loop both log in
	fails int
	next  time.Time
}

// retry logs in with the saved name and password if there is one for this Wi-Fi, and reports
// success. It waits longer after each failure, so that the account is not locked.
func (a *autoLogin) retry(ctx context.Context, ssid string, dns []string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	saved := loadLogin(a.file)
	if saved == nil || time.Now().Before(a.next) {
		return false
	}
	p, err := a.find(ctx, dns)
	if err == nil {
		if !saved.fits(ssid, p) {
			return false
		}
		err = a.enter(ctx, p, saved.User, saved.Pass, dns)
	}
	if err != nil {
		log.Print("portal: automatic login: ", err)
		a.next = time.Now().Add(min(30*time.Second<<min(a.fails, 5), 15*time.Minute))
		a.fails++
		return false
	}
	log.Print("portal: logged in automatically")
	return true
}

// find looks for a form and keeps a copy of the page. The copy never holds what anyone typed.
func (a *autoLogin) find(ctx context.Context, dns []string) (*loginPage, error) {
	p, err := findLogin(ctx, a.probe, dns)
	if err != nil {
		return nil, err
	}
	if old, _ := os.ReadFile(a.page); len(old) != len(p.html) { // the session code changes every time
		if err := writePrivate(a.page, p.html); err != nil {
			log.Print("portal: ", err)
		}
	}
	return p, nil
}

func (a *autoLogin) enter(ctx context.Context, p *loginPage, user, pass string, dns []string) error {
	if err := p.submit(ctx, user, pass); err != nil {
		return err
	}
	for range 3 { // the firewall can take a moment
		if probe(ctx, a.probe, dns) == online {
			a.fails, a.next = 0, time.Time{}
			return nil
		}
		time.Sleep(time.Second)
	}
	return errors.New("the login was sent, but the internet is still blocked")
}

const formPage = `<!DOCTYPE html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Pixelframe</title>
<style>body{font:18px system-ui;max-width:24em;margin:2em auto;padding:0 1em;background:#111;color:#eee}input,button{font:inherit;width:100%%;box-sizing:border-box;padding:.6em;margin:.3em 0 1em;border-radius:.4em;border:1px solid #666}input[type=checkbox]{width:auto;margin-right:.5em}button{background:#1db954;border:0;color:#000}a{color:#8cf}</style>
%s</html>`

// phoneForm asks the phone for the Wi-Fi name and password on behalf of the login page.
type phoneForm struct {
	auto   *autoLogin
	ssid   string
	dns    []string
	done   func() // lets the phone's traffic through again
	ctx    context.Context
	server http.Server
}

func (f *phoneForm) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	show := func(note string) {
		if note != "" {
			note = "<p><b>" + html.EscapeString(note) + "</b></p>"
		}
		fmt.Fprintf(w, formPage, `<h1>Wi-Fi login</h1>`+note+`<p>The record player needs your login for <b>`+html.EscapeString(f.ssid)+`</b>.</p>
<form method="post" action="/"><label>Name<input name="user" autocapitalize="none" autocorrect="off" required></label>
<label>Password<input name="pass" type="password" required></label>
<p><label><input type="checkbox" name="save" value="1" checked>Save on the record player, so it can log in again by itself</label></p>
<button>Log in</button></form>`)
	}
	if r.Method != http.MethodPost {
		show("")
		return
	}
	user, pass := r.PostFormValue("user"), r.PostFormValue("pass")
	if user == "" || pass == "" {
		show("Please fill in both.")
		return
	}
	f.auto.mu.Lock()
	defer f.auto.mu.Unlock()
	p, err := f.auto.find(f.ctx, f.dns)
	if err == nil {
		err = f.auto.enter(f.ctx, p, user, pass, f.dns)
	}
	if err != nil {
		log.Print("portal: login from the phone: ", err)
		show("That did not work: " + err.Error() + ". Please try again.")
		return
	}
	log.Print("portal: logged in from the phone")
	note := "The login was not saved, so this page comes back when the Wi-Fi asks again."
	if r.PostFormValue("save") != "" {
		note = "From now on it logs in by itself."
		if err := (&savedLogin{f.ssid, p.host, user, pass}).save(f.auto.file); err != nil {
			log.Print("portal: ", err)
			note = "The login could not be saved."
		}
	} else {
		os.Remove(f.auto.file)
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, formPage, "<h1>Done</h1><p>The record player is online. "+note+"</p><p>Your phone can go back to its usual network.</p>")
	w.Write(b.Bytes())
	f.done()
}

// serve starts answering on addr until the returned function is called.
func (f *phoneForm) serve(addr string) (func(), error) {
	l, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	f.server = http.Server{Handler: http.MaxBytesHandler(f, 8<<10), ReadTimeout: 10 * time.Second}
	go f.server.Serve(l)
	return func() { f.server.Close() }, nil
}

package main

import (
	"context"
	"encoding/json"
	"errors"
	"html"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Login pages that are a plain name and password form, such as FortiGate's, can be filled in by
// the Pi itself. Other pages are left to the phone.

const maxPage = 256 << 10

// loginPage is a name and password form found behind the probe address.
type loginPage struct {
	host       string // host and port that showed the form and receives it
	action     string
	fields     url.Values // hidden fields, such as the session code
	user, pass string     // names of the two fields to fill in
	html       []byte
	client     *http.Client
}

// webClient keeps cookies and does not follow redirects. dns is as for probe.
func webClient(dns []string) *http.Client {
	dialer := &net.Dialer{}
	if len(dns) > 0 {
		dialer.Resolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, network, net.JoinHostPort(dns[0], "53"))
		}}
	}
	jar, _ := cookiejar.New(nil)
	return &http.Client{
		Jar:           jar,
		Transport:     &http.Transport{DialContext: dialer.DialContext, DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

var (
	errNoForm  = errors.New("the login page is not a plain name and password form")
	errRefused = errors.New("the name or password was refused")

	scriptJump = regexp.MustCompile(`(?i)location(?:\.href)?\s*=\s*["']([^"']+)["']`)
	metaJump   = regexp.MustCompile(`(?i)<meta[^>]+http-equiv=["']?refresh[^>]+url=([^"'>\s]+)`)
	formTag    = regexp.MustCompile(`(?is)<form\b([^>]*)>(.*?)</form>`)
	inputTag   = regexp.MustCompile(`(?is)<input\b([^>]*)>`)
	attribute  = regexp.MustCompile(`(?s)([a-zA-Z-]+)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`)
)

// findLogin follows the network's redirects from the probe address to its login form.
func findLogin(ctx context.Context, probe string, dns []string) (*loginPage, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	client := webClient(dns)
	at, err := url.Parse(probe)
	if err != nil {
		return nil, err
	}
	for range 6 {
		body, next, err := fetch(ctx, client, "GET", at, nil)
		if err != nil {
			return nil, err
		}
		if next == "" {
			if p := parseLogin(at, body); p != nil {
				p.client = client
				return p, nil
			}
			if m := scriptJump.FindSubmatch(body); m != nil {
				next = string(m[1])
			} else if m := metaJump.FindSubmatch(body); m != nil {
				next = string(m[1])
			} else {
				return nil, errNoForm
			}
		}
		if at, err = at.Parse(html.UnescapeString(next)); err != nil {
			return nil, err
		}
	}
	return nil, errors.New("the login page redirects without end")
}

// fetch returns a page, or the address it redirects to.
func fetch(ctx context.Context, client *http.Client, method string, u *url.URL, form url.Values) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, method, u.String(), strings.NewReader(form.Encode()))
	if err != nil {
		return nil, "", errors.New("bad login page address")
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, maxPage))
	if res.StatusCode >= 300 && res.StatusCode < 400 {
		return nil, res.Header.Get("Location"), err
	}
	return body, "", err
}

func attributes(tag []byte) map[string]string {
	a := map[string]string{}
	for _, m := range attribute.FindAllSubmatch(tag, -1) {
		a[strings.ToLower(string(m[1]))] = html.UnescapeString(string(m[2]) + string(m[3]) + string(m[4]))
	}
	return a
}

// parseLogin finds a form with one name and one password field that posts back to its own host.
func parseLogin(at *url.URL, body []byte) *loginPage {
	for _, form := range formTag.FindAllSubmatch(body, -1) {
		f := attributes(form[1])
		action, err := at.Parse(f["action"])
		if err != nil || action.Host != at.Host || !strings.EqualFold(f["method"], "post") {
			continue
		}
		p := &loginPage{host: at.Host, action: action.String(), fields: url.Values{}, html: body}
		texts, passwords := 0, 0
		for _, input := range inputTag.FindAllSubmatch(form[2], -1) {
			a := attributes(input[1])
			name := a["name"]
			if name == "" {
				continue
			}
			switch strings.ToLower(a["type"]) {
			case "", "text", "email":
				p.user = name
				texts++
			case "password":
				p.pass = name
				passwords++
			case "checkbox":
				if a["value"] == "" {
					a["value"] = "on"
				}
				p.fields.Set(name, a["value"])
			case "hidden", "submit":
				p.fields.Set(name, a["value"])
			}
		}
		if texts == 1 && passwords == 1 {
			return p
		}
	}
	return nil
}

// submit sends the form. No error means only that the page did not ask again.
func (p *loginPage) submit(ctx context.Context, user, pass string) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	u, err := url.Parse(p.action)
	if err != nil {
		return err
	}
	form := url.Values{}
	for k, v := range p.fields {
		form[k] = v
	}
	form.Set(p.user, user)
	form.Set(p.pass, pass)
	body, _, err := fetch(ctx, p.client, "POST", u, form)
	if err != nil {
		return err
	}
	if parseLogin(u, body) != nil {
		return errRefused
	}
	return nil
}

// savedLogin is only ever sent to the same login page on the same Wi-Fi.
type savedLogin struct{ SSID, Host, User, Pass string }

func loadLogin(path string) *savedLogin {
	b, err := os.ReadFile(path)
	l := new(savedLogin)
	if err != nil || json.Unmarshal(b, l) != nil || l.Host == "" {
		return nil
	}
	return l
}

func (l *savedLogin) fits(ssid string, p *loginPage) bool {
	return l != nil && ssid != "" && l.SSID == ssid && l.Host == p.host
}

func (l *savedLogin) save(path string) error {
	b, err := json.Marshal(l)
	if err != nil {
		return err
	}
	return writePrivate(path, b)
}

// writePrivate replaces a file in one step, readable by its owner only.
func writePrivate(path string, b []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".new-*") // mode 0600
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

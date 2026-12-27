package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// login runs Spotify's browser login. The browser may be on any machine: either the callback
// reaches this process (ssh -L 8888:127.0.0.1:8888), or the user pastes the address it ended on.
func (s *Spotify) login(ctx context.Context, in io.Reader, out io.Writer) error {
	redirect, err := url.Parse(s.redirect)
	if err != nil {
		return err
	}
	state := rand.Text()
	fmt.Fprintf(out, "1. Open this address in a browser and log in to Spotify:\n\n%s/authorize?%s\n\n", s.accounts, url.Values{
		"client_id": {s.id}, "response_type": {"code"}, "redirect_uri": {s.redirect},
		"scope": {scope}, "state": {state}, "show_dialog": {"true"},
	}.Encode())
	fmt.Fprint(out, "2. If the browser then shows an error page, copy its full address (it starts with\n   "+
		s.redirect+") and paste it here, then press Enter:\n> ")

	type answer struct {
		code string
		err  error
	}
	answers := make(chan answer, 4)

	if l, err := net.Listen("tcp", redirect.Host); err == nil {
		srv := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != redirect.Path {
				http.NotFound(w, r)
				return
			}
			code, err := codeFrom(r.URL.Query(), state)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				if errors.Is(err, errState) {
					return // stray request; keep waiting for the real one
				}
			} else {
				fmt.Fprintln(w, "Spotify login received. You can close this tab.")
			}
			select {
			case answers <- answer{code, err}:
			default:
			}
		})}
		go srv.Serve(l)
		defer func() {
			c, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			srv.Shutdown(c)
		}()
	}
	go func() {
		lines := bufio.NewScanner(in)
		for lines.Scan() {
			text := strings.TrimSpace(lines.Text())
			if text == "" {
				continue
			}
			u, err := url.Parse(text)
			if err == nil {
				var code string
				if code, err = codeFrom(u.Query(), state); err == nil {
					answers <- answer{code, nil}
					return
				}
			}
			fmt.Fprintf(out, "That address did not work (%v). Paste the full address:\n> ", err)
		}
	}()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case a := <-answers:
		if a.err != nil {
			return a.err
		}
		return s.token(ctx, url.Values{"grant_type": {"authorization_code"}, "code": {a.code}, "redirect_uri": {s.redirect}}, "")
	}
}

var errState = errors.New("the address is not from this login attempt")

func codeFrom(q url.Values, state string) (string, error) {
	if q.Get("state") != state {
		return "", errState
	}
	if e := q.Get("error"); e != "" {
		return "", fmt.Errorf("spotify refused the login: %s", e)
	}
	if q.Get("code") == "" {
		return "", errors.New("the address has no login code")
	}
	return q.Get("code"), nil
}

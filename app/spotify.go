package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const scope = "user-read-currently-playing"

// Limits on what is read from the network, so a bad reply cannot exhaust memory.
const (
	maxJSON  = 512 << 10
	maxImage = 2 << 20
	maxSide  = 1000
)

// errLogin means Spotify wants the user to log in (again).
var errLogin = errors.New("spotify login needed: run `pixelframe auth`")

// retryAfter is Spotify's rate-limit answer.
type retryAfter time.Duration

func (r retryAfter) Error() string { return "rate limited for " + time.Duration(r).String() }

// Spotify is a minimal Web API client. Only the poller goroutine uses it.
type Spotify struct {
	id, secret, redirect string
	tokenFile            string
	accounts, api        string // base URLs, replaced in tests
	http                 *http.Client

	access  string
	expires time.Time
	revoked string // refresh token Spotify has refused; not sent again
}

// Playing is the part of the currently-playing reply the frame needs.
type Playing struct {
	ImageURL string
	Playing  bool
	Left     time.Duration // until the current track ends; 0 if unknown
}

func newSpotify(cfg map[string]string, tokenFile string) (*Spotify, error) {
	s := &Spotify{
		id: cfg["SPOTIFY_CLIENT_ID"], secret: cfg["SPOTIFY_CLIENT_SECRET"], redirect: cfg["SPOTIFY_REDIRECT_URI"],
		tokenFile: tokenFile,
		accounts:  "https://accounts.spotify.com", api: "https://api.spotify.com",
		http: &http.Client{
			Timeout: 20 * time.Second,
			Transport: &http.Transport{
				Proxy:                 http.ProxyFromEnvironment,
				MaxIdleConns:          2,
				MaxIdleConnsPerHost:   1,
				IdleConnTimeout:       30 * time.Second,
				TLSHandshakeTimeout:   15 * time.Second, // slow on an ARMv6 core
				ResponseHeaderTimeout: 15 * time.Second,
			},
		},
	}
	if s.id == "" || s.secret == "" {
		return nil, errors.New("SPOTIFY_CLIENT_ID and SPOTIFY_CLIENT_SECRET must be set")
	}
	if s.redirect == "" {
		s.redirect = "http://127.0.0.1:8888/callback"
	}
	return s, nil
}

// do sends the request and returns the status and a size-limited body.
func (s *Spotify) do(req *http.Request, limit int64) (int, http.Header, []byte, error) {
	resp, err := s.http.Do(req)
	if err != nil {
		return 0, nil, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err == nil && int64(len(body)) > limit {
		err = fmt.Errorf("reply from %s is over %d bytes", req.URL.Host, limit)
	}
	return resp.StatusCode, resp.Header, body, err
}

// Current asks what is playing; nil means nothing.
func (s *Spotify) Current(ctx context.Context) (*Playing, error) {
	for attempt := 0; ; attempt++ {
		if s.access == "" || time.Now().After(s.expires) {
			if err := s.refresh(ctx); err != nil {
				return nil, err
			}
		}
		req, err := http.NewRequestWithContext(ctx, "GET", s.api+"/v1/me/player/currently-playing?additional_types=track,episode", nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+s.access)
		status, head, body, err := s.do(req, maxJSON)
		switch {
		case err != nil:
			return nil, err
		case status == http.StatusOK:
			return parsePlaying(body)
		case status == http.StatusNoContent:
			return nil, nil
		case status == http.StatusUnauthorized && attempt == 0:
			s.access = ""
		case status == http.StatusTooManyRequests:
			return nil, rateLimit(head)
		default:
			return nil, fmt.Errorf("currently-playing: HTTP %d: %.200s", status, body)
		}
	}
}

func rateLimit(h http.Header) error {
	secs, err := strconv.Atoi(h.Get("Retry-After"))
	if err != nil || secs < 1 {
		secs = 5
	}
	return retryAfter(time.Duration(secs) * time.Second)
}

type coverImage struct {
	URL   string `json:"url"`
	Width int    `json:"width"`
}

func parsePlaying(body []byte) (*Playing, error) {
	var r struct {
		IsPlaying bool  `json:"is_playing"`
		Progress  int64 `json:"progress_ms"`
		Item      *struct {
			Duration int64        `json:"duration_ms"`
			Images   []coverImage `json:"images"` // episodes
			Album    struct {
				Images []coverImage `json:"images"` // tracks
			} `json:"album"`
		} `json:"item"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, fmt.Errorf("currently-playing: %w", err)
	}
	if r.Item == nil {
		return nil, nil
	}
	images := r.Item.Album.Images
	if len(images) == 0 {
		images = r.Item.Images
	}
	cover := pickCover(images)
	if cover == "" {
		return nil, nil
	}
	return &Playing{
		ImageURL: cover,
		Playing:  r.IsPlaying,
		Left:     time.Duration(max(0, r.Item.Duration-r.Progress)) * time.Millisecond,
	}, nil
}

// pickCover takes the smallest cover of at least twice the disc size (normally 300 px):
// enough detail to scale down well, and a quarter of the memory of the 640 px one.
func pickCover(images []coverImage) string {
	best := coverImage{}
	for _, im := range images {
		enough, bestEnough := im.Width >= 2*disc, best.Width >= 2*disc
		if best.URL == "" || enough && (!bestEnough || im.Width < best.Width) || !enough && !bestEnough && im.Width > best.Width {
			best = im
		}
	}
	return best.URL
}

// Cover downloads and scales album art.
func (s *Spotify) Cover(ctx context.Context, url string) (*Art, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	status, _, body, err := s.do(req, maxImage)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("cover: HTTP %d", status)
	}
	conf, _, err := image.DecodeConfig(bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("cover: %w", err)
	}
	if conf.Width < 1 || conf.Height < 1 || conf.Width > maxSide || conf.Height > maxSide {
		return nil, fmt.Errorf("cover: unusable size %dx%d", conf.Width, conf.Height)
	}
	img, _, err := image.Decode(bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("cover: %w", err)
	}
	return scaleArt(img), nil
}

// refresh gets a new access token. The access token lives only in memory; the file changes
// only when Spotify issues a new refresh token, which keeps writes off the SD card.
func (s *Spotify) refresh(ctx context.Context) error {
	raw, err := os.ReadFile(s.tokenFile)
	if errors.Is(err, os.ErrNotExist) {
		return errLogin
	} else if err != nil {
		return err
	}
	var saved struct {
		Refresh string `json:"refresh_token"`
	}
	if json.Unmarshal(raw, &saved) != nil || saved.Refresh == "" || saved.Refresh == s.revoked {
		return errLogin
	}
	return s.token(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {saved.Refresh}}, saved.Refresh)
}

func (s *Spotify) token(ctx context.Context, form url.Values, oldRefresh string) error {
	req, err := http.NewRequestWithContext(ctx, "POST", s.accounts+"/api/token", strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(url.QueryEscape(s.id), url.QueryEscape(s.secret))
	status, head, body, err := s.do(req, maxJSON)
	if err != nil {
		return err
	}
	var r struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
		Expires int    `json:"expires_in"`
		Error   string `json:"error"`
	}
	jsonErr := json.Unmarshal(body, &r)
	switch {
	case status == http.StatusTooManyRequests:
		return rateLimit(head)
	case r.Error == "invalid_grant":
		s.revoked = oldRefresh
		return errLogin
	case status != http.StatusOK:
		return fmt.Errorf("token: HTTP %d: %.200s", status, body)
	case jsonErr != nil || r.Access == "":
		return errors.New("token: unexpected reply")
	}
	s.access, s.expires = r.Access, time.Now().Add(time.Duration(max(r.Expires-60, 30))*time.Second)
	if r.Refresh != "" && r.Refresh != oldRefresh {
		if err := saveToken(s.tokenFile, r.Refresh); err != nil {
			return fmt.Errorf("saving the Spotify login: %w", err)
		}
	}
	return nil
}

// saveToken replaces the file atomically: a power cut leaves the old or the new one, never half.
func saveToken(path, refresh string) error {
	data, err := json.Marshal(map[string]string{"refresh_token": refresh})
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".token-*") // mode 0600
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return err
	}
	if d, err := os.Open(filepath.Dir(path)); err == nil {
		d.Sync()
		d.Close()
	}
	return nil
}

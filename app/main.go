// Pixelframe shows the album art playing on Spotify as a spinning record on a 64x64 LED panel.
package main

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"strings"
)

type options struct {
	dir, user, mapping                     string
	brightness, slowdown, pwmBits, refresh int
	fps, rpm                               float64
	showRefresh                            bool
}

// readConfig reads KEY=value lines; # starts a comment line and quotes around values are optional.
func readConfig(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	cfg := map[string]string{}
	lines := bufio.NewScanner(f)
	for lines.Scan() {
		line := strings.TrimSpace(lines.Text())
		if line == "" || line[0] == '#' {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("%s: expected KEY=value lines", path)
		}
		v = strings.TrimSpace(v)
		if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
			v = v[1 : len(v)-1]
		}
		cfg[strings.TrimSpace(k)] = v
	}
	return cfg, lines.Err()
}

// notify tells systemd about readiness and liveness; it does nothing outside systemd.
func notify(msg string) {
	path := os.Getenv("NOTIFY_SOCKET")
	if path == "" {
		return
	}
	c, err := net.DialUnix("unixgram", nil, &net.UnixAddr{Name: path, Net: "unixgram"})
	if err != nil {
		return
	}
	defer c.Close()
	c.Write([]byte(msg))
}

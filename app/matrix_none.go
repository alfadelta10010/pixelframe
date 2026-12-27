//go:build !matrix

package main

import "errors"

func openDisplay(options, string) (Display, error) {
	return nil, errors.New("built without panel support; use build.sh for the Pi binary")
}

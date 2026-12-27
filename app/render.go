package main

import (
	"image"
	"image/color"
)

// Geometry of the 64x64 panel and the record drawn on it.
const (
	panel      = 64
	margin     = 2
	disc       = panel - 2*margin // album art diameter
	frameBytes = panel * panel * 3
)

// Frame is one panel image, packed RGB rows.
type Frame [frameBytes]byte

// Art is album art already scaled to the disc, so the full-size cover never stays in memory.
type Art [disc * disc * 3]byte

// scaleArt centre-crops img to a square and area-averages it down (or up) to the disc size.
func scaleArt(img image.Image) *Art {
	b := img.Bounds()
	side := min(b.Dx(), b.Dy())
	x0, y0 := b.Min.X+(b.Dx()-side)/2, b.Min.Y+(b.Dy()-side)/2
	ycc, _ := img.(*image.YCbCr)

	out := new(Art)
	for y := range disc {
		sy0, sy1 := span(y, side)
		for x := range disc {
			sx0, sx1 := span(x, side)
			var r, g, bl, n uint32
			for sy := sy0; sy < sy1; sy++ {
				for sx := sx0; sx < sx1; sx++ {
					var pr, pg, pb uint8
					if ycc != nil {
						yi, ci := ycc.YOffset(x0+sx, y0+sy), ycc.COffset(x0+sx, y0+sy)
						pr, pg, pb = color.YCbCrToRGB(ycc.Y[yi], ycc.Cb[ci], ycc.Cr[ci])
					} else {
						r16, g16, b16, _ := img.At(x0+sx, y0+sy).RGBA()
						pr, pg, pb = uint8(r16>>8), uint8(g16>>8), uint8(b16>>8)
					}
					r, g, bl, n = r+uint32(pr), g+uint32(pg), bl+uint32(pb), n+1
				}
			}
			o := (y*disc + x) * 3
			out[o], out[o+1], out[o+2] = uint8((r+n/2)/n), uint8((g+n/2)/n), uint8((bl+n/2)/n)
		}
	}
	return out
}

// span is the source pixel range that output pixel i covers; never empty.
func span(i, side int) (int, int) {
	a, b := i*side/disc, (i+1)*side/disc
	return a, max(b, a+1)
}

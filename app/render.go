package main

import (
	"image"
	"image/color"
	"math"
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

// overlay is drawn over the spinning art: out = (art*keep + add) / 256.
type overlay struct {
	keep [panel * panel]uint16
	add  [panel * panel]uint16 // the overlay is neutral grey, so one value serves all channels
}

// Renderer draws frames without allocating.
type Renderer struct{ over overlay }

const centre = (panel - 1) / 2.0

func newRenderer() *Renderer {
	r := new(Renderer)
	const outer = disc / 2.0
	for y := range panel {
		for x := range panel {
			d := math.Hypot(float64(x)-centre, float64(y)-centre)
			keep, add := 1.0, 0.0
			blend := func(alpha, grey float64) { keep, add = keep*(1-alpha), add*(1-alpha)+grey*alpha }
			blend(inside(d, 5.5)*210/255, 16)                  // label
			blend((inside(d, 5.5)-inside(d, 4.5))*90/255, 220) // label ring
			blend(inside(d, 2.5), 0)                           // spindle hole
			blend(inside(d, outer)-inside(d, outer-2), 6)      // dark rim
			blend(1-inside(d, outer), 0)                       // outside the disc
			i := y*panel + x
			r.over.keep[i], r.over.add[i] = uint16(keep*256+0.5), uint16(add*256+0.5)
		}
	}
	return r
}

// inside is the anti-aliased coverage of a circle at distance d from its centre.
func inside(d, radius float64) float64 { return min(1, max(0, radius-d+0.5)) }

// record draws the art as a disc turned clockwise by angle degrees.
func (r *Renderer) record(f *Frame, art *Art, angle float64) {
	sin, cos := math.Sincos(angle * math.Pi / 180)
	s, c := int32(sin*65536), int32(cos*65536)
	const last = (disc - 1) << 16
	const mid = last / 2

	o := 0
	for y := range panel {
		// Doubled offsets keep the half-pixel centre exact in integers.
		dx, dy := int32(-(panel - 1)), int32(2*y-(panel-1))
		u, v := mid+(c*dx+s*dy)/2, mid+(c*dy-s*dx)/2
		for x := range panel {
			i := y*panel + x
			keep, add := uint32(r.over.keep[i]), uint32(r.over.add[i])
			if keep == 0 {
				g := uint8(add >> 8)
				f[o], f[o+1], f[o+2] = g, g, g
			} else {
				uu, vv := min(max(u, 0), last-1), min(max(v, 0), last-1)
				p := int(vv>>16)*disc*3 + int(uu>>16)*3
				fu, fv := uint32(uu>>8)&255, uint32(vv>>8)&255
				w11 := fu * fv
				w10, w01 := fu*256-w11, fv*256-w11
				w00 := 65536 - w11 - w10 - w01
				for ch := range 3 {
					a := uint32(art[p+ch])*w00 + uint32(art[p+3+ch])*w10 +
						uint32(art[p+disc*3+ch])*w01 + uint32(art[p+disc*3+3+ch])*w11
					f[o+ch] = uint8(((a>>8)*keep + add<<8) >> 16)
				}
			}
			o += 3
			u += c
			v -= s
		}
	}
}

// ring draws the standby picture: an empty record whose colour tells the state.
func (r *Renderer) ring(f *Frame, c color.RGBA) {
	const outer = disc / 2.0
	for y := range panel {
		for x := range panel {
			d := math.Hypot(float64(x)-centre, float64(y)-centre)
			ring, dot := inside(d, outer)-inside(d, outer-2), inside(d, 3.5)/3
			o := (y*panel + x) * 3
			f[o] = uint8(float64(c.R) * (ring + dot))
			f[o+1] = uint8(float64(c.G) * (ring + dot))
			f[o+2] = uint8(float64(c.B) * (ring + dot))
		}
	}
}

// quadrants draws the wiring check: red, green / blue, grey, inside a white border.
func (r *Renderer) quadrants(f *Frame) {
	quad := [4]color.RGBA{{255, 0, 0, 0}, {0, 255, 0, 0}, {0, 0, 255, 0}, {90, 90, 90, 0}}
	for y := range panel {
		for x := range panel {
			c := quad[y/(panel/2)*2+x/(panel/2)]
			if x == 0 || y == 0 || x == panel-1 || y == panel-1 {
				c = color.RGBA{255, 255, 255, 0}
			}
			o := (y*panel + x) * 3
			f[o], f[o+1], f[o+2] = c.R, c.G, c.B
		}
	}
}

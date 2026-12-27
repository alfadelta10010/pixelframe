package main

import (
	"fmt"
	"image"
	"image/color"
	"testing"
)

func quadArt() *Art {
	img := image.NewRGBA(image.Rect(0, 0, 300, 300))
	c := [4]color.RGBA{{250, 0, 0, 255}, {0, 250, 0, 255}, {0, 0, 250, 255}, {250, 250, 0, 255}}
	for y := range 300 {
		for x := range 300 {
			img.SetRGBA(x, y, c[y/150*2+x/150])
		}
	}
	return scaleArt(img)
}

func at(f *Frame, x, y int) [3]byte { o := (y*panel + x) * 3; return [3]byte(f[o : o+3]) }

func TestRecordTurnsClockwise(t *testing.T) {
	r, a, f := newRenderer(), quadArt(), new(Frame)
	red, green, blue := [3]byte{250, 0, 0}, [3]byte{0, 250, 0}, [3]byte{0, 0, 250}
	r.record(f, a, 0)
	if at(f, 18, 18) != red || at(f, 45, 18) != green || at(f, 18, 45) != blue {
		t.Fatalf("0 degrees: %v %v %v", at(f, 18, 18), at(f, 45, 18), at(f, 18, 45))
	}
	if at(f, 0, 0) != [3]byte{} || at(f, 32, 32) != [3]byte{} {
		t.Fatal("corner and spindle hole must be black")
	}
	r.record(f, a, 90)
	if at(f, 45, 18) != red || at(f, 18, 18) != blue {
		t.Fatalf("90 degrees clockwise: top right %v, top left %v", at(f, 45, 18), at(f, 18, 18))
	}
}

func TestRenderAnyAngleAndNoAllocs(t *testing.T) {
	r, a, f := newRenderer(), quadArt(), new(Frame)
	for d := 0.0; d < 360; d += 0.37 {
		r.record(f, a, d)
	}
	if n := testing.AllocsPerRun(50, func() { r.record(f, a, 33) }); n != 0 {
		t.Fatalf("%v allocations per frame", n)
	}
}

func TestScaleOddSizes(t *testing.T) {
	for _, s := range [][2]int{{1, 1}, {64, 64}, {59, 61}, {640, 300}, {299, 640}} {
		img := image.NewYCbCr(image.Rect(0, 0, s[0], s[1]), image.YCbCrSubsampleRatio420)
		for i := range img.Y {
			img.Y[i] = 100
		}
		for i := range img.Cb {
			img.Cb[i], img.Cr[i] = 128, 128
		}
		for _, v := range scaleArt(img) {
			if v != 100 {
				t.Fatalf("%v: got %d", s, v)
			}
		}
	}
}

func TestPickCover(t *testing.T) {
	c := func(w ...int) (r []coverImage) {
		for _, x := range w {
			r = append(r, coverImage{fmt.Sprint(x), x})
		}
		return
	}
	for want, in := range map[string][]coverImage{"300": c(640, 300, 64), "64": c(64), "": nil, "640": c(640), "100": c(64, 100, 30)} {
		if got := pickCover(in); got != want {
			t.Errorf("%v: got %q", in, got)
		}
	}
}

func BenchmarkRecord(b *testing.B) {
	r, a, f := newRenderer(), quadArt(), new(Frame)
	for i := range b.N {
		r.record(f, a, float64(i))
	}
}

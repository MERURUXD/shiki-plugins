//go:build ignore

// Command icons draws the plugins' icons: plain geometric marks, not the
// sites' logos. Run it from the repository root after changing a design:
//
//	go run icons.go
package main

import (
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"
)

const (
	size = 128 // pixels a side
	ss   = 4   // samples per pixel a side, for smooth edges
)

// shape reports whether a point, in units of the icon's side (0 to 1),
// is inside.
type shape func(x, y float64) bool

type layer struct {
	in shape
	c  color.NRGBA
}

func roundedRect(x0, y0, x1, y1, r float64) shape {
	return func(x, y float64) bool {
		if x < x0 || x > x1 || y < y0 || y > y1 {
			return false
		}
		cx := math.Max(x0+r, math.Min(x, x1-r))
		cy := math.Max(y0+r, math.Min(y, y1-r))
		return math.Hypot(x-cx, y-cy) <= r
	}
}

// arc is a ring between radii r0 and r1 around (cx, cy), from angle a0 to
// a1 in degrees, clockwise from three o'clock.
func arc(cx, cy, r0, r1, a0, a1 float64) shape {
	return func(x, y float64) bool {
		d := math.Hypot(x-cx, y-cy)
		if d < r0 || d > r1 {
			return false
		}
		a := math.Atan2(y-cy, x-cx) * 180 / math.Pi
		if a < 0 {
			a += 360
		}
		return a >= a0 && a <= a1
	}
}

func triangle(ax, ay, bx, by, cx, cy float64) shape {
	side := func(px, py, qx, qy, x, y float64) float64 { return (qx-px)*(y-py) - (qy-py)*(x-px) }
	return func(x, y float64) bool {
		d1, d2, d3 := side(ax, ay, bx, by, x, y), side(bx, by, cx, cy, x, y), side(cx, cy, ax, ay, x, y)
		neg := d1 < 0 || d2 < 0 || d3 < 0
		pos := d1 > 0 || d2 > 0 || d3 > 0
		return !(neg && pos)
	}
}

func minus(a, b shape) shape { return func(x, y float64) bool { return a(x, y) && !b(x, y) } }

func draw(path string, layers []layer) {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for py := range size {
		for px := range size {
			var r, g, b, a float64
			for sy := range ss {
				for sx := range ss {
					x := (float64(px) + (float64(sx)+0.5)/ss) / size
					y := (float64(py) + (float64(sy)+0.5)/ss) / size
					// Later layers paint over earlier ones.
					for i := len(layers) - 1; i >= 0; i-- {
						if l := layers[i]; l.in(x, y) {
							r, g, b, a = r+float64(l.c.R), g+float64(l.c.G), b+float64(l.c.B), a+255
							break
						}
					}
				}
			}
			if a == 0 {
				continue
			}
			n := a / 255
			img.SetNRGBA(px, py, color.NRGBA{uint8(r/n + 0.5), uint8(g/n + 0.5), uint8(b/n + 0.5), uint8(a/(ss*ss) + 0.5)})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		log.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
}

func main() {
	white := color.NRGBA{255, 255, 255, 255}
	tile := roundedRect(0, 0, 1, 1, 0.22)

	// 再漫画: "again", a ring that comes round to an arrowhead.
	angle := 300.0 * math.Pi / 180
	tipX, tipY := 0.5+0.27*math.Cos(angle), 0.5+0.27*math.Sin(angle)
	draw("zaimanhua/icon.png", []layer{
		{tile, color.NRGBA{0xF2, 0x6B, 0x3A, 255}},
		{arc(0.5, 0.5, 0.20, 0.34, 0, 285), white},
		{triangle(tipX-0.13, tipY+0.01, tipX+0.13, tipY-0.01, tipX+0.04, tipY+0.17), white},
	})

	// 拷贝漫画: "copy", a page with its copy behind it.
	back := roundedRect(0.24, 0.20, 0.64, 0.70, 0.06)
	front := roundedRect(0.36, 0.30, 0.76, 0.80, 0.06)
	edge := 0.05
	draw("copymanga/icon.png", []layer{
		{tile, color.NRGBA{0x2A, 0x9D, 0x8F, 255}},
		{minus(back, roundedRect(0.36-edge, 0.30-edge, 0.76+edge, 0.80+edge, 0.06+edge)), color.NRGBA{255, 255, 255, 170}},
		{front, white},
		{roundedRect(0.44, 0.42, 0.68, 0.46, 0.02), color.NRGBA{0x2A, 0x9D, 0x8F, 255}},
		{roundedRect(0.44, 0.52, 0.68, 0.56, 0.02), color.NRGBA{0x2A, 0x9D, 0x8F, 255}},
		{roundedRect(0.44, 0.62, 0.60, 0.66, 0.02), color.NRGBA{0x2A, 0x9D, 0x8F, 255}},
	})
}

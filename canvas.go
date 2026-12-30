// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"math"
	"strings"
)

// All the art, including the lettering, is rendered locally. A common
// framebuffer supplies the text-cell and bitmap terminal backends.
type rgb uint32
type canvas struct {
	w, h   int
	pixels []rgb
}

func newCanvas(w, h int) *canvas {
	return &canvas{w, h, make([]rgb, w*h)}
}
func clamp8(x int) int {
	if x < 0 {
		return 0
	}
	if x > 255 {
		return 255
	}
	return x
}
func colorOf(r, g, b int) rgb { return rgb(clamp8(r)<<16 | clamp8(g)<<8 | clamp8(b)) }
func (c rgb) red() int        { return int(c>>16) & 255 }
func (c rgb) green() int      { return int(c>>8) & 255 }
func (c rgb) blue() int       { return int(c) & 255 }
func (c rgb) value() int      { return c.red()*2 + c.green()*5 + c.blue() }
func unit(f float64) float64 {
	if f < 0 {
		return 0
	}
	if f > 1 {
		return 1
	}
	return f
}
func ease(x float64) float64       { x = unit(x); return x * x * (3 - 2*x) }
func fade(t, a, b float64) float64 { return ease((t - a) / (b - a)) }
func blend(c, d rgb, f float64) rgb {
	if f <= 0 {
		return c
	}
	if f >= 1 {
		return d
	}
	m := int(f * 256)
	n := 256 - m
	return rgb(((c.red()*n+d.red()*m)>>8)<<16 | ((c.green()*n+d.green()*m)>>8)<<8 | (c.blue()*n+d.blue()*m)>>8)
}
func plus(c, d rgb, f float64) rgb {
	if f <= 0 {
		return c
	}
	m := int(f * 256)
	return colorOf(c.red()+d.red()*m/256, c.green()+d.green()*m/256, c.blue()+d.blue()*m/256)
}
func (b *canvas) at(x, y int) rgb {
	if x < 0 || y < 0 || x >= b.w || y >= b.h {
		return black
	}
	return b.pixels[y*b.w+x]
}
func (b *canvas) set(x, y int, c rgb) {
	if uint(x) < uint(b.w) && uint(y) < uint(b.h) {
		b.pixels[y*b.w+x] = c
	}
}
func (b *canvas) box(x, y, w, h int, c rgb) {
	for j := max(y, 0); j < min(y+h, b.h); j++ {
		for i := max(x, 0); i < min(x+w, b.w); i++ {
			b.pixels[j*b.w+i] = c
		}
	}
}
func (b *canvas) dot(x, y, r int, c rgb) {
	if r == 0 {
		b.set(x, y, c)
		return
	}
	for j := -r; j <= r; j++ {
		a := int(math.Sqrt(float64(r*r - j*j)))
		b.box(x-a, y+j, a*2+1, 1, c)
	}
}
func (b *canvas) light(x, y, rx, ry int, c rgb, strength float64) {
	if rx < 1 || ry < 1 || strength <= 0 {
		return
	}
	for j := max(0, y-ry); j < min(b.h, y+ry+1); j++ {
		dy := float64(j-y) / float64(ry)
		fy := 1 - dy*dy
		for i := max(0, x-rx); i < min(b.w, x+rx+1); i++ {
			dx := float64(i-x) / float64(rx)
			f := fy - dx*dx
			if f > 0 {
				at := j*b.w + i
				b.pixels[at] = plus(b.pixels[at], c, strength*f*f)
			}
		}
	}
}
func absInt(i int) int {
	if i < 0 {
		return -i
	}
	return i
}
func (b *canvas) line(x0, y0, x1, y1, r int, c rgb) {
	dx, dy := absInt(x1-x0), -absInt(y1-y0)
	sx, sy := 1, 1
	if x0 > x1 {
		sx = -1
	}
	if y0 > y1 {
		sy = -1
	}
	err := dx + dy
	for {
		b.dot(x0, y0, r, c)
		if x0 == x1 && y0 == y1 {
			return
		}
		d := 2 * err
		if d >= dy {
			err += dy
			x0 += sx
		}
		if d <= dx {
			err += dx
			y0 += sy
		}
	}
}
func point(x, y int, r, a float64) (int, int) {
	return x + int(math.Round(r*math.Cos(a))), y + int(math.Round(r*math.Sin(a)))
}
func (b *canvas) arc(x, y int, r, start, end float64, thick int, c rgb) {
	n := max(2, int(math.Abs(end-start)*r*.7))
	x0, y0 := point(x, y, r, start)
	for i := 1; i <= n; i++ {
		x1, y1 := point(x, y, r, start+float64(i)*(end-start)/float64(n))
		b.line(x0, y0, x1, y1, thick, c)
		x0, y0 = x1, y1
	}
}
func (b *canvas) spark(x, y, r int, c rgb) {
	for j := -r; j <= r; j++ {
		q := 1 - float64(absInt(j))/float64(max(r, 1))
		b.set(x+j, y, blend(b.at(x+j, y), c, q*q))
		b.set(x, y+j, blend(b.at(x, y+j), c, q*q))
	}
}

// A hand-drawn five-column ROM style face. Each constant holds seven scan rows.
var glyphs = map[rune][7]byte{
	'+': {0, 4, 4, 31, 4, 4, 0}, '=': {0, 0, 31, 0, 31, 0, 0}, '>': {0, 16, 8, 4, 8, 16, 0},
	'_': {0, 0, 0, 0, 0, 0, 31}, '|': {4, 4, 4, 4, 4, 4, 4}, '~': {0, 0, 9, 22, 0, 0, 0},
	'A': {14, 17, 17, 31, 17, 17, 17}, 'B': {30, 17, 17, 30, 17, 17, 30}, 'C': {15, 16, 16, 16, 16, 16, 15},
	'D': {30, 17, 17, 17, 17, 17, 30}, 'E': {31, 16, 16, 30, 16, 16, 31}, 'F': {31, 16, 16, 30, 16, 16, 16},
	'G': {15, 16, 16, 23, 17, 17, 15}, 'H': {17, 17, 17, 31, 17, 17, 17}, 'I': {31, 4, 4, 4, 4, 4, 31},
	'J': {7, 2, 2, 2, 2, 18, 12}, 'K': {17, 18, 20, 24, 20, 18, 17}, 'L': {16, 16, 16, 16, 16, 16, 31},
	'M': {17, 27, 21, 21, 17, 17, 17}, 'N': {17, 25, 25, 21, 19, 19, 17}, 'O': {14, 17, 17, 17, 17, 17, 14},
	'P': {30, 17, 17, 30, 16, 16, 16}, 'Q': {14, 17, 17, 17, 21, 18, 13}, 'R': {30, 17, 17, 30, 20, 18, 17},
	'S': {15, 16, 16, 14, 1, 1, 30}, 'T': {31, 4, 4, 4, 4, 4, 4}, 'U': {17, 17, 17, 17, 17, 17, 14},
	'V': {17, 17, 17, 17, 17, 10, 4}, 'W': {17, 17, 17, 21, 21, 21, 10}, 'X': {17, 17, 10, 4, 10, 17, 17},
	'Y': {17, 17, 10, 4, 4, 4, 4}, 'Z': {31, 1, 2, 4, 8, 16, 31},
	'0': {14, 17, 19, 21, 25, 17, 14}, '1': {4, 12, 4, 4, 4, 4, 14}, '2': {14, 17, 1, 2, 4, 8, 31},
	'3': {30, 1, 1, 14, 1, 1, 30}, '4': {2, 6, 10, 18, 31, 2, 2}, '5': {31, 16, 16, 30, 1, 1, 30},
	'6': {14, 16, 16, 30, 17, 17, 14}, '7': {31, 1, 2, 4, 8, 8, 8}, '8': {14, 17, 17, 14, 17, 17, 14},
	'9': {14, 17, 17, 15, 1, 1, 14}, '/': {1, 1, 2, 4, 8, 16, 16}, ':': {0, 4, 4, 0, 4, 4, 0},
	'-': {0, 0, 0, 31, 0, 0, 0}, '.': {0, 0, 0, 0, 0, 4, 4}, ',': {0, 0, 0, 0, 0, 4, 8},
}

func (b *canvas) text(cx, y, scale, gap int, s string, c rgb, opacity float64) {
	if opacity <= 0 {
		return
	}
	spacing := scale*5 + gap
	x := cx - (len(s)*spacing-gap)/2
	for _, ch := range strings.ToUpper(s) {
		for j, row := range glyphs[ch] {
			for i := 0; i < 5; i++ {
				if row&(16>>i) == 0 {
					continue
				}
				sx, sy := x+i*scale, y+j*scale
				b.box(sx, sy, scale, scale, blend(b.at(sx, sy), c, opacity))
			}
		}
		x += spacing
	}
}

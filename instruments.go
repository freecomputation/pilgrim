// SPDX-License-Identifier: AGPL-3.0-only
package main

import "math"

// Six instrument drawings. Coordinates in each drawing are relative to
// a square with a radius of 100 units. These are illustrations, never
// invented progress, measurements, package output or machine identifiers.
type instrument struct {
	*canvas
	x, y           int
	scale, seconds float64
}

func (d instrument) pos(a, b float64) (int, int) {
	return d.x + int(math.Round(a*d.scale)), d.y + int(math.Round(b*d.scale))
}
func (d instrument) stroke(c rgb, points ...float64) {
	x, y := d.pos(points[0], points[1])
	for i := 2; i < len(points); i += 2 {
		u, v := d.pos(points[i], points[i+1])
		d.line(x, y, u, v, 0, c)
		x, y = u, v
	}
}
func (d instrument) node(a, b float64, color rgb) {
	x, y := d.pos(a, b)
	r := max(1, int(2.3*d.scale))
	d.light(x, y, r*6, r*6, color, .5)
	d.dot(x, y, r, color)
	d.set(x, y, parchment)
}
func (d instrument) ring(radius, start, end float64, c rgb) {
	d.arc(d.x, d.y, d.scale*radius, start*turn, end*turn, 0, c)
}
func (d instrument) rotor() {
	for i := 0; i < 72; i++ {
		a := turn * float64(i) / 72
		r, c := 99., rgb(0x296283)
		if i%6 == 0 {
			r, c = 92, sun
		} else if i%3 == 0 {
			r, c = 96, frost
		}
		d.stroke(c, r*math.Cos(a), r*math.Sin(a), 102*math.Cos(a), 102*math.Sin(a))
	}
	for j := 0; j < 4; j++ {
		a := float64(j)*.25 + d.seconds*.035
		d.ring(107, a, a+.165, 0x398db7)
		d.ring(110, a+.06, a+.09, ochre)
	}
}
func (d instrument) survey() {
	// A projection of elevation contours on a slowly turning wire globe.
	d.ring(74, 0, 1, star)
	for j := -3; j <= 3; j++ {
		y := float64(j) * 18
		x := math.Sqrt(74*74 - y*y)
		d.stroke(0x317699, -x, y, x, y)
	}
	for i := 0; i < 7; i++ {
		k := math.Cos(d.seconds*.36 + float64(i)*math.Pi/7)
		var x, y float64
		for j := 0; j <= 42; j++ {
			a := math.Pi * float64(j) / 42
			u, v := 74*k*math.Sin(a), 74*math.Cos(a)
			if j > 0 {
				d.stroke(0x5cbbcf, x, y, u, v)
			}
			x, y = u, v
		}
	}
	a := d.seconds * .52
	d.stroke(ochre, -88, 0, 88, 0, 0, 0, 0, 86)
	d.stroke(sun, 0, 0, 74*math.Cos(a), 74*math.Sin(a))
	d.node(56*math.Cos(a), 56*math.Sin(a), sun)
	d.node(-32, -18, star)
	d.node(34, 36, star)
}
func (d instrument) guard() {
	// Five contacts on a shield correspond to the five kernel controls.
	for _, s := range []float64{-1, 1} {
		d.stroke(sun, 0, -80, s*65, -57, s*56, 22, s*39, 51, 0, 83)
		d.stroke(frost, 0, -70, s*55, -50, s*48, 20, s*32, 46, 0, 71)
	}
	for j := -2; j <= 2; j++ {
		y := float64(j)*17 - 3
		a := 33. - float64(j*j)*2
		d.stroke(0x448fbc, -a, y, a, y)
		x := a * math.Sin(d.seconds*1.23+float64(j)*.72)
		d.node(x, y, star)
	}
}
func (d instrument) layers() {
	for i := 2; i >= 0; i-- {
		y := float64(i-1) * (38 + 5*math.Sin(d.seconds*1.4))
		c := []rgb{sun, star, 0x46acc8}[i]
		// Fill each isometric sheet before drawing its copper edge.
		for j := -31; j <= 31; j++ {
			w := float64(31-absInt(j)) * 2.38
			d.stroke(0x0c2740, -w, y+float64(j), w, y+float64(j))
		}
		d.stroke(c, 0, y-32, 74, y, 0, y+32, -74, y, 0, y-32)
		d.stroke(0x406d91, -74, y, -74, y+7, 0, y+39, 74, y+7, 74, y)
		for j := -2; j <= 2; j++ {
			x := float64(j) * 11
			d.stroke(0x2a83a7, x-27, y+12, x+27, y-12)
		}
		d.node(0, y+32, c)
	}
}
func (d instrument) route() {
	// The original link is kept while a new identity is installed.
	for _, k := range []float64{-1, 1} {
		c := star
		if k > 0 {
			c = sun
		}
		d.stroke(c, -67, 0, -31, 0, 12, 43*k, 58, 43*k)
		d.stroke(c, 36, 35*k, 44, 43*k, 36, 51*k)
		d.stroke(c, 50, 34*k, 67, 34*k, 67, 52*k, 50, 52*k, 50, 34*k)
		q := math.Mod(d.seconds*.38+.25*k+1, 1)
		d.node(-67+q*123, 43*k*unit((q*123-36)/43), c)
		d.node(58, 43*k, c)
	}
	d.node(-67, 0, parchment)
}
func (d instrument) screen() {
	d.stroke(star, -72, -52, 72, -52, 72, 45, -72, 45, -72, -52)
	d.stroke(frost, -72, 33, 72, 33)
	d.stroke(sun, -11, 45, -16, 59, -35, 63, 35, 63, 16, 59, 11, 45)
	d.stroke(0x4f8fb1, -68, 12, -40, -23, -22, -9, -10, -16, 24, 15, 43, -4, 68, 9)
	d.stroke(0x266488, -68, 21, 68, 21)
	x, y := d.pos(27, -22+3*math.Cos(d.seconds))
	r := max(1, int(11*d.scale))
	d.light(x, y, r*3, r*3, 0xff8b35, .6)
	d.dot(x, y, r, sun)
	d.node(-59, 39, star)
	d.stroke(parchment, -49, 39, -28, 39)
}
func (d instrument) prove() {
	for i := 0; i < 3; i++ {
		a := float64(i) / 3
		d.ring(73, a+.017, a+.31, sun)
		d.ring(62, a-.08, a+.11, frost)
		d.node(73*math.Cos(a*turn), 73*math.Sin(a*turn), sun)
	}
	d.window(d.x, d.y, d.scale*60, 22+d.seconds)
}

func (b *canvas) blueprint(idx int, t float64, wide bool) {
	w, h := b.w, b.h
	cx := w * 26 / 100
	radius := math.Min(float64(w)*.193, float64(h)*.305)
	if !wide {
		cx = w * 3 / 4
		radius = math.Min(float64(w)*.164, float64(h)*.235)
	}
	step := max(4, h/18)
	for y := 0; y < h; y++ {
		c := blend(0x051321, 0x0b2540, float64(y)/float64(h))
		if y%step == 0 {
			c = blend(c, 0x277995, .18)
		}
		b.box(0, y, w, 1, c)
		for x := 0; x < w; x += step {
			b.set(x, y, blend(c, 0x2e81a0, .14))
			if y%step == 0 {
				b.set(x, y, 0x326585)
			}
		}
	}
	d := instrument{b, cx, h / 2, radius / 100, t}
	b.light(d.x, d.y, int(radius*1.5), int(radius*1.45), 0x0866a2, .32)
	d.rotor()
	d.illustrate(idx)
	// A short registration slip when a new drawing arrives.
	b.fracture(t, (1-fade(t, .04, .62))*.88)
}

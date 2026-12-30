// SPDX-License-Identifier: AGPL-3.0-only
package main

import "math"

// A single red exposure, then the old plate drains into the next drawing.
// Only Pilgrim's procedural artwork is sampled. The desktop, scrollback,
// prompts and command output are never read by the compositor.
const mutationSeconds = 5.8

// One band at a time can lose registration. The amount is in pixels,
// not terminal columns. All lettering needed to operate Pilgrim is drawn
// after this pass, so it never suffers the distortion.
func (b *canvas) fracture(t, strength float64) {
	if strength <= 0 {
		return
	}
	w, h := b.w, b.h
	scratch := make([]rgb, w)
	for k := 0; k < 8; k++ {
		u := math.Mod(t*.74+noise(k, 49), 1)
		amp := math.Sin(u*math.Pi) * strength
		y := int((.12 + .72*noise(k, int(t*.74+noise(k, 49))+66)) * float64(h))
		span := max(1, int((.004+.028*noise(k, 37))*float64(h)))
		dx := int((noise(k, 29) - .5) * float64(w) * amp * .16)
		if dx == 0 {
			continue
		}
		for j := y; j < min(y+span, h); j++ {
			row := b.pixels[j*w : j*w+w]
			copy(scratch, row)
			for x := range row {
				a := scratch[(x+dx+w)%w]
				d := scratch[(x+dx*2+w)%w]
				c := rgb(uint32(a)&0xffff | uint32(d)&0xff0000)
				if j == y && (x+17*k)%max(2, w/5) < w/14 {
					c = blend(c, 0x74ddf7, .48*amp)
				}
				row[x] = blend(row[x], c, amp)
			}
		}
	}
}

// Draw the legend as a large illuminated negative in the red plate.
// This face remains visible while the lower rows stretch into rivulets.
func (b *canvas) warning(t float64) {
	w, h := b.w, b.h
	swell := fade(t, 0, .32) * (1 - fade(t, .56, 1.56))
	for y := 0; y < h; y++ {
		d := math.Abs(2*float64(y)/float64(h) - 1)
		shade := blend(0x330819, 0xa10920, .83-d*.68)
		if y%max(3, h/124) == 1 {
			shade = blend(shade, black, .11)
		}
		b.box(0, y, w, 1, blend(shade, 0xe21829, swell*(.63-.27*d)))
	}
	b.light(w/2, h/2, w*3/5, h*2/3, 0xe81f23, .38+.1*swell)
	for i := 0; i < 2; i++ {
		y := h*22/100 + i*h*56/100
		for x := 0; x < w; x++ {
			height := max(1, h/32)
			for j := 0; j < height; j++ {
				if (x+j)%max(4, w/38) < max(2, w/76) {
					b.set(x, y+j, blend(b.at(x, y+j), 0xff8252, .53))
				}
			}
		}
		b.box(0, y-2, w, 1, 0xef6049)
	}
	// Registration marks and the track that carries the outgoing name.
	for _, sign := range []int{-1, 1} {
		x := w/2 + sign*w*46/100
		b.box(x, h*3/10, 1, h*4/10, 0xf16854)
		for j := -4; j <= 4; j++ {
			y := h/2 + h*j/20
			b.line(x, y, x-sign*(w/85+absInt(j)%2), y, 0, 0xffbf96)
		}
	}
	font := max(1, min(w/87, h/20))
	b.text(w/2, (h-7*font)/2, font, font, "NOW MUTATING", 0xfff8ec, 1)
	small := max(1, min(w/192, h/61))
	b.text(w/2, h*31/100, small, small*2, "TRISQUEL  /  ECNE", 0xffdbb5, 1)
	b.text(w/2, h*64/100, small, small*2, "PILGRIM    /    0.1", 0xffc6b5, 1)
	b.fracture(t, .22+.66*fade(t, .7, 1.45))
}

// A continuous displacement field shared by the meniscus, filaments and
// falling beads. Larger lobes are surrounded by finer vertical streaks.
func meltFront(x, t float64) float64 {
	swell := math.Sin(math.Pi * t)
	flow := func(z float64, seed int) float64 {
		k := int(math.Floor(z))
		v := ease(z - float64(k))
		return noise(k, seed)*(1-v) + noise(k+1, seed)*v - .5
	}
	// A fine thread runs down the middle of each broader tongue.
	u := x*18 + .4*flow(x*12, 9)
	a := math.Sin(math.Pi * u)
	finger := (1 - a*a) / (1 + 8*a*a)
	return -.09 + 1.24*t*t + swell*(.27*flow(x*8, 38)+.1*flow(x*27, 18)+
		finger*(.18+.18*flow(u, 44))-.047)
}

func (b *canvas) liquefy(old *canvas, t float64) {
	if t <= 0 {
		copy(b.pixels, old.pixels)
		return
	}
	if t >= 1 {
		return
	}
	w, h := b.w, b.h
	for x := 0; x < w; x++ {
		u := float64(x) / float64(w)
		edge := meltFront(u, t) * float64(h)
		width := float64(h) * (.018 + .024*noise(x/5, 44))
		side := int(math.Sin(33*u+t*4) * float64(w) * .009)
		drift := int(noise(x, 16) * 1.4)
		for y := max(0, int(edge-width*1.6)); y < h; y++ {
			d := float64(y) - edge
			if d < 0 {
				b.set(x, y, plus(b.at(x, y), 0xff5d11, unit(1+d/(width*1.6))*.6))
				continue
			}
			px := max(0, min(w-1, x+int(float64(side)*unit(1-d/(width*3)))))
			// Pull the liquid vertically. Near the front the source is
			// sampled more slowly, giving each column its own viscous tail.
			lift := float64(y) - math.Max(0, edge)*(.75+.24*unit(1-d/float64(h)))
			py := max(0, min(h-1, int(lift)-drift))
			c := old.at(px, py)
			f := unit(1 - d/width)
			c = blend(c, 0xff6119, f*f)
			c = blend(c, 0xffda73, unit((f-.48)*2.8))
			if d < math.Max(1, .005*float64(h)) {
				c = 0xffffdb
			}
			b.set(x, y, c)
		}
	}
	for i := 0; i < 44; i++ {
		u := noise(i, 7)
		age := math.Mod(t*2.7+noise(i, 11), 1)
		x := int(u * float64(w))
		y := int((meltFront(u, t) - .25*(1-age*age)) * float64(h))
		if y < 0 || y >= h {
			continue
		}
		r := max(1, int(float64(h)*(.002+.005*noise(i, 3))))
		b.light(x, y, r*5, r*8, 0xff7521, .74)
		b.line(x, y-r*3, x, y, 0, 0xffad31)
		b.dot(x, y, r, 0xffda78)
		b.set(x, y, parchment)
	}
}

func (p *theater) mutation(t float64) {
	b := p.canvas
	w, h := b.w, b.h
	if p.outgoing == nil || p.outgoing.w != w || p.outgoing.h != h {
		p.outgoing = newCanvas(w, h)
	}
	p.outgoing.warning(math.Min(t, 1.8))
	q := unit((t - 1.54) / 3.52)
	if q <= 0 {
		copy(b.pixels, p.outgoing.pixels)
		return
	}
	b.sky(t, 0)
	b.circuits(t, .95)
	r := math.Min(float64(h)*.34, float64(w)*.275)
	b.dial(w/2, h/2, r, t, .92)
	b.orbits(t, .52)
	b.light(w/2, h/2, w/2, max(2, h/13), 0x008ee3, .3)
	font := max(1, min(w/78, h/32))
	b.box(w/2-30*font, h/2-6*font, 60*font, 12*font, 0x06172c)
	b.text(w/2, h/2-7*font/2, font, 3*font, "TRINITY", parchment, 1)
	b.fracture(t, .75*(1-fade(t, 3.5, 5.6)))
	b.liquefy(p.outgoing, q)
}

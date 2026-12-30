// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"fmt"
	"math"
)

func (b *canvas) dial(cx, cy int, r, t, opacity float64) {
	if opacity <= 0 {
		return
	}
	color := func(c rgb) rgb { return blend(0x0c2540, c, opacity) }
	b.light(cx, cy, int(r*1.58), int(r*1.55), 0x0d66ac, .33*opacity)
	for j, f := range []float64{1.12, 1.04, 1, .92, .89, .75} {
		c := color([]rgb{0x225477, 0x356184, 0x7fbccd, 0x316287, 0xc2924c, 0x305475}[j])
		b.arc(cx, cy, f*r, -turn/4, -turn/4+turn*opacity, 0, c)
	}
	for i := 0; i < 120; i++ {
		if i > int(opacity*120) {
			break
		}
		a := turn*float64(i)/120 + t*.038
		length := .026
		c := color(0x48759b)
		if i%5 == 0 {
			length = .057
			c = color(star)
		}
		if i%10 == 0 {
			length = .085
			c = color(sun)
		}
		x, y := point(cx, cy, r*1.01, a)
		xx, yy := point(cx, cy, r*(1.01-length), a)
		b.line(x, y, xx, yy, 0, c)
	}
	for i := 0; i < 12; i++ {
		a := turn*float64(i)/12 - .087*t
		b.arc(cx, cy, 1.076*r, a, a+.30, 0, color(frost))
		x, y := point(cx, cy, r*1.076, a)
		b.dot(x, y, int(r/80), color(star))
	}
	for i := 0; i < 8; i++ {
		a := turn * float64(i) / 8
		x, y := point(cx, cy, 1.13*r, a)
		u, v := point(cx, cy, r*.995, a)
		l, m := point(cx, cy, 1.048*r, a-.039)
		j, k := point(cx, cy, 1.048*r, a+.039)
		c := color(sun)
		b.line(x, y, l, m, 0, c)
		b.line(l, m, u, v, 0, c)
		b.line(u, v, j, k, 0, c)
		b.line(j, k, x, y, 0, c)
	}
}

func (b *canvas) orbits(t, f float64) {
	if f <= 0 {
		return
	}
	w, h := b.w, b.h
	r := float64(h) * (.17 + .12*fade(t, 10, 15))
	for n := 0; n < 3; n++ {
		tint := []rgb{sun, star, 0x59cafa}[n]
		a := turn*float64(n)/3 + t*.08
		for i := 0; i <= 240; i++ {
			q := float64(i) / 240
			z := t*(1.1+.08*float64(n)) - turn*(1-q)
			u, v := r*1.42*math.Cos(z), r*.59*math.Sin(z)
			x := w/2 + int(u*math.Cos(a)-v*math.Sin(a))
			y := h/2 + int(v*math.Cos(a)+u*math.Sin(a))
			b.set(x, y, blend(b.at(x, y), tint, q*f*.7))
			if i == 240 {
				b.light(x, y, h/18, h/18, tint, .55*f)
				b.spark(x, y, h/22, blend(b.at(x, y), parchment, f))
			}
		}
	}
}

func (b *canvas) window(cx, cy int, r, t float64) {
	if t < 15 {
		return
	}
	phases := []float64{fade(t, 15, 17), fade(t, 16.2, 18.4), fade(t, 17.5, 19.7)}
	s := r / 25
	at := func(x, y float64) (int, int) { return cx + int(math.Round(x*s)), cy + int(math.Round(y*s)) }
	sheen := func(row float64) rgb {
		shine := math.Exp(-math.Pow((row+20-math.Mod(t*11, 50))/3, 2))
		return blend(blend(0xffe9a6, 0xb07831, unit((row+20)/38)), parchment, .45*shine)
	}
	curves := [][6]float64{{0, -19, 10, -13, 10, -6}, {10, -6, 19, -3, 18, 11}, {18, 11, 8, 16, 0, 10}}
	for _, dir := range []float64{-1, 1} {
		for k, p := range curves {
			if phases[k] <= 0 {
				continue
			}
			lastX, lastY := at(dir*p[0], p[1])
			n := max(36, int(r))
			for j := 1; j <= n; j++ {
				v := phases[k] * float64(j) / float64(n)
				u := 1 - v
				x := dir * (p[0]*u*u + 2*p[2]*u*v + p[4]*v*v)
				y := p[1]*u*u + 2*p[3]*u*v + p[5]*v*v
				x1, y1 := at(x, y)
				b.line(lastX, lastY, x1, y1, int(s*.95), sheen(y))
				lastX, lastY = x1, y1
				if s >= 2 {
					xx, yy := at(x*.865, y*.865)
					b.dot(xx, yy, 0, ochre)
				}
			}
			if phases[k] < 1 {
				b.light(lastX, lastY, int(4*s), int(4*s), sun, .6)
				b.spark(lastX, lastY, int(4*s), parchment)
			}
		}
	}
	cross := fade(t, 18.3, 20.4)
	if cross > 0 {
		w := max(1, int(1.66*s))
		height := int(19 * s * cross)
		x, y := at(0, -11)
		b.box(x-w, y, w*2, height, parchment)
		if height > int(7*s) {
			arm := int(8 * s * fade(t, 19.1, 20.5))
			b.box(x-arm, cy-int(s*4)-w, 2*arm, 2*w, parchment)
			b.box(x, cy-int(s*4), arm, w, sun)
			b.box(x, y, w, height, sun)
		}
		b.light(x, cy-int(4*s), int(9*s), int(9*s), 0xffb34c, .25*cross)
	}
	x, y := at(0, 17)
	if t > 20 {
		b.spark(x, y, int(3.7*s), parchment)
	}
}

func (b *canvas) title(t float64, y int) {
	f := fade(t, 23.5, 26.1)
	if f <= 0 {
		return
	}
	s := max(1, min(b.w/65, b.h/59))
	gap := s * 3
	name := "TRINITY"
	x := (b.w - (len(name)*(5*s+gap) - gap)) / 2
	for i, ch := range name {
		letter := unit(f*9 - float64(i))
		if letter <= 0 {
			break
		}
		offset := int((1 - letter) * float64(s) * 2)
		for j, row := range glyphs[ch] {
			for k := 0; k < 5; k++ {
				if row&(16>>k) == 0 {
					continue
				}
				for v := 0; v < s; v++ {
					px := x + k*s
					py := y + j*s + v + offset
					f := float64(j*s+v) / float64(7*s)
					c := blend(0xffebae, 0xfffdf5, unit(f*2))
					if f > .52 {
						c = blend(0xc48437, 0xffedab, (f-.52)*2.2)
					}
					shine := unit(1 - math.Abs(float64(px)/float64(b.w)-(t-26)*.42)*12)
					b.box(px, py, s, 1, blend(b.at(px, py), blend(c, 0xffffff, shine), letter))
				}
			}
		}
		x += 5*s + gap
	}
	subtitle := fade(t, 25.4, 27)
	font := max(1, s/3)
	b.text(b.w/2, y+s*9, font, max(2, font*3), "GNU/LINUX", star, subtitle)
	if subtitle > 0 {
		w := int(subtitle * float64(b.w) * .15)
		z := y + s*9 + font*3
		for _, sign := range []int{-1, 1} {
			x := b.w/2 + sign*font*43
			b.line(x, z, x+w*sign, z, 0, ochre)
			b.spark(x+w*sign, z, max(1, font*3), sun)
		}
	}
}

// Four continuous movements. The clock advances independently of system
// work. The film only plays in rehearsal or after a successful verification.
func (b *canvas) render(t float64, preview, pixelText bool) {
	w, h := b.w, b.h
	t = math.Max(0, math.Min(duration, t))
	dawn := (.2+.8*fade(t, 0, 8))*(1-fade(t, 9, 14)) + .37*fade(t, 23, 30)
	b.sky(t, dawn)
	b.landscape(t, (1-fade(t, 9, 14))+fade(t, 23, 29))
	if t > 22 {
		// Deepen the lake under the titles, retaining the moving reflections.
		strength := fade(t, 22, 25)
		for y := h / 2; y < h; y++ {
			a := strength * ease((float64(y)/float64(h)-.51)*6)
			for x := 0; x < w; x++ {
				b.set(x, y, blend(b.at(x, y), 0x010b1e, .67*a))
			}
		}
	}
	b.grid(t, fade(t, 7.4, 10)*(1-fade(t, 11, 14)))
	b.circuits(t, fade(t, 10.6, 14)*(1-fade(t, 20.5, 23.5)))
	b.orbits(t, fade(t, 10, 13)*(1-fade(t, 16, 19)))
	if t >= 13 {
		f := fade(t, 20.8, 24.5)
		y := int(float64(h) * (.50 - .195*f))
		r := math.Min(float64(h)*(.357-.136*f), float64(w)*.395)
		b.dial(w/2, y, r, t, fade(t, 13, 15))
		b.window(w/2, y, r, t)
		flash := math.Exp(-math.Pow((t-20.7)*1.75, 2))
		if flash > .002 {
			b.light(w/2, y-int(r*.15), w/2, max(1, h/30), parchment, .75*flash)
			b.light(w/2, y-int(r*.15), h/5, h/5, sun, .55*flash)
		}
	}
	if pixelText {
		b.title(t, h*62/100)
		q := fade(t, .5, 1.95) * (1 - fade(t, 6, 7.6))
		f := max(1, min(w/255, h/124))
		b.text(w/2, h*26/100, f, 2*f, "THY WORD IS A LAMP UNTO MY FEET,", parchment, q)
		b.text(w/2, h*26/100+11*f, f, 2*f, "AND A LIGHT UNTO MY PATH.", star, q)
		b.text(w/2, h*26/100+25*f, max(1, f*2/3), 2*f, "PSALM 119:105   /   KJV", sun, q)
		b.text(w/2, h*27/100, max(1, min(h/82, w/55)), 2*f, "TRISQUEL", parchment, fade(t, 7.9, 9)*(1-fade(t, 10, 11.3)))
		label := "PILGRIM    /    TRINITY GNU/LINUX"
		if preview {
			label = "PILGRIM    /    PREVIEW ONLY"
		}
		small := max(1, min(h/252, w/247))
		b.box(0, h*91/100, w, h-h*91/100, 0x06142a)
		b.box(0, h*91/100, w, 1, 0x274562)
		b.text(w/2, h*94/100, small, small, label, star, .93)
		if w >= 370*small && h >= 230 {
			b.text(small*49, h*94/100, small, small, "ENTER TO SKIP", frost, .92)
			now, total := filmTime(t, preview)
			b.text(w-small*49, h*94/100, small, small, fmt.Sprintf("%02d:%02d / %02d:%02d", int(now)/60, int(now)%60, int(total)/60, int(total)%60), sun, .92)
		}
	}
	for y := 0; y < h; y++ {
		if y < h/100 || y >= h-h/100 {
			b.box(0, y, w, 1, black)
		}
	}
	now, total := filmTime(t, preview)
	b.box(0, h-1, int(float64(w)*now/total), 1, ochre)
}

func filmTime(t float64, preview bool) (float64, float64) {
	if !preview {
		return t, duration
	}
	if t >= rehearsalStart {
		t += rehearsalMiddle
	}
	return t, duration + rehearsalMiddle
}

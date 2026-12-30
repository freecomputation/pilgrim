// SPDX-License-Identifier: AGPL-3.0-only
package main

import "math"

var chapters = [...]string{"ORIGIN", "VIGIL", "FORGE", "PASSAGE", "DAWN", "SEAL"}

// One instrument comes forward at a time. The same drawing is used for
// the detailed view, so a stage never acquires a different meaning there.
func (d instrument) illustrate(phase int) {
	switch phase {
	case 0:
		d.survey()
	case 1:
		d.guard()
	case 2:
		d.layers()
	case 3:
		d.route()
	case 4:
		d.screen()
	case 5:
		d.prove()
	}
}

// Six pairs of wires fan out from the central instrument. The pulse
// positions are ornamental. Only the active chapter selects a pair.
func (d instrument) wings(phase int, accent rgb) {
	for j := 0; j < 6; j++ {
		for _, side := range []float64{-1, 1} {
			inner := float64(j)*19 - 47.5
			y := 1.72 * inner
			x := side * math.Sqrt(122*122-inner*inner)
			u := side * (158 + math.Abs(inner)*.19)
			v := side * (195 + noise(j, 8)*92)
			c := rgb(0x25577a)
			if j == phase {
				c = accent
			}
			d.stroke(c, x, inner, u, inner, u+side*(math.Abs(y-inner)), y, v, y)
			if j == phase {
				d.node(v, y, accent)
			}
			q := math.Mod(d.seconds*.28+noise(j, 5), 1)
			a := u + side*math.Abs(y-inner)
			d.node(a+(v-a)*q, y, blend(0x1f5878, accent, .23+.17*math.Sin(float64(j)+d.seconds)))
		}
	}
}

// The curved filaments and ticks are drawn into a generated night sky.
// No text, filenames or contents from the workstation are used for texture.
func (p *theater) chapter(f drawing) {
	b := p.canvas
	w, h := b.w, b.h
	t := f.seconds
	c := []rgb{0x77ddff, 0x74f5d7, 0xffb85f, 0x79dafa, 0xff9675, 0xffda84}[f.phase]
	b.sky(t+float64(f.phase)*2, .06)
	r := min(float64(h)*.24, float64(w)*.278)
	cx, cy := w/2, h*43/100
	d := instrument{b, cx, cy, r / 100, t}
	b.light(cx, cy, int(r*2.28), int(r*1.82), 0x074c81, .63)
	b.light(cx, cy, int(r*1.1), int(r*1.1), c, .085)
	d.wings(f.phase, c)
	// The linework turns slowly in opposite directions around the dial.
	for j := 0; j < 3; j++ {
		a := float64(j)/3 + t*.019
		d.ring(118, a, a+.255, 0x367493)
		d.ring(121, a+.028, a+.084, c)
		d.ring(136, -a-.11, -a+.07, 0x315978)
		d.node(118*math.Cos(a*turn), 118*math.Sin(a*turn), c)
	}
	for j := 0; j < 144; j++ {
		a := turn*float64(j)/144 - t*.045
		x, y := d.pos(129*math.Cos(a), 129*math.Sin(a))
		b.set(x, y, 0x42798a)
		if j%12 == 0 {
			end := 136.
			if j%36 == 0 {
				end = 144
			}
			d.stroke(c, 127*math.Cos(a), 127*math.Sin(a), end*math.Cos(a), end*math.Sin(a))
		}
	}
	for _, side := range []float64{-1, 1} {
		for j := 0; j < 11; j++ {
			u := float64(j) * .025
			tint := blend(0x133754, c, .18+.14*math.Sin(2*t+float64(j)*.55))
			for i := 0; i < 128; i++ {
				z := float64(i) / 127
				a := side * (130 + 230*z)
				v := (8 + u*123) * math.Sin(z*turn*1.45+t*.8+u*7) * math.Sin(math.Pi*z)
				x, y := d.pos(a, v)
				if x >= 0 && x < w {
					b.set(x, y, blend(b.at(x, y), tint, .72))
				}
			}
		}
	}
	d.rotor()
	d.illustrate(f.phase)
	// The outer six points follow the installer events, never a timer.
	for i := 0; i < 6; i++ {
		x := cx + (2*i-5)*max(3, int(r*.16))
		y := h * 89 / 100
		shade := rgb(0x325274)
		if i < f.phase {
			shade = 0x609cb3
		}
		if f.data.reuse && (i == 2 || i == 3) {
			shade = 0x355264
		}
		if i == f.phase {
			shade = c
			b.light(x, y, max(3, h/35), max(2, h/55), c, .62)
		}
		b.dot(x, y, max(1, h/240), shade)
	}
	b.fracture(t, .88*(1-fade(t, .08, .66)))
	title := chapters[f.phase]
	if p.bitmap {
		s := max(1, min(h/155, w/116))
		b.text(cx, h*79/100, s, s*4, title, parchment, 1)
		thin := max(1, min(w/350, h/226))
		b.text(cx, h*5/100, thin, 2*thin, "PILGRIM   /   "+f.mark(), star, .9)
		b.text(cx, h*95/100, thin, thin, f.status()+"   /   "+f.footer(), frost, .97)
		return
	}
	p.sampleCanvas()
	p.caption(0, " PILGRIM   /   "+f.mark()+" ", star, 1)
	p.caption(p.h*79/100, " "+spaced(title)+" ", parchment, 1)
	p.caption(p.h-1, " "+f.status()+"   /   "+f.footer()+" ", frost, 1)
}

func spaced(s string) string {
	text := ""
	for _, v := range s {
		if text != "" {
			text += "  "
		}
		text += string(v)
	}
	return text
}

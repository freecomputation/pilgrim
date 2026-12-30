// SPDX-License-Identifier: AGPL-3.0-only
package main

import "math"

const (
	black     rgb = 0x040b18
	blue      rgb = 0x123555
	star      rgb = 0xc7eeff
	frost     rgb = 0x7fcae6
	parchment rgb = 0xffefc2
	sun       rgb = 0xffcb66
	ochre     rgb = 0xbe8239
	turn          = 2 * math.Pi
	duration      = 32.0
)

func noise(a, b int) float64 {
	n := uint32(a)*0x632be5ab + uint32(b)*0x85157af5
	n ^= n >> 16
	n *= 0x7feb352d
	n ^= n >> 15
	n *= 0x846ca68b
	n ^= n >> 16
	return float64(n&0xffff) / 65535
}
func terrain(x float64, seed int) float64 {
	sum, amp := 0., .5
	for k := 0; k < 7; k++ {
		i := int(math.Floor(x))
		f := x - float64(i)
		sum += amp * ((1-f)*noise(i, seed) + f*noise(i+1, seed))
		x *= 2.19
		amp *= .54
	}
	return sum
}
func (b *canvas) sky(t, dawn float64) {
	w, h := b.w, b.h
	horizon := h * 74 / 100
	for y := 0; y < h; y++ {
		f := unit(float64(y) / float64(horizon))
		c := blend(0x030b19, 0x143451, f)
		if f < .67 {
			c = blend(c, blend(0x03112b, 0x275684, f/.67), dawn)
		} else {
			c = blend(c, blend(0x275684, 0xffad79, (f-.67)/.33), dawn)
		}
		b.box(0, y, w, 1, c)
	}
	// Drifting stars and parallax. Use a fixed seed even when the screen resizes.
	count := min(1600, max(135, w*h/650))
	for i := 1; i <= count; i++ {
		k := noise(i, 5)
		x := int(math.Mod(noise(i, 11)+t*(.00025+.00069*k), 1) * float64(w))
		y := int(noise(i, 13) * float64(horizon))
		intensity := unit(.54 + .22*math.Sin(t*1.46+float64(i)) + .26*k)
		c := blend(b.at(x, y), star, intensity*(1-dawn*.86*float64(y)/float64(horizon)))
		if k > .952 {
			b.spark(x, y, max(2, h/107), c)
		} else {
			b.set(x, y, c)
		}
	}
	for n := 0; n < 3; n++ {
		u := (t - []float64{1.1, 7.9, 27.5}[n]) / 1.55
		if u <= 0 || u >= 1 {
			continue
		}
		for i := 0; i < 48; i++ {
			v := u - float64(i)/210
			x := int((noise(n+2, 77)*.42 + .43 - v*.43) * float64(w))
			y := int((.065 + v*.34) * float64(h))
			b.set(x, y, blend(b.at(x, y), parchment, (1-float64(i)/48)*math.Sin(math.Pi*u)))
		}
	}
}

func (b *canvas) landscape(t, opacity float64) {
	if opacity <= 0 {
		return
	}
	w, h := b.w, b.h
	horizon := h * 74 / 100
	cx := w / 2
	rise := fade(t, 0, 10)
	sy := horizon - int(float64(h)*(.066+.141*rise))
	b.light(cx, sy, h*2/3, h*2/5, 0xff7b3a, .48*opacity)
	b.light(cx, sy, h/4, h/4, 0xffa44b, .46*opacity)
	b.light(cx, sy, w/2, max(h/55, 1), sun, .53*opacity)
	r := max(2, h*7/100)
	for y := -r; y <= r; y++ {
		dx := int(math.Sqrt(float64(r*r - y*y)))
		c := blend(parchment, 0xff994e, .5+float64(y)/float64(2*r))
		if y > 0 && y%max(3, r/5) == 0 {
			continue
		}
		for x := cx - dx; x <= cx+dx; x++ {
			b.set(x, sy+y, blend(b.at(x, sy+y), c, opacity))
		}
	}
	for layer, shade := range []rgb{0x70587a, 0x404976, 0x183756, 0x0a233f} {
		slope, last := 0., 0.
		for x := 0; x < w; x++ {
			u := float64(x) / float64(w)
			distance := math.Abs(u*2 - 1)
			p := u*6 + float64(layer)*16 + t*.003*float64(1+layer)
			ridge := terrain(p, layer+11)
			peak := .13 - .037*float64(layer) + .29*distance*distance
			elevation := float64(h) * peak * (ridge + .53)
			height := int(math.Round(elevation))
			y0 := horizon - height
			warm := unit(1-distance*1.45) * (.42 - .1*float64(layer))
			light := blend(shade, 0xe59c87, warm)
			// Smooth the slope before quantizing the ridge. Neighboring
			// columns shouldn't flash whenever a summit crosses a pixel.
			if x > 0 {
				slope = .9*slope + .1*(elevation-last)
			}
			last = elevation
			if x < cx {
				light = blend(light, 0xfab494, unit(-slope)*.12)
			} else {
				light = blend(light, 0xfab494, unit(slope)*.12)
			}
			for y := y0; y <= horizon; y++ {
				k := float64(y-y0) / float64(max(1, height))
				c := blend(light, shade, ease(k*1.8))
				if y == y0 && layer < 3 {
					c = blend(c, 0xffce9c, .26)
				}
				b.set(x, y, blend(b.at(x, y), c, opacity))
			}
		}
	}
	// The lake reflects the actual scene with a moving horizontal wave field.
	for y := horizon; y < h; y++ {
		depth := y - horizon
		f := float64(depth) / float64(h-horizon)
		drift := math.Sin(float64(depth)*2.24+t*1.4) * float64(h) * (.004 + .014*f)
		for x := 0; x < w; x++ {
			jitter := int(drift + 3*noise(x/6, y+int(t*5)))
			reflected := b.at(max(0, min(w-1, x+jitter)), horizon-1-depth/2)
			c := blend(reflected, 0x081b36, .36+.58*f)
			dist := math.Abs(float64(x+jitter-cx)) / float64(h)
			if dist < .055+.17*f && noise(y, x/max(2, h/50)) > .57 {
				c = blend(c, sun, unit(1-dist/(.07+.17*f))*(1-f)*.74)
			}
			b.set(x, y, blend(b.at(x, y), c, opacity))
		}
	}
	for _, side := range []int{-1, 1} {
		for i := 0; i < w*3/10; i++ {
			x := i
			if side == 1 {
				x = w - 1 - i
			}
			edge := 1 - float64(i)/float64(w*3/10)
			base := int((.84 - .10*edge) * float64(h))
			shade := blend(b.at(x, base), 0x030e21, opacity)
			depth := max(1, int((.019+edge*.063)*float64(h)))
			for j := 0; j < depth; j++ {
				b.set(x, base+j, blend(shade, b.at(x, base+j), ease(float64(j)/float64(depth))))
			}
			if i%max(2, w/135) != 0 {
				continue
			}
			pine := int(float64(h) * (.025 + .21*noise(i, 38+side)) * edge)
			for dy := 0; dy < pine; dy++ {
				width := int(float64(dy) * (.075 + .105*noise(dy, 1)))
				b.box(x-width, base-pine+dy, 2*width+1, 1, shade)
			}
		}
	}
}
func (b *canvas) grid(t, opacity float64) {
	if opacity <= 0 {
		return
	}
	w, h := b.w, b.h
	horizon := int(.66 * float64(h))
	c := blend(b.at(0, horizon), 0x4198b6, opacity)
	for y := horizon; y < h; y++ {
		f := float64(y-horizon) / float64(h-horizon)
		for x := 0; x < w; x++ {
			b.set(x, y, blend(b.at(x, y), black, f*opacity))
		}
	}
	for i := -16; i <= 16; i++ {
		b.line(w/2+i*w/52, horizon, w/2+i*w/9, h-1, 0, c)
	}
	for z := 0; z < 14; z++ {
		d := math.Mod(float64(z)+t*1.6, 14) / 14
		y := horizon + int(d*d*float64(h-horizon))
		b.box(0, y, w, 1, blend(c, frost, .22*d*opacity))
	}
}

// Copper lines fan out on 45-degree bends. A light travels down each path.
func (b *canvas) circuits(t, opacity float64) {
	if opacity <= 0 {
		return
	}
	w, h := b.w, b.h
	for i := 0; i < 12; i++ {
		for _, direction := range []int{-1, 1} {
			x0 := w/2 + direction*int(float64(w)*(.29+.14*noise(i, 4)))
			x1 := x0 - direction*int(.08*float64(h))
			x2 := w/2 + direction*int(.265*float64(h))
			y0 := h/2 + int((float64(i)-5.5)*.066*float64(h))
			y1 := h/2 + int((float64(i)-5.5)*.029*float64(h))
			path := [][2]int{{x0, y0}, {x1, y0}, {x1 - direction*absInt(y1-y0), y1}, {x2, y1}}
			pulse := math.Mod(t*.45+noise(i, 3), 1)
			for k := 0; k < 3; k++ {
				x, y := path[k][0], path[k][1]
				xx, yy := path[k+1][0], path[k+1][1]
				c := blend(b.at(x, y), 0x3284a8, opacity*.74)
				b.line(x, y, xx, yy, 0, c)
				q := pulse*3 - float64(k)
				if q >= 0 && q < 1 {
					px, py := x+int(float64(xx-x)*q), y+int(float64(yy-y)*q)
					b.spark(px, py, max(2, h/100), blend(c, sun, opacity))
				}
			}
			b.dot(x0, y0, max(1, h/330), blend(b.at(x0, y0), frost, opacity))
		}
	}
}

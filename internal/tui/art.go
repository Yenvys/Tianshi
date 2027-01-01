package tui

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

// Ornamen digambar di titik braille: satu huruf berisi 2 x 4 titik dengan satu warna. Semuanya dihitung dari
// ukuran layar dan nomor gambar, jadi detailnya ikut ruang yang ada dan gerakannya berulang tanpa sambungan.
const artLoop = 24 // gambar dalam satu putaran (24 tetap mulus dan memangkas setengah RAM cache)

var arts = map[string]func(c *canvas, t float64){"kompas": drawCompass, "awan": drawClouds, "logo": drawLogo}

type artKey struct{ name, size string }

var artCache = map[artKey]*[artLoop][]string{}

// art mengembalikan gambar ke-i. Hasilnya disimpan, jadi setelah satu putaran tidak ada yang dihitung lagi.
func art(name string, cols, rows, i int) []string {
	key := artKey{name, fmt.Sprint(cols, "x", rows)}
	loop := artCache[key]
	if loop == nil {
		for k := range artCache { // ukuran lama tidak dipakai lagi setelah jendelanya berubah
			if k.name == name {
				delete(artCache, k)
			}
		}
		loop = new([artLoop][]string)
		artCache[key] = loop
	}
	if i %= artLoop; loop[i] == nil {
		loop[i] = drawArt(name, cols, rows, i)
	}
	return loop[i]
}

// dropArt menghapus cache satu ornamen (mis. kompas saat chat dibuka) supaya RAM tidak tertahan.
func dropArt(name string) {
	for k := range artCache {
		if k.name == name {
			delete(artCache, k)
		}
	}
}

func drawArt(name string, cols, rows, i int) []string {
	if name == "judul" {
		return drawTitle(i)
	}
	c := &canvas{cols: cols, rows: rows, tone: make([]uint8, cols*2*rows*4)}
	arts[name](c, 2*math.Pi*float64(i%artLoop)/artLoop)
	return c.lines()
}

// tones dari yang paling redup (palet navy-purple). Nomor 0 berarti kosong.
var tones = [...]string{"", "38;2;31;30;62", "38;2;56;52;104", "38;2;86;78;148", "38;2;124;112;198", "38;2;172;158;232", "38;2;226;218;255"}

// wallTones untuk wallpaper chat dan profil: cukup jelas terlihat di latar navy-gelap tapi tetap di bawah nada teks/gelembung.
var wallTones = [...]string{"", "38;2;34;32;68", "38;2;54;49;102", "38;2;78;70;138"}

var wallCache = map[string][]string{}

// wallpaper mengembalikan gambar kompas redup statis seukuran cols x rows untuk latar area percakapan.
func wallpaper(cols, rows int) []string {
	if cols < 1 || rows < 1 {
		return nil
	}
	key := fmt.Sprint(cols, "x", rows)
	if lines := wallCache[key]; lines != nil {
		return lines
	}
	clear(wallCache)
	c := &canvas{cols: cols, rows: rows, tone: make([]uint8, cols*2*rows*4)}
	drawCompass(c, 0)
	for i, v := range c.tone {
		switch {
		case v == 0:
		case v <= 2:
			c.tone[i] = 1
		case v <= 4:
			c.tone[i] = 2
		default:
			c.tone[i] = 3
		}
	}
	lines := c.linesWith(wallTones[:])
	// Pad sekali di sini supaya viewContent dan viewAbout tidak memanggil fit() ulang di tiap tick.
	for i, s := range lines {
		lines[i] = fit(s, cols)
	}
	wallCache[key] = lines
	return lines
}

type point struct{ x, y float64 }

type canvas struct {
	cols, rows int
	tone       []uint8
}

func (c *canvas) dot(x, y float64, tone uint8) {
	px, py := int(math.Round(x)), int(math.Round(y))
	if px < 0 || py < 0 || px >= c.cols*2 || py >= c.rows*4 {
		return
	}
	if at := py*c.cols*2 + px; tone > c.tone[at] {
		c.tone[at] = tone
	}
}

// cut mengosongkan titik supaya yang digambar berikutnya terlihat di depan.
func (c *canvas) cut(inside func(x, y float64) bool) {
	for i := range c.tone {
		if inside(float64(i%(c.cols*2)), float64(i/(c.cols*2))) {
			c.tone[i] = 0
		}
	}
}

// hole sama dengan cut untuk satu lingkaran, tanpa menyapu seluruh gambar.
func (c *canvas) hole(o point, r float64) {
	for y := max(0, int(o.y-r)); y <= min(c.rows*4-1, int(o.y+r)); y++ {
		for x := max(0, int(o.x-r)); x <= min(c.cols*2-1, int(o.x+r)); x++ {
			if math.Hypot(float64(x)-o.x, float64(y)-o.y) < r {
				c.tone[y*c.cols*2+x] = 0
			}
		}
	}
}

func (c *canvas) line(a, b point, tone uint8, dash func(d float64) bool) {
	n := math.Max(math.Abs(b.x-a.x), math.Abs(b.y-a.y))
	for i := 0.0; i <= n; i++ {
		if dash == nil || dash(i) {
			c.dot(a.x+(b.x-a.x)*i/math.Max(n, 1), a.y+(b.y-a.y)*i/math.Max(n, 1), tone)
		}
	}
}

func (c *canvas) ring(o point, r float64, tone uint8, show func(a float64) bool) {
	n := math.Ceil(r * 8)
	for i := range int(n) {
		if a := 2 * math.Pi * float64(i) / n; show == nil || show(a) {
			c.dot(o.x+r*math.Cos(a), o.y+r*math.Sin(a), tone)
		}
	}
}

// spark adalah bintang bersudut empat, berkedip sesuai glow (0 sampai 1).
func (c *canvas) spark(o point, r, glow float64) {
	r *= 0.35 + 0.65*glow
	tone := uint8(3 + math.Round(2*glow))
	for d := -r; d <= r; d++ {
		t := tone
		if math.Abs(d) > r*0.55 {
			t -= 2
		}
		c.dot(o.x+d, o.y, t)
		c.dot(o.x, o.y+d, t)
	}
	c.dot(o.x, o.y, tone+1)
}

// curve menghaluskan garis lewat p (Catmull-Rom). Makin ke ujung makin banyak bergerak.
func curve(p []point, sway, phase float64) (path []point) {
	for i := range p {
		far := float64(i) / float64(len(p)-1)
		s := sway * far * math.Sin(phase-2.4*far)
		p[i] = point{p[i].x + s*0.6, p[i].y + s}
	}
	p = append([]point{p[0]}, append(p, p[len(p)-1])...)
	const steps = 48
	for i := 1; i+2 < len(p); i++ { // Catmull-Rom
		for j := range steps {
			u := float64(j) / steps
			f := func(a, b, c, d float64) float64 {
				return 0.5 * (2*b + (c-a)*u + (2*a-5*b+4*c-d)*u*u + (3*b-a-3*c+d)*u*u*u)
			}
			path = append(path, point{f(p[i-1].x, p[i].x, p[i+1].x, p[i+2].x), f(p[i-1].y, p[i].y, p[i+1].y, p[i+2].y)})
		}
	}
	return path
}

// arm adalah tentakel lewat pts, lalu ujungnya menggulung sejauh curl putaran (negatif berarti ke arah sebaliknya).
// Pangkalnya selebar wide, ujungnya lancip dan paling banyak bergerak.
func (c *canvas) arm(pts []point, wide, curl, sway, phase float64) {
	p := slices.Clone(pts)
	if a, b := p[len(p)-2], p[len(p)-1]; curl != 0 { // spiral yang mengecil, menyambung arah terakhirnya
		turn, r := math.Copysign(math.Pi/3, curl), math.Hypot(b.x-a.x, b.y-a.y)*0.75
		at := math.Atan2(b.y-a.y, b.x-a.x)
		for range int(math.Abs(curl) * 6) {
			at += turn
			b = point{b.x + r*math.Cos(at), b.y + r*math.Sin(at)}
			p, r = append(p, b), r*0.8
		}
	}
	path := curve(p, sway, phase)
	walked, next := 0.0, wide*0.6
	var cups []point // batil isap, dilubangi paling akhir supaya tidak tertutup lagi
	var sizes []float64
	for i := 1; i+1 < len(path); i++ {
		a, b, o := path[i-1], path[i+1], path[i]
		l := math.Max(math.Hypot(b.x-a.x, b.y-a.y), 1e-6)
		walked += l / 2
		n := point{(b.y - a.y) / l, -(b.x - a.x) / l}
		if curl < 0 { // batil isapnya selalu di sisi dalam gulungan
			n = point{-n.x, -n.y}
		}
		w := wide / 2 * math.Pow(1-float64(i)/float64(len(path)), 0.9)
		if w < 0.9 {
			c.dot(o.x, o.y, 4)
			continue
		}
		at := func(d float64) (float64, float64) { return o.x + n.x*d, o.y + n.y*d }
		for d := -w + 0.5; d < w; d += 0.5 {
			x, y := at(d)
			if even := (int(math.Round(x))+int(math.Round(y)))%2 == 0; even || d > w*0.4 { // sisi dalamnya lebih gelap
				c.dot(x, y, 2)
			}
		}
		x, y := at(w)
		c.dot(x, y, 5)
		x, y = at(-w)
		c.dot(x, y, 4)
		if w > 1.8 && walked > next {
			next = walked + max(w*1.2, 4)
			x, y = at(-w * 0.35)
			cups = append(cups, point{x, y})
			sizes = append(sizes, max(w*0.42, 1))
		}
	}
	for i, o := range cups {
		c.hole(o, sizes[i]+0.6)
		c.dot(o.x, o.y, 4)
	}
}

func (c *canvas) lines() []string { return c.linesWith(tones[:]) }

func (c *canvas) linesWith(palette []string) []string {
	bits := [4][2]rune{{0x01, 0x08}, {0x02, 0x10}, {0x04, 0x20}, {0x40, 0x80}}
	out := make([]string, c.rows)
	for r := range c.rows {
		var s strings.Builder
		blank, last := 0, uint8(0)
		for col := range c.cols {
			var mask rune
			best := uint8(0)
			for dy := range 4 {
				for dx := range 2 {
					if v := c.tone[(r*4+dy)*c.cols*2+col*2+dx]; v > 0 {
						mask |= bits[dy][dx]
						best = max(best, v)
					}
				}
			}
			if mask == 0 {
				blank++
				continue
			}
			s.WriteString(strings.Repeat(" ", blank))
			blank = 0
			if best != last {
				s.WriteString("\x1b[" + palette[best] + "m")
				last = best
			}
			s.WriteRune(0x2800 + mask)
		}
		if last > 0 {
			s.WriteString("\x1b[m")
		}
		out[r] = s.String()
	}
	return out
}

// between: x ada di antara a dan b setelah dibulatkan ke satu putaran sepanjang n.
func between(x, n, a, b float64) bool {
	x = math.Mod(math.Mod(x, n)+n, n)
	return x >= a && x < b
}

func drawCompass(c *canvas, t float64) {
	o := point{float64(c.cols) - 1, float64(c.rows)*2 - 0.5}
	f := math.Min(float64(c.cols)/65, float64(c.rows)*2/36)
	r := 26 * f
	at := func(x, y float64) point { return point{o.x + x*f, o.y + y*f} }
	path := func(v ...float64) (out []point) {
		for i := 0; i < len(v); i += 2 {
			out = append(out, at(v[i], v[i+1]))
		}
		return out
	}
	glow := func(phase float64) float64 { return 0.5 + 0.5*math.Sin(t+phase) }

	for i := range 46 { // debu bintang, naik pelan. Letaknya acak tapi tetap
		h := float64(i)
		x, y := math.Mod(h*47.31, 128)-64, math.Mod(h*29.17+h*h*3.7, 70)-35
		if glow(h*1.9) > 0.45 {
			c.dot(at(x, y).x, at(x, y).y, uint8(1+i%3))
		}
	}
	for _, v := range [][2]float64{{-46, 0}, {47, 1.5}} { // garis jatuh dari bintang
		c.line(at(v[0], -35), at(v[0], -16), 2, func(d float64) bool { return between(d-t/(2*math.Pi)*12*f, 6*f, 0, 3.4*f) })
	}

	sway := 2.4 * f
	c.arm(path(-15, -9, -28, -19, -43, -20, -55, -13), 9*f, -1.1, sway, t)
	c.arm(path(-18, 12, -32, 17, -44, 13, -50, 4), 9*f, 1, sway*0.6, t+1)
	c.arm(path(-20, 18, -34, 24, -47, 22, -57, 27), 7*f, 0.9, sway, t+2)
	c.arm(path(-12, 22, -20, 29, -30, 31), 5*f, 1, sway, t+3)
	c.arm(path(18, -12, 32, -13, 41, -20, 40, -28), 8.4*f, -1, sway, t+4)
	c.arm(path(20, 2, 34, -3, 47, -7, 58, -2), 9*f, 1, sway, t+5)
	c.arm(path(16, 14, 29, 15, 40, 22, 53, 24), 9.6*f, -1.1, sway*0.7, t+2.5)
	c.arm(path(10, 23, 19, 29, 31, 31), 5.4*f, -1, sway, t+3.5)

	c.hole(o, r+1.5)
	c.ring(o, r, 4, func(a float64) bool { return !between(a, math.Pi/6, 0, 0.05) })
	c.ring(o, r*0.93, 2, func(a float64) bool { return between(a-t/12, math.Pi/12, 0, 0.12) })
	c.ring(o, r*0.75, 4, nil)
	c.ring(o, r*0.69, 2, func(a float64) bool { return between(a+t/12, math.Pi/12, 0, 0.09) })
	c.ring(o, r*0.3, 2, func(a float64) bool { return between(a-t/4, math.Pi/2, 0.2, 1.1) })
	polar := func(a, d float64) point { return point{o.x + d*r*math.Cos(a), o.y + d*r*math.Sin(a)} }
	for i := range 48 { // garis derajat, berputar pelan
		a, from := (float64(i)+t/(2*math.Pi)*2)*math.Pi/24, 0.88
		if i%2 == 0 {
			from = 0.83
		}
		c.line(polar(a, from), polar(a, 0.9), 3, nil)
	}
	for i := range 4 {
		a := math.Pi/4 + float64(i)*math.Pi/2
		c.line(polar(a, 0.16), polar(a, 1.14), 2, func(d float64) bool { return between(d-t/(2*math.Pi)*10, 5, 0, 3) })
		c.line(polar(a, 0.1), polar(a, 0.3), 4, nil)
		c.spark(polar(a, 1.02), 2.2*f, glow(float64(i)*1.6))
	}
	for i, d := range []float64{1.24, 1.36, 1.24, 1.36} { // timur, selatan, barat, utara
		a := float64(i) * math.Pi / 2
		c.line(polar(a, 0.4), polar(a, d), 4, nil)
		for w := -0.06; w <= 0.061; w += 0.02 { // mata panah di antara dua lingkaran
			c.line(polar(a+w, 0.84), polar(a, 0.94), 5, nil)
		}
		c.spark(polar(a, d), 1.6*f, glow(float64(i)+2))
	}

	// Bintang tengah: tiap sudut punya sisi terang dan sisi gelap, dan kilaunya berputar.
	tall, flat := 0.66*r, 0.52*r
	star := func(x, y float64) float64 { return math.Pow(math.Abs(x)/flat, 0.42) + math.Pow(math.Abs(y)/tall, 0.42) }
	c.hole(o, 0.27*r)
	c.cut(func(x, y float64) bool { return star(x-o.x, y-o.y) < 1.1 })
	for y := -math.Ceil(tall); y <= tall; y++ {
		for x := -math.Ceil(flat); x <= flat; x++ {
			if star(x, y) > 1 {
				continue
			}
			tone := uint8(3)
			if (x*y < 0) == (math.Abs(x) < math.Abs(y)) || x == 0 || y == 0 {
				tone = 5
			}
			if math.Cos(math.Atan2(y, x)-t) > 0.75 {
				tone++
			}
			c.dot(o.x+x, o.y+y, tone)
		}
	}
	c.ring(o, 0.27*r, 3, func(a float64) bool { return between(a+math.Pi/8, math.Pi/2, math.Pi/4, math.Pi/2) })
	for i, v := range [][3]float64{{-46, -25, 5}, {54, -17, 3.4}, {-61, 9, 4}, {61, 11, 4}, {-24, -31, 2.4}, {8, 33.5, 2}} {
		c.spark(at(v[0], v[1]), v[2]*f, glow(float64(i)*1.3))
	}
}

type puff struct{ x, y, r float64 }

// cloud mengisi gabungan beberapa lingkaran, dengan tepi atas yang terang.
func (c *canvas) cloud(puffs []puff, edge, fill uint8) {
	inside := func(x, y, in float64) bool {
		for _, p := range puffs {
			if math.Hypot(x-p.x, (y-p.y)*1.15) < p.r-in {
				return true
			}
		}
		return false
	}
	c.cut(func(x, y float64) bool { return inside(x, y, 0) })
	for i := range c.tone {
		x, y := float64(i%(c.cols*2)), float64(i/(c.cols*2))
		if !inside(x, y, 0) {
			continue
		}
		if !inside(x, y-1, 0) || !inside(x-1, y, 0) || !inside(x+1, y, 0) {
			c.dot(x, y, edge)
			continue
		}
		for _, p := range puffs { // lengkung tiap gumpalan di bagian dalam
			if d := math.Hypot(x-p.x, (y-p.y)*1.15); y < p.y-p.r*0.35 && d > p.r-1 && d < p.r {
				c.dot(x, y, fill+1)
			}
		}
		c.dot(x, y, fill) // penuh, supaya bentuknya tetap jelas di ruang sekecil ini
	}
}

func drawClouds(c *canvas, t float64) {
	w, h := float64(c.cols)*2, float64(c.rows)*4
	o := point{w/2 - 0.5, h + 1}
	r := math.Min(w*0.72, h*0.86)
	turn := t / (2 * math.Pi)
	c.ring(o, r, 3, func(a float64) bool { return !between(a, math.Pi/8, 0, 0.05) })
	c.ring(o, r*0.78, 4, nil)
	c.ring(o, r*0.36, 2, func(a float64) bool { return between(a-turn*math.Pi/6, math.Pi/6, 0, 0.3) })
	for i := range 24 {
		a := math.Pi + (float64(i)+turn)*math.Pi/24
		c.line(point{o.x + r*0.88*math.Cos(a), o.y + r*0.88*math.Sin(a)}, point{o.x + r*0.93*math.Cos(a), o.y + r*0.93*math.Sin(a)}, 3, nil)
	}
	for _, a := range []float64{-0.75, 0.75} {
		dir := point{math.Sin(a), -math.Cos(a)}
		c.line(point{o.x + dir.x*r*0.36, o.y + dir.y*r*0.36}, point{o.x + dir.x*r*1.08, o.y + dir.y*r*1.08}, 3,
			func(d float64) bool { return between(d-turn*5, 5, 0, 3) })
	}
	c.line(point{o.x, h}, point{o.x, h*0.02 + 1}, 4, nil)
	c.spark(point{o.x, o.y - r*0.89}, 4, 0.5+0.5*math.Sin(t))
	c.spark(point{w * 0.8, h * 0.14}, 3, 0.5+0.5*math.Sin(t+2))
	c.spark(point{w * 0.14, h * 0.2}, 2, 0.5+0.5*math.Sin(t+4))

	s, drift := w/40, 1.8*math.Sin(t)
	at := func(shift float64, v ...float64) (out []puff) {
		for i := 0; i < len(v); i += 3 {
			out = append(out, puff{v[i]*s + shift, h + v[i+1]*s, v[i+2] * s})
		}
		return out
	}
	c.cloud(at(-drift, 0, -9, 6, 7, -8, 5, 40, -8, 5, 35, -5, 4), 3, 1)
	c.cloud(at(drift, -1, -4, 6, 6, -5, 4.6, 12, -2, 4, 17, 0, 3, 24, 1, 3, 30, -1, 3.6, 36, -2, 4, 41, -4, 5), 4, 2)
}

// drawLogo: tentakel/ombak ornamen bertekstur titik braille yang lebih tebal dan berdetail mengelilingi bintang kompas.
func drawLogo(c *canvas, t float64) {
	o := point{float64(c.cols) - 0.5, float64(c.rows)*2 - 0.5}
	f := math.Min(float64(c.cols)/30, float64(c.rows)/5)
	at := func(side, x, y float64) point { return point{o.x + side*x*f, o.y + y*f} }
	glow := func(phase float64) float64 { return 0.5 + 0.5*math.Sin(t+phase) }

	// Debu bintang halus di sekitar ornamen.
	for i := range 14 {
		h := float64(i)
		x, y := math.Mod(h*19.7, 56)-28, math.Mod(h*11.3, 18)-9
		if glow(h*1.7) > 0.45 {
			c.dot(o.x+x*f, o.y+y*f, uint8(2+i%2))
		}
	}
	for _, side := range []float64{-1, 1} {
		// Pita bertitik tebal (tepi terang + isi jarang) supaya logo tampak penuh namun tetap bertekstur titik braille.
		ribbon := func(edgeTone, fillTone uint8, wide, phase float64, pts ...point) {
			path := curve(pts, 0.85*f, t+phase*side)
			for i := 1; i+1 < len(path); i++ {
				a, b, q := path[i-1], path[i+1], path[i]
				l := math.Max(math.Hypot(b.x-a.x, b.y-a.y), 1e-6)
				nx, ny := (b.y-a.y)/l, -(b.x-a.x)/l
				w := wide * f * (1 - 0.62*float64(i)/float64(len(path)))
				for d := -w; d <= w; d += 0.65 {
					x, y := q.x+nx*d, q.y+ny*d
					if math.Abs(d) >= w-0.85*f {
						c.dot(x, y, edgeTone)
					} else if (int(math.Round(x))+int(math.Round(y)))%2 == 0 {
						c.dot(x, y, fillTone)
					}
				}
			}
		}
		ribbon(4, 2, 1.85, 1, at(side, 5.5, 4.2), at(side, 11.5, 6.2), at(side, 18.5, 7.2), at(side, 24.5, 4.8), at(side, 27.5, 6.8))
		ribbon(5, 3, 1.95, 2, at(side, 5.8, 0.4), at(side, 12.5, 1.4), at(side, 19.5, -0.2), at(side, 25.5, -2.5), at(side, 27.8, 0.2), at(side, 24.5, 2.2))
		ribbon(4, 2, 1.6, 3, at(side, 5.0, -3.2), at(side, 9.2, -7.2), at(side, 15.0, -7.6), at(side, 17.5, -4.4), at(side, 14.2, -2.8))
		c.spark(at(side, 24.5, -6.2), 1.6*f, glow(side+2))
	}
	c.hole(o, 5.4*f)
	c.ring(o, 5.0*f, 4, func(a float64) bool { return !between(a, math.Pi/4, 0, 0.06) })
	c.ring(o, 3.6*f, 2, func(a float64) bool { return between(a-t/6, math.Pi/6, 0, 0.25) })
	for i := range 4 {
		a := float64(i) * math.Pi / 2
		tip := 7.2 * f
		if i%2 == 0 {
			tip = 5.8 * f
		}
		c.line(o, point{o.x + tip*math.Cos(a), o.y + tip*math.Sin(a)}, 5, nil)
		c.line(point{o.x + 1.2*f*math.Cos(a), o.y + 1.2*f*math.Sin(a)}, point{o.x + 3.0*f*math.Cos(a), o.y + 3.0*f*math.Sin(a)}, 6, nil)
	}
	c.dot(o.x, o.y, 6)
}

// Huruf judul TIANSHI dalam kisi braille (14 titik tinggi di 4 baris = 16 titik),
// dengan batang lebih tebal dan kaki serif yang tegas seperti rancangan referensi.
var titleGlyphs = [][14]string{
	{
		"##############",
		"##############",
		"##   ####   ##",
		"     ####     ",
		"     ####     ",
		"     ####     ",
		"     ####     ",
		"     ####     ",
		"     ####     ",
		"     ####     ",
		"     ####     ",
		"     ####     ",
		"   ########   ",
		"   ########   ",
	},
	{
		"########",
		"########",
		"  ####  ",
		"  ####  ",
		"  ####  ",
		"  ####  ",
		"  ####  ",
		"  ####  ",
		"  ####  ",
		"  ####  ",
		"  ####  ",
		"  ####  ",
		"########",
		"########",
	},
	{
		"      ####      ",
		"     ######     ",
		"     ######     ",
		"    ###  ###    ",
		"    ###  ###    ",
		"   ###    ###   ",
		"   ###    ###   ",
		"  ###      ###  ",
		"  ############  ",
		" ############## ",
		" ####      #### ",
		" ###        ### ",
		"######    ######",
		"######    ######",
	},
	{
		"#####     #####",
		"######     ### ",
		"######     ### ",
		"#######    ### ",
		"### ####   ### ",
		"###  ####  ### ",
		"###  ####  ### ",
		"###   #### ### ",
		"###   #### ### ",
		"###    ####### ",
		"###     ###### ",
		"###     ###### ",
		"###      ##### ",
		"#####     #### ",
	},
	{
		"  ##########  ",
		" ############ ",
		"####      ####",
		"###        ###",
		"####          ",
		" ######       ",
		"  ########    ",
		"    ########  ",
		"       #######",
		"          ####",
		"###        ###",
		"####      ####",
		" ############ ",
		"  ##########  ",
	},
	{
		"#####     #####",
		"#####     #####",
		" ####     #### ",
		" ####     #### ",
		" ####     #### ",
		" ####     #### ",
		" ############# ",
		" ############# ",
		" ####     #### ",
		" ####     #### ",
		" ####     #### ",
		" ####     #### ",
		"#####     #####",
		"#####     #####",
	},
	{
		"########",
		"########",
		"  ####  ",
		"  ####  ",
		"  ####  ",
		"  ####  ",
		"  ####  ",
		"  ####  ",
		"  ####  ",
		"  ####  ",
		"  ####  ",
		"  ####  ",
		"########",
		"########",
	},
}

const titleW = 54 // lebar judul dalam huruf terminal

// drawTitle menulis TIANSHI dengan titik braille tebal bergradasi dan kilau lembut yang berjalan sekali tiap putaran.
func drawTitle(i int) []string {
	c := &canvas{cols: titleW, rows: 4, tone: make([]uint8, titleW*2*4*4)}
	x := 2
	for k, glyph := range titleGlyphs {
		if k > 0 {
			x += 2
		}
		for y, row := range glyph {
			for dx, ch := range row {
				if ch != '#' {
					continue
				}
				// Tepi lebih terang, isi sedikit bertekstur titik agar tetap tampak artistik namun tebal dan jelas terbaca.
				edge := dx == 0 || dx+1 == len(row) || row[dx-1] == ' ' || row[dx+1] == ' ' || y == 0 || y+1 == len(glyph) || glyph[y-1][dx] == ' ' || glyph[y+1][dx] == ' '
				tone := uint8(3)
				if edge {
					tone = 4
				} else if (dx+y)%2 == 0 {
					tone = 4
				}
				if y >= 11 && !edge {
					tone = 3
				}
				wave := float64(x+dx+y) - float64(i%artLoop)*(140.0/artLoop)
				if math.Abs(wave) < 7 {
					tone = min(6, tone+1)
				}
				c.dot(float64(x+dx), float64(y+1), tone)
			}
		}
		x += len(glyph[0])
	}
	return c.lines()
}

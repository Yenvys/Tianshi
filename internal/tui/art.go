package tui

import (
	"fmt"
	"math"
	"strings"
)

// Ornamen digambar di titik braille: satu huruf berisi 2 x 4 titik dengan satu warna. Semuanya dihitung dari
// ukuran layar dan nomor gambar, jadi detailnya ikut ruang yang ada dan gerakannya berulang tanpa sambungan.
const artLoop = 48 // gambar dalam satu putaran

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

func drawArt(name string, cols, rows, i int) []string {
	c := &canvas{cols: cols, rows: rows, tone: make([]uint8, cols*2*rows*4)}
	arts[name](c, 2*math.Pi*float64(i%artLoop)/artLoop)
	return c.lines()
}

// tones dari yang paling redup. Nomor 0 berarti kosong.
var tones = [...]string{"", "38;2;33;27;58", "38;2;60;51;99", "38;2;88;77;137", "38;2;124;110;187", "38;2;171;157;226", "38;2;229;221;255"}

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

// arm adalah lengan gurita lewat pts. Pangkalnya selebar wide, ujungnya lancip dan paling banyak bergerak.
func (c *canvas) arm(pts []point, wide, sway, phase float64) {
	p := make([]point, 0, len(pts)+2)
	for i, q := range pts {
		far := float64(i) / float64(len(pts)-1)
		s := sway * far * math.Sin(phase-2.4*far)
		p = append(p, point{q.x + s*0.6, q.y + s})
	}
	p = append([]point{p[0]}, append(p, p[len(p)-1])...)
	var path []point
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
	walked := 0.0
	for i := 1; i+1 < len(path); i++ {
		a, b := path[i-1], path[i+1]
		l := math.Max(math.Hypot(b.x-a.x, b.y-a.y), 1e-6)
		walked += l / 2
		n := point{-(b.y - a.y) / l, (b.x - a.x) / l}
		if n.y > 0 { // sisi atas selalu yang terkena cahaya
			n = point{-n.x, -n.y}
		}
		w := wide / 2 * math.Pow(1-float64(i)/float64(len(path)), 0.8)
		if w < 0.8 {
			c.dot(path[i].x, path[i].y, 3)
			continue
		}
		for d := -w + 1; d < w; d += 0.5 {
			c.dot(path[i].x+n.x*d, path[i].y+n.y*d, 1)
		}
		c.dot(path[i].x+n.x*w, path[i].y+n.y*w, 4)
		c.dot(path[i].x-n.x*w, path[i].y-n.y*w, 2)
		if w > 1.6 && math.Mod(walked, 5) < 1.2 { // batil isap
			c.dot(path[i].x-n.x*(w-1.2), path[i].y-n.y*(w-1.2), 4)
		}
	}
}

func (c *canvas) lines() []string {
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
				s.WriteString("\x1b[" + tones[best] + "m")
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

	sway := 2.6 * f
	c.arm(path(-15, -9, -30, -18, -47, -18, -57, -10, -59, -2, -55, 0), 5.4*f, sway, t)
	c.arm(path(-20, 14, -33, 18, -45, 14, -46, 5, -37, -1, -24, 1), 6.6*f, sway*0.6, t+1)
	c.arm(path(-26, 18, -39, 20, -49, 15, -58, 18, -62, 25, -58, 28), 4.6*f, sway, t+2)
	c.arm(path(-32, 17, -35, 25, -27, 31, -16, 30, -12, 26), 3.6*f, sway, t+3)
	c.arm(path(22, -7, 36, -11, 41, -20, 36, -28, 26, -29, 22, -26), 5.4*f, sway, t+4)
	c.arm(path(25, 5, 35, -3, 47, -8, 57, -4, 59, 4, 54, 9, 50, 6), 5.6*f, sway, t+5)
	c.arm(path(12, 16, 25, 13, 34, 20, 42, 29, 53, 27, 57, 19, 49, 12, 38, 13), 7*f, sway*0.7, t+2.5)
	c.arm(path(54, 16, 60, 20, 63, 28, 59, 31), 3*f, sway*0.8, t+3.5)

	c.cut(func(x, y float64) bool { return math.Hypot(x-o.x, y-o.y) < r+1.5 })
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
	c.cut(func(x, y float64) bool { return math.Hypot(x-o.x, y-o.y) < 0.27*r || star(x-o.x, y-o.y) < 1.1 })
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

func drawLogo(c *canvas, t float64) {
	o := point{float64(c.cols) - 0.5, float64(c.rows)*2 - 0.5}
	arm := func(phase, wide float64, v ...float64) {
		for _, side := range []float64{-1, 1} {
			var p []point
			for i := 0; i < len(v); i += 2 {
				p = append(p, point{o.x + side*v[i], o.y + v[i+1]})
			}
			c.arm(p, wide, 1.4, t+phase*side)
		}
	}
	arm(1, 1, 4, 3, 8, 5, 12, 3, 14, -1, 12, -3.5, 10, -2)
	arm(2, 1, 4, -3, 7, -5, 9, -4)
	c.cut(func(x, y float64) bool { return math.Hypot(x-o.x, y-o.y) < 5 })
	c.ring(o, 4.6, 4, nil)
	c.spark(o, 6, 0.6+0.4*math.Sin(t))
}

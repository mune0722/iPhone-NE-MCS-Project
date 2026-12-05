// Package noise はバニラ 26.3 の synth パッケージ(GradientNoise / PerlinNoise /
// NoiseStack / NormalNoise)をビット単位で再現する。
//
// 26.x からノイズの評価は float(32bit) で行われるので、Go 側も float32 で計算する。
// arm64 では Go コンパイラが x*y+z を FMA に融合してしまい Java と結果が変わるため、
// 積は必ず float32(...) で一度丸めてから足す。
package noise

import (
	"math"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

type grad struct{ x, y, z float32 }

var gradients = [16]grad{
	{1, 1, 0}, {-1, 1, 0}, {1, -1, 0}, {-1, -1, 0},
	{1, 0, 1}, {-1, 0, 1}, {1, 0, -1}, {-1, 0, -1},
	{0, 1, 1}, {0, -1, 1}, {0, 1, -1}, {0, -1, -1},
	{1, 1, 0}, {0, -1, 1}, {-1, 1, 0}, {0, -1, -1},
}

func gradDot(h int, x, y, z float32) float32 {
	g := gradients[h&15]
	return float32(float32(g.x*x)+float32(g.y*y)) + float32(g.z*z)
}

var halfRoundOff = math.Nextafter(1.6777216e7, math.Inf(-1))

// Wrap は GradientNoise.wrap。
func Wrap(v float64) float64 {
	if v >= -halfRoundOff && v < halfRoundOff {
		return v
	}
	return v - float64(math.Floor(v/3.3554432e7+0.5)*3.3554432e7)
}

// Perlin は PerlinNoise(1オクターブの改良パーリン)。
type Perlin struct {
	perms            [256]byte
	OffX, OffY, OffZ float64
}

func NewPerlin(r rng.Source) *Perlin { return newGradient(r, 256) }

func newGradient(r rng.Source, scale float64) *Perlin {
	p := &Perlin{}
	p.OffX = r.NextDouble() * scale
	p.OffY = r.NextDouble() * scale
	p.OffZ = r.NextDouble() * scale
	for i := 0; i < 256; i++ {
		p.perms[i] = byte(i)
	}
	for i := 0; i < 256; i++ {
		j := int(r.NextIntN(int32(256 - i)))
		p.perms[i], p.perms[i+j] = p.perms[i+j], p.perms[i]
	}
	return p
}

func (p *Perlin) permute(i int) int { return int(p.perms[i&255]) }

func floor(v float64) int { return int(int32(math.Floor(v))) }

// Get は PerlinNoise.get(x,y,z)。
func (p *Perlin) Get(x, y, z float64) float32 {
	x = Wrap(x) + p.OffX
	y = Wrap(y) + p.OffY
	z = Wrap(z) + p.OffZ
	xi, yi, zi := floor(x), floor(y), floor(z)
	fx := float32(x - float64(xi))
	fy := float32(y - float64(yi))
	fz := float32(z - float64(zi))
	return p.sampleAndLerp(xi, yi, zi, fx, fy, fz, fy)
}

func (p *Perlin) sampleAndLerp(xi, yi, zi int, fx, fy, fz, fyLerp float32) float32 {
	a := p.permute(xi)
	b := p.permute(xi + 1)
	aa := p.permute(a + yi)
	ab := p.permute(a + yi + 1)
	ba := p.permute(b + yi)
	bb := p.permute(b + yi + 1)
	d000 := gradDot(p.permute(aa+zi), fx, fy, fz)
	d100 := gradDot(p.permute(ba+zi), fx-1, fy, fz)
	d010 := gradDot(p.permute(ab+zi), fx, fy-1, fz)
	d110 := gradDot(p.permute(bb+zi), fx-1, fy-1, fz)
	d001 := gradDot(p.permute(aa+zi+1), fx, fy, fz-1)
	d101 := gradDot(p.permute(ba+zi+1), fx-1, fy, fz-1)
	d011 := gradDot(p.permute(ab+zi+1), fx, fy-1, fz-1)
	d111 := gradDot(p.permute(bb+zi+1), fx-1, fy-1, fz-1)
	return Lerp3(Smoothstep(fx), Smoothstep(fyLerp), Smoothstep(fz),
		d000, d100, d010, d110, d001, d101, d011, d111)
}

// Smoothstep は Mth.smoothstep(float)。
func Smoothstep(t float32) float32 {
	return float32(float32(float32(t*t)*t) * float32(float32(t*float32(float32(t*6)-15))+10))
}

// Lerp は Mth.lerp(float)。
func Lerp(d, a, b float32) float32 { return a + float32(d*(b-a)) }

func Lerp2(dx, dy, a, b, c, d float32) float32 { return Lerp(dy, Lerp(dx, a, b), Lerp(dx, c, d)) }

func Lerp3(dx, dy, dz, a, b, c, d, e, f, g, h float32) float32 {
	return Lerp(dz, Lerp2(dx, dy, a, b, c, d), Lerp2(dx, dy, e, f, g, h))
}

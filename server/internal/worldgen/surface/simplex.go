package surface

import (
	"math"
	"sync"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

// Simplex は SimplexNoise(2 次元の get だけ。GradientNoise と同じ乱数の使い方)。
// 氷山の融け具合(Biome.TemperatureModifier.FROZEN)でだけ使う。
type simplex struct {
	perms      [256]byte
	offX, offY float64
}

var simplexGrad = [12][3]int{
	{1, 1, 0}, {-1, 1, 0}, {1, -1, 0}, {-1, -1, 0},
	{1, 0, 1}, {-1, 0, 1}, {1, 0, -1}, {-1, 0, -1},
	{0, 1, 1}, {0, -1, 1}, {0, 1, -1}, {0, -1, -1},
}

var (
	sqrt3 = math.Sqrt(3.0)
	f2    = 0.5 * (sqrt3 - 1.0)
	g2    = (3.0 - sqrt3) / 6.0
)

// newSimplex は SimplexNoise(random, true)(オフセットは 0 倍されるが乱数は消費する)。
func newSimplex(r rng.Source) *simplex {
	p := &simplex{}
	p.offX = r.NextDouble() * 0.0
	p.offY = r.NextDouble() * 0.0
	_ = r.NextDouble() * 0.0
	for i := 0; i < 256; i++ {
		p.perms[i] = byte(i)
	}
	for i := 0; i < 256; i++ {
		j := int(r.NextIntN(int32(256 - i)))
		p.perms[i], p.perms[i+j] = p.perms[i+j], p.perms[i]
	}
	return p
}

func (p *simplex) permute(i int) int { return int(p.perms[i&255]) }

func jfloorD(v float64) int { return int(int32(math.Floor(v))) }

func (p *simplex) corner(idx int, x, y, z, base float64) float64 {
	t := base - float64(x*x)
	t = t - float64(y*y)
	t = t - float64(z*z)
	if t < 0 {
		return 0
	}
	t = float64(t * t)
	g := simplexGrad[idx]
	dot := float64(float64(g[0])*x) + float64(float64(g[1])*y)
	dot = dot + float64(float64(g[2])*z)
	return float64(float64(t*t) * dot)
}

// get は SimplexNoise.get(x, y)。
func (p *simplex) get(x, y float64) float32 {
	x = x + p.offX
	y = y + p.offY
	s := float64((x + y) * f2)
	i := jfloorD(x + s)
	j := jfloorD(y + s)
	t := float64(float64(i+j) * g2)
	x0 := x - (float64(i) - t)
	y0 := y - (float64(j) - t)
	var i1, j1 int
	if x0 > y0 {
		i1, j1 = 1, 0
	} else {
		i1, j1 = 0, 1
	}
	x1 := (x0 - float64(i1)) + g2
	y1 := (y0 - float64(j1)) + g2
	x2 := (x0 - 1.0) + float64(2.0*g2)
	y2 := (y0 - 1.0) + float64(2.0*g2)
	ii, jj := i&255, j&255
	gi0 := p.permute(ii+p.permute(jj)) % 12
	gi1 := p.permute(ii+i1+p.permute(jj+j1)) % 12
	gi2 := p.permute(ii+1+p.permute(jj+1)) % 12
	n0 := p.corner(gi0, x0, y0, 0.0, 0.5)
	n1 := p.corner(gi1, x1, y1, 0.0, 0.5)
	n2 := p.corner(gi2, x2, y2, 0.0, 0.5)
	return float32(float64(70.0 * float64((n0+n1)+n2)))
}

// simplexStack は NoiseStack(Simplex のみ)の 2 次元 get。
type simplexLayer struct {
	n    *simplex
	freq float64
	amp  float32
}
type simplexStack []simplexLayer

func (s simplexStack) get(x, z float64) float32 {
	var sum float32
	for _, l := range s {
		v := l.n.get(x*l.freq, z*l.freq)
		sum = sum + float32(l.amp*v)
	}
	return sum
}

var (
	infoOnce  sync.Once
	infoNoise *simplex
)

// BiomeInfoNoise は Biome.BIOME_INFO_NOISE.get(x, z)(地物の noise_threshold_count などが使う)。
func BiomeInfoNoise(x, z float64) float32 {
	infoOnce.Do(func() { infoNoise = newSimplex(rng.NewLegacy(2345)) })
	return infoNoise.get(x, z)
}

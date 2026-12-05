package feature

import (
	"math"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

// Random は net.minecraft.util.RandomSource のうち地物が使う部分。
type Random interface {
	NextInt() int32
	NextIntN(bound int32) int32
	NextLong() int64
	NextBoolean() bool
	NextFloat() float32
	NextDouble() float64
	NextGaussian() float64
}

// WGRandom は WorldgenRandom(XoroshiroRandomSource を包み、LegacyRandomSource(BitRandomSource)の
// アルゴリズムで next(bits) = (int)(xoroshiro.nextLong() >>> (64 - bits)) から各種の値を作る)。
type WGRandom struct {
	x     *rng.Xoroshiro
	count int
	gauss struct {
		next2 float64
		have  bool
	}
}

func NewWGRandom(seed int64) *WGRandom { return &WGRandom{x: rng.NewXoroshiro(seed)} }

// SetSeed は WorldgenRandom.setSeed(包んだ乱数の setSeed。ガウス分布の持ち越しは消えない)。
func (r *WGRandom) SetSeed(seed int64) { r.x = rng.NewXoroshiro(seed) }

func (r *WGRandom) next(bits uint) int32 {
	r.count++
	return int32(uint64(r.x.NextLong()) >> (64 - bits))
}

func (r *WGRandom) NextInt() int32 { return r.next(32) }

func (r *WGRandom) NextIntN(bound int32) int32 {
	if bound <= 0 {
		panic("bound must be positive")
	}
	if bound&(bound-1) == 0 {
		return int32((int64(bound) * int64(r.next(31))) >> 31)
	}
	for {
		b := r.next(31)
		v := b % bound
		if b-v+(bound-1) >= 0 {
			return v
		}
	}
}

func (r *WGRandom) NextLong() int64 {
	hi := int64(r.next(32))
	lo := int64(r.next(32))
	return (hi << 32) + lo
}
func (r *WGRandom) NextBoolean() bool  { return r.next(1) != 0 }
func (r *WGRandom) NextFloat() float32 { return float32(r.next(24)) * 5.9604645e-8 }
func (r *WGRandom) NextDouble() float64 {
	hi := int64(r.next(26))
	lo := int64(r.next(27))
	return float64((hi<<27)+lo) * 1.1102230246251565e-16
}

// NextGaussian は MarsagliaPolarGaussian。
func (r *WGRandom) NextGaussian() float64 {
	if r.gauss.have {
		r.gauss.have = false
		return r.gauss.next2
	}
	for {
		a := 2*r.NextDouble() - 1
		b := 2*r.NextDouble() - 1
		s := float64(a*a) + float64(b*b)
		if s < 1 && s != 0 {
			m := math.Sqrt(-2 * rng.StrictLog(s) / s)
			r.gauss.next2 = float64(b * m)
			r.gauss.have = true
			return float64(a * m)
		}
	}
}

// SetDecorationSeed は WorldgenRandom.setDecorationSeed。
func (r *WGRandom) SetDecorationSeed(worldSeed int64, x, z int32) int64 {
	r.SetSeed(worldSeed)
	a := r.NextLong() | 1
	b := r.NextLong() | 1
	s := (int64(x)*a + int64(z)*b) ^ worldSeed
	r.SetSeed(s)
	return s
}

// SetFeatureSeed は WorldgenRandom.setFeatureSeed。
func (r *WGRandom) SetFeatureSeed(decorationSeed int64, index, step int32) {
	r.SetSeed(decorationSeed + int64(index) + int64(10000*step))
}

// randomBetweenInclusive は Mth.randomBetweenInclusive(random, lo, hi) = random.nextInt(hi - lo + 1) + lo。
func randomBetweenInclusive(r Random, lo, hi int32) int32 { return r.NextIntN(hi-lo+1) + lo }

// mthNextInt は Mth.nextInt(random, min, max)(min >= max なら min)。
func mthNextInt(r Random, lo, hi int32) int32 {
	if lo >= hi {
		return lo
	}
	return r.NextIntN(hi-lo+1) + lo
}

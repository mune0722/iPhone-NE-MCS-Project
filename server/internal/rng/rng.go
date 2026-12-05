// Package rng はバニラ(26.3)の乱数源をビット単位で再現する。
// Xoroshiro128++ 系(XoroshiroRandomSource)と旧来の Java LCG 系(LegacyRandomSource)。
package rng

import (
	"crypto/md5"
	"encoding/binary"
	"math"
	"math/bits"
)

const (
	Golden = -7046029254386353131 // RandomSupport.GOLDEN_RATIO_64
	Silver = 7640891576956012809  // RandomSupport.SILVER_RATIO_64
)

// Source は RandomSource 相当。
type Source interface {
	NextLong() int64
	NextInt() int32
	NextIntN(bound int32) int32
	NextBoolean() bool
	NextFloat() float32
	NextDouble() float64
	NextGaussian() float64
	Consume(n int)
	ForkPositional() Positional
	Fork() Source
}

// Positional は PositionalRandomFactory 相当。
type Positional interface {
	At(x, y, z int32) Source
	FromHashOf(name string) Source
	FromSeed(seed int64) Source
}

func MixStafford13(z int64) int64 {
	u := uint64(z)
	u = (u ^ (u >> 30)) * 0xBF58476D1CE4E5B9
	u = (u ^ (u >> 27)) * 0x94D049BB133111EB
	return int64(u ^ (u >> 31))
}

type Seed128 struct{ Lo, Hi int64 }

func UpgradeSeedUnmixed(seed int64) Seed128 {
	lo := seed ^ Silver
	return Seed128{lo, lo + Golden}
}

func UpgradeSeed(seed int64) Seed128 {
	s := UpgradeSeedUnmixed(seed)
	return Seed128{MixStafford13(s.Lo), MixStafford13(s.Hi)}
}

func SeedFromHashOf(name string) Seed128 {
	h := md5.Sum([]byte(name))
	return Seed128{int64(binary.BigEndian.Uint64(h[0:8])), int64(binary.BigEndian.Uint64(h[8:16]))}
}

// GetSeed は Mth.getSeed(x,y,z)。
func GetSeed(x, y, z int32) int64 {
	l := int64(x*3129871) ^ int64(z)*116129781 ^ int64(y)
	l = l*l*42317861 + l*11
	return l >> 16
}

// ---- Xoroshiro ----

type Xoroshiro struct {
	lo, hi uint64
	gauss  gaussian
}

func NewXoroshiro(seed int64) *Xoroshiro {
	s := UpgradeSeed(seed)
	return NewXoroshiro128(s.Lo, s.Hi)
}

func NewXoroshiro128(lo, hi int64) *Xoroshiro {
	if lo == 0 && hi == 0 {
		lo, hi = Golden, Silver
	}
	return &Xoroshiro{lo: uint64(lo), hi: uint64(hi)}
}

func (r *Xoroshiro) NextLong() int64 {
	s0, s1 := r.lo, r.hi
	res := bits.RotateLeft64(s0+s1, 17) + s0
	s1 ^= s0
	r.lo = bits.RotateLeft64(s0, 49) ^ s1 ^ (s1 << 21)
	r.hi = bits.RotateLeft64(s1, 28)
	return int64(res)
}

func (r *Xoroshiro) nextBits(n uint) uint64 { return uint64(r.NextLong()) >> (64 - n) }

func (r *Xoroshiro) NextInt() int32 { return int32(r.NextLong()) }

func (r *Xoroshiro) NextIntN(bound int32) int32 {
	if bound <= 0 {
		panic("bound must be positive")
	}
	m := uint64(uint32(r.NextInt())) * uint64(bound)
	low := m & 0xFFFFFFFF
	if low < uint64(bound) {
		t := uint32(-bound) % uint32(bound)
		for low < uint64(t) {
			m = uint64(uint32(r.NextInt())) * uint64(bound)
			low = m & 0xFFFFFFFF
		}
	}
	return int32(m >> 32)
}

func (r *Xoroshiro) NextBoolean() bool  { return r.NextLong()&1 != 0 }
func (r *Xoroshiro) NextFloat() float32 { return float32(r.nextBits(24)) * 5.9604645e-8 }
func (r *Xoroshiro) NextDouble() float64 {
	return float64(r.nextBits(53)) * 1.1102230246251565e-16
}
func (r *Xoroshiro) NextGaussian() float64 { return r.gauss.next(r) }
func (r *Xoroshiro) Consume(n int) {
	for i := 0; i < n; i++ {
		r.NextLong()
	}
}
func (r *Xoroshiro) Fork() Source { return NewXoroshiro128(r.NextLong(), r.NextLong()) }
func (r *Xoroshiro) ForkPositional() Positional {
	return XoroshiroPositional{r.NextLong(), r.NextLong()}
}

type XoroshiroPositional struct{ Lo, Hi int64 }

func (p XoroshiroPositional) At(x, y, z int32) Source {
	return NewXoroshiro128(GetSeed(x, y, z)^p.Lo, p.Hi)
}
func (p XoroshiroPositional) FromHashOf(name string) Source {
	s := SeedFromHashOf(name)
	return NewXoroshiro128(s.Lo^p.Lo, s.Hi^p.Hi)
}
func (p XoroshiroPositional) FromSeed(seed int64) Source {
	return NewXoroshiro128(seed^p.Lo, seed^p.Hi)
}

// ---- Legacy (java.util.Random 互換 LCG) ----

const (
	lcgMul  = 0x5DEECE66D
	lcgAdd  = 0xB
	lcgMask = (1 << 48) - 1
)

type Legacy struct {
	seed  int64
	gauss gaussian
}

func NewLegacy(seed int64) *Legacy { return &Legacy{seed: (seed ^ lcgMul) & lcgMask} }

func (r *Legacy) SetSeed(seed int64) { r.seed = (seed ^ lcgMul) & lcgMask; r.gauss.have = false }

func (r *Legacy) next(n uint) int32 {
	r.seed = (r.seed*lcgMul + lcgAdd) & lcgMask
	return int32(r.seed >> (48 - n))
}

func (r *Legacy) NextInt() int32 { return r.next(32) }
func (r *Legacy) NextIntN(bound int32) int32 {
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
func (r *Legacy) NextLong() int64 {
	hi := int64(r.next(32))
	lo := int64(r.next(32))
	return (hi << 32) + lo
}
func (r *Legacy) NextBoolean() bool  { return r.next(1) != 0 }
func (r *Legacy) NextFloat() float32 { return float32(r.next(24)) * 5.9604645e-8 }
func (r *Legacy) NextDouble() float64 {
	hi := int64(r.next(26))
	lo := int64(r.next(27))
	return float64((hi<<27)+lo) * 1.1102230246251565e-16
}
func (r *Legacy) NextGaussian() float64 { return r.gauss.next(r) }
func (r *Legacy) Consume(n int) {
	for i := 0; i < n; i++ {
		r.next(32)
	}
}
func (r *Legacy) Fork() Source               { return NewLegacy(r.NextLong()) }
func (r *Legacy) ForkPositional() Positional { return LegacyPositional{r.NextLong()} }

type LegacyPositional struct{ Seed int64 }

func (p LegacyPositional) At(x, y, z int32) Source { return NewLegacy(GetSeed(x, y, z) ^ p.Seed) }
func (p LegacyPositional) FromHashOf(name string) Source {
	return NewLegacy(int64(javaStringHash(name)) ^ p.Seed)
}
func (p LegacyPositional) FromSeed(seed int64) Source { return NewLegacy(seed) }

func javaStringHash(s string) int32 {
	var h int32
	for _, c := range utf16(s) {
		h = 31*h + int32(c)
	}
	return h
}

func utf16(s string) []uint16 {
	out := make([]uint16, 0, len(s))
	for _, r := range s {
		if r >= 0x10000 {
			r -= 0x10000
			out = append(out, uint16(0xD800+(r>>10)), uint16(0xDC00+(r&0x3FF)))
		} else {
			out = append(out, uint16(r))
		}
	}
	return out
}

// MarsagliaPolarGaussian
type gaussian struct {
	next2 float64
	have  bool
}

func (g *gaussian) next(r interface{ NextDouble() float64 }) float64 {
	if g.have {
		g.have = false
		return g.next2
	}
	for {
		a := 2*r.NextDouble() - 1
		b := 2*r.NextDouble() - 1
		s := float64(a*a) + float64(b*b)
		if s < 1 && s != 0 {
			m := math.Sqrt(-2 * StrictLog(s) / s)
			g.next2 = float64(b * m)
			g.have = true
			return float64(a * m)
		}
	}
}

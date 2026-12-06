package noise

import (
	"fmt"
	"math"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

const (
	perlinStdDev = 0.2702247831245211 // PerlinNoise.STANDARD_DEVIATION
	inputFactor  = 1.0181268882175227
	targetDev    = 0.3333333333333333
)

// Params は worldgen/noise/*.json(NormalNoise$Parameters)。
type Params struct {
	BaseAmplitude      float64   `json:"base_amplitude"`
	BaseOctave         int       `json:"base_octave"`
	OctaveCount        int       `json:"octave_count"`
	Normalize          string    `json:"normalize"`
	AmplitudeModifiers []float64 `json:"amplitude_modifiers"`
}

// Defaults はコーデックの省略時既定値を埋める。
func (p *Params) Defaults() {
	if p.BaseAmplitude == 0 {
		p.BaseAmplitude = 1
	}
	if p.OctaveCount == 0 {
		p.OctaveCount = 1
	}
	if p.Normalize == "" {
		p.Normalize = "enabled"
	}
}

type octave struct {
	index     int
	frequency float64
	amplitude float64
}

func buildOctaves(baseOctave int, baseAmp float64, count int, normalize bool, mods []float64) []octave {
	freq := math.Pow(2, float64(baseOctave))
	amp := baseAmp
	if normalize {
		amp *= math.Pow(0.5, float64(-(count-1))) / (math.Pow(0.5, float64(-count)) - 1)
	}
	var out []octave
	for i := 0; i < count; i++ {
		m := 1.0
		if len(mods) > 0 {
			m = mods[i]
		}
		if m != 0 {
			out = append(out, octave{baseOctave + i, freq, amp * m})
		}
		freq *= 2
		amp *= 0.5
	}
	return out
}

// javaSum は DoubleStream.sum(JDK 18+ の補償付き総和)。
func javaSum(vs []float64) float64 {
	var s, c, simple float64
	for _, v := range vs {
		t := v - c
		velvel := s + t
		c = (velvel - s) - t
		s = velvel
		simple += v
	}
	r := s - c
	if math.IsNaN(r) && math.IsInf(simple, 0) {
		return simple
	}
	return r
}

func normalizationFactor(sumAbs float64, oct []octave) float64 {
	var dev float64
	for _, o := range oct {
		a := perlinStdDev * math.Abs(o.amplitude)
		dev += a * a
	}
	dev = math.Sqrt(dev)
	if dev == 0 {
		return 0
	}
	return (sumAbs * targetDev) / (dev * math.Sqrt(2))
}

// Normal は NormalNoise から作られた Noise(NoiseStack$Perlin)。
type Normal struct {
	layers []layer
	Max    float32 // NoiseStack.range の上端(下端は -Max)
}

type layer struct {
	noise *Perlin
	freq  float64
	amp   float32
}

// NewNormal は NormalNoise(params).create(r)。
func NewNormal(r rng.Source, p Params) *Normal {
	p.Defaults()
	if p.Normalize == "legacy" {
		panic("noise: legacy normalization is not implemented")
	}
	oct := buildOctaves(p.BaseOctave, p.BaseAmplitude, p.OctaveCount, p.Normalize != "disabled", p.AmplitudeModifiers)
	abs := make([]float64, len(oct))
	for i, o := range oct {
		abs[i] = math.Abs(o.amplitude)
	}
	sum := javaSum(abs)
	nf := normalizationFactor(sum, oct)
	n := &Normal{}
	pa := r.ForkPositional()
	pb := r.ForkPositional()
	for _, o := range oct {
		seed := fmt.Sprintf("octave_%d", o.index)
		a := NewPerlin(pa.FromHashOf(seed))
		b := NewPerlin(pb.FromHashOf(seed))
		amp := float32(nf * o.amplitude)
		n.layers = append(n.layers, layer{a, o.frequency, amp}, layer{b, o.frequency * inputFactor, amp})
		// NoiseStack の range: 各層 Perlin.RANGE[-2,2] × amp を float で足す
		m := float32(2 * float32(math.Abs(float64(amp))))
		n.Max += m
		n.Max += m
	}
	return n
}

// Get は NoiseStack$Perlin.get(x,y,z)。
func (n *Normal) Get(x, y, z float64) float32 {
	var v float32
	for _, l := range n.layers {
		v += float32(l.amp * l.noise.Get(x*l.freq, y*l.freq, z*l.freq))
	}
	return v
}

// NewParity は NormalNoise.createParity(baseOctave, amps).create(r)。
// 基準振幅を computeParityBaseAmplitude で決め直す(GeodeFeature が使う)。
func NewParity(r rng.Source, baseOctave int, amps []float64) *Normal {
	oct := buildOctaves(baseOctave, 1.0, len(amps), true, amps)
	abs := make([]float64, len(oct))
	for i, o := range oct {
		abs[i] = math.Abs(o.amplitude)
	}
	nf := normalizationFactor(javaSum(abs), oct)
	base := 1.0
	if nf != 0 {
		lo, hi := math.MaxInt32, math.MinInt32
		for i := range amps {
			if amps[i] != 0 {
				if i < lo {
					lo = i
				}
				if i > hi {
					hi = i
				}
			}
		}
		pn := 1.0 * 0.5 * 0.3333333333333333 / (0.1 * (1.0 + 1.0/float64(hi-lo+1)))
		base = pn / nf
	}
	return NewNormal(r, Params{BaseAmplitude: base, BaseOctave: baseOctave, OctaveCount: len(amps), Normalize: "enabled", AmplitudeModifiers: amps})
}

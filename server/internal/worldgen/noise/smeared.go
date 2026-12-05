package noise

import "github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"

// Smeared は SmearedPerlinNoise(y 方向を段状にずらす旧地形ノイズ用)。
type Smeared struct {
	Perlin
	fudgeYScale float64
}

func NewSmeared(r rng.Source, fudgeYScale float64) *Smeared {
	return &Smeared{Perlin: *newGradient(r, 256), fudgeYScale: fudgeYScale}
}

func (p *Smeared) Get(x, y, z float64) float32 {
	wx := Wrap(x) + p.OffX
	wy := Wrap(y) + p.OffY
	wz := Wrap(z) + p.OffZ
	xi, yi, zi := floor(wx), floor(wy), floor(wz)
	fx := float32(wx - float64(xi))
	fyd := wy - float64(yi)
	fz := float32(wz - float64(zi))
	fy := float32(fyd - p.computeFudgeY(y, fyd))
	return p.sampleAndLerp(xi, yi, zi, fx, fy, fz, float32(fyd))
}

func (p *Smeared) computeFudgeY(y, fy float64) float64 {
	t := fy
	if y >= 0 && y < fy {
		t = y
	}
	return float64(floor(t/p.fudgeYScale+float64(float32(1e-7)))) * p.fudgeYScale
}

// Getter は Noise.get(x,y,z)。
type Getter interface {
	Get(x, y, z float64) float32
}

// Stack は NoiseStack(層を順に足す)。
type Stack struct {
	Layers []StackLayer
}

type StackLayer struct {
	Noise Getter
	Freq  float64
	Amp   float32
}

func (s *Stack) Get(x, y, z float64) float32 {
	var v float32
	for _, l := range s.Layers {
		v += float32(l.Amp * l.Noise.Get(x*l.Freq, y*l.Freq, z*l.Freq))
	}
	return v
}

// CreateFbm は BlendedNoise.createFbm。
func CreateFbm(r rng.Source, firstOctave int, fudgeBase, ampFactor float64) *Stack {
	if firstOctave > 0 {
		panic("firstOctave>0")
	}
	n := -firstOctave + 1
	freq := 1.0
	amp := ampFactor / (pow2(n) - 1)
	s := &Stack{}
	for i := n - 1; i >= 0; i-- {
		s.Layers = append(s.Layers, StackLayer{NewSmeared(r, fudgeBase*freq), freq, float32(amp)})
		freq /= 2
		amp *= 2
	}
	return s
}

func pow2(n int) float64 {
	v := 1.0
	for i := 0; i < n; i++ {
		v *= 2
	}
	return v
}

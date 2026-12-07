package structure

import (
	"math"
	"sync"
)

// Beardifier は構造物の周りの地形の補正(levelgen.Beardifier)。density.Sampler を満たす。
type Beardifier struct {
	pieces    []beardRigid
	junctions []Junction
	box       *BBox // 影響する範囲(ピースとジャンクションを囲んで 24 広げたもの)。nil なら補正なし
}

type beardRigid struct {
	box   BBox
	adapt int // 1 bury, 2 beard_thin, 3 beard_box, 4 encapsulate
	gld   int32
}

const (
	adaptNone = iota
	adaptBury
	adaptBeardThin
	adaptBeardBox
	adaptEncapsulate
)

func adaptOf(s string) int {
	switch s {
	case "bury":
		return adaptBury
	case "beard_thin":
		return adaptBeardThin
	case "beard_box":
		return adaptBeardBox
	case "encapsulate":
		return adaptEncapsulate
	}
	return adaptNone
}

//go:noinline
func mulF(a, b float32) float32 { return a * b }

// lengthSquared3 は Mth.lengthSquared(float, float, float)(乗算と加算を融合させない)。
func lengthSquared3(x, y, z float32) float32 {
	a := mulF(x, x)
	b := mulF(y, y)
	c := mulF(z, z)
	return a + b + c
}

// fastInvSqrt は Mth.fastInvSqrt(double)。
func fastInvSqrt(x float64) float64 {
	half := mul64(0.5, x)
	i := int64(math.Float64bits(x))
	i = 6910469410427058090 - (i >> 1)
	x = math.Float64frombits(uint64(i))
	return mul64(x, 1.5-mul64(mul64(half, x), x))
}

const (
	kernelRadius = 12
	kernelSize   = 24
)

var (
	kernelOnce sync.Once
	kernel     []float32
)

func initKernel() {
	kernel = make([]float32, kernelSize*kernelSize*kernelSize)
	for i := 0; i < kernelSize; i++ {
		for j := 0; j < kernelSize; j++ {
			for k := 0; k < kernelSize; k++ {
				// computeBeardContribution(dx = j-12, dy = k-12, dz = i-12)
				dx, dy, dz := float64(j-kernelRadius), float64(k-kernelRadius)+0.5, float64(i-kernelRadius)
				l := mul64(dx, dx) + mul64(dy, dy) + mul64(dz, dz)
				kernel[(i*kernelSize+j)*kernelSize+k] = float32(math.Pow(2.718281828459045, -l/16.0))
			}
		}
	}
}

func inKernel(v int32) bool { return v >= 0 && v < kernelSize }

// beardContribution は Beardifier.getBeardContribution(dx, dy, dz, yToGround)。
func beardContribution(dx, dy, dz, yToGround int32) float32 {
	kx, ky, kz := dx+kernelRadius, dy+kernelRadius, dz+kernelRadius
	if !inKernel(kx) || !inKernel(ky) || !inKernel(kz) {
		return 0
	}
	kernelOnce.Do(initKernel)
	yy := float32(yToGround) + 0.5
	l := lengthSquared3(float32(dx), yy, float32(dz))
	inv := float32(fastInvSqrt(float64(l / 2)))
	v := mulF(-yy, inv) / 2
	return mulF(v, kernel[(kz*kernelSize+kx)*kernelSize+ky])
}

// buryContribution は Beardifier.getBuryContribution(dx, dy, dz)。
func buryContribution(dx, dy, dz float32) float32 {
	l := lengthSquared3(dx, dy, dz)
	if l >= 36 {
		return 0
	}
	return 1 - float32(math.Sqrt(float64(l)))/6
}

func (b *Beardifier) inBox(x, y, z int32) bool { return b.box != nil && b.box.IsInside(x, y, z) }

// Sample は Beardifier.sampleValue(x, y, z)。
func (b *Beardifier) Sample(x, y, z int32) float32 {
	if !b.inBox(x, y, z) {
		return 0
	}
	var sum float32
	for i := range b.pieces {
		p := &b.pieces[i]
		bb := p.box
		dx := max(0, bb.MinX-x, x-bb.MaxX)
		dz := max(0, bb.MinZ-z, z-bb.MaxZ)
		groundY := bb.MinY + p.gld
		yToGround := y - groundY
		var dy int32
		switch p.adapt {
		case adaptNone:
			dy = 0
		case adaptBury, adaptBeardThin:
			dy = yToGround
		case adaptBeardBox:
			dy = max(0, groundY-y, y-bb.MaxY)
		case adaptEncapsulate:
			dy = max(0, bb.MinY-y, y-bb.MaxY)
		}
		var c float32
		switch p.adapt {
		case adaptNone:
			c = 0
		case adaptBury:
			c = buryContribution(float32(dx), float32(dy)/2, float32(dz))
		case adaptBeardThin, adaptBeardBox:
			c = mulF(beardContribution(dx, dy, dz, yToGround), 0.8)
		case adaptEncapsulate:
			c = mulF(buryContribution(float32(dx)/2, float32(dy)/2, float32(dz)/2), 0.8)
		}
		sum += c
	}
	for i := range b.junctions {
		j := &b.junctions[i]
		dx, dy, dz := x-j.SourceX, y-j.SourceGroundY, z-j.SourceZ
		sum += mulF(beardContribution(dx, dy, dz, dy), 0.4)
	}
	return sum
}

// Beardifier は Beardifier.forStructuresInChunk(チャンク (cx, cz) の周りの構造物から補正を作る)。補正がなければ nil。
func (m *Manager) Beardifier(cx, cz int32) *Beardifier {
	refs := m.Referencing(cx, cz)
	if len(refs) == 0 {
		return nil
	}
	minX, minZ := cx*16, cz*16
	b := &Beardifier{}
	var box *BBox
	include := func(o BBox) {
		if box == nil {
			c := o
			box = &c
			return
		}
		box.Encapsulate(o.MinX, o.MinY, o.MinZ)
		box.Encapsulate(o.MaxX, o.MaxY, o.MaxZ)
	}
	for _, name := range sortedKeys(refs) {
		st, err := GetStructure(name)
		if err != nil {
			continue
		}
		adapt := adaptOf(st.TerrainAdaptation())
		if adapt == adaptNone {
			continue
		}
		for _, start := range refs[name] {
			for _, p := range start.Pieces {
				// isCloseToChunk(chunkPos, 12)
				if !p.BB.IntersectsXZ(minX-12, minZ-12, minX+15+12, minZ+15+12) {
					continue
				}
				if p.Impl != nil {
					// ジグソーでないピースは Rigid(bb, adaptation, 0)
					b.pieces = append(b.pieces, beardRigid{p.BB, adapt, 0})
					include(p.BB)
				} else if p.Element.Projection == "rigid" {
					b.pieces = append(b.pieces, beardRigid{p.BB, adapt, p.GroundLevelDelta})
					include(p.BB)
				}
				for _, j := range p.Junctions {
					if j.SourceX > minX-12 && j.SourceZ > minZ-12 && j.SourceX < minX+15+12 && j.SourceZ < minZ+15+12 {
						b.junctions = append(b.junctions, j)
						include(BBox{j.SourceX, j.SourceGroundY, j.SourceZ, j.SourceX, j.SourceGroundY, j.SourceZ})
					}
				}
			}
		}
	}
	if box == nil {
		return nil
	}
	e := BBox{box.MinX - 24, box.MinY - 24, box.MinZ - 24, box.MaxX + 24, box.MaxY + 24, box.MaxZ + 24}
	b.box = &e
	return b
}

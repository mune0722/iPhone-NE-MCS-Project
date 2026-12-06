package terrain

import "math"

// このファイルは Aquifer$NoiseBasedAquifer(26.3、exclusion と surface_level つき)のバイトコードどおりの移植。
// float/double の演算順序はバイトコードに合わせ、積の結果は float64(...) で丸めてから足す
// (arm64 などの FMA 融合で結果が変わらないようにするため)。

const (
	// DimensionType.WAY_BELOW_MIN_Y(MIN_Y=-2032 の 16 倍。オラクルで確認済み)。
	wayBelowMinY = -32512

	// FLOWING_UPDATE_SIMULARITY = similarity(square(10), square(12))。
	flowingUpdateSimilarity = 1.0 - float64(144-100)/25.0
)

// surfaceSamplingOffsets は SURFACE_SAMPLING_OFFSETS_IN_CHUNKS。
var surfaceSamplingOffsets = [13][2]int32{
	{0, 0}, {-2, -1}, {-1, -1}, {0, -1}, {1, -1}, {-3, 0}, {-2, 0}, {-1, 0}, {1, 0}, {-2, 1}, {-1, 1}, {0, 1}, {1, 1},
}

// fluidStatus は Aquifer$FluidStatus。
type fluidStatus struct {
	level int32
	typ   Block
}

// at は FluidStatus.at(y)。
func (f fluidStatus) at(y int32) Block {
	if y < f.level {
		return f.typ
	}
	return Air
}

func floorDiv(a, b int32) int32 {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

// jfloor は Mth.floor(double)(Math.floor して (int) へ。d2i は飽和、NaN は 0)。
func jfloor(v float64) int32 {
	f := math.Floor(v)
	switch {
	case f != f:
		return 0
	case f >= math.MaxInt32:
		return math.MaxInt32
	case f <= math.MinInt32:
		return math.MinInt32
	}
	return int32(f)
}

func gridX(x int32) int32              { return x >> 4 }
func fromGridX(g, o int32) int32       { return g<<4 + o }
func gridY(y int32) int32              { return floorDiv(y, 12) }
func fromGridY(g, o int32) int32       { return g*12 + o }
func gridZ(z int32) int32              { return z >> 4 }
func fromGridZ(g, o int32) int32       { return g<<4 + o }
func adjustSurfaceLevel(s int32) int32 { return s + 8 }

// similarity は NoiseBasedAquifer.similarity(a, b) = 1.0 - (b - a) / 25.0。
func similarity(a, b int32) float64 { return 1.0 - float64(b-a)/25.0 }

func surfaceKey(x, z int32) uint64 { return uint64(uint32(x)) | uint64(uint32(z))<<32 }

// aquifer はチャンク 1 つぶんの NoiseBasedAquifer。
type aquifer struct {
	g *Generator

	minGridX, minGridY, minGridZ int32
	gridSizeX, gridSizeZ         int32

	status   []fluidStatus
	statusOK []bool
	loc      [][3]int32
	locOK    []bool
	surf     map[uint64]int32

	skipSamplingAboveY int32
	schedule           bool // shouldScheduleFluidUpdate
}

// globalFluid は NoiseBasedChunkGenerator.createFluidPicker の computeFluid。
func (g *Generator) globalFluid(y int32) fluidStatus {
	if y < min(-54, g.seaLevel) {
		return fluidStatus{-54, Lava}
	}
	return fluidStatus{g.seaLevel, g.defaultFluid}
}

// newAquifer は NoiseBasedAquifer のコンストラクタ(体積は 16×height×16、原点 minX,minY,minZ)。
func newAquifer(g *Generator, minX, minY, minZ, height int32) *aquifer {
	return newAquiferBox(g, minX, minY, minZ, 16, height, 16)
}

// newAquiferBox は大きさ sx×height×sz の体積の NoiseBasedAquifer(列の高さ問い合わせは 1×height×1)。
func newAquiferBox(g *Generator, minX, minY, minZ, sx, height, sz int32) *aquifer {
	a := &aquifer{g: g, surf: make(map[uint64]int32)}
	maxX, maxY, maxZ := minX+sx-1, minY+height-1, minZ+sz-1
	a.minGridX = gridX(minX - 5)
	maxGX := gridX(maxX-5) + 1
	a.gridSizeX = maxGX - a.minGridX + 1
	a.minGridY = gridY(minY+1) - 1
	maxGY := gridY(maxY+1) + 1
	sizeY := maxGY - a.minGridY + 1
	a.minGridZ = gridZ(minZ - 5)
	maxGZ := gridZ(maxZ-5) + 1
	a.gridSizeZ = maxGZ - a.minGridZ + 1
	n := int(a.gridSizeX * sizeY * a.gridSizeZ)
	a.status = make([]fluidStatus, n)
	a.statusOK = make([]bool, n)
	a.loc = make([][3]int32, n)
	a.locOK = make([]bool, n)

	ms := adjustSurfaceLevel(a.maxSurfaceLevel(
		fromGridX(a.minGridX, 0), fromGridZ(a.minGridZ, 0), fromGridX(maxGX, 9), fromGridZ(maxGZ, 9)))
	v12 := gridY(ms+12) + 1
	a.skipSamplingAboveY = fromGridY(v12, 11) - 1
	return a
}

// maxSurfaceLevel は DensityVolume(w,1,d, 4 ブロック刻み)で surface_level を評価し、キャッシュへ入れて最大を返す。
func (a *aquifer) maxSurfaceLevel(x1, z1, x2, z2 int32) int32 {
	qx1, qx2, qz1, qz2 := x1>>2, x2>>2, z1>>2, z2>>2
	w, d := qx2-qx1+1, qz2-qz1+1
	best := int32(math.MinInt32)
	for j := int32(0); j < d; j++ {
		bz := qz1<<2 + j*4
		for i := int32(0); i < w; i++ {
			bx := qx1<<2 + i*4
			v := jfloor(float64(a.g.surface.Sample(bx, 0, bz)))
			a.surf[surfaceKey(bx, bz)] = v
			if v > best {
				best = v
			}
		}
	}
	return best
}

// surfaceLevel は surfaceLevel(x, z)(4 ブロックに丸めた列の surface_level を覚える)。
func (a *aquifer) surfaceLevel(x, z int32) int32 {
	qx, qz := (x>>2)<<2, (z>>2)<<2
	k := surfaceKey(qx, qz)
	if v, ok := a.surf[k]; ok {
		return v
	}
	v := jfloor(float64(a.g.surface.Sample(qx, 0, qz)))
	a.surf[k] = v
	return v
}

func (a *aquifer) index(gx, gy, gz int32) int32 {
	x, y, z := gx-a.minGridX, gy-a.minGridY, gz-a.minGridZ
	return (y*a.gridSizeZ+z)*a.gridSizeX + x
}

// location は帯水層の中心位置(グリッドセルごとに位置乱数で決まる)。
func (a *aquifer) location(idx, gx, gy, gz int32) [3]int32 {
	if a.locOK[idx] {
		return a.loc[idx]
	}
	r := a.g.aquiferRandom.At(gx, gy, gz)
	px := fromGridX(gx, r.NextIntN(10))
	py := fromGridY(gy, r.NextIntN(9))
	pz := fromGridZ(gz, r.NextIntN(10))
	a.loc[idx] = [3]int32{px, py, pz}
	a.locOK[idx] = true
	return a.loc[idx]
}

// statusAt は getAquiferStatus(idx)(location が先に求まっていること)。
func (a *aquifer) statusAt(idx int32) fluidStatus {
	if a.statusOK[idx] {
		return a.status[idx]
	}
	p := a.loc[idx]
	s := a.computeFluid(p[0], p[1], p[2])
	a.status[idx], a.statusOK[idx] = s, true
	return s
}

// computeSubstance は Aquifer.computeSubstance。第 2 戻り値が false なら null(= default_block)。
func (a *aquifer) computeSubstance(x, y, z int32, density float64) (Block, bool) {
	if density > 0 {
		a.schedule = false
		return 0, false
	}
	global := a.g.globalFluid(y)
	if y > a.skipSamplingAboveY {
		a.schedule = false
		return global.at(y), true
	}
	if global.at(y) == Lava {
		a.schedule = false
		return Lava, true
	}
	gx0, gy0, gz0 := gridX(x-5), gridY(y+1), gridZ(z-5)
	d1, d2, d3, d4 := int32(math.MaxInt32), int32(math.MaxInt32), int32(math.MaxInt32), int32(math.MaxInt32)
	var i1, i2, i3, i4 int32
	for dx := int32(0); dx <= 1; dx++ {
		for dy := int32(-1); dy <= 1; dy++ {
			for dz := int32(0); dz <= 1; dz++ {
				gx, gy, gz := gx0+dx, gy0+dy, gz0+dz
				idx := a.index(gx, gy, gz)
				p := a.location(idx, gx, gy, gz)
				ex, ey, ez := p[0]-x, p[1]-y, p[2]-z
				dist := ex*ex + ey*ey + ez*ez
				switch {
				case d1 >= dist:
					i4, i3, i2, i1 = i3, i2, i1, idx
					d4, d3, d2, d1 = d3, d2, d1, dist
				case d2 >= dist:
					i4, i3, i2 = i3, i2, idx
					d4, d3, d2 = d3, d2, dist
				case d3 >= dist:
					i4, i3 = i3, idx
					d4, d3 = d3, dist
				case d4 >= dist:
					i4 = idx
					d4 = dist
				}
			}
		}
	}
	s1 := a.statusAt(i1)
	sim12 := similarity(d1, d2)
	b1 := s1.at(y)
	if sim12 <= 0 {
		a.schedule = sim12 >= flowingUpdateSimilarity && s1 != a.statusAt(i2)
		return b1, true
	}
	if b1 == Water {
		if a.g.globalFluid(y-1).at(y-1) == Lava {
			a.schedule = true
			return b1, true
		}
	}
	mut := math.NaN() // MutableDouble(NaN): バリアノイズは必要になるまで評価しない
	s2 := a.statusAt(i2)
	p12 := float64(sim12 * a.calculatePressure(x, y, z, &mut, s1, s2))
	if density+p12 > 0 {
		a.schedule = false
		return 0, false
	}
	s3 := a.statusAt(i3)
	sim13 := similarity(d1, d3)
	if sim13 > 0 {
		p13 := float64(float64(sim12*sim13) * a.calculatePressure(x, y, z, &mut, s1, s3))
		if density+p13 > 0 {
			a.schedule = false
			return 0, false
		}
	}
	sim23 := similarity(d2, d3)
	if sim23 > 0 {
		p23 := float64(float64(sim12*sim23) * a.calculatePressure(x, y, z, &mut, s2, s3))
		if density+p23 > 0 {
			a.schedule = false
			return 0, false
		}
	}
	diff12 := s1 != s2
	diff23 := sim23 >= flowingUpdateSimilarity && s2 != s3
	diff13 := sim13 >= flowingUpdateSimilarity && s1 != s3
	if diff12 || diff23 || diff13 {
		a.schedule = true
	} else {
		a.schedule = sim13 >= flowingUpdateSimilarity &&
			similarity(d1, d4) >= flowingUpdateSimilarity && s1 != a.statusAt(i4)
	}
	return b1, true
}

// calculatePressure は NoiseBasedAquifer.calculatePressure。mut は MutableDouble(NaN なら未評価)。
func (a *aquifer) calculatePressure(x, y, z int32, mut *float64, s1, s2 fluidStatus) float64 {
	b1, b2 := s1.at(y), s2.at(y)
	if (b1 == Lava && b2 == Water) || (b1 == Water && b2 == Lava) {
		return 2.0
	}
	diff := s1.level - s2.level
	if diff < 0 {
		diff = -diff
	}
	if diff == 0 {
		return 0
	}
	mid := 0.5 * float64(s1.level+s2.level)
	e := float64(y) + 0.5 - mid
	f := float64(diff) / 2.0
	g := f - math.Abs(e)
	var j float64
	if e > 0 {
		h := 0.0 + g
		if h > 0 {
			j = h / 1.5
		} else {
			j = h / 2.5
		}
	} else {
		h := 3.0 + g
		if h > 0 {
			j = h / 3.0
		} else {
			j = h / 10.0
		}
	}
	var k float64
	if j < -2.0 || j > 2.0 {
		k = 0.0
	} else {
		if math.IsNaN(*mut) {
			*mut = float64(a.g.barrier.Sample(x, y, z))
		}
		k = *mut
	}
	return 2.0 * (k + j)
}

// computeFluid は NoiseBasedAquifer.computeFluid(帯水層の中心位置での流体の高さと種類)。
func (a *aquifer) computeFluid(x, y, z int32) fluidStatus {
	global := a.g.globalFluid(y)
	minSurface := int32(math.MaxInt32)
	above12, below12 := y+12, y-12
	flagA := false
	for _, o := range surfaceSamplingOffsets {
		sx, sz := x+o[0]<<4, z+o[1]<<4
		sl := a.surfaceLevel(sx, sz)
		adj := adjustSurfaceLevel(sl)
		origin := o[0] == 0 && o[1] == 0
		if origin && below12 > adj {
			return global
		}
		above := above12 > adj
		if above || origin {
			fs := a.g.globalFluid(adj)
			if fs.at(adj) != Air {
				if origin {
					flagA = true
				}
				if above {
					return fs
				}
			}
		}
		minSurface = min(minSurface, sl)
	}
	level := a.computeSurfaceLevel(x, y, z, global, minSurface, flagA)
	return fluidStatus{level, a.computeFluidType(x, y, z, global, level)}
}

// clampedMap は Mth.clampedMap(v, 0, 64, 1, 0)(flagA 用)を一般形で。
func mthLerp(t, a, b float64) float64        { return a + float64(t*(b-a)) }
func mthInverseLerp(v, a, b float64) float64 { return (v - a) / (b - a) }
func mthClampedLerp(t, a, b float64) float64 {
	if t < 0 {
		return a
	}
	if t > 1 {
		return b
	}
	return mthLerp(t, a, b)
}
func mthClampedMap(v, f0, f1, t0, t1 float64) float64 {
	return mthClampedLerp(mthInverseLerp(v, f0, f1), t0, t1)
}
func mthMap(v, f0, f1, t0, t1 float64) float64 { return mthLerp(mthInverseLerp(v, f0, f1), t0, t1) }
func mthClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	return math.Min(v, hi)
}

// computeSurfaceLevel は NoiseBasedAquifer.computeSurfaceLevel。
func (a *aquifer) computeSurfaceLevel(x, y, z int32, global fluidStatus, minSurface int32, flagA bool) int32 {
	var v7, v9 float64
	if float64(a.g.exclusion.Sample(x, y, z)) > 0 {
		v7, v9 = -1.0, -1.0
	} else {
		d := adjustSurfaceLevel(minSurface) - y
		v13 := 0.0
		if flagA {
			v13 = mthClampedMap(float64(d), 0.0, 64.0, 1.0, 0.0)
		}
		v15 := mthClamp(float64(a.g.floodedness.Sample(x, y, z)), -1.0, 1.0)
		v17 := mthMap(v13, 1.0, 0.0, -0.3, 0.8)
		v19 := mthMap(v13, 1.0, 0.0, -0.8, 0.4)
		v7 = v15 - v19
		v9 = v15 - v17
	}
	switch {
	case v9 > 0:
		return global.level
	case v7 > 0:
		return a.computeRandomizedFluidSurfaceLevel(x, y, z, minSurface)
	}
	return wayBelowMinY
}

// computeRandomizedFluidSurfaceLevel は NoiseBasedAquifer.computeRandomizedFluidSurfaceLevel。
func (a *aquifer) computeRandomizedFluidSurfaceLevel(x, y, z, minSurface int32) int32 {
	gx, gy, gz := floorDiv(x, 16), floorDiv(y, 40), floorDiv(z, 16)
	base := gy*40 + 20
	v := float64(a.g.spread.Sample(gx, gy, gz) * float32(10.0)) // float の積 → double
	q := jfloor(v/3.0) * 3                                      // Mth.quantize(v, 3)
	return min(minSurface, base+q)
}

// computeFluidType は NoiseBasedAquifer.computeFluidType。
func (a *aquifer) computeFluidType(x, y, z int32, global fluidStatus, level int32) Block {
	t := global.typ
	if level <= -10 && level != wayBelowMinY && global.typ != Lava {
		gx, gy, gz := floorDiv(x, 64), floorDiv(y, 40), floorDiv(z, 64)
		if math.Abs(float64(a.g.lava.Sample(gx, gy, gz))) > 0.3 {
			t = Lava
		}
	}
	return t
}

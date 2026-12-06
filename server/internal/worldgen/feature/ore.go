package feature

import (
	"math"
	"sync"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

// Mth.sin(double) の表(SIN[i] = (float)Math.sin(i / 10430.378350470453))。
var (
	sinOnce sync.Once
	sinTab  [65536]float32
)

func mthSin(x float64) float32 {
	sinOnce.Do(func() {
		for i := range sinTab {
			sinTab[i] = float32(rng.StrictSin(float64(i) / 10430.378350470453))
		}
	})
	return sinTab[int32(int64(float64(x*10430.378350470453))&65535)]
}

func ceilF(f float32) int32  { return int32(math.Ceil(float64(f))) }
func floorD(d float64) int32 { return int32(math.Floor(d)) }

// lerpD は Mth.lerp(double delta, double start, double end)。
func lerpD(delta, start, end float64) float64 { return start + float64(delta*(end-start)) }

type oreTarget struct {
	state uint16
	test  RuleTest
}

// oreFeature は OreFeature(AbstractOreFeature の目標リスト + 大きさ + 空気に触れたとき捨てる確率)。
type oreFeature struct {
	targets []oreTarget
	size    int32
	discard float32
}

func parseOre(m map[string]any) Feature {
	o := &oreFeature{size: asInt(m["size"]), discard: float32(asFloat(m["discard_chance_on_air_exposure"]))}
	for _, e := range asList(m["targets"]) {
		em := asMap(e)
		o.targets = append(o.targets, oreTarget{ParseState(em["state"]), ParseRuleTest(em["target"])})
	}
	return o
}

// shouldSkipAirCheck は AbstractOreFeature.shouldSkipAirCheck。
func shouldSkipAirCheck(r Random, chance float32) bool {
	if chance <= 0 {
		return true
	}
	if chance >= 1 {
		return false
	}
	return r.NextFloat() >= chance
}

func (o *oreFeature) canPlaceOre(reg *Region, s uint16, rnd Random, t *oreTarget, p Pos) bool {
	if !t.test.Test(s, p.Y, rnd) {
		return false
	}
	if shouldSkipAirCheck(rnd, o.discard) {
		return true
	}
	return !adjacentToAir(reg, p)
}

// bulkState は BulkSectionAccess.getBlockState(ビルド高さの外は空気)。
func bulkState(reg *Region, p Pos) uint16 {
	if isOutside(p.Y) {
		return airID
	}
	return reg.State(p.X, p.Y, p.Z)
}

func adjacentToAir(reg *Region, p Pos) bool {
	for d := 0; d < 6; d++ {
		q := p.Rel(d)
		if blockstate.States[bulkState(reg, q)].Air {
			return true
		}
	}
	return false
}

func (o *oreFeature) Place(reg *Region, rnd Random, pos Pos) bool {
	f := rnd.NextFloat() * 3.1415927
	g := float32(o.size) / 8.0
	i := ceilF(float32(float32(float32(o.size)/16.0*2.0)+1.0) / 2.0)
	sn := rng.StrictSin(float64(f))
	cs := rng.StrictCos(float64(f))
	d := float64(pos.X) + float64(sn*float64(g))
	e := float64(pos.X) - float64(sn*float64(g))
	h := float64(pos.Z) + float64(cs*float64(g))
	j := float64(pos.Z) - float64(cs*float64(g))
	l := float64(pos.Y + rnd.NextIntN(3) - 2)
	m := float64(pos.Y + rnd.NextIntN(3) - 2)
	n := pos.X - ceilF(g) - i
	oo := pos.Y - 2 - i
	p := pos.Z - ceilF(g) - i
	q := 2 * (ceilF(g) + i)
	rr := 2 * (2 + i)
	for s := n; s <= n+q; s++ {
		for t := p; t <= p+q; t++ {
			if oo <= reg.Height(OceanFloorWG, s, t) {
				return o.doPlace(reg, rnd, d, e, h, j, l, m, n, oo, p, q, rr)
			}
		}
	}
	return false
}

func (o *oreFeature) doPlace(reg *Region, rnd Random, x1, x2, z1, z2, y1, y2 float64, minX0, minY0, minZ0, width, height int32) bool {
	placed := 0
	bits := make([]bool, int(width)*int(height)*int(width))
	arr := make([]float64, int(o.size)*4)
	for i := int32(0); i < o.size; i++ {
		f := float32(i) / float32(o.size)
		x := lerpD(float64(f), x1, x2)
		y := lerpD(float64(f), y1, y2)
		z := lerpD(float64(f), z1, z2)
		d := float64(rnd.NextDouble()*float64(o.size)) / 16.0
		rad := float64(float64(float64(mthSin(float64(float32(3.1415927)*f))+1.0)*d)+1.0) / 2.0
		arr[i*4+0] = x
		arr[i*4+1] = y
		arr[i*4+2] = z
		arr[i*4+3] = rad
	}
	for i := int32(0); i < o.size-1; i++ {
		if arr[i*4+3] <= 0 {
			continue
		}
		for j := i + 1; j < o.size; j++ {
			if arr[j*4+3] <= 0 {
				continue
			}
			dx := arr[i*4+0] - arr[j*4+0]
			dy := arr[i*4+1] - arr[j*4+1]
			dz := arr[i*4+2] - arr[j*4+2]
			dr := arr[i*4+3] - arr[j*4+3]
			if float64(dr*dr) > float64(float64(float64(dx*dx)+float64(dy*dy))+float64(dz*dz)) {
				if dr > 0 {
					arr[j*4+3] = -1
				} else {
					arr[i*4+3] = -1
				}
			}
		}
	}
	for i := int32(0); i < o.size; i++ {
		rad := arr[i*4+3]
		if rad < 0 {
			continue
		}
		x, y, z := arr[i*4+0], arr[i*4+1], arr[i*4+2]
		mnx := max(floorD(x-rad), minX0)
		mny := max(floorD(y-rad), minY0)
		mnz := max(floorD(z-rad), minZ0)
		mxx := max(floorD(x+rad), mnx)
		mxy := max(floorD(y+rad), mny)
		mxz := max(floorD(z+rad), mnz)
		for xx := mnx; xx <= mxx; xx++ {
			dx := (float64(xx) + 0.5 - x) / rad
			if !(float64(dx*dx) < 1) {
				continue
			}
			for yy := mny; yy <= mxy; yy++ {
				dy := (float64(yy) + 0.5 - y) / rad
				if !(float64(float64(dx*dx)+float64(dy*dy)) < 1) {
					continue
				}
				for zz := mnz; zz <= mxz; zz++ {
					dz := (float64(zz) + 0.5 - z) / rad
					if !(float64(float64(float64(dx*dx)+float64(dy*dy))+float64(dz*dz)) < 1) {
						continue
					}
					if isOutside(yy) {
						continue
					}
					bi := int(xx-minX0) + int(yy-minY0)*int(width) + int(zz-minZ0)*int(width)*int(height)
					if bits[bi] {
						continue
					}
					bits[bi] = true
					if !reg.CanWrite(xx, zz) {
						continue
					}
					p := Pos{xx, yy, zz}
					st := reg.State(xx, yy, zz)
					for k := range o.targets {
						if o.canPlaceOre(reg, st, rnd, &o.targets[k], p) {
							reg.SetBlockRaw(xx, yy, zz, o.targets[k].state)
							placed++
							break
						}
					}
				}
			}
		}
	}
	return placed > 0
}

// mthCos は Mth.cos(double)。
func mthCos(x float64) float32 {
	mthSin(0) // 表の初期化
	return sinTab[int32(int64(float64(x*10430.378350470453)+16384.0)&65535)]
}

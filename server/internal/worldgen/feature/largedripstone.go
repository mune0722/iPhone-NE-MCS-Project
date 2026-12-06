package feature

import (
	"math"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

func init() { featureTypes["large_dripstone"] = parseLargeDripstone }

type largeDripstone struct {
	repSet                             map[string]bool
	repTag                             []bool
	searchRange                        int32
	columnRadius                       IntProvider
	heightScale                        FloatProvider
	maxRatio                           float32
	stalactiteBluntness, stalagmiteBlu FloatProvider
	windSpeed                          FloatProvider
	minRadiusForWind                   int32
	minBluntnessForWind                float32
}

func parseLargeDripstone(m map[string]any) Feature {
	f := &largeDripstone{searchRange: 30}
	f.repSet, f.repTag = parseBlockSet(m["replaceable_blocks"])
	if v, ok := m["floor_to_ceiling_search_range"].(float64); ok {
		f.searchRange = int32(v)
	}
	f.columnRadius = ParseIntProvider(m["column_radius"])
	f.heightScale = ParseFloatProvider(m["height_scale"])
	f.maxRatio = float32(asFloat(m["max_column_radius_to_cave_height_ratio"]))
	f.stalactiteBluntness = ParseFloatProvider(m["stalactite_bluntness"])
	f.stalagmiteBlu = ParseFloatProvider(m["stalagmite_bluntness"])
	f.windSpeed = ParseFloatProvider(m["wind_speed"])
	f.minRadiusForWind = int32(asFloat(m["min_radius_for_wind"]))
	f.minBluntnessForWind = float32(asFloat(m["min_bluntness_for_wind"]))
	return f
}

// intBounds は IntProvider.minInclusive / maxInclusive(必要な種類だけ)。
func intBounds(p IntProvider) (int32, int32) {
	switch t := p.(type) {
	case constInt:
		return int32(t), int32(t)
	case uniformInt:
		return t.lo, t.hi
	case clampedInt:
		return t.lo, t.hi
	}
	panic(ErrUnsupported{"IntProvider の範囲"})
}

func (f *largeDripstone) replaceable(s uint16) bool {
	if f.repTag != nil {
		return f.repTag[s]
	}
	return f.repSet[blockstate.States[s].Block]
}

func isEmptyOrWaterOrLavaState(s uint16) bool {
	b := blockstate.States[s].Block
	return blockstate.States[s].Air || b == "minecraft:water" || b == "minecraft:lava"
}

// speleothemHeight は SpeleothemUtils.getSpeleothemHeight(double×4)。
func speleothemHeight(a, b, c, d float64) float64 {
	if a < d {
		a = d
	}
	const k = 0.384
	e := float64(a/b) * k
	e = a / b * k
	f := 0.75 * math.Pow(e, 1.3333333333333333)
	g := math.Pow(e, 0.6666666666666666)
	h := 0.3333333333333333 * rng.StrictLog(e)
	i := math.Max(c*(f-g-h), 0)
	return i / k * b
}

// isCircleMostlyEmbeddedInStone は SpeleothemUtils.isCircleMostlyEmbeddedInStone。
func isCircleMostlyEmbeddedInStone(reg *Region, p Pos, radius int32) bool {
	if isEmptyOrWaterOrLavaState(reg.State(p.X, p.Y, p.Z)) {
		return false
	}
	step := float32(6.0) / float32(radius)
	for a := float32(0); a < 6.2831855; a = a + step {
		dx := int32(float32(mthCos(float64(a)) * float32(radius)))
		dz := int32(float32(mthSin(float64(a)) * float32(radius)))
		if isEmptyOrWaterOrLavaState(reg.State(p.X+dx, p.Y, p.Z+dz)) {
			return false
		}
	}
	return true
}

type windOffsetter struct {
	on        bool
	originY   int32
	wx, wz    float64
	maxOffset int32
}

func (w *windOffsetter) offset(p Pos) Pos {
	if !w.on {
		return p
	}
	dy := float64(w.originY - p.Y)
	x := int32(math.Floor(float64(w.wx * dy)))
	z := int32(math.Floor(float64(w.wz * dy)))
	x = min(max(x, -w.maxOffset), w.maxOffset)
	z = min(max(z, -w.maxOffset), w.maxOffset)
	return Pos{p.X + x, p.Y, p.Z + z}
}

type ldrip struct {
	root      Pos
	up        bool
	radius    int32
	bluntness float64
	scale     float64
}

func (d *ldrip) heightAtRadius(r float32) int32 {
	return int32(speleothemHeight(float64(r), float64(d.radius), d.scale, d.bluntness))
}

func (d *ldrip) suitableForWind(minR int32, minB float32) bool {
	return d.radius >= minR && d.bluntness >= float64(minB)
}

func (d *ldrip) moveBack(reg *Region, w *windOffsetter) bool {
	for d.radius > 1 {
		cur := d.root
		maxSteps := min(10, d.heightAtRadius(0))
		for i := int32(0); i < maxSteps; i++ {
			if blockstate.States[reg.State(cur.X, cur.Y, cur.Z)].Block == "minecraft:lava" {
				return false
			}
			if isCircleMostlyEmbeddedInStone(reg, w.offset(cur), d.radius) {
				d.root = cur
				return true
			}
			if d.up {
				cur.Y--
			} else {
				cur.Y++
			}
		}
		d.radius /= 2
	}
	return false
}

func (d *ldrip) placeBlocks(reg *Region, r Random, w *windOffsetter) {
	dripstone, _ := blockstate.ID("minecraft:dripstone_block", nil)
	for dx := -d.radius; dx <= d.radius; dx++ {
		for dz := -d.radius; dz <= d.radius; dz++ {
			dist := float32(math.Sqrt(float64(float32(dx*dx + dz*dz))))
			if dist > float32(d.radius) {
				continue
			}
			h := d.heightAtRadius(dist)
			if h <= 0 {
				continue
			}
			if float64(r.NextFloat()) < 0.2 {
				h = int32(float32(h) * (float32(r.NextFloat()*(1.0-float32(0.8))) + float32(0.8)))
			}
			cur := Pos{d.root.X + dx, d.root.Y, d.root.Z + dz}
			flag := false
			maxY := int32(math.MaxInt32)
			if d.up {
				maxY = reg.Height(WorldSurfaceWG, cur.X, cur.Z)
			}
			for i := int32(0); i < h; i++ {
				if cur.Y >= maxY {
					break
				}
				p := w.offset(cur)
				s := reg.State(p.X, p.Y, p.Z)
				if isEmptyOrWaterOrLavaState(s) {
					flag = true
					reg.SetBlock(p.X, p.Y, p.Z, uint16(dripstone))
				} else if flag && BlockTag("base_stone_overworld")[s] {
					break
				}
				if d.up {
					cur.Y++
				} else {
					cur.Y--
				}
			}
		}
	}
}

func (f *largeDripstone) Place(reg *Region, r Random, pos Pos) bool {
	if !isEmptyOrWaterState(reg.State(pos.X, pos.Y, pos.Z)) {
		return false
	}
	col, ok := scanColumn(reg, pos, f.searchRange, isEmptyOrWaterState, func(s uint16) bool {
		return blockstate.States[s].Block == "minecraft:dripstone_block" || f.replaceable(s) || blockstate.States[s].Block == "minecraft:lava"
	})
	if !ok || !col.floor.ok || !col.ceil.ok {
		return false
	}
	height := col.height().v
	if height < 4 {
		return false
	}
	maxRadius := int32(float32(height) * f.maxRatio)
	lo, hi := intBounds(f.columnRadius)
	maxRadius = min(max(maxRadius, lo), hi)
	radius := randomBetweenInclusive(r, lo, maxRadius)
	mk := func(p Pos, up bool, b FloatProvider) *ldrip {
		bl := float64(b.Sample(r))
		sc := float64(f.heightScale.Sample(r))
		return &ldrip{root: p, up: up, radius: radius, bluntness: bl, scale: sc}
	}
	stalactite := mk(Pos{pos.X, col.ceil.v - 1, pos.Z}, false, f.stalactiteBluntness)
	stalagmite := mk(Pos{pos.X, col.floor.v + 1, pos.Z}, true, f.stalagmiteBlu)
	w := &windOffsetter{}
	if stalactite.suitableForWind(f.minRadiusForWind, f.minBluntnessForWind) && stalagmite.suitableForWind(f.minRadiusForWind, f.minBluntnessForWind) {
		speed := f.windSpeed.Sample(r)
		ang := float32(r.NextFloat()*float32(3.1415927)) + 0
		w = &windOffsetter{on: true, originY: pos.Y, maxOffset: 16 - radius,
			wx: float64(float32(mthCos(float64(ang)) * speed)), wz: float64(float32(mthSin(float64(ang)) * speed))}
	}
	b1 := stalactite.moveBack(reg, w)
	b2 := stalagmite.moveBack(reg, w)
	if b1 {
		stalactite.placeBlocks(reg, r, w)
	}
	if b2 {
		stalagmite.placeBlocks(reg, r, w)
	}
	return true
}

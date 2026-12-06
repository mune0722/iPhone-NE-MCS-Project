package feature

import (
	"math"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/noise"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

func init() { featureTypes["geode"] = parseGeode }

// geode は GeodeFeature(晶洞)。
type geode struct {
	filling, inner, altInner, middle, outer stateProvider
	placements                              []uint16
	cannotReplace, invalid                  []bool
	fillingD, innerD, middleD, outerD       float64
	baseCrack, crackChance                  float64
	crackOffset                             int32
	usePotential, useAlt                    float64
	requireAlt                              bool
	wall, points, offset                    IntProvider
	wallMax                                 int32
	minGen, maxGen                          int32
	noiseMul                                float64
	threshold                               int32
}

func optF(m map[string]any, k string, d float64) float64 {
	if v, ok := m[k]; ok {
		return asFloat(v)
	}
	return d
}

func optIntProv(m map[string]any, k string, lo, hi int32) (IntProvider, int32) {
	v, ok := m[k]
	if !ok {
		return uniformInt{lo, hi}, hi
	}
	p := ParseIntProvider(v)
	switch t := v.(type) {
	case map[string]any:
		if typeOf(t) == "uniform" {
			return p, asInt(t["max_inclusive"])
		}
		panic(ErrUnsupported{"geode の整数プロバイダ " + typeOf(t)})
	}
	return p, asInt(v)
}

func parseGeode(m map[string]any) Feature {
	g := &geode{}
	b := asMap(m["blocks"])
	g.filling = parseStateProvider(b["filling_provider"])
	g.inner = parseStateProvider(b["inner_layer_provider"])
	g.altInner = parseStateProvider(b["alternate_inner_layer_provider"])
	g.middle = parseStateProvider(b["middle_layer_provider"])
	g.outer = parseStateProvider(b["outer_layer_provider"])
	for _, e := range asList(b["inner_placements"]) {
		g.placements = append(g.placements, ParseState(e))
	}
	_, g.cannotReplace = parseBlockSet(b["cannot_replace"])
	_, g.invalid = parseBlockSet(b["invalid_blocks"])
	if g.cannotReplace == nil || g.invalid == nil {
		panic(ErrUnsupported{"geode の集合がタグでない"})
	}
	l := asMap(m["layers"])
	g.fillingD = optF(l, "filling", 1.7)
	g.innerD = optF(l, "inner_layer", 2.2)
	g.middleD = optF(l, "middle_layer", 3.2)
	g.outerD = optF(l, "outer_layer", 4.2)
	c := asMap(m["crack"])
	g.crackChance = asFloat(c["generate_crack_chance"])
	g.baseCrack = optF(c, "base_crack_size", 2.0)
	g.crackOffset = 2
	if v, ok := c["crack_point_offset"]; ok {
		g.crackOffset = asInt(v)
	}
	g.usePotential = optF(m, "use_potential_placements_chance", 0.35)
	g.useAlt = optF(m, "use_alternate_layer0_chance", 0)
	g.requireAlt = true
	if v, ok := m["placements_require_layer0_alternate"]; ok {
		g.requireAlt = v.(bool)
	}
	g.wall, g.wallMax = optIntProv(m, "outer_wall_distance", 4, 5)
	g.points, _ = optIntProv(m, "distribution_points", 3, 4)
	g.offset, _ = optIntProv(m, "point_offset", 1, 2)
	g.minGen, g.maxGen = -16, 16
	if v, ok := m["min_gen_offset"]; ok {
		g.minGen = asInt(v)
	}
	if v, ok := m["max_gen_offset"]; ok {
		g.maxGen = asInt(v)
	}
	g.noiseMul = optF(m, "noise_multiplier", 0.05)
	g.threshold = asInt(m["invalid_blocks_threshold"])
	return g
}

func invSqrt(x float64) float64 { return 1.0 / math.Sqrt(x) }

func distSqr(a, b Pos) float64 {
	dx, dy, dz := float64(a.X-b.X), float64(a.Y-b.Y), float64(a.Z-b.Z)
	return float64(dx*dx) + float64(dy*dy) + float64(dz*dz)
}

type geodePoint struct {
	p   Pos
	off int32
}

func (g *geode) Place(reg *Region, r Random, origin Pos) bool {
	n := g.points.Sample(r)
	nz := noise.NewParity(rng.NewLegacy(reg.Seed()), -4, []float64{1.0})
	c := float64(n) / float64(g.wallMax)
	fill := 1.0 / math.Sqrt(g.fillingD)
	inner := 1.0 / math.Sqrt(g.innerD+c)
	middle := 1.0 / math.Sqrt(g.middleD+c)
	outer := 1.0 / math.Sqrt(g.outerD+c)
	crackBase := g.baseCrack + float64(r.NextDouble()/2.0)
	extra := 0.0
	if n > 3 {
		extra = c
	}
	crackScale := 1.0 / math.Sqrt(crackBase+extra)
	hasCrack := float64(r.NextFloat()) < g.crackChance
	var pts []geodePoint
	var crack []Pos
	invalid := int32(0)
	for i := int32(0); i < n; i++ {
		dx, dy, dz := g.wall.Sample(r), g.wall.Sample(r), g.wall.Sample(r)
		p := origin.Add(dx, dy, dz)
		s := reg.State(p.X, p.Y, p.Z)
		if blockstate.States[s].Air || g.invalid[s] {
			invalid++
			if invalid > g.threshold {
				return false
			}
		}
		pts = append(pts, geodePoint{p, g.offset.Sample(r)})
	}
	if hasCrack {
		k := r.NextIntN(4)
		d := n*2 + 1
		var xs, zs int32
		switch k {
		case 0:
			xs, zs = d, 0
		case 1:
			xs, zs = 0, d
		case 2:
			xs, zs = d, d
		}
		for _, y := range [...]int32{7, 5, 1} {
			crack = append(crack, origin.Add(xs, y, zs))
		}
	}
	var potential []Pos
	replaceable := func(s uint16) bool { return !g.cannotReplace[s] }
	safeSet := func(p Pos, s uint16) {
		if replaceable(reg.State(p.X, p.Y, p.Z)) {
			reg.SetBlock(p.X, p.Y, p.Z, s)
		}
	}
	lo, hi := origin.Add(g.minGen, g.minGen, g.minGen), origin.Add(g.maxGen, g.maxGen, g.maxGen)
	air, _ := blockstate.ID("minecraft:air", nil)
	for z := lo.Z; z <= hi.Z; z++ {
		for y := lo.Y; y <= hi.Y; y++ {
			for x := lo.X; x <= hi.X; x++ {
				p := Pos{x, y, z}
				nv := float64(nz.Get(float64(x), float64(y), float64(z)))
				nm := float64(nv * g.noiseMul)
				sum := 0.0
				for _, q := range pts {
					sum += invSqrt(distSqr(p, q.p)+float64(q.off)) + nm
				}
				if sum < outer {
					continue
				}
				if sum >= fill {
					s, _ := g.filling.state(reg, r, p)
					safeSet(p, s)
					continue
				}
				cs := 0.0
				for _, q := range crack {
					cs += invSqrt(distSqr(p, q)+float64(g.crackOffset)) + nm
				}
				if hasCrack && cs >= crackScale {
					safeSet(p, uint16(air))
					continue
				}
				switch {
				case sum >= inner:
					useAlt := float64(r.NextFloat()) < g.useAlt
					var s uint16
					if useAlt {
						s, _ = g.altInner.state(reg, r, p)
					} else {
						s, _ = g.inner.state(reg, r, p)
					}
					safeSet(p, s)
					if !g.requireAlt || useAlt {
						if float64(r.NextFloat()) < g.usePotential {
							potential = append(potential, p)
						}
					}
				case sum >= middle:
					s, _ := g.middle.state(reg, r, p)
					safeSet(p, s)
				default:
					s, _ := g.outer.state(reg, r, p)
					safeSet(p, s)
				}
			}
		}
	}
	for _, p := range potential {
		st := g.placements[r.NextIntN(int32(len(g.placements)))]
		for d := 0; d < 6; d++ {
			if _, ok := blockstate.States[st].Props["facing"]; ok {
				if id, ok := blockstate.With(int32(st), "facing", dirName(d)); ok {
					st = uint16(id)
				}
			}
			q := p.Rel(d)
			ns := reg.State(q.X, q.Y, q.Z)
			if _, ok := blockstate.States[st].Props["waterlogged"]; ok {
				v := "false"
				if f := blockstate.States[ns].Fluid; f != nil && f.Source {
					v = "true"
				}
				if id, ok := blockstate.With(int32(st), "waterlogged", v); ok {
					st = uint16(id)
				}
			}
			if canClusterGrow(ns) {
				safeSet(q, st)
				break
			}
		}
	}
	return true
}

// canClusterGrow は BuddingAmethystBlock.canClusterGrowAtState。
func canClusterGrow(s uint16) bool {
	st := &blockstate.States[s]
	return st.Air || (st.Block == "minecraft:water" && st.Fluid != nil && st.Fluid.Amount == 8)
}

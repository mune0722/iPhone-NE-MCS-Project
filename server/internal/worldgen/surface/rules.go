package surface

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/data"
)

// このファイルは material_rule / material_condition(MaterialRule・MaterialCondition とその評価器)の移植。
// 値はどれも位置の純関数なので、バニラの Lazy*Condition(結果の使い回し)は評価の結果に影響しない。
// 使い回しが効果を持つ高価なもの(バイオーム・ノイズ・最小地表高さ)だけ ctx / ノードにキャッシュを持つ。

type rule func(c *ctx) (uint16, bool)
type cond func(c *ctx) bool

// ctx は MaterialRuleContext(いま評価している位置と、列・y ごとの値)。
type ctx struct {
	s       *System
	x, y, z int32

	surfaceDepth int32
	gradX, gradZ int32
	stoneAbove   int32
	stoneBelow   int32
	waterHeight  int32
	xzGen, yGen  uint64
	secondaryOK  bool
	secondary    float64
	minSurfaceOK bool
	minSurface   int32
	biomeOK      bool
	biomeID      int32
}

const noWater = math.MinInt32

func (c *ctx) updateXZ(x, z, gx, gz int32) {
	c.xzGen++
	c.yGen++
	c.x, c.z, c.gradX, c.gradZ = x, z, gx, gz
	c.secondaryOK, c.minSurfaceOK = false, false
	c.surfaceDepth = c.s.surfaceDepth(x, z)
}

func (c *ctx) updateY(stoneAbove, stoneBelow, waterHeight, y int32) {
	c.yGen++
	c.biomeOK = false
	c.y, c.waterHeight, c.stoneBelow, c.stoneAbove = y, waterHeight, stoneBelow, stoneAbove
}

func (c *ctx) getSecondary() float64 {
	if !c.secondaryOK {
		c.secondary = c.s.surfaceSecondaryAt(c.x, c.z)
		c.secondaryOK = true
	}
	return c.secondary
}

func (c *ctx) getBiome() int32 {
	if !c.biomeOK {
		c.biomeID = c.s.biomeAt(c.x, c.y, c.z)
		c.biomeOK = true
	}
	return c.biomeID
}

// getMinSurfaceLevel は MaterialRuleContext.getMinSurfaceLevel。
func (c *ctx) getMinSurfaceLevel() int32 {
	if !c.minSurfaceOK {
		f := c.s.chunkSurface.Sample(c.x, 0, c.z)
		c.minSurface = jfloor(float64(f)) + c.surfaceDepth - 8
		c.minSurfaceOK = true
	}
	return c.minSurface
}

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

// ---- コンパイル ----

type compiler struct {
	s     *System
	rules map[string]rule
	conds map[string]cond
}

func stripNS(id string) string { return strings.TrimPrefix(id, "minecraft:") }

func (cp *compiler) rule(raw json.RawMessage) rule {
	t := strings.TrimSpace(string(raw))
	if strings.HasPrefix(t, "\"") {
		var id string
		json.Unmarshal(raw, &id)
		id = stripNS(id)
		if r, ok := cp.rules[id]; ok {
			return r
		}
		d, ok := data.Get("material_rule/" + id)
		if !ok {
			panic("surface: unknown material_rule " + id)
		}
		// 自己参照はない前提(バニラのデータはレジストリ参照で循環しない)。
		r := cp.rule(d)
		cp.rules[id] = r
		return r
	}
	var n map[string]json.RawMessage
	if err := json.Unmarshal(raw, &n); err != nil {
		panic(err)
	}
	var ty string
	json.Unmarshal(n["type"], &ty)
	switch stripNS(ty) {
	case "block":
		var name string
		json.Unmarshal(n["result_state"], &name)
		st := cp.s.state(name)
		return func(*ctx) (uint16, bool) { return st, true }
	case "bandlands":
		return func(c *ctx) (uint16, bool) { return c.s.band(c.x, c.y, c.z), true }
	case "sequence":
		var items []json.RawMessage
		json.Unmarshal(n["sequence"], &items)
		rs := make([]rule, len(items))
		for i, it := range items {
			rs[i] = cp.rule(it)
		}
		if len(rs) == 1 {
			return rs[0]
		}
		return func(c *ctx) (uint16, bool) {
			for _, r := range rs {
				if v, ok := r(c); ok {
					return v, true
				}
			}
			return 0, false
		}
	case "condition":
		ct := cp.cond(n["if_true"])
		th := cp.rule(n["then_run"])
		return func(c *ctx) (uint16, bool) {
			if !ct(c) {
				return 0, false
			}
			return th(c)
		}
	case "ore_vein":
		return cp.oreVein(n)
	}
	panic("surface: material rule type " + ty + " is not implemented")
}

func (cp *compiler) cond(raw json.RawMessage) cond {
	t := strings.TrimSpace(string(raw))
	if strings.HasPrefix(t, "\"") {
		var id string
		json.Unmarshal(raw, &id)
		id = stripNS(id)
		if r, ok := cp.conds[id]; ok {
			return r
		}
		d, ok := data.Get("material_condition/" + id)
		if !ok {
			panic("surface: unknown material_condition " + id)
		}
		r := cp.cond(d)
		cp.conds[id] = r
		return r
	}
	var n map[string]json.RawMessage
	if err := json.Unmarshal(raw, &n); err != nil {
		panic(err)
	}
	var ty string
	json.Unmarshal(n["type"], &ty)
	s := cp.s
	getI := func(k string) int32 {
		var v int32
		json.Unmarshal(n[k], &v)
		return v
	}
	getB := func(k string) bool {
		var v bool
		json.Unmarshal(n[k], &v)
		return v
	}
	switch stripNS(ty) {
	case "biome":
		set := map[int32]bool{}
		var one string
		if json.Unmarshal(n["biome_is"], &one) == nil {
			set[s.biomeIntern(one)] = true
		} else {
			var many []string
			json.Unmarshal(n["biome_is"], &many)
			for _, b := range many {
				set[s.biomeIntern(b)] = true
			}
		}
		return func(c *ctx) bool { return set[c.getBiome()] }
	case "noise_threshold":
		var name string
		json.Unmarshal(n["noise"], &name)
		var lo, hi float64
		json.Unmarshal(n["min_threshold"], &lo)
		json.Unmarshal(n["max_threshold"], &hi)
		is3d := getB("is_3d")
		g := s.comp.Noise(name)
		var gen uint64
		var val float64
		if is3d {
			return func(c *ctx) bool {
				if gen != c.yGen {
					val = float64(g.Get(float64(c.x), float64(c.y), float64(c.z)))
					gen = c.yGen
				}
				return val >= lo && val <= hi
			}
		}
		return func(c *ctx) bool {
			if gen != c.xzGen {
				val = float64(g.Get(float64(c.x), 0, float64(c.z)))
				gen = c.xzGen
			}
			return val >= lo && val <= hi
		}
	case "vertical_gradient":
		var rname string
		json.Unmarshal(n["random_name"], &rname)
		tb := s.anchor(n["true_at_and_below"])
		fa := s.anchor(n["false_at_and_above"])
		f := s.comp.PositionalFactory(rname)
		return func(c *ctx) bool {
			y := c.y
			if y <= tb {
				return true
			}
			if y >= fa {
				return false
			}
			p := mthMap(float64(y), float64(tb), float64(fa), 1.0, 0.0)
			r := f.At(c.x, y, c.z)
			return float64(r.NextFloat()) < p
		}
	case "y_above":
		a := s.anchor(n["anchor"])
		mul := getI("surface_depth_multiplier")
		addStone := getB("add_stone_depth")
		return func(c *ctx) bool {
			var add int32
			if addStone {
				add = c.stoneAbove
			}
			return c.y+add >= a+c.surfaceDepth*mul
		}
	case "water":
		off := getI("offset")
		mul := getI("surface_depth_multiplier")
		addStone := getB("add_stone_depth")
		return func(c *ctx) bool {
			if c.waterHeight == noWater {
				return true
			}
			var add int32
			if addStone {
				add = c.stoneAbove
			}
			return c.y+add >= c.waterHeight+off+c.surfaceDepth*mul
		}
	case "steep":
		return func(c *ctx) bool { return c.gradX <= -4 || c.gradZ >= 4 }
	case "not":
		in := cp.cond(n["invert"])
		return func(c *ctx) bool { return !in(c) }
	case "hole":
		return func(c *ctx) bool { return c.surfaceDepth <= 0 }
	case "above_preliminary_surface":
		return func(c *ctx) bool { return c.y >= c.getMinSurfaceLevel() }
	case "stone_depth":
		off := getI("offset")
		addSurface := getB("add_surface_depth")
		rng2 := getI("secondary_depth_range")
		var st string
		json.Unmarshal(n["surface_type"], &st)
		ceiling := stripNS(st) == "ceiling"
		return func(c *ctx) bool {
			stone := c.stoneAbove
			if ceiling {
				stone = c.stoneBelow
			}
			var sd int32
			if addSurface {
				sd = c.surfaceDepth
			}
			var sec int32
			if rng2 != 0 {
				sec = int32(mthMap(c.getSecondary(), -1.0, 1.0, 0.0, float64(rng2)))
			}
			return stone <= 1+off+sd+sec
		}
	}
	panic("surface: material condition type " + ty + " is not implemented")
}

func mthLerp(t, a, b float64) float64 { return a + float64(t*(b-a)) }
func mthMap(v, f0, f1, t0, t1 float64) float64 {
	return mthLerp((v-f0)/(f1-f0), t0, t1)
}

// anchor は VerticalAnchor.resolveY(WorldGenerationContext: minY, 高さ)。
func (s *System) anchor(raw json.RawMessage) int32 {
	var m map[string]int32
	if err := json.Unmarshal(raw, &m); err != nil {
		panic(err)
	}
	if v, ok := m["absolute"]; ok {
		return v
	}
	if v, ok := m["above_bottom"]; ok {
		return s.minY + v
	}
	if v, ok := m["below_top"]; ok {
		return s.height - 1 + s.minY - v
	}
	panic(fmt.Sprintf("surface: anchor %v", m))
}

// oreVein は OreVeinRule.compile の評価器。
func (cp *compiler) oreVein(n map[string]json.RawMessage) rule {
	s := cp.s
	var dn, gn, rn, fb, ob, rb string
	json.Unmarshal(n["density"], &dn)
	json.Unmarshal(n["filler_gap"], &gn)
	json.Unmarshal(n["richness"], &rn)
	json.Unmarshal(n["filler_block"], &fb)
	json.Unmarshal(n["ore_block"], &ob)
	json.Unmarshal(n["raw_ore_block"], &rb)
	var rawChance float32
	json.Unmarshal(n["raw_ore_chance"], &rawChance)
	dens := s.comp.Ref(dn)
	gap := s.comp.Ref(gn)
	rich := s.comp.Ref(rn)
	filler, ore, raw := s.state(fb), s.state(ob), s.state(rb)
	f := s.comp.PositionalFactory("ore")
	return func(c *ctx) (uint16, bool) {
		toggle := dens.Sample(c.x, c.y, c.z)
		if toggle <= 0 {
			return 0, false
		}
		r := f.At(c.x, c.y, c.z)
		if r.NextFloat() > toggle {
			return 0, false
		}
		rv := rich.Sample(c.x, c.y, c.z)
		if r.NextFloat() < rv && gap.Sample(c.x, c.y, c.z) < 0 {
			if r.NextFloat() < rawChance {
				return raw, true
			}
			return ore, true
		}
		return filler, true
	}
}

// state はブロック名の既定の状態の番号。
func (s *System) state(name string) uint16 {
	if !strings.Contains(name, ":") {
		name = "minecraft:" + name
	}
	id, ok := blockstate.ID(name, nil)
	if !ok {
		panic("surface: unknown block " + name)
	}
	return uint16(id)
}

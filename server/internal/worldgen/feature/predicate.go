package feature

import (
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
)

// Pos はブロック座標。
type Pos struct{ X, Y, Z int32 }

func (p Pos) Add(x, y, z int32) Pos { return Pos{p.X + x, p.Y + y, p.Z + z} }

// Direction の並びは net.minecraft.core.Direction.values()(DOWN, UP, NORTH, SOUTH, WEST, EAST)。
var dirVec = [6][3]int32{{0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0}}

var dirNames = map[string]int{"down": 0, "up": 1, "north": 2, "south": 3, "west": 4, "east": 5}

func (p Pos) Rel(d int) Pos { return Pos{p.X + dirVec[d][0], p.Y + dirVec[d][1], p.Z + dirVec[d][2]} }

// BlockPredicate は net.minecraft.world.level.levelgen.blockpredicates.BlockPredicate。
type BlockPredicate interface {
	Test(r *Region, p Pos) bool
}

type predFunc func(r *Region, p Pos) bool

func (f predFunc) Test(r *Region, p Pos) bool { return f(r, p) }

func parseOffset(m map[string]any) Pos {
	var o Pos
	if v, ok := m["offset"]; ok {
		l := asList(v)
		o = Pos{asInt(l[0]), asInt(l[1]), asInt(l[2])}
	}
	return o
}

func nameList(v any) []string {
	switch t := v.(type) {
	case string:
		return []string{t}
	case []any:
		out := make([]string, len(t))
		for i, e := range t {
			out[i] = e.(string)
		}
		return out
	}
	panic("feature: ブロック名のはずが")
}

// ParseBlockPredicate は BlockPredicate の JSON を読む。
func ParseBlockPredicate(v any) BlockPredicate {
	m := asMap(v)
	switch typeOf(v) {
	case "true":
		return predFunc(func(*Region, Pos) bool { return true })
	case "not":
		inner := ParseBlockPredicate(m["predicate"])
		return predFunc(func(r *Region, p Pos) bool { return !inner.Test(r, p) })
	case "all_of":
		var ps []BlockPredicate
		for _, e := range asList(m["predicates"]) {
			ps = append(ps, ParseBlockPredicate(e))
		}
		return predFunc(func(r *Region, p Pos) bool {
			for _, q := range ps {
				if !q.Test(r, p) {
					return false
				}
			}
			return true
		})
	case "any_of":
		var ps []BlockPredicate
		for _, e := range asList(m["predicates"]) {
			ps = append(ps, ParseBlockPredicate(e))
		}
		return predFunc(func(r *Region, p Pos) bool {
			for _, q := range ps {
				if q.Test(r, p) {
					return true
				}
			}
			return false
		})
	case "matching_blocks":
		off := parseOffset(m)
		set := map[string]bool{}
		for _, n := range nameList(m["blocks"]) {
			set[n] = true
		}
		return predFunc(func(r *Region, p Pos) bool {
			return set[blockstate.States[r.State(p.X+off.X, p.Y+off.Y, p.Z+off.Z)].Block]
		})
	case "matching_block_tag":
		off := parseOffset(m)
		tag := BlockTag(m["tag"].(string))
		return predFunc(func(r *Region, p Pos) bool {
			return tag[r.State(p.X+off.X, p.Y+off.Y, p.Z+off.Z)]
		})
	case "matching_fluids":
		off := parseOffset(m)
		set := map[string]bool{}
		for _, n := range nameList(m["fluids"]) {
			set[n] = true
		}
		return predFunc(func(r *Region, p Pos) bool {
			return set[FluidName(r.State(p.X+off.X, p.Y+off.Y, p.Z+off.Z))]
		})
	case "solid":
		off := parseOffset(m)
		return predFunc(func(r *Region, p Pos) bool {
			return blockstate.States[r.State(p.X+off.X, p.Y+off.Y, p.Z+off.Z)].Solid
		})
	case "replaceable":
		off := parseOffset(m)
		return predFunc(func(r *Region, p Pos) bool {
			return blockstate.States[r.State(p.X+off.X, p.Y+off.Y, p.Z+off.Z)].Replaceable
		})
	case "has_sturdy_face":
		off := parseOffset(m)
		d, ok := dirNames[m["direction"].(string)]
		if !ok {
			panic("feature: has_sturdy_face の向き")
		}
		return predFunc(func(r *Region, p Pos) bool {
			return blockstate.States[r.State(p.X+off.X, p.Y+off.Y, p.Z+off.Z)].Sturdy[d] == '1'
		})
	case "would_survive":
		off := parseOffset(m)
		s := ParseState(m["state"])
		if !survivable(s) && !strings.HasSuffix(blockstate.States[s].Block, "_sapling") {
			panic(ErrUnsupported{"would_survive " + blockstate.States[s].Block})
		}
		return predFunc(func(r *Region, p Pos) bool { return canSurvive(r, s, p.Add(off.X, off.Y, off.Z)) })
	case "height_range":
		lo, hi := ParseAnchor(m["min_inclusive"]), ParseAnchor(m["max_inclusive"])
		return predFunc(func(_ *Region, p Pos) bool { return p.Y >= lo() && p.Y <= hi() })
	case "inside_world_bounds":
		off := parseOffset(m)
		return predFunc(func(r *Region, p Pos) bool { return !isOutside(p.Y + off.Y) })
	}
	panic(ErrUnsupported{"BlockPredicate " + typeOf(v)})
}

// FluidName は状態の流体の名前(空なら "minecraft:empty")。
func FluidName(s uint16) string {
	f := blockstate.States[s].Fluid
	if f == nil {
		return "minecraft:empty"
	}
	return f.Type
}

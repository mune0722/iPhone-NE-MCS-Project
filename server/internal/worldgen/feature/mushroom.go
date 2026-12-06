package feature

import "github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"

func init() {
	featureTypes["huge_red_mushroom"] = func(m map[string]any) Feature { return parseHugeMushroom(m, true) }
	featureTypes["huge_brown_mushroom"] = func(m map[string]any) Feature { return parseHugeMushroom(m, false) }
}

// hugeMushroom は HugeRedMushroomFeature / HugeBrownMushroomFeature(AbstractHugeMushroomFeature)。
type hugeMushroom struct {
	cap, stem stateProvider
	radius    int32
	canPlace  BlockPredicate
	red       bool
}

func parseHugeMushroom(m map[string]any, red bool) Feature {
	h := &hugeMushroom{cap: parseStateProvider(m["cap_provider"]), stem: parseStateProvider(m["stem_provider"]),
		radius: 2, canPlace: ParseBlockPredicate(m["can_place_on"]), red: red}
	if v, ok := m["foliage_radius"]; ok {
		h.radius = asInt(v)
	}
	return h
}

// treeRadius は getTreeRadiusForHeight(第 1・2 引数は赤では高さ・茶では使わない)。
func (h *hugeMushroom) treeRadius(second, y int32) int32 {
	if h.red {
		if y < second && y >= second-3 {
			return h.radius
		}
		if y == second {
			return h.radius
		}
		return 0
	}
	if y <= 3 {
		return 0
	}
	return h.radius
}

func (h *hugeMushroom) Place(reg *Region, r Random, pos Pos) bool {
	height := r.NextIntN(3) + 4
	if r.NextIntN(12) == 0 {
		height *= 2
	}
	// isValidPosition
	if pos.Y < MinY+1 || pos.Y+height+1 > MaxY {
		return false
	}
	if !h.canPlace.Test(reg, pos.Below(1)) {
		return false
	}
	leaves := BlockTag("leaves")
	for y := int32(0); y <= height; y++ {
		rad := h.treeRadius(-1, y)
		for x := -rad; x <= rad; x++ {
			for z := -rad; z <= rad; z++ {
				s := reg.State(pos.X+x, pos.Y+y, pos.Z+z)
				if !blockstate.States[s].Air && !leaves[s] {
					return false
				}
			}
		}
	}
	if h.red {
		h.redCap(reg, r, pos, height)
	} else {
		h.brownCap(reg, r, pos, height)
	}
	for i := int32(0); i < height; i++ {
		s, _ := h.stem.state(reg, r, pos)
		h.placeBlock(reg, pos.Above(i), s)
	}
	return true
}

func (h *hugeMushroom) placeBlock(reg *Region, p Pos, s uint16) {
	cur := reg.State(p.X, p.Y, p.Z)
	if blockstate.States[cur].Air || BlockTag("replaceable_by_mushrooms")[cur] {
		reg.SetBlock(p.X, p.Y, p.Z, s)
	}
}

func hasHugeMushroomProps(s uint16) bool {
	p := blockstate.States[s].Props
	for _, k := range [...]string{"west", "east", "north", "south", "up"} {
		if _, ok := p[k]; !ok {
			return false
		}
	}
	return true
}

func withProps(s uint16, kv map[string]bool) uint16 {
	for k, v := range kv {
		val := "false"
		if v {
			val = "true"
		}
		id, _ := blockstate.With(int32(s), k, val)
		s = uint16(id)
	}
	return s
}

func (h *hugeMushroom) redCap(reg *Region, r Random, origin Pos, height int32) {
	for y := height - 3; y <= height; y++ {
		rad := h.radius - 1
		if y < height {
			rad = h.radius
		}
		inner := h.radius - 2
		for x := -rad; x <= rad; x++ {
			for z := -rad; z <= rad; z++ {
				xEdge := x == -rad || x == rad
				zEdge := z == -rad || z == rad
				if y < height && xEdge == zEdge {
					continue
				}
				p := origin.Add(x, y, z)
				s, _ := h.cap.state(reg, r, p)
				if hasHugeMushroomProps(s) {
					s = withProps(s, map[string]bool{"up": y >= height-1, "west": x < -inner, "east": x > inner, "north": z < -inner, "south": z > inner})
				}
				h.placeBlock(reg, p, s)
			}
		}
	}
}

func (h *hugeMushroom) brownCap(reg *Region, r Random, origin Pos, height int32) {
	fr := h.radius
	for x := -fr; x <= fr; x++ {
		for z := -fr; z <= fr; z++ {
			xmin, xmax, zmin, zmax := x == -fr, x == fr, z == -fr, z == fr
			xEdge, zEdge := xmin || xmax, zmin || zmax
			if xEdge && zEdge {
				continue
			}
			p := origin.Add(x, height, z)
			west := xmin || (zEdge && x == 1-fr)
			east := xmax || (zEdge && x == fr-1)
			north := zmin || (xEdge && z == 1-fr)
			south := zmax || (xEdge && z == fr-1)
			s, _ := h.cap.state(reg, r, p)
			if hasHugeMushroomProps(s) {
				s = withProps(s, map[string]bool{"west": west, "east": east, "north": north, "south": south})
			}
			h.placeBlock(reg, p, s)
		}
	}
}

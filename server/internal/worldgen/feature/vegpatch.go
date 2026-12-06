package feature

import "github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"

func init() {
	featureTypes["vegetation_patch"] = func(m map[string]any) Feature { return parseVegPatch(m, false) }
	featureTypes["waterlogged_vegetation_patch"] = func(m map[string]any) Feature { return parseVegPatch(m, true) }
}

// vegPatch は VegetationPatchFeature と、それを継承した WaterloggedVegetationPatchFeature(水の溜まり)。
type vegPatch struct {
	set         map[string]bool
	tag         []bool
	ground      stateProvider
	vegetation  *PlacedFeature
	surfaceDir  int // CaveSurface.getDirection(CEILING=上、FLOOR=下)
	depth       IntProvider
	extraBottom float32
	vertical    int32
	vegChance   float32
	radius      IntProvider
	extraEdge   float32
	waterlogged bool
}

func parseVegPatch(m map[string]any, wl bool) Feature {
	v := &vegPatch{waterlogged: wl}
	v.set, v.tag = parseBlockSet(m["replaceable"])
	v.ground = parseStateProvider(m["ground_state"])
	v.vegetation = loadPlacedRef(m["vegetation_feature"])
	switch m["surface"] {
	case "ceiling":
		v.surfaceDir = dirUp
	case "floor":
		v.surfaceDir = dirDown
	default:
		panic(ErrUnsupported{"vegetation_patch の surface"})
	}
	v.depth = ParseIntProvider(m["depth"])
	v.extraBottom = float32(asFloat(m["extra_bottom_block_chance"]))
	v.vertical = asInt(m["vertical_range"])
	v.vegChance = float32(asFloat(m["vegetation_chance"]))
	v.radius = ParseIntProvider(m["xz_radius"])
	v.extraEdge = float32(asFloat(m["extra_edge_column_chance"]))
	return v
}

func (v *vegPatch) replaceable(s uint16) bool {
	if v.tag != nil {
		return v.tag[s]
	}
	return v.set[blockstate.States[s].Block]
}

func (v *vegPatch) Place(reg *Region, r Random, origin Pos) bool {
	xr := v.radius.Sample(r) + 1
	zr := v.radius.Sample(r) + 1
	set := v.placeGroundPatch(reg, r, origin, xr, zr)
	for _, p := range set.Slice() {
		if v.vegChance > 0 && r.NextFloat() < v.vegChance {
			v.placeVegetation(reg, r, p)
		}
	}
	return set.Len() > 0
}

func (v *vegPatch) placeGroundPatch(reg *Region, r Random, origin Pos, xr, zr int32) *JSet {
	set := v.baseGroundPatch(reg, r, origin, xr, zr)
	if !v.waterlogged {
		return set
	}
	exposed := func(p Pos) bool {
		for _, d := range [...]int{2, 5, 3, 4, 0} { // 北・東・南・西・下
			q := p.Rel(d)
			if blockstate.States[reg.State(q.X, q.Y, q.Z)].Sturdy[opposite(d)] != '1' {
				return true
			}
		}
		return false
	}
	out := NewJSet()
	for _, p := range set.Slice() {
		if !exposed(p) {
			out.Add(p)
		}
	}
	water, _ := blockstate.ID("minecraft:water", map[string]string{"level": "0"})
	for _, p := range out.Slice() {
		reg.SetBlock(p.X, p.Y, p.Z, uint16(water))
	}
	return out
}

func (v *vegPatch) baseGroundPatch(reg *Region, r Random, origin Pos, xr, zr int32) *JSet {
	dir := v.surfaceDir
	opp := opposite(dir)
	set := NewJSet()
	air := func(p Pos) bool { return blockstate.States[reg.State(p.X, p.Y, p.Z)].Air }
	for x := -xr; x <= xr; x++ {
		xe := x == -xr || x == xr
		for z := -zr; z <= zr; z++ {
			ze := z == -zr || z == zr
			anyEdge := xe || ze
			corner := xe && ze
			edgeOnly := anyEdge && !corner
			if corner {
				continue
			}
			if edgeOnly && (v.extraEdge == 0 || r.NextFloat() > v.extraEdge) {
				continue
			}
			pos := origin.Add(x, 0, z)
			for i := int32(0); air(pos) && i < v.vertical; i++ {
				pos = pos.Rel(dir)
			}
			for i := int32(0); !air(pos) && i < v.vertical; i++ {
				pos = pos.Rel(opp)
			}
			ground := pos.Rel(dir)
			gs := reg.State(ground.X, ground.Y, ground.Z)
			if !air(pos) || blockstate.States[gs].Sturdy[opp] != '1' {
				continue
			}
			depth := v.depth.Sample(r)
			if v.extraBottom > 0 && r.NextFloat() < v.extraBottom {
				depth++
			}
			if v.placeGround(reg, r, ground, depth) {
				set.Add(ground)
			}
		}
	}
	return set
}

func (v *vegPatch) placeGround(reg *Region, r Random, pos Pos, depth int32) bool {
	for i := int32(0); i < depth; i++ {
		state, _ := v.ground.state(reg, r, pos)
		cur := reg.State(pos.X, pos.Y, pos.Z)
		if blockstate.States[state].Block == blockstate.States[cur].Block {
			continue
		}
		if !v.replaceable(cur) {
			return i != 0
		}
		reg.SetBlock(pos.X, pos.Y, pos.Z, state)
		pos = pos.Rel(v.surfaceDir)
	}
	return true
}

func (v *vegPatch) placeVegetation(reg *Region, r Random, pos Pos) bool {
	if !v.waterlogged {
		return placeNested(reg, v.vegetation, r, pos.Rel(opposite(v.surfaceDir)))
	}
	if !placeNested(reg, v.vegetation, r, pos.Below(1).Rel(opposite(v.surfaceDir))) {
		return false
	}
	s := reg.State(pos.X, pos.Y, pos.Z)
	if blockstate.States[s].Props["waterlogged"] == "false" {
		if id, ok := blockstate.With(int32(s), "waterlogged", "true"); ok {
			reg.SetBlock(pos.X, pos.Y, pos.Z, uint16(id))
		}
	}
	return true
}

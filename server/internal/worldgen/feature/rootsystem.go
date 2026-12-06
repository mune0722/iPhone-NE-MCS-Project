package feature

import "github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"

func init() { featureTypes["root_system"] = parseRootSystem }

// rootSystem は RootSystemFeature(アザレアの木とその根)。
type rootSystem struct {
	tree                                      *PlacedFeature
	requiredSpace, levelDist, levelDev, rootR int32
	rootRepSet                                map[string]bool
	rootRepTag                                []bool
	rootProv                                  stateProvider
	rootAttempts, rootMaxHeight               int32
	hangR, hangSpan                           int32
	hangProv                                  stateProvider
	hangAttempts, allowedWater                int32
	allowed                                   BlockPredicate
}

func parseRootSystem(m map[string]any) Feature {
	f := &rootSystem{
		tree:          loadPlacedRef(m["feature"]),
		requiredSpace: asInt(m["required_vertical_space_for_tree"]),
		levelDist:     asInt(m["level_test_distance"]),
		levelDev:      asInt(m["max_level_deviation"]),
		rootR:         asInt(m["root_radius"]),
		rootProv:      parseStateProvider(m["root_state_provider"]),
		rootAttempts:  asInt(m["root_placement_attempts"]),
		rootMaxHeight: asInt(m["root_column_max_height"]),
		hangR:         asInt(m["hanging_root_radius"]),
		hangSpan:      asInt(m["hanging_roots_vertical_span"]),
		hangProv:      parseStateProvider(m["hanging_root_state_provider"]),
		hangAttempts:  asInt(m["hanging_root_placement_attempts"]),
		allowedWater:  asInt(m["allowed_vertical_water_for_tree"]),
		allowed:       ParseBlockPredicate(m["allowed_tree_position"]),
	}
	f.rootRepSet, f.rootRepTag = parseBlockSet(m["root_replaceable"])
	return f
}

func (f *rootSystem) rootReplaceable(s uint16) bool {
	if f.rootRepTag != nil {
		return f.rootRepTag[s]
	}
	return f.rootRepSet[blockstate.States[s].Block]
}

func (f *rootSystem) Place(reg *Region, r Random, origin Pos) bool {
	if !blockstate.States[reg.State(origin.X, origin.Y, origin.Z)].Air {
		return false
	}
	mut := origin
	if f.placeDirtAndTree(reg, r, &mut, origin) {
		f.placeRoots(reg, r, origin)
	}
	return true
}

// isAllowedTreeSpace は RootSystemFeature.isAllowedTreeSpace。
func isAllowedTreeSpace(s uint16, i, allowedWater int32) bool {
	if blockstate.States[s].Air {
		return true
	}
	return i+1 <= allowedWater && FluidTag("water")[FluidName(s)]
}

func (f *rootSystem) spaceForTree(reg *Region, pos Pos) bool {
	m := pos
	for i := int32(1); i <= f.requiredSpace; i++ {
		m.Y++
		if !isAllowedTreeSpace(reg.State(m.X, m.Y, m.Z), i, f.allowedWater) {
			return false
		}
	}
	if f.levelDist > 0 {
		m2 := pos
		// Direction.from2DDataValue(0..3) = 南, 西, 北, 東
		for _, d := range [4]int{dirSouth, dirWest, dirNorth, dirEast} {
			m2 = m2.Move(d, f.levelDist)
			below := reg.State(m2.X, m2.Y-f.levelDev, m2.Z)
			above := reg.State(m2.X, m2.Y+f.levelDev, m2.Z)
			if blockstate.States[below].Air || !blockstate.States[above].Air {
				return false
			}
			m2 = pos
		}
	}
	return true
}

func (f *rootSystem) placeDirtAndTree(reg *Region, r Random, mut *Pos, origin Pos) bool {
	for i := int32(0); i < f.rootMaxHeight; i++ {
		mut.Y++
		if reg.Height(WorldSurface, mut.X, mut.Z) < mut.Y {
			return false
		}
		if f.allowed.Test(reg, *mut) && f.spaceForTree(reg, *mut) {
			below := reg.State(mut.X, mut.Y-1, mut.Z)
			if FluidTag("lava")[FluidName(below)] || !blockstate.States[below].Solid {
				return false
			}
			if placeNested(reg, f.tree, r, *mut) {
				f.placeDirt(reg, r, origin, origin.Y+i)
				return true
			}
		}
	}
	return false
}

func (f *rootSystem) placeDirt(reg *Region, r Random, origin Pos, maxY int32) {
	for y := origin.Y; y < maxY; y++ {
		f.placeRootedDirt(reg, r, origin.X, origin.Z, Pos{origin.X, y, origin.Z})
	}
}

func (f *rootSystem) placeRootedDirt(reg *Region, r Random, x, z int32, m Pos) {
	for i := int32(0); i < f.rootAttempts; i++ {
		dx := r.NextIntN(f.rootR) - r.NextIntN(f.rootR)
		dz := r.NextIntN(f.rootR) - r.NextIntN(f.rootR)
		m = Pos{m.X + dx, m.Y, m.Z + dz}
		if f.rootReplaceable(reg.State(m.X, m.Y, m.Z)) {
			if s, ok := f.rootProv.state(reg, r, m); ok {
				reg.SetBlock(m.X, m.Y, m.Z, s)
			}
		}
		m.X, m.Z = x, z
	}
}

func (f *rootSystem) placeRoots(reg *Region, r Random, origin Pos) {
	for i := int32(0); i < f.hangAttempts; i++ {
		dx := r.NextIntN(f.hangR) - r.NextIntN(f.hangR)
		dy := r.NextIntN(f.hangSpan) - r.NextIntN(f.hangSpan)
		dz := r.NextIntN(f.hangR) - r.NextIntN(f.hangR)
		m := Pos{origin.X + dx, origin.Y + dy, origin.Z + dz}
		if !blockstate.States[reg.State(m.X, m.Y, m.Z)].Air {
			continue
		}
		s, ok := f.hangProv.state(reg, r, m)
		if !ok {
			continue
		}
		// BlockState.canSurvive: HangingRootsBlock は上面が頑丈(下向き)であること。他(ブロックそのもの)は常に真
		survive := true
		if blockstate.States[s].Block == "minecraft:hanging_roots" {
			survive = blockstate.States[reg.State(m.X, m.Y+1, m.Z)].Sturdy[dirDown] == '1'
		}
		if survive && blockstate.States[reg.State(m.X, m.Y+1, m.Z)].Sturdy[dirDown] == '1' {
			reg.SetBlock(m.X, m.Y, m.Z, s)
		}
	}
}

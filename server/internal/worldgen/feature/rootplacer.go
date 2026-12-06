package feature

import "github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"

func parseRootPlacer(m map[string]any) rootPlacer {
	if typeOf(m) != "mangrove_root_placer" {
		panic(ErrUnsupported{"root_placer " + typeOf(m)})
	}
	mp := asMap(m["mangrove_root_placement"])
	rp := &mangroveRoots{
		offsetY:  ParseIntProvider(m["trunk_offset_y"]),
		provider: parseStateProvider(m["root_provider"]),
		width:    asInt(mp["max_root_width"]),
		length:   asInt(mp["max_root_length"]),
		skew:     float32(asFloat(mp["random_skew_chance"])),
		muddy:    parseStateProvider(mp["muddy_roots_provider"]),
	}
	rp.growSet, rp.growTag = parseBlockSet(mp["can_grow_through"])
	rp.muddySet, rp.muddyTag = parseBlockSet(mp["muddy_roots_in"])
	if a, ok := m["above_root_placement"]; ok {
		am := asMap(a)
		rp.above = parseStateProvider(am["above_root_provider"])
		rp.aboveChance = float32(asFloat(am["above_root_placement_chance"]))
	}
	return rp
}

// mangroveRoots は MangroveRootPlacer。
type mangroveRoots struct {
	offsetY           IntProvider
	provider          stateProvider
	above             stateProvider // nil なら aboveRootPlacement なし
	aboveChance       float32
	width, length     int32
	skew              float32
	muddy             stateProvider
	growSet, muddySet map[string]bool
	growTag, muddyTag []bool
}

func inSet(set map[string]bool, tag []bool, s uint16) bool {
	if tag != nil {
		return tag[s]
	}
	return set[blockstate.States[s].Block]
}

func (m *mangroveRoots) trunkOrigin(origin Pos, r Random) Pos {
	return Pos{origin.X, origin.Y + m.offsetY.Sample(r), origin.Z}
}

func (m *mangroveRoots) canPlaceRoot(c *treeCtx, p Pos) bool {
	return validTreePos(c.reg, p) || inSet(m.growSet, m.growTag, c.reg.State(p.X, p.Y, p.Z))
}

// waterlogged は RootPlacer.getPotentiallyWaterloggedState。
func (m *mangroveRoots) waterlogged(c *treeCtx, p Pos, s uint16) uint16 {
	if _, has := blockstate.States[s].Props["waterlogged"]; !has {
		return s
	}
	v := "false"
	if FluidTag("water")[FluidName(c.reg.State(p.X, p.Y, p.Z))] {
		v = "true"
	}
	out, _ := blockstate.With(int32(s), "waterlogged", v)
	return uint16(out)
}

func (m *mangroveRoots) placeRoot(c *treeCtx, p Pos) {
	if inSet(m.muddySet, m.muddyTag, c.reg.State(p.X, p.Y, p.Z)) {
		if s, ok := m.muddy.state(c.reg, c.r, p); ok {
			c.rootSet(p, m.waterlogged(c, p, s))
		}
		return
	}
	if !m.canPlaceRoot(c, p) {
		return
	}
	s, _ := m.provider.state(c.reg, c.r, p)
	c.rootSet(p, m.waterlogged(c, p, s))
	if m.above != nil {
		up := Pos{p.X, p.Y + 1, p.Z}
		if c.r.NextFloat() < m.aboveChance && blockstate.States[c.reg.State(up.X, up.Y, up.Z)].Air {
			as, _ := m.above.state(c.reg, c.r, up)
			c.rootSet(up, m.waterlogged(c, up, as))
		}
	}
}

func (m *mangroveRoots) placeRoots(c *treeCtx, origin, trunkOrigin Pos) bool {
	var list []Pos
	for cur := origin; cur.Y < trunkOrigin.Y; cur.Y++ {
		if !m.canPlaceRoot(c, cur) {
			return false
		}
	}
	list = append(list, Pos{trunkOrigin.X, trunkOrigin.Y - 1, trunkOrigin.Z})
	for _, d := range horizontalDirs {
		p := trunkOrigin.Rel(d)
		var sub []Pos
		if !m.simulateRoots(c, p, d, trunkOrigin, &sub, 0) {
			return false
		}
		list = append(list, sub...)
		list = append(list, trunkOrigin.Rel(d))
	}
	for _, p := range list {
		m.placeRoot(c, p)
	}
	return true
}

func (m *mangroveRoots) simulateRoots(c *treeCtx, pos Pos, dir int, trunkOrigin Pos, list *[]Pos, depth int32) bool {
	if depth == m.length || int32(len(*list)) > m.length {
		return false
	}
	for _, p := range m.potential(c.r, pos, dir, trunkOrigin) {
		if m.canPlaceRoot(c, p) {
			*list = append(*list, p)
			if !m.simulateRoots(c, p, dir, trunkOrigin, list, depth+1) {
				return false
			}
		}
	}
	return true
}

func (m *mangroveRoots) potential(r Random, pos Pos, dir int, trunkOrigin Pos) []Pos {
	below := Pos{pos.X, pos.Y - 1, pos.Z}
	fwd := pos.Rel(dir)
	dist := abs32(pos.X-trunkOrigin.X) + abs32(pos.Y-trunkOrigin.Y) + abs32(pos.Z-trunkOrigin.Z)
	if dist > m.width-3 && dist <= m.width {
		if r.NextFloat() < m.skew {
			return []Pos{below, {fwd.X, fwd.Y - 1, fwd.Z}}
		}
		return []Pos{below}
	}
	if dist > m.width {
		return []Pos{below}
	}
	if r.NextFloat() < m.skew {
		return []Pos{below}
	}
	if r.NextBoolean() {
		return []Pos{fwd}
	}
	return []Pos{below}
}

package feature

import "github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"

func init() {
	featureTypes["speleothem"] = parseSpeleothem
	featureTypes["speleothem_cluster"] = parseSpeleothemCluster
}

// speleoBase は SpeleothemUtils が使う(基盤ブロック・尖ったブロック・置換可能なブロック)。
type speleoBase struct {
	base, pointed string
	repSet        map[string]bool
	repTag        []bool
}

func parseSpeleoBase(m map[string]any) speleoBase {
	b := speleoBase{
		base:    blockstate.States[ParseState(m["base_block"])].Block,
		pointed: blockstate.States[ParseState(m["pointed_block"])].Block,
	}
	b.repSet, b.repTag = parseBlockSet(m["replaceable_blocks"])
	return b
}

func (b speleoBase) replaceable(s uint16) bool {
	if b.repTag != nil {
		return b.repTag[s]
	}
	return b.repSet[blockstate.States[s].Block]
}

// isBase は SpeleothemUtils.isBase(state is base || state is replaceable)。
func (b speleoBase) isBase(s uint16) bool {
	return blockstate.States[s].Block == b.base || b.replaceable(s)
}

func isEmptyOrWaterState(s uint16) bool {
	st := &blockstate.States[s]
	return st.Air || st.Block == "minecraft:water"
}

func isWaterAt(s uint16) bool { return FluidTag("water")[FluidName(s)] }

// placeBaseBlockIfPossible は SpeleothemUtils.placeBaseBlockIfPossible。
func (b speleoBase) placeBaseBlockIfPossible(reg *Region, p Pos) bool {
	if !b.replaceable(reg.State(p.X, p.Y, p.Z)) {
		return false
	}
	id, _ := blockstate.ID(b.base, nil)
	reg.SetBlock(p.X, p.Y, p.Z, uint16(id))
	return true
}

// growSpeleothem は SpeleothemUtils.growSpeleothem + buildBaseToTipColumn。
func (b speleoBase) growSpeleothem(reg *Region, p Pos, d int, height int32, mergeTip bool) {
	q := p.Rel(oppositeDir[d])
	if !b.isBase(reg.State(q.X, q.Y, q.Z)) {
		return
	}
	cur := p
	vd := "up"
	if d == dirDown {
		vd = "down"
	}
	put := func(thick string) {
		id, ok := blockstate.ID(b.pointed, map[string]string{"vertical_direction": vd, "thickness": thick})
		if !ok {
			panic("feature: pointed block の状態")
		}
		s := uint16(id)
		if isWaterAt(reg.State(cur.X, cur.Y, cur.Z)) {
			s2, _ := blockstate.With(int32(s), "waterlogged", "true")
			s = uint16(s2)
		}
		reg.SetBlock(cur.X, cur.Y, cur.Z, s)
		cur = cur.Rel(d)
	}
	if height >= 3 {
		put("base")
		for i := int32(0); i < height-3; i++ {
			put("middle")
		}
	}
	if height >= 2 {
		put("frustum")
	}
	if height >= 1 {
		if mergeTip {
			put("tip_merge")
		} else {
			put("tip")
		}
	}
}

// ---- speleothem(尖った鍾乳石・石筍の 1 本) ----

type speleothemFeature struct {
	speleoBase
	taller, directional, radius2, radius3 float32
}

func parseSpeleothem(m map[string]any) Feature {
	f := &speleothemFeature{speleoBase: parseSpeleoBase(m), taller: 0.2, directional: 0.7, radius2: 0.5, radius3: 0.5}
	for k, dst := range map[string]*float32{"chance_of_taller_generation": &f.taller, "chance_of_directional_spread": &f.directional,
		"chance_of_spread_radius2": &f.radius2, "chance_of_spread_radius3": &f.radius3} {
		if v, ok := m[k].(float64); ok {
			*dst = float32(v)
		}
	}
	return f
}

func (f *speleothemFeature) Place(reg *Region, r Random, pos Pos) bool {
	above := f.isBase(reg.State(pos.X, pos.Y+1, pos.Z))
	below := f.isBase(reg.State(pos.X, pos.Y-1, pos.Z))
	var tip int
	switch {
	case above && below:
		if r.NextBoolean() {
			tip = dirDown
		} else {
			tip = dirUp
		}
	case above:
		tip = dirDown
	case below:
		tip = dirUp
	default:
		return false
	}
	bp := pos.Rel(oppositeDir[tip])
	f.createPatchOfBaseBlocks(reg, r, bp)
	height := int32(1)
	if r.NextFloat() < f.taller {
		q := pos.Rel(tip)
		if isEmptyOrWaterState(reg.State(q.X, q.Y, q.Z)) {
			height = 2
		}
	}
	f.growSpeleothem(reg, pos, tip, height, false)
	return true
}

func (f *speleothemFeature) createPatchOfBaseBlocks(reg *Region, r Random, p Pos) {
	f.placeBaseBlockIfPossible(reg, p)
	for _, d := range horizontalDirs {
		if r.NextFloat() > f.directional {
			continue
		}
		p1 := p.Rel(d)
		f.placeBaseBlockIfPossible(reg, p1)
		if r.NextFloat() > f.radius2 {
			continue
		}
		p2 := p1.Rel(int(r.NextIntN(6)))
		f.placeBaseBlockIfPossible(reg, p2)
		if r.NextFloat() > f.radius3 {
			continue
		}
		p3 := p2.Rel(int(r.NextIntN(6)))
		f.placeBaseBlockIfPossible(reg, p3)
	}
}

// ---- Column(net.minecraft.world.level.levelgen.Column の必要部分) ----

type spOpt struct {
	v  int32
	ok bool
}

type column struct{ floor, ceil spOpt }

func (c column) height() spOpt {
	if c.floor.ok && c.ceil.ok {
		return spOpt{c.ceil.v - c.floor.v - 1, true}
	}
	return spOpt{}
}

// scanColumn は Column.scan(level, pos, range, inside, edge)。
func scanColumn(reg *Region, pos Pos, rng int32, inside, edge func(uint16) bool) (column, bool) {
	if !inside(reg.State(pos.X, pos.Y, pos.Z)) {
		return column{}, false
	}
	scan := func(d int32) spOpt {
		y := pos.Y
		for i := int32(1); i < rng && inside(reg.State(pos.X, y, pos.Z)); i++ {
			y += d
		}
		if edge(reg.State(pos.X, y, pos.Z)) {
			return spOpt{y, true}
		}
		return spOpt{}
	}
	up := scan(1)
	down := scan(-1)
	return column{floor: down, ceil: up}, true
}

// ---- speleothem_cluster ----

type speleothemCluster struct {
	speleoBase
	searchRange, diffMax, deviation int32
	height, radius, layer           IntProvider
	density, wetness                FloatProvider
	chanceAtMax                     float32
	maxEdge, maxCenter              int32
}

func parseSpeleothemCluster(m map[string]any) Feature {
	return &speleothemCluster{
		speleoBase:  parseSpeleoBase(m),
		searchRange: int32(asFloat(m["floor_to_ceiling_search_range"])),
		height:      ParseIntProvider(m["height"]),
		radius:      ParseIntProvider(m["radius"]),
		diffMax:     int32(asFloat(m["max_stalagmite_stalactite_height_diff"])),
		deviation:   int32(asFloat(m["height_deviation"])),
		layer:       ParseIntProvider(m["speleothem_block_layer_thickness"]),
		density:     ParseFloatProvider(m["density"]),
		wetness:     ParseFloatProvider(m["wetness"]),
		chanceAtMax: float32(asFloat(m["chance_of_speleothem_at_max_distance_from_center"])),
		maxEdge:     int32(asFloat(m["max_distance_from_edge_affecting_chance_of_speleothem"])),
		maxCenter:   int32(asFloat(m["max_distance_from_center_affecting_height_bias"])),
	}
}

// clampedMapF は Mth.clampedMap(float×5)。
func clampedMapF(v, inMin, inMax, outMin, outMax float32) float32 {
	t := (v - inMin) / (inMax - inMin)
	if t < 0 {
		return outMin
	}
	if t > 1 {
		return outMax
	}
	return outMin + float32(t*(outMax-outMin))
}

func (c *speleothemCluster) Place(reg *Region, r Random, pos Pos) bool {
	if !isEmptyOrWaterState(reg.State(pos.X, pos.Y, pos.Z)) {
		return false
	}
	h := c.height.Sample(r)
	wet := c.wetness.Sample(r)
	dens := c.density.Sample(r)
	rx := c.radius.Sample(r)
	rz := c.radius.Sample(r)
	for dx := -rx; dx <= rx; dx++ {
		for dz := -rz; dz <= rz; dz++ {
			ch := c.chanceAt(rx, rz, dx, dz)
			c.placeColumn(reg, r, Pos{pos.X + dx, pos.Y, pos.Z + dz}, dx, dz, wet, ch, h, dens)
		}
	}
	return true
}

func (c *speleothemCluster) chanceAt(rx, rz, dx, dz int32) float64 {
	a := rx - abs32(dx)
	b := rz - abs32(dz)
	return float64(clampedMapF(float32(min(a, b)), 0, float32(c.maxEdge), c.chanceAtMax, 1))
}

func (c *speleothemCluster) isLava(reg *Region, p Pos) bool {
	return blockstate.States[reg.State(p.X, p.Y, p.Z)].Block == "minecraft:lava"
}

func (c *speleothemCluster) heightAt(r Random, dx, dz int32, dens float32, maxH int32) int32 {
	if r.NextFloat() > dens {
		return 0
	}
	dist := abs32(dx) + abs32(dz)
	bias := float32(clampedMap(float64(dist), 0, float64(c.maxCenter), float64(maxH)/2.0, 0))
	return int32(clampedNormalFloat{bias, float32(c.deviation), 0, float32(maxH)}.Sample(r))
}

func (c *speleothemCluster) canPlacePool(reg *Region, p Pos) bool {
	s := reg.State(p.X, p.Y, p.Z)
	b := blockstate.States[s].Block
	if b == "minecraft:water" || b == c.base || b == c.pointed {
		return false
	}
	if isWaterAt(reg.State(p.X, p.Y+1, p.Z)) {
		return false
	}
	for _, d := range horizontalDirs {
		q := p.Rel(d)
		if !c.canBeAdjacentToWater(reg, q) {
			return false
		}
	}
	return c.canBeAdjacentToWater(reg, Pos{p.X, p.Y - 1, p.Z})
}

func (c *speleothemCluster) canBeAdjacentToWater(reg *Region, p Pos) bool {
	s := reg.State(p.X, p.Y, p.Z)
	return BlockTag("base_stone_overworld")[s] || isWaterAt(s)
}

func (c *speleothemCluster) replaceBlocksWithBase(reg *Region, p Pos, n int32, d int) {
	for i := int32(0); i < n; i++ {
		if !c.placeBaseBlockIfPossible(reg, p) {
			return
		}
		p = p.Rel(d)
	}
}

func (c *speleothemCluster) placeColumn(reg *Region, r Random, pos Pos, dx, dz int32, wet float32, chance float64, height int32, dens float32) {
	col, ok := scanColumn(reg, pos, c.searchRange, isEmptyOrWaterState, func(s uint16) bool { return !isEmptyOrWaterState(s) })
	if !ok {
		return
	}
	ceil, floor := col.ceil, col.floor
	if !ceil.ok && !floor.ok {
		return
	}
	pool := r.NextFloat() < wet
	col2 := col
	if pool && floor.ok && c.canPlacePool(reg, Pos{pos.X, floor.v, pos.Z}) {
		col2 = column{floor: spOpt{floor.v - 1, true}, ceil: col.ceil}
		id, _ := blockstate.ID("minecraft:water", nil)
		reg.SetBlock(pos.X, floor.v, pos.Z, uint16(id))
	}
	floor2 := col2.floor
	var hCeil int32
	if r.NextDouble() < chance && ceil.ok && !c.isLava(reg, Pos{pos.X, ceil.v, pos.Z}) {
		c.replaceBlocksWithBase(reg, Pos{pos.X, ceil.v, pos.Z}, c.layer.Sample(r), dirUp)
		maxH := height
		if floor2.ok {
			maxH = min(height, ceil.v-floor2.v)
		}
		hCeil = c.heightAt(r, dx, dz, dens, maxH)
	}
	var hFloor int32
	if r.NextDouble() < chance && floor2.ok && !c.isLava(reg, Pos{pos.X, floor2.v, pos.Z}) {
		c.replaceBlocksWithBase(reg, Pos{pos.X, floor2.v, pos.Z}, c.layer.Sample(r), dirDown)
		if ceil.ok {
			hFloor = max(0, hCeil+r.NextIntN(2*c.diffMax+1)-c.diffMax)
		} else {
			hFloor = c.heightAt(r, dx, dz, dens, height)
		}
	}
	var h1, h2 int32
	if ceil.ok && floor2.ok && ceil.v-hCeil <= floor2.v+hFloor {
		f, cl := floor2.v, ceil.v
		lo := max(cl-hCeil, f+1)
		hi := min(f+hFloor, cl-1)
		mid := lo + r.NextIntN(hi+1-lo+1)
		h1 = cl - mid
		h2 = (mid - 1) - f
	} else {
		h1, h2 = hCeil, hFloor
	}
	merge := r.NextBoolean() && h1 > 0 && h2 > 0 && col2.height().ok && h1+h2 == col2.height().v
	if ceil.ok {
		c.growSpeleothem(reg, Pos{pos.X, ceil.v - 1, pos.Z}, dirDown, h1, merge)
	}
	if floor2.ok {
		c.growSpeleothem(reg, Pos{pos.X, floor2.v + 1, pos.Z}, dirUp, h2, merge)
	}
}

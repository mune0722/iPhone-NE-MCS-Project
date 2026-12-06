package feature

import (
	"math"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
)

type foliagePlacer interface {
	foliageHeight(r Random, treeHeight int32) int32
	foliageRadius(r Random, h int32) int32
	createFoliage(c *treeCtx, trunkHeight int32, a attachment, foliageHeight, radius int32)
}

// foliageBase は FoliagePlacer の radius / offset と共通の葉置き。
type foliageBase struct {
	radius, offset IntProvider
	// skip は shouldSkipLocation(signed 版を持つ種類は skipSigned)。
	skip       func(r Random, dx, y, dz, rng int32, large bool) bool
	skipSigned func(r Random, dx, y, dz, rng int32, large bool) bool
}

func (f *foliageBase) foliageRadius(r Random, _ int32) int32 { return f.radius.Sample(r) }

// shouldSkipLocationSigned の既定。
func (f *foliageBase) shouldSkipSigned(r Random, dx, y, dz, rng int32, large bool) bool {
	if f.skipSigned != nil {
		return f.skipSigned(r, dx, y, dz, rng, large)
	}
	var ax, az int32
	if large {
		ax = min(absI(dx), absI(dx-1))
		az = min(absI(dz), absI(dz-1))
	} else {
		ax, az = absI(dx), absI(dz)
	}
	return f.skip(r, ax, y, az, rng, large)
}

// placeLeavesRow は FoliagePlacer.placeLeavesRow。
func (f *foliageBase) placeLeavesRow(c *treeCtx, p Pos, rng, y int32, large bool) {
	extra := int32(0)
	if large {
		extra = 1
	}
	for dx := -rng; dx <= rng+extra; dx++ {
		for dz := -rng; dz <= rng+extra; dz++ {
			if f.shouldSkipSigned(c.r, dx, y, dz, rng, large) {
				continue
			}
			tryPlaceLeaf(c, p.Add(dx, y, dz))
		}
	}
}

// tryPlaceLeaf は FoliagePlacer.tryPlaceLeaf。
func tryPlaceLeaf(c *treeCtx, p Pos) bool {
	st := c.reg.State(p.X, p.Y, p.Z)
	persistent := blockstate.States[st].Props["persistent"] == "true"
	if persistent || !validTreePos(c.reg, p) {
		return false
	}
	s, _ := c.cfg.foliageProv.state(c.reg, c.r, p)
	if _, ok := blockstate.States[s].Props["waterlogged"]; ok {
		wl := FluidName(st) == "minecraft:water" && blockstate.States[st].Fluid.Source
		v := "false"
		if wl {
			v = "true"
		}
		if id, ok := blockstate.With(int32(s), "waterlogged", v); ok {
			s = uint16(id)
		}
	}
	c.foliageSet(p, s)
	return true
}

func (f *foliageBase) placeLeavesRowWithHangingLeavesBelow(c *treeCtx, p Pos, rng, y int32, large bool, hangChance, extChance float32) {
	f.placeLeavesRow(c, p, rng, y, large)
	extra := int32(0)
	if large {
		extra = 1
	}
	below := p.Below(1)
	for _, d := range horizontalDirs {
		cw := clockWise(d)
		var off int32
		if dirVec[cw][0]+dirVec[cw][1]+dirVec[cw][2] > 0 { // AxisDirection.POSITIVE
			off = rng + extra
		} else {
			off = rng
		}
		pos := p.Add(0, y-1, 0).Move(cw, off).Move(d, -rng)
		for i := -rng; i < rng+extra; i++ {
			if c.foliage.Has(pos.Above(1)) && tryPlaceExtension(c, hangChance, below, pos) {
				tryPlaceExtension(c, extChance, below, pos.Below(1))
			}
			pos = pos.Move(d, 1)
		}
	}
}

func tryPlaceExtension(c *treeCtx, chance float32, base, pos Pos) bool {
	if absI(pos.X-base.X)+absI(pos.Y-base.Y)+absI(pos.Z-base.Z) >= 7 {
		return false
	}
	if c.r.NextFloat() > chance {
		return false
	}
	return tryPlaceLeaf(c, pos)
}

func parseFoliagePlacer(m map[string]any) foliagePlacer {
	fb := foliageBase{radius: ParseIntProvider(m["radius"]), offset: ParseIntProvider(m["offset"])}
	switch typeOf(m) {
	case "blob_foliage_placer":
		b := &blobFoliage{foliageBase: fb, height: asInt(m["height"])}
		b.skip = blobSkip
		return b
	case "bush_foliage_placer":
		b := &bushFoliage{blobFoliage{foliageBase: fb, height: asInt(m["height"])}}
		b.skip = blobSkip2
		return b
	case "fancy_foliage_placer":
		b := &fancyFoliage{blobFoliage{foliageBase: fb, height: asInt(m["height"])}}
		b.skip = func(r Random, dx, y, dz, rng int32, large bool) bool {
			a := float32(dx) + 0.5
			bb := float32(dz) + 0.5
			return a*a+bb*bb > float32(rng*rng)
		}
		return b
	case "spruce_foliage_placer":
		b := &spruceFoliage{foliageBase: fb, trunkHeight: ParseIntProvider(m["trunk_height"])}
		b.skip = func(r Random, dx, y, dz, rng int32, large bool) bool { return dx == rng && dz == rng && rng > 0 }
		return b
	case "pine_foliage_placer":
		b := &pineFoliage{foliageBase: fb, height: ParseIntProvider(m["height"])}
		b.skip = func(r Random, dx, y, dz, rng int32, large bool) bool { return dx == rng && dz == rng && rng > 0 }
		return b
	case "acacia_foliage_placer":
		b := &acaciaFoliage{foliageBase: fb}
		b.skip = func(r Random, dx, y, dz, rng int32, large bool) bool {
			if y != 0 {
				return dx == rng && dz == rng && rng > 0
			}
			return (dx > 1 || dz <= 1) && dx != 0 && dz != 0
		}
		return b
	case "mega_pine_foliage_placer":
		b := &megaPineFoliage{foliageBase: fb, crown: ParseIntProvider(m["crown_height"])}
		b.skip = megaSkip
		return b
	case "jungle_foliage_placer":
		b := &jungleFoliage{foliageBase: fb, height: asInt(m["height"])}
		b.skip = megaSkip
		return b
	case "dark_oak_foliage_placer":
		b := &darkOakFoliage{foliageBase: fb}
		b.skip = func(r Random, dx, y, dz, rng int32, large bool) bool {
			if y == -1 && !large {
				return dx == rng && dz == rng
			}
			if y == 1 {
				return dx+dz > rng*2-2
			}
			return false
		}
		b.skipSigned = func(r Random, dx, y, dz, rng int32, large bool) bool {
			if y == 0 && large && (dx == -rng || dx >= rng) && (dz == -rng || dz >= rng) {
				return true
			}
			var ax, az int32
			if large {
				ax = min(absI(dx), absI(dx-1))
				az = min(absI(dz), absI(dz-1))
			} else {
				ax, az = absI(dx), absI(dz)
			}
			return b.skip(r, ax, y, az, rng, large)
		}
		return b
	case "random_spread_foliage_placer":
		return &randomSpreadFoliage{foliageBase: fb, height: ParseIntProvider(m["foliage_height"]), attempts: asInt(m["leaf_placement_attempts"])}
	case "cherry_foliage_placer":
		b := &cherryFoliage{foliageBase: fb, height: ParseIntProvider(m["height"]),
			wide: float32(asFloat(m["wide_bottom_layer_hole_chance"])), corner: float32(asFloat(m["corner_hole_chance"])),
			hang: float32(asFloat(m["hanging_leaves_chance"])), hangExt: float32(asFloat(m["hanging_leaves_extension_chance"]))}
		b.skip = func(r Random, dx, y, dz, rng int32, large bool) bool {
			if y == -1 && (dx == rng || dz == rng) && r.NextFloat() < b.wide {
				return true
			}
			cornerBlock := dx == rng && dz == rng
			wide := rng > 2
			if wide {
				return cornerBlock || (dx+dz > rng*2-2 && r.NextFloat() < b.corner)
			}
			return cornerBlock && r.NextFloat() < b.corner
		}
		return b
	case "poplar_foliage_placer":
		return &poplarFoliage{foliageBase: fb, height: ParseIntProvider(m["height"]), side: float32(asFloat(m["side_hole_chance"]))}
	}
	panic(ErrUnsupported{"foliage_placer " + typeOf(m)})
}

func blobSkip(r Random, dx, y, dz, rng int32, large bool) bool {
	return dx == rng && dz == rng && (r.NextIntN(2) == 0 || y == 0)
}

func blobSkip2(r Random, dx, y, dz, rng int32, large bool) bool {
	return dx == rng && dz == rng && r.NextIntN(2) == 0
}

func megaSkip(r Random, dx, y, dz, rng int32, large bool) bool {
	if dx+dz >= 7 {
		return true
	}
	return dx*dx+dz*dz > rng*rng
}

// ---- 各種 ----

type blobFoliage struct {
	foliageBase
	height int32
}

func (b *blobFoliage) foliageHeight(Random, int32) int32 { return b.height }

func (b *blobFoliage) createFoliage(c *treeCtx, _ int32, a attachment, fh, rad int32) {
	off := b.offset.Sample(c.r)
	h := fh + a.heightOffset
	for y := off; y >= off-h; y-- {
		r := max(rad+a.radiusOffset-1-y/2, 0)
		b.placeLeavesRow(c, a.pos, r, y, a.doubleTrunk())
	}
}

type bushFoliage struct{ blobFoliage }

func (b *bushFoliage) createFoliage(c *treeCtx, _ int32, a attachment, fh, rad int32) {
	off := b.offset.Sample(c.r)
	h := fh + a.heightOffset
	for y := off; y >= off-h; y-- {
		r := rad + a.radiusOffset - 1 - y
		b.placeLeavesRow(c, a.pos, r, y, a.doubleTrunk())
	}
}

type fancyFoliage struct{ blobFoliage }

func (b *fancyFoliage) createFoliage(c *treeCtx, _ int32, a attachment, fh, rad int32) {
	off := b.offset.Sample(c.r)
	for y := off; y >= off-fh; y-- {
		r := rad
		if y != off && y != off-fh {
			r++
		}
		b.placeLeavesRow(c, a.pos, r, y, a.doubleTrunk())
	}
}

type spruceFoliage struct {
	foliageBase
	trunkHeight IntProvider
}

func (b *spruceFoliage) foliageHeight(r Random, h int32) int32 {
	return max(4, h-b.trunkHeight.Sample(r))
}

func (b *spruceFoliage) createFoliage(c *treeCtx, _ int32, a attachment, fh, rad int32) {
	off := b.offset.Sample(c.r)
	p := a.pos
	r := c.r.NextIntN(2)
	mx, mn := int32(1), int32(0)
	h := fh + a.heightOffset
	for y := off; y >= -h; y-- {
		b.placeLeavesRow(c, p, r, y, a.doubleTrunk())
		if r >= mx {
			r = mn
			mn = 1
			mx = min(mx+1, rad+a.radiusOffset)
		} else {
			r++
		}
	}
}

type pineFoliage struct {
	foliageBase
	height IntProvider
}

func (b *pineFoliage) foliageHeight(r Random, _ int32) int32 { return b.height.Sample(r) }

func (b *pineFoliage) foliageRadius(r Random, h int32) int32 {
	return b.radius.Sample(r) + r.NextIntN(max(h+1, 1))
}

func (b *pineFoliage) createFoliage(c *treeCtx, _ int32, a attachment, fh, rad int32) {
	off := b.offset.Sample(c.r)
	r := int32(0)
	h := fh + a.heightOffset
	for y := off; y >= off-h; y-- {
		b.placeLeavesRow(c, a.pos, r, y, a.doubleTrunk())
		if r >= 1 && y == off-h+1 {
			r--
		} else if r < rad+a.radiusOffset {
			r++
		}
	}
}

type acaciaFoliage struct{ foliageBase }

func (b *acaciaFoliage) foliageHeight(Random, int32) int32 { return 0 }

func (b *acaciaFoliage) createFoliage(c *treeCtx, _ int32, a attachment, fh, rad int32) {
	off := b.offset.Sample(c.r)
	large := a.doubleTrunk()
	p := a.pos.Above(off)
	h := fh + a.heightOffset
	b.placeLeavesRow(c, p, rad+a.radiusOffset, -1-h, large)
	b.placeLeavesRow(c, p, rad-1, -h, large)
	b.placeLeavesRow(c, p, rad+a.radiusOffset-1, 0, large)
}

type megaPineFoliage struct {
	foliageBase
	crown IntProvider
}

func (b *megaPineFoliage) foliageHeight(r Random, _ int32) int32 { return b.crown.Sample(r) }

func (b *megaPineFoliage) createFoliage(c *treeCtx, _ int32, a attachment, fh, rad int32) {
	off := b.offset.Sample(c.r)
	p := a.pos
	prev := int32(0)
	h := fh + a.heightOffset
	for y := p.Y - h + off; y <= p.Y+off; y++ {
		dy := p.Y - y
		r := rad + a.radiusOffset + floorF(float32(dy)/float32(h)*3.5)
		var rr int32
		if dy > 0 && r == prev && y&1 == 0 {
			rr = r + 1
		} else {
			rr = r
		}
		b.placeLeavesRow(c, Pos{p.X, y, p.Z}, rr, 0, a.doubleTrunk())
		prev = r
	}
}

type jungleFoliage struct {
	foliageBase
	height int32
}

func (b *jungleFoliage) foliageHeight(Random, int32) int32 { return b.height }

func (b *jungleFoliage) createFoliage(c *treeCtx, _ int32, a attachment, fh, rad int32) {
	off := b.offset.Sample(c.r)
	var h int32
	if a.doubleTrunk() {
		h = fh
	} else {
		h = 1 + c.r.NextIntN(2)
	}
	h += a.heightOffset
	for y := off; y >= off-h; y-- {
		r := rad + a.radiusOffset + 1 - y
		b.placeLeavesRow(c, a.pos, r, y, a.doubleTrunk())
	}
}

type darkOakFoliage struct{ foliageBase }

func (b *darkOakFoliage) foliageHeight(Random, int32) int32 { return 4 }

func (b *darkOakFoliage) createFoliage(c *treeCtx, _ int32, a attachment, fh, rad int32) {
	off := b.offset.Sample(c.r)
	p := a.pos.Above(off)
	large := a.doubleTrunk()
	if large {
		b.placeLeavesRow(c, p, rad+2, -1, large)
		b.placeLeavesRow(c, p, rad+3, 0, large)
		b.placeLeavesRow(c, p, rad+2, 1, large)
		if c.r.NextBoolean() {
			b.placeLeavesRow(c, p, rad, 2, large)
		}
	} else {
		b.placeLeavesRow(c, p, rad+2, -1, large)
		b.placeLeavesRow(c, p, rad+1, 0, large)
	}
}

type randomSpreadFoliage struct {
	foliageBase
	height   IntProvider
	attempts int32
}

func (b *randomSpreadFoliage) foliageHeight(r Random, _ int32) int32 { return b.height.Sample(r) }

func (b *randomSpreadFoliage) createFoliage(c *treeCtx, _ int32, a attachment, fh, rad int32) {
	p := a.pos
	r := c.r
	for i := int32(0); i < b.attempts; i++ {
		dx := r.NextIntN(rad) - r.NextIntN(rad)
		dy := r.NextIntN(fh) - r.NextIntN(fh)
		dz := r.NextIntN(rad) - r.NextIntN(rad)
		tryPlaceLeaf(c, p.Add(dx, dy, dz))
	}
}

type cherryFoliage struct {
	foliageBase
	height                      IntProvider
	wide, corner, hang, hangExt float32
}

func (b *cherryFoliage) foliageHeight(r Random, _ int32) int32 { return b.height.Sample(r) }

func (b *cherryFoliage) createFoliage(c *treeCtx, _ int32, a attachment, fh, rad int32) {
	off := b.offset.Sample(c.r)
	large := a.doubleTrunk()
	p := a.pos.Above(off)
	r := rad + a.radiusOffset - 1
	h := fh + a.heightOffset
	b.placeLeavesRow(c, p, r-2, h-3, large)
	b.placeLeavesRow(c, p, r-1, h-4, large)
	for y := h - 5; y >= 0; y-- {
		b.placeLeavesRow(c, p, r, y, large)
	}
	b.placeLeavesRowWithHangingLeavesBelow(c, p, r, -1, large, b.hang, b.hangExt)
	b.placeLeavesRowWithHangingLeavesBelow(c, p, r-1, -2, large, b.hang, b.hangExt)
}

type poplarFoliage struct {
	foliageBase
	height IntProvider
	side   float32
}

func (b *poplarFoliage) foliageHeight(r Random, _ int32) int32 { return b.height.Sample(r) }

func (b *poplarFoliage) createFoliage(c *treeCtx, _ int32, a attachment, fh, rad int32) {
	off := b.offset.Sample(c.r)
	large := a.doubleTrunk()
	p := a.pos.Above(off)
	r := rad + a.radiusOffset - 1
	flag := c.r.NextBoolean()
	h := fh + a.heightOffset
	b.row(c, p, r-2, h-1, large, h, flag)
	b.row(c, p, r-1, h-2, large, h, flag)
	b.row(c, p, r-1, h-3, large, h, flag)
	for y := h - 4; y >= 1; y-- {
		b.row(c, p, r, y, large, h, flag)
	}
	b.replaceLeavesWithLog(c, p, r, h-4, large, h, flag)
	b.row(c, p, r-1, 0, large, h, flag)
	b.row(c, p, clampI(r-2, 1, 2), -1, large, h, flag)
}

func clampI(v, lo, hi int32) int32 { return max(lo, min(v, hi)) }

func (b *poplarFoliage) row(c *treeCtx, p Pos, rng, y int32, large bool, h int32, flag bool) {
	extra := int32(0)
	if large {
		extra = 1
	}
	for dx := -rng; dx <= rng+extra; dx++ {
		for dz := -rng; dz <= rng+extra; dz++ {
			if b.skipLoc(c.r, dx, y, dz, rng, large, h, flag) {
				continue
			}
			tryPlaceLeaf(c, p.Add(dx, y, dz))
		}
	}
}

func (b *poplarFoliage) partialRhombus(h, y int32) bool { return h-1 == y || h-2 == y }

func (b *poplarFoliage) cornersToCut(dx, dz, rng int32, partial, flag bool) int32 {
	var corner bool
	if flag {
		corner = leftTopOrRightLower(dx, dz)
	} else {
		corner = leftLowerOrRightTop(dx, dz)
	}
	if corner {
		return rng - 1
	}
	if partial {
		return rng + 1
	}
	return rng
}

func leftLowerOrRightTop(a, b int32) bool { return (a > 0 && b >= 0) || (b > 0 && a < 0) }
func leftTopOrRightLower(a, b int32) bool { return (a > 0 && b <= 0) || (b < 0 && a < 0) }

func within(rng, ax, az, cut, hole int32) bool { return ax+az <= rng*2-(cut+hole) }

func (b *poplarFoliage) skipLoc(r Random, dx, y, dz, rng int32, large bool, h int32, flag bool) bool {
	partial := b.partialRhombus(h, y)
	cut := b.cornersToCut(dx, dz, rng, partial, flag)
	ax, az := absI(dx), absI(dz)
	edge := ax == rng || az == rng
	if partial && edge {
		return true
	}
	hole := int32(0)
	if r.NextFloat() <= b.side {
		hole = 1
	}
	return !within(rng, ax, az, cut, hole)
}

func (b *poplarFoliage) replaceLeavesWithLog(c *treeCtx, p Pos, rng, y int32, large bool, h int32, flag bool) {
	extra := int32(0)
	if large {
		extra = 1
	}
	for dx := -rng; dx <= rng+extra; dx++ {
		for dz := -rng; dz <= rng+extra; dz++ {
			az := absI(dz)
			ax := absI(dx)
			partial := b.partialRhombus(h, y)
			cut := b.cornersToCut(dx, dz, rng, partial, flag)
			// isWithinRhombusShape(range, |dx|, |dz|, cut, 2)
			if !within(rng, ax, az, cut, 2) {
				continue
			}
			if !((az == 0 && rng-ax >= 4) || (ax == 0 && rng-az >= 4)) {
				continue
			}
			pos := p.Add(dx, y, dz)
			axis := "z"
			if az == 0 {
				axis = "x"
			}
			tryPlaceLogAt(c, pos, axis)
		}
	}
}

// tryPlaceLogAt は PoplarFoliagePlacer.tryPlaceLog(葉が foliage_provider の状態と等しいときだけ幹で置き換える)。
func tryPlaceLogAt(c *treeCtx, pos Pos, axis string) {
	st := c.reg.State(pos.X, pos.Y, pos.Z)
	want, _ := c.cfg.foliageProv.state(c.reg, c.r, pos)
	if st != want {
		return
	}
	s := c.trunkState(pos)
	c.foliageSet(pos, setAxis(s, axis))
}

var _ = math.Pi

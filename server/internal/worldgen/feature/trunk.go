package feature

import (
	"math"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

// attachment は FoliagePlacer.FoliageAttachment(葉を付ける位置)。
type attachment struct {
	pos          Pos
	radiusOffset int32
	heightOffset int32
	sizeX, sizeZ int32
}

func newAttachment(p Pos, radiusOffset int32, doubleTrunk bool) attachment {
	s := int32(1)
	if doubleTrunk {
		s = 2
	}
	return attachment{p, radiusOffset, 0, s, s}
}

func (a attachment) doubleTrunk() bool { return a.sizeX == 2 && a.sizeZ == 2 }

type trunkPlacer interface {
	treeHeight(r Random) int32
	placeTrunk(c *treeCtx, free int32, origin Pos) []attachment
	// validTreePos は TrunkPlacer.validTreePos(仮想メソッド)。
	valid(reg *Region, p Pos) bool
}

type trunkBase struct{ base, a, b int32 }

func (t trunkBase) treeHeight(r Random) int32 {
	h := t.base + r.NextIntN(t.a+1)
	return h + r.NextIntN(t.b+1)
}

func (trunkBase) valid(reg *Region, p Pos) bool { return validTreePos(reg, p) }

func parseTrunkPlacer(m map[string]any) trunkPlacer {
	tb := trunkBase{asInt(m["base_height"]), asInt(m["height_rand_a"]), asInt(m["height_rand_b"])}
	switch typeOf(m) {
	case "straight_trunk_placer":
		return straightTrunk{tb}
	case "forking_trunk_placer":
		return forkingTrunk{tb}
	case "giant_trunk_placer":
		return giantTrunk{tb}
	case "mega_jungle_trunk_placer":
		return megaJungleTrunk{giantTrunk{tb}}
	case "dark_oak_trunk_placer":
		return darkOakTrunk{tb}
	case "bending_trunk_placer":
		return bendingTrunk{tb, optInt(m, "min_height_for_leaves", 1), ParseIntProvider(m["bend_length"])}
	case "fancy_trunk_placer":
		return fancyTrunk{tb}
	case "upwards_branching_trunk_placer":
		return upwardsBranchingTrunk{tb, ParseIntProvider(m["extra_branch_steps"]), float32(asFloat(m["place_branch_per_log_probability"])),
			ParseIntProvider(m["extra_branch_length"]), blockTagOrList(m["can_grow_through"])}
	case "cherry_trunk_placer":
		so := asMap(m["branch_start_offset_from_top"])
		lo, hi := asInt(so["min_inclusive"]), asInt(so["max_inclusive"])
		return cherryTrunk{tb, ParseIntProvider(m["branch_count"]), ParseIntProvider(m["branch_horizontal_length"]),
			uniformInt{lo, hi}, uniformInt{lo, hi - 1}, ParseIntProvider(m["branch_end_offset_from_top"])}
	case "poplar_trunk_placer":
		return poplarTrunk{tb, ParseIntProvider(m["trunk_height_above_branches"]), ParseIntProvider(m["branch_amount"])}
	}
	panic(ErrUnsupported{"trunk_placer " + typeOf(m)})
}

// blockTagOrList は HolderSet<Block>(#tag か名前の並び)を状態番号の表にする。
func blockTagOrList(v any) []bool {
	t := make([]bool, len(blockstate.States))
	switch x := v.(type) {
	case string:
		if len(x) > 0 && x[0] == '#' {
			return BlockTag(x)
		}
		v = []any{x}
	}
	for _, e := range asList(v) {
		name := e.(string)
		if b, ok := blockstate.Blocks[name]; ok {
			for id := b.MinID; id <= b.MaxID; id++ {
				t[id] = true
			}
		}
	}
	return t
}

// ---- 直線 ----

type straightTrunk struct{ trunkBase }

func (t straightTrunk) placeTrunk(c *treeCtx, free int32, o Pos) []attachment {
	c.placeBelowTrunkBlock(o.Below(1))
	for i := int32(0); i < free; i++ {
		c.placeLogT(t, o.Above(i))
	}
	return []attachment{newAttachment(o.Above(free), 0, false)}
}

// placeLogT は仮想の validTreePos つきの placeLog。
func (c *treeCtx) placeLogT(t trunkPlacer, p Pos) bool { return c.placeLogTWith(t, p, nil) }

func (c *treeCtx) placeLogTWith(t trunkPlacer, p Pos, mod func(uint16) uint16) bool {
	if t.valid(c.reg, p) {
		s := c.trunkState(p)
		if mod != nil {
			s = mod(s)
		}
		c.trunkSet(p, s)
		return true
	}
	return false
}

func (c *treeCtx) isFreeT(t trunkPlacer, p Pos) bool {
	return t.valid(c.reg, p) || BlockTag("logs")[c.reg.State(p.X, p.Y, p.Z)]
}

func (c *treeCtx) placeLogIfFreeT(t trunkPlacer, p Pos) {
	if c.isFreeT(t, p) {
		c.placeLogT(t, p)
	}
}

// ---- 二股 ----

type forkingTrunk struct{ trunkBase }

func (t forkingTrunk) placeTrunk(c *treeCtx, free int32, o Pos) []attachment {
	r := c.r
	c.placeBelowTrunkBlock(o.Below(1))
	var list []attachment
	dir := randomHorizontal(r)
	i := free - r.NextIntN(4) - 1
	j := 3 - r.NextIntN(3)
	x, z := o.X, o.Z
	y, hasY := int32(0), false
	for k := int32(0); k < free; k++ {
		yy := o.Y + k
		if k >= i && j > 0 {
			x += dirVec[dir][0]
			z += dirVec[dir][2]
			j--
		}
		if c.placeLogT(t, Pos{x, yy, z}) {
			y, hasY = yy+1, true
		}
	}
	if hasY {
		list = append(list, newAttachment(Pos{x, y, z}, 1, false))
	}
	x, z = o.X, o.Z
	dir2 := randomHorizontal(r)
	if dir2 != dir {
		l := i - r.NextIntN(2) - 1
		m := 1 + r.NextIntN(3)
		hasY = false
		for n := l; n < free && m > 0; n, m = n+1, m-1 {
			if n < 1 {
				continue
			}
			yy := o.Y + n
			x += dirVec[dir2][0]
			z += dirVec[dir2][2]
			if c.placeLogT(t, Pos{x, yy, z}) {
				y, hasY = yy+1, true
			}
		}
		if hasY {
			list = append(list, newAttachment(Pos{x, y, z}, 0, false))
		}
	}
	return list
}

// ---- 巨大(2×2) ----

type giantTrunk struct{ trunkBase }

func (t giantTrunk) placeTrunk(c *treeCtx, free int32, o Pos) []attachment {
	b := o.Below(1)
	c.placeBelowTrunkBlock(b)
	c.placeBelowTrunkBlock(b.Move(dirEast, 1))
	c.placeBelowTrunkBlock(b.Move(dirSouth, 1))
	c.placeBelowTrunkBlock(b.Move(dirSouth, 1).Move(dirEast, 1))
	for i := int32(0); i < free; i++ {
		c.placeLogIfFreeT(t, o.Add(0, i, 0))
		if i < free-1 {
			c.placeLogIfFreeT(t, o.Add(1, i, 0))
			c.placeLogIfFreeT(t, o.Add(1, i, 1))
			c.placeLogIfFreeT(t, o.Add(0, i, 1))
		}
	}
	return []attachment{newAttachment(o.Above(free), 0, true)}
}

type megaJungleTrunk struct{ g giantTrunk }

func (t megaJungleTrunk) treeHeight(r Random) int32     { return t.g.treeHeight(r) }
func (t megaJungleTrunk) valid(reg *Region, p Pos) bool { return validTreePos(reg, p) }

func (t megaJungleTrunk) placeTrunk(c *treeCtx, free int32, o Pos) []attachment {
	list := t.g.placeTrunk(c, free, o)
	r := c.r
	for i := free - 2 - r.NextIntN(4); i > free/2; i -= 2 + r.NextIntN(4) {
		f := r.NextFloat() * 6.2831855
		var x, z int32
		for k := int32(0); k < 5; k++ {
			x = int32(float32(1.5) + mthCos(float64(f))*float32(k))
			z = int32(float32(1.5) + mthSin(float64(f))*float32(k))
			c.placeLogT(t, o.Add(x, i-3+k/2, z))
		}
		list = append(list, newAttachment(o.Add(x, i, z), -2, false))
	}
	return list
}

// ---- ダークオーク ----

type darkOakTrunk struct{ trunkBase }

func (t darkOakTrunk) placeTrunk(c *treeCtx, free int32, o Pos) []attachment {
	r := c.r
	var list []attachment
	b := o.Below(1)
	c.placeBelowTrunkBlock(b)
	c.placeBelowTrunkBlock(b.Move(dirEast, 1))
	c.placeBelowTrunkBlock(b.Move(dirSouth, 1))
	c.placeBelowTrunkBlock(b.Move(dirSouth, 1).Move(dirEast, 1))
	dir := randomHorizontal(r)
	i := free - r.NextIntN(4)
	j := 2 - r.NextIntN(3)
	x0, y0, z0 := o.X, o.Y, o.Z
	x, z := x0, z0
	topY := y0 + free - 1
	for k := int32(0); k < free; k++ {
		if k >= i && j > 0 {
			x += dirVec[dir][0]
			z += dirVec[dir][2]
			j--
		}
		p := Pos{x, y0 + k, z}
		if isAirOrLeaves(c.reg, p) {
			c.placeLogT(t, p)
			c.placeLogT(t, p.Move(dirEast, 1))
			c.placeLogT(t, p.Move(dirSouth, 1))
			c.placeLogT(t, p.Move(dirEast, 1).Move(dirSouth, 1))
		}
	}
	list = append(list, newAttachment(Pos{x, topY, z}, 0, true))
	for dx := int32(-1); dx <= 2; dx++ {
		for dz := int32(-1); dz <= 2; dz++ {
			if dx >= 0 && dx <= 1 && dz >= 0 && dz <= 1 {
				continue
			}
			if r.NextIntN(3) > 0 {
				continue
			}
			n := r.NextIntN(3) + 2
			for m := int32(0); m < n; m++ {
				c.placeLogT(t, Pos{x0 + dx, topY - m - 1, z0 + dz})
			}
			list = append(list, newAttachment(Pos{x0 + dx, topY, z0 + dz}, 0, false))
		}
	}
	return list
}

// ---- 曲がる(アザレア) ----

type bendingTrunk struct {
	trunkBase
	minHeightForLeaves int32
	bendLength         IntProvider
}

func (t bendingTrunk) placeTrunk(c *treeCtx, free int32, o Pos) []attachment {
	r := c.r
	dir := randomHorizontal(r)
	i := free - 1
	pos := o
	c.placeBelowTrunkBlock(pos.Below(1))
	var list []attachment
	for k := int32(0); k <= i; k++ {
		if k+1 >= i+r.NextIntN(2) {
			pos = pos.Move(dir, 1)
		}
		if validTreePos(c.reg, pos) {
			c.placeLogT(t, pos)
		}
		if k >= t.minHeightForLeaves {
			list = append(list, newAttachment(pos, 0, false))
		}
		pos = pos.Above(1)
	}
	n := t.bendLength.Sample(r)
	for m := int32(0); m <= n; m++ {
		if validTreePos(c.reg, pos) {
			c.placeLogT(t, pos)
		}
		list = append(list, newAttachment(pos, 0, false))
		pos = pos.Move(dir, 1)
	}
	return list
}

// ---- 大きな樫 ----

type fancyTrunk struct{ trunkBase }

type fancyCoords struct {
	att  attachment
	base int32
}

func fancyTreeShape(height, y int32) float32 {
	if float32(y) < float32(height)*0.3 {
		return -1.0
	}
	f := float32(height) / 2.0
	g := f - float32(y)
	h := float32(math.Sqrt(float64(f*f - g*g)))
	if g == 0 {
		h = f
	} else if float32(math.Abs(float64(g))) >= f {
		return 0
	}
	return h * 0.5
}

func (t fancyTrunk) placeTrunk(c *treeCtx, free int32, o Pos) []attachment {
	r := c.r
	j := free + 2
	k := floorD(float64(j) * 0.618)
	c.placeBelowTrunkBlock(o.Below(1))
	// Math.pow(1.0 * j / 13.0, 2.0) は x*x(HotSpot が y==2 を x*x にする)
	q := 1.0 * float64(j) / 13.0
	l := min(int32(1), floorD(1.382+q*q))
	m := o.Y + k
	n := j - 5
	var list []fancyCoords
	list = append(list, fancyCoords{newAttachment(o.Above(n), 0, false), m})
	for ; n >= 0; n-- {
		f := fancyTreeShape(j, n)
		if f < 0 {
			continue
		}
		for oo := int32(0); oo < l; oo++ {
			d3 := 1.0 * float64(f) * (float64(r.NextFloat()) + 0.328)
			d4 := float64(r.NextFloat()*2.0) * math.Pi
			d5 := d3*rng.StrictSin(d4) + 0.5
			d6 := d3*rng.StrictCos(d4) + 0.5
			p := o.Add(floorD(d5), n-1, floorD(d6))
			q5 := p.Above(5)
			if t.makeLimb(c, p, q5, false) {
				dx := o.X - p.X
				dz := o.Z - p.Z
				d7 := float64(p.Y) - math.Sqrt(float64(dx*dx+dz*dz))*0.381
				var ty int32
				if d7 > float64(m) {
					ty = m
				} else {
					ty = int32(d7)
				}
				rp := Pos{o.X, ty, o.Z}
				if t.makeLimb(c, rp, p, false) {
					list = append(list, fancyCoords{newAttachment(p, 0, false), rp.Y})
				}
			}
		}
	}
	t.makeLimb(c, o, o.Above(k), true)
	// makeBranches
	for _, fc := range list {
		base := fc.base
		pos := Pos{o.X, base, o.Z}
		if pos != fc.att.pos && t.trimBranches(j, base-o.Y) {
			t.makeLimb(c, pos, fc.att.pos, true)
		}
	}
	var out []attachment
	for _, fc := range list {
		if t.trimBranches(j, fc.base-o.Y) {
			out = append(out, fc.att)
		}
	}
	return out
}

func (fancyTrunk) trimBranches(height, localY int32) bool {
	return float64(localY) >= float64(height)*0.2
}

func absI(a int32) int32 {
	if a < 0 {
		return -a
	}
	return a
}

func (t fancyTrunk) makeLimb(c *treeCtx, start, end Pos, place bool) bool {
	if !place && start == end {
		return true
	}
	dx, dy, dz := end.X-start.X, end.Y-start.Y, end.Z-start.Z
	steps := max(absI(dx), max(absI(dy), absI(dz)))
	fx, fy, fz := float32(dx)/float32(steps), float32(dy)/float32(steps), float32(dz)/float32(steps)
	for i := int32(0); i <= steps; i++ {
		p := start.Add(floorF(0.5+float32(i)*fx), floorF(0.5+float32(i)*fy), floorF(0.5+float32(i)*fz))
		if place {
			axis := t.logAxis(start, p)
			c.placeLogTWith(t, p, func(s uint16) uint16 { return setAxis(s, axis) })
		} else if !c.isFreeT(t, p) {
			return false
		}
	}
	return true
}

func floorF(f float32) int32 { return int32(math.Floor(float64(f))) }

func (fancyTrunk) logAxis(start, p Pos) string {
	axis := "y"
	dx, dz := absI(p.X-start.X), absI(p.Z-start.Z)
	m := max(dx, dz)
	if m > 0 {
		if dx == m {
			axis = "x"
		} else {
			axis = "z"
		}
	}
	return axis
}

// setAxis は BlockState.trySetValue(AXIS, axis)。
func setAxis(s uint16, axis string) uint16 {
	if _, ok := blockstate.States[s].Props["axis"]; !ok {
		return s
	}
	if id, ok := blockstate.With(int32(s), "axis", axis); ok {
		return uint16(id)
	}
	return s
}

func dirAxis(d int) string { return [6]string{"y", "y", "z", "z", "x", "x"}[d] }

// ---- マングローブ(上へ枝分かれ) ----

type upwardsBranchingTrunk struct {
	trunkBase
	extraSteps  IntProvider
	branchProb  float32
	extraLength IntProvider
	canGrow     []bool
}

func (t upwardsBranchingTrunk) valid(reg *Region, p Pos) bool {
	return validTreePos(reg, p) || t.canGrow[reg.State(p.X, p.Y, p.Z)]
}

func (t upwardsBranchingTrunk) placeTrunk(c *treeCtx, free int32, o Pos) []attachment {
	r := c.r
	var list []attachment
	for i := int32(0); i < free; i++ {
		y := o.Y + i
		p := Pos{o.X, y, o.Z}
		if c.placeLogT(t, p) && i < free-1 && r.NextFloat() < t.branchProb {
			dir := randomHorizontal(r)
			l := t.extraLength.Sample(r)
			off := max(0, l-t.extraLength.Sample(r)-1)
			steps := t.extraSteps.Sample(r)
			list = t.placeBranch(c, free, list, p, y, dir, off, steps)
		}
		if i == free-1 {
			list = append(list, newAttachment(Pos{o.X, y + 1, o.Z}, 0, false))
		}
	}
	return list
}

func (t upwardsBranchingTrunk) placeBranch(c *treeCtx, free int32, list []attachment, pos Pos, y int32, dir int, off, steps int32) []attachment {
	yEnd := y + off
	x, z := pos.X, pos.Z
	cur := pos
	for k := off; k < free && steps > 0; k, steps = k+1, steps-1 {
		if k < 1 {
			continue
		}
		yy := y + k
		x += dirVec[dir][0]
		z += dirVec[dir][2]
		yEnd = yy
		cur = Pos{x, yy, z}
		if c.placeLogT(t, cur) {
			yEnd++
		}
		list = append(list, newAttachment(cur, 0, false))
	}
	if yEnd-y > 1 {
		p := Pos{x, yEnd, z}
		list = append(list, newAttachment(p, 0, false))
		list = append(list, newAttachment(p.Below(2), 0, false))
	}
	return list
}

// ---- 桜 ----

type cherryTrunk struct {
	trunkBase
	branchCount, branchHorizLen IntProvider
	startOff, secondStartOff    uniformInt
	endOff                      IntProvider
}

func (t cherryTrunk) placeTrunk(c *treeCtx, free int32, o Pos) []attachment {
	r := c.r
	c.placeBelowTrunkBlock(o.Below(1))
	first := max(0, free-1+t.startOff.Sample(r))
	second := max(0, free-1+t.secondStartOff.Sample(r))
	if second >= first {
		second++
	}
	cnt := t.branchCount.Sample(r)
	one := cnt == 3
	more := cnt >= 2
	var trunkH int32
	switch {
	case one:
		trunkH = free
	case more:
		trunkH = max(first, second) + 1
	default:
		trunkH = first + 1
	}
	for i := int32(0); i < trunkH; i++ {
		c.placeLogT(t, o.Above(i))
	}
	var list []attachment
	if one {
		list = append(list, newAttachment(o.Above(trunkH), 0, false))
	}
	dir := randomHorizontal(r)
	mod := func(s uint16) uint16 { return setAxis(s, dirAxis(dir)) }
	list = append(list, t.generateBranch(c, free, o, mod, dir, first, first < trunkH-1))
	if more {
		list = append(list, t.generateBranch(c, free, o, mod, opposite(dir), second, second < trunkH-1))
	}
	return list
}

func (t cherryTrunk) generateBranch(c *treeCtx, free int32, o Pos, mod func(uint16) uint16, dir int, startOff int32, flag bool) attachment {
	r := c.r
	pos := o.Above(startOff)
	endY := free - 1 + t.endOff.Sample(r)
	b := flag || endY < startOff
	hl := t.branchHorizLen.Sample(r)
	if b {
		hl++
	}
	target := o.Move(dir, hl).Above(endY)
	cnt := 1
	if b {
		cnt = 2
	}
	for i := 0; i < cnt; i++ {
		pos = pos.Move(dir, 1)
		c.placeLogTWith(t, pos, mod)
	}
	dv := dirDown
	if target.Y > pos.Y {
		dv = dirUp
	}
	for {
		dist := absI(pos.X-target.X) + absI(pos.Y-target.Y) + absI(pos.Z-target.Z)
		if dist == 0 {
			break
		}
		f := float32(absI(target.Y-pos.Y)) / float32(dist)
		up := r.NextFloat() < f
		if up {
			pos = pos.Move(dv, 1)
			c.placeLogTWith(t, pos, nil)
		} else {
			pos = pos.Move(dir, 1)
			c.placeLogTWith(t, pos, mod)
		}
	}
	return newAttachment(target.Above(1), 0, false)
}

// ---- ポプラ ----

type poplarTrunk struct {
	trunkBase
	aboveBranches, branchAmount IntProvider
}

// shuffledHorizontal は getShuffledBranchDirections(Direction.allShuffled から水平だけ)。
func shuffledHorizontal(r Random) []int {
	l := []int{dirDown, dirUp, dirNorth, dirSouth, dirWest, dirEast}
	for i := len(l); i > 1; i-- {
		j := int(r.NextIntN(int32(i)))
		l[i-1], l[j] = l[j], l[i-1]
	}
	var out []int
	for _, d := range l {
		if d != dirDown && d != dirUp {
			out = append(out, d)
		}
	}
	return out
}

func (t poplarTrunk) placeTrunk(c *treeCtx, free int32, o Pos) []attachment {
	r := c.r
	c.placeBelowTrunkBlock(o.Below(1))
	branchY := free - t.aboveBranches.Sample(r)
	for i := int32(0); i < free; i++ {
		c.placeLogT(t, o.Above(i))
		dirs := shuffledHorizontal(r)
		if branchY-1 == i {
			n := t.branchAmount.Sample(r)
			for k := int32(0); k < n; k++ {
				d := dirs[k]
				c.placeLogTWith(t, o.Above(i).Move(d, 1), func(s uint16) uint16 { return setAxis(s, dirAxis(d)) })
			}
		}
	}
	return []attachment{newAttachment(o.Above(branchY), 0, false)}
}

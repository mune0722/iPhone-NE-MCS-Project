package feature

import "github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"

func init() {
	featureTypes["fallen_tree"] = parseFallenTree
}

func dirIndex(name string) int {
	for i, n := range [6]string{"down", "up", "north", "south", "west", "east"} {
		if n == name {
			return i
		}
	}
	panic(ErrUnsupported{"direction " + name})
}

// fallenTree は FallenTreeFeature(切り株と倒れた丸太)。
type fallenTree struct {
	trunk          stateProvider
	length         IntProvider
	stump, logDeco []treeDecorator
}

func parseFallenTree(m map[string]any) Feature {
	f := &fallenTree{trunk: parseStateProvider(m["trunk_provider"]), length: ParseIntProvider(m["log_length"])}
	for _, e := range asList(m["stump_decorators"]) {
		f.stump = append(f.stump, parseTreeDecorator(asMap(e)))
	}
	for _, e := range asList(m["log_decorators"]) {
		f.logDeco = append(f.logDeco, parseTreeDecorator(asMap(e)))
	}
	return f
}

func (f *fallenTree) isOverSolidGround(reg *Region, p Pos) bool {
	return blockstate.States[reg.State(p.X, p.Y-1, p.Z)].Sturdy[dirUp] == '1'
}

func (f *fallenTree) mayPlaceOn(reg *Region, p Pos) bool {
	return validTreePos(reg, p) && f.isOverSolidGround(reg, p)
}

func (f *fallenTree) placeLog(c *treeCtx, p Pos, mod func(uint16) uint16) {
	s, _ := f.trunk.state(c.reg, c.r, p)
	if mod != nil {
		s = mod(s)
	}
	c.reg.SetBlock(p.X, p.Y, p.Z, s)
}

func (f *fallenTree) decorate(c *treeCtx, logs *JSet, decos []treeDecorator) {
	if len(decos) == 0 {
		return
	}
	dc := &decoCtx{c: c, logs: sortedByY(logs)}
	for _, d := range decos {
		d.place(dc)
	}
}

func (f *fallenTree) Place(reg *Region, r Random, origin Pos) bool {
	c := &treeCtx{reg: reg, r: r, roots: NewJSet(), trunk: NewJSet(), foliage: NewJSet(), deco: NewJSet()}
	// 切り株
	f.placeLog(c, origin, nil)
	st := NewJSet()
	st.Add(origin)
	f.decorate(c, st, f.stump)
	dir := horizontalDirs[r.NextIntN(4)]
	length := f.length.Sample(r) - 2
	start := origin
	for i, n := int32(0), 2+r.NextIntN(2); i < n; i++ {
		start = start.Rel(dir)
	}
	// setGroundHeightForFallenLogStartPos
	start = start.Above(1)
	for i := 0; i < 6; i++ {
		if f.mayPlaceOn(reg, start) {
			break
		}
		start = start.Below(1)
	}
	// canPlaceEntireFallenLog
	p := start
	gap := 0
	for i := int32(0); i < length; i++ {
		if !validTreePos(reg, p) {
			return true
		}
		if !f.isOverSolidGround(reg, p) {
			gap++
			if gap > 2 {
				return true
			}
		} else {
			gap = 0
		}
		p = p.Rel(dir)
	}
	axis := dirAxis(dir)
	logs := NewJSet()
	p = start
	for i := int32(0); i < length; i++ {
		f.placeLog(c, p, func(s uint16) uint16 { return setAxis(s, axis) })
		logs.Add(p)
		p = p.Rel(dir)
	}
	f.decorate(c, logs, f.logDeco)
	return true
}

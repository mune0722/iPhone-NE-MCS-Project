package placement

import "math/rand/v2"

// SpeleothemBlock(PointedDripstoneBlock・SulfurSpikeBlock)の randomTick と成長。

// speleothemMaxGrowth は getMaxGrowthLength(既定 7、硫黄のとげは 2)。
func speleothemMaxGrowth(name string) int {
	if name == "sulfur_spike" {
		return 2
	}
	return 7
}

func speleothemTipDir(s uint16) int { return dirOf(prop(s, "vertical_direction")) }

func isTipThickness(s uint16, mergedOk bool) bool {
	if !inTag("speleothems", s) {
		return false
	}
	t := prop(s, "thickness")
	return t == "tip" || mergedOk && t == "tip_merge"
}

func isStalactiteSpel(s uint16) bool {
	return inTag("speleothems", s) && speleothemTipDir(s) == Down
}

// speleothemRandomTick は SpeleothemBlock.randomTick(PointedDripstoneBlock は先に大釜への水・溶岩の移送を試みる。移送は未実装)。
func (cx *ctx) speleothemRandomTick(pos [3]int, s uint16) {
	if rand.Float32() < 0.011377778 && isStalactiteSpel(s) && !sameBlock(cx.w.at(rel(pos, Up)), s) {
		cx.growStalactiteOrStalagmite(pos, s)
	}
}

// speleothemCanGrow は canGrow(上が blockToGrowOn。鍾乳石は更にその上が水源)。
func (cx *ctx) speleothemCanGrow(pos [3]int, s uint16) bool {
	name := bname(s)
	grow := "dripstone_block"
	if name == "sulfur_spike" {
		grow = "sulfur"
	}
	if bname(cx.w.at(rel(pos, Up))) != grow {
		return false
	}
	if name == "pointed_dripstone" {
		f := cx.w.at(rel(rel(pos, Up), Up))
		return isWater(f) && st(f).Fluid.Source
	}
	return true
}

// findSpeleothemTip は findTip(max 回まで tip 方向へ、同じ向きの同じブロックを通って先端を探す)。無ければ ok=false。
func (cx *ctx) findSpeleothemTip(s uint16, pos [3]int, max int, mergedOk bool) ([3]int, bool) {
	if isTipThickness(s, mergedOk) {
		return pos, true
	}
	d := speleothemTipDir(s)
	cur := pos
	for i := 1; i < max; i++ {
		cur = rel(cur, d)
		n := cx.w.at(cur)
		if isTipThickness(n, mergedOk) {
			return cur, true
		}
		if cur[1] < worldMinY || cur[1] >= worldMinY+384 || !(sameBlock(n, s) && speleothemTipDir(n) == d) {
			return cur, false
		}
	}
	return pos, false
}

func (cx *ctx) growStalactiteOrStalagmite(pos [3]int, s uint16) {
	if !cx.speleothemCanGrow(pos, s) {
		return
	}
	tip, ok := cx.findSpeleothemTip(s, pos, speleothemMaxGrowth(bname(s)), false)
	if !ok {
		return
	}
	ts := cx.w.at(tip)
	if !(isStalactiteSpel(ts) && prop(ts, "thickness") == "tip" && prop(ts, "waterlogged") != "true" && cx.speleothemCanTipGrow(ts, tip)) {
		return
	}
	if randInt(2) == 0 {
		cx.speleothemGrow(ts, tip, Down)
	} else {
		cx.growStalagmiteBelow(ts, tip)
	}
}

func unmergedTipDir(s uint16, d int) bool {
	return inTag("speleothems", s) && prop(s, "thickness") == "tip" && speleothemTipDir(s) == d
}

func (cx *ctx) speleothemCanTipGrow(ts uint16, tip [3]int) bool {
	d := speleothemTipDir(ts)
	n := cx.w.at(rel(tip, d))
	if st(n).Fluid != nil {
		return false
	}
	return isAir(n) || unmergedTipDir(n, Opposite(d))
}

func (cx *ctx) speleothemGrow(ts uint16, tip [3]int, d int) {
	p := rel(tip, d)
	n := cx.w.at(p)
	if unmergedTipDir(n, Opposite(d)) {
		cx.createMergedTips(ts, n, p)
	} else if isAir(n) || isWater(n) {
		cx.createSpeleothem(ts, p, d, "tip")
	}
}

func (cx *ctx) createSpeleothem(like uint16, pos [3]int, d int, thickness string) {
	n := with(like, "vertical_direction", dirNames[d])
	n = with(n, "thickness", thickness)
	n = with(n, "waterlogged", boolStr(isWater(cx.w.at(pos))))
	cx.setBlockAndUpdate(pos, n)
}

func (cx *ctx) createMergedTips(like uint16, n uint16, pos [3]int) {
	var ctite, cmite [3]int
	if speleothemTipDir(n) == Up {
		cmite, ctite = pos, rel(pos, Up)
	} else {
		ctite, cmite = pos, rel(pos, Down)
	}
	cx.createSpeleothem(like, ctite, Down, "tip_merge")
	cx.createSpeleothem(like, cmite, Up, "tip_merge")
}

func (cx *ctx) speleothemValidPlacement(like uint16, pos [3]int, d int) bool {
	return speleothemValid(cx, pos, d, like)
}

func (cx *ctx) blocksStalagmiteScan(s uint16, n uint16) bool {
	if bname(s) != "pointed_dripstone" {
		return false
	}
	return !canDripThrough(n)
}

// canDripThrough は PointedDripstoneBlock.canDripThrough(空気は通す、不透明・流体は通さず、他は 4×16×4 の中央の柱に当たらなければ通す)。
func canDripThrough(n uint16) bool {
	if isAir(n) {
		return true
	}
	if st(n).Occlude && st(n).FullCollision {
		return false
	}
	if st(n).Fluid != nil {
		return false
	}
	for _, b := range st(n).Collision {
		if b[0] < 10.0/16 && b[3] > 6.0/16 && b[2] < 10.0/16 && b[5] > 6.0/16 && b[1] < 1 && b[4] > 0 {
			return false
		}
	}
	return true
}

func (cx *ctx) growStalagmiteBelow(ts uint16, tip [3]int) {
	pos := tip
	for i := 0; i < 10; i++ {
		pos = rel(pos, Down)
		n := cx.w.at(pos)
		if st(n).Fluid != nil {
			return
		}
		if unmergedTipDir(n, Up) && cx.speleothemCanTipGrow(n, pos) {
			cx.speleothemGrow(n, pos, Up)
			return
		}
		if cx.speleothemValidPlacement(ts, pos, Up) && !isWater(cx.w.at(rel(pos, Down))) {
			cx.speleothemGrow(ts, rel(pos, Down), Up)
			return
		}
		if cx.blocksStalagmiteScan(ts, n) {
			return
		}
	}
}

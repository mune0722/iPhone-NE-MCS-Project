package fluid

// FlowingFluid.tick 以下の流れの計算。

// flowTick は液体ティックの本体。流れている液体は周りから自分の量を決め直し、そのあと広がる。
func (e *Engine) flowTick(x, y, z int, id uint16, f FState) {
	if !f.Source {
		nl := e.newLiquid(x, y, z, id, f.Kind)
		delay := e.spreadDelay(f.Kind)
		if nl.Empty() {
			f = nl
			id = idAir
			e.SetBlock(x, y, z, id)
		} else if nl != f {
			f = nl
			id = LegacyBlock(f)
			e.SetBlock(x, y, z, id)
			e.schedule(x, y, z, f.ftype(), delay)
		}
	}
	e.spread(x, y, z, id, f)
}

// spreadDelay は液体ティックの間隔。溶岩は「高くなるとき 3/4 の確率で 4 倍」だが、直前の置き換えで
// onPlace が同じ予約を先に入れるため、その予約は無視される(重複)。なので間隔は基本の値でよい。
func (e *Engine) spreadDelay(k Kind) int { return e.tickDelay(k) }

// height は FlowingFluid.getHeight:真上に同じ液体があれば 1、なければ 量/9。
func (e *Engine) height(f FState, x, y, z int) float32 {
	if f.Kind != None && e.fluidAt(x, y+1, z).Kind == f.Kind {
		return 1
	}
	return f.ownHeight()
}

// canBeReplacedWith は FluidState.canBeReplacedWith:f(今ある液体)を、種類 nk の液体が dir の向きに置き換えられるか。
func (e *Engine) canBeReplacedWith(f FState, x, y, z int, nk Kind, dir int) bool {
	switch f.Kind {
	case Water:
		return dir == Down && nk != Water
	case Lava:
		return e.height(f, x, y, z) >= 0.44444445 && nk == Water
	}
	return true
}

// canHoldSpecificFluid は、そのブロックが nl の液体を受け入れられるか。
// 液体を入れられるブロックは、水源の水(水張り)だけ受け入れる。流れる水や溶岩は入れない。
func canHoldSpecificFluid(id uint16, nl FState) bool {
	if isContainer[id] {
		if !waterlogged[id] && nl.Kind == Water && nl.Source && hasWaterlogged(id) {
			return true
		}
		return false
	}
	return true
}

func hasWaterlogged(id uint16) bool { return isWaterloggable[id] }

func (e *Engine) isSourceOfKind(f FState, k Kind) bool { return f.Kind == k && f.Source }

// canMaybePassThrough: 隣へ流れられそうか(隣が同じ液体の水源でなく、液体を受け入れるブロックで、形の壁がない)。
func (e *Engine) canMaybePassThrough(k Kind, dir int, id, nid uint16, nf FState) bool {
	return !e.isSourceOfKind(nf, k) && canHoldAny[nid] && canPassThroughWall(dir, id, nid)
}

// canPassThrough は、斜面探索用:流れる液体として隣に入れるか。
func (e *Engine) canPassThrough(k Kind, dir int, id, nid uint16, nf FState) bool {
	return e.canMaybePassThrough(k, dir, id, nid, nf) && canHoldSpecificFluid(nid, flowing(k, 1, false))
}

// isWaterHole は FlowingFluid.isWaterHole:その下が、流れ落ちられる穴か。
func (e *Engine) isWaterHole(k Kind, id, bid uint16) bool {
	if !canPassThroughWall(Down, id, bid) {
		return false
	}
	if fluidOf[bid].Kind == k {
		return true
	}
	return canHoldAny[bid] && canHoldSpecificFluid(bid, flowing(k, 1, false))
}

// sourceNeighborCount は水平4方向の同じ液体の水源の数。
func (e *Engine) sourceNeighborCount(k Kind, x, y, z int) int {
	n := 0
	for _, d := range horizontal {
		if e.isSourceOfKind(e.fluidAt(x+off[d][0], y, z+off[d][2]), k) {
			n++
		}
	}
	return n
}

// newLiquid は FlowingFluid.getNewLiquid:周りの状況から、その位置の液体がどうなるべきか。
func (e *Engine) newLiquid(x, y, z int, id uint16, k Kind) FState {
	maxAmt, sources := 0, 0
	for _, d := range horizontal {
		nx, nz := x+off[d][0], z+off[d][2]
		nid := e.get(nx, y, nz)
		nf := fluidOf[nid]
		if nf.Kind != k {
			continue
		}
		if canPassThroughWall(d, id, nid) {
			if nf.Source {
				sources++
			}
			maxAmt = max(maxAmt, int(nf.Amount))
		}
	}
	if sources >= 2 && e.canConvertToSource(k) {
		bid := e.get(x, y-1, z)
		if solidOf[bid] || e.isSourceOfKind(fluidOf[bid], k) {
			return sourceOf(k)
		}
	}
	aid := e.get(x, y+1, z)
	af := fluidOf[aid]
	if !af.Empty() && af.Kind == k && canPassThroughWall(Up, id, aid) {
		return flowing(k, 8, true)
	}
	amt := maxAmt - e.dropOff(k)
	if amt <= 0 {
		return FState{}
	}
	return flowing(k, amt, false)
}

// spread は FlowingFluid.spread:まず下へ、だめなら(または水源なら)横へ広げる。
func (e *Engine) spread(x, y, z int, id uint16, f FState) {
	if f.Empty() {
		return
	}
	k := f.Kind
	bid := e.get(x, y-1, z)
	bf := fluidOf[bid]
	if e.canMaybePassThrough(k, Down, id, bid, bf) {
		nl := e.newLiquid(x, y-1, z, bid, k)
		if e.canBeReplacedWith(bf, x, y-1, z, nl.Kind, Down) && canHoldSpecificFluid(bid, nl) {
			e.spreadTo(x, y-1, z, bid, Down, nl)
			if e.sourceNeighborCount(k, x, y, z) >= 3 {
				e.spreadToSides(x, y, z, id, f)
			}
			return
		}
	}
	if f.Source || !e.isWaterHole(k, id, bid) {
		e.spreadToSides(x, y, z, id, f)
	}
}

// spreadToSides は横に広げる。広げる先は getSpread が決める。
func (e *Engine) spreadToSides(x, y, z int, id uint16, f FState) {
	amt := int(f.Amount) - e.dropOff(f.Kind)
	if f.Falling {
		amt = 7
	}
	if amt <= 0 {
		return
	}
	m := e.getSpread(x, y, z, id, f.Kind)
	// バニラの EnumMap の並び(北・南・西・東)で処理する
	for _, d := range [4]int{North, South, West, East} {
		if nl, ok := m[d]; ok {
			nx, nz := x+off[d][0], z+off[d][2]
			e.spreadTo(nx, y, nz, e.get(nx, y, nz), d, nl)
		}
	}
}

type spreadCtx struct {
	e    *Engine
	k    Kind
	y    int
	hole map[[2]int]bool
}

func (c *spreadCtx) isHole(x, z int) bool {
	key := [2]int{x, z}
	if v, ok := c.hole[key]; ok {
		return v
	}
	v := c.e.isWaterHole(c.k, c.e.get(x, c.y, z), c.e.get(x, c.y-1, z))
	c.hole[key] = v
	return v
}

// slopeDistance は FlowingFluid.getSlopeDistance:穴までの近さ(horizontal 方向に最大 slopeFindDistance まで探す)。
func (e *Engine) slopeDistance(c *spreadCtx, x, z, dist, from int, id uint16) int {
	lowest := 1000
	for _, d := range horizontal {
		if d == from {
			continue
		}
		nx, nz := x+off[d][0], z+off[d][2]
		nid := e.get(nx, c.y, nz)
		nf := fluidOf[nid]
		if !e.canPassThrough(c.k, d, id, nid, nf) {
			continue
		}
		if c.isHole(nx, nz) {
			return dist
		}
		if dist < e.slopeFindDistance(c.k) {
			if r := e.slopeDistance(c, nx, nz, dist+1, opposite(d), nid); r < lowest {
				lowest = r
			}
		}
	}
	return lowest
}

// getSpread は FlowingFluid.getSpread:横に流す先。穴に一番近くなる方向だけ(穴がなければ、行ける方向すべて)。
func (e *Engine) getSpread(x, y, z int, id uint16, k Kind) map[int]FState {
	best := 1000
	res := map[int]FState{}
	var ctx *spreadCtx
	for _, d := range horizontal {
		nx, nz := x+off[d][0], z+off[d][2]
		nid := e.get(nx, y, nz)
		nf := fluidOf[nid]
		if !e.canMaybePassThrough(k, d, id, nid, nf) {
			continue
		}
		nl := e.newLiquid(nx, y, nz, nid, k)
		if !canHoldSpecificFluid(nid, nl) {
			continue
		}
		if ctx == nil {
			ctx = &spreadCtx{e: e, k: k, y: y, hole: map[[2]int]bool{}}
		}
		var dist int
		if ctx.isHole(nx, nz) {
			dist = 0
		} else {
			dist = e.slopeDistance(ctx, nx, nz, 1, opposite(d), nid)
		}
		if dist < best {
			clear(res)
		}
		if dist <= best {
			if e.canBeReplacedWith(nf, nx, y, nz, nl.Kind, d) {
				res[d] = nl
			}
			best = dist
		}
	}
	return res
}

// spreadTo は FlowingFluid.spreadTo:隣のブロックを液体に置き換える。
// 溶岩が下の水に落ちると石になる。水を入れられるブロックには水張りにする。
func (e *Engine) spreadTo(x, y, z int, id uint16, dir int, nl FState) {
	if nl.Kind == Lava && dir == Down && e.fluidAt(x, y, z).Kind == Water {
		if isLiquid[id] {
			e.SetBlock(x, y, z, idStone)
		}
		return // 液体が混ざる音だけ(ブロックは変えない)
	}
	if isContainer[id] {
		// 水張りにする(水源の水だけ受け入れる)
		if wl, ok := waterloggedOf(id); ok && !waterlogged[id] && nl.Kind == Water && nl.Source {
			e.SetBlock(x, y, z, wl)
			e.schedule(x, y, z, nl.ftype(), e.tickDelay(Water))
		}
		return
	}
	e.SetBlock(x, y, z, LegacyBlock(nl))
}

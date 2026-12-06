package placement

// 近隣更新(バニラの Level.setBlock と CollectingNeighborUpdater)。
//
// Level.setBlock は、LevelChunk.setBlockState(古いブロックの affectNeighborsAfterRemoval → 新しいブロックの onPlace)のあと、
// flags&1 なら隣へ neighborChanged、flags&16==0 なら隣へ updateShape を出す。これらは CollectingNeighborUpdater に積まれ、
// 更新の最中に出た更新は「いまの1手」が終わってから(積んだ順に)深さ優先で処理される。

const (
	flagUpdateNeighbors = 1
	flagUpdateClients   = 2
	flagKnownShape      = 16
	flagSuppressDrops   = 32
	flagMovedByPiston   = 64
)

// 近隣更新の順(Direction の UPDATE_ORDER と BlockBehaviour の UPDATE_SHAPE_ORDER)
var (
	updateOrder      = [6]int{West, East, Down, Up, North, South}
	updateShapeOrder = [6]int{West, East, North, South, Down, Up}
)

type nkind int

const (
	nkShape  nkind = iota // updateShape 1回
	nkSimple              // 1か所の neighborChanged
	nkMulti               // 6方向の neighborChanged(1手ずつ)
)

type nupd struct {
	kind   nkind
	pos    [3]int // nkShape: 更新されるブロックの場所 / nkSimple: 知らされるブロック / nkMulti: 変わったブロックの場所
	from   [3]int // nkShape: 変わったブロックの場所 / nkSimple: 変わった場所
	dir    int    // nkShape: pos から見た、変わった隣の向き
	nstate uint16 // nkShape: 積んだときの、変わったブロックの状態
	flags  int
	rec    int
	skip   int    // nkMulti: 飛ばす向き(-1 なら無し)
	block  string // 変わったブロック(neighborChanged に渡る sourceBlock)
	idx    int
}

const maxRecursion = 512

// addAndRun は CollectingNeighborUpdater.addAndRun。
func (cx *ctx) addAndRun(u *nupd) {
	running := cx.ncount > 0
	cx.ncount++
	if running {
		cx.nadded = append(cx.nadded, u)
		return
	}
	cx.nstack = append(cx.nstack, u)
	cx.runUpdates()
}

func (cx *ctx) runUpdates() {
	for len(cx.nstack) > 0 || len(cx.nadded) > 0 {
		for i := len(cx.nadded) - 1; i >= 0; i-- {
			cx.nstack = append(cx.nstack, cx.nadded[i])
		}
		cx.nadded = cx.nadded[:0]
		top := cx.nstack[len(cx.nstack)-1]
		for len(cx.nadded) == 0 {
			if !cx.runNext(top) {
				cx.nstack = cx.nstack[:len(cx.nstack)-1]
				break
			}
		}
	}
	cx.nstack = cx.nstack[:0]
	cx.nadded = cx.nadded[:0]
	cx.ncount = 0
}

func (cx *ctx) runNext(u *nupd) bool {
	switch u.kind {
	case nkShape:
		cx.executeShapeUpdate(u)
		return false
	case nkSimple:
		cx.neighborChanged(u.pos, u.from, u.block)
		return false
	default:
		if u.idx >= len(updateOrder) {
			return false
		}
		d := updateOrder[u.idx]
		u.idx++
		if d != u.skip {
			cx.neighborChanged(rel(u.pos, d), u.pos, u.block)
		}
		return u.idx < len(updateOrder)
	}
}

// updateNeighborsAt は Level.updateNeighborsAt(pos, block):6方向に neighborChanged。
func (cx *ctx) updateNeighborsAt(pos [3]int, block string) {
	cx.addAndRun(&nupd{kind: nkMulti, pos: pos, skip: -1, block: block})
}

// updateNeighborsAtExceptFromFacing は、skip の向きを除く。
func (cx *ctx) updateNeighborsAtExceptFromFacing(pos [3]int, block string, skip int) {
	cx.addAndRun(&nupd{kind: nkMulti, pos: pos, skip: skip, block: block})
}

// neighborChangedAt は Level.neighborChanged(pos, block):1か所。
func (cx *ctx) neighborChangedAt(pos, from [3]int, block string) {
	cx.addAndRun(&nupd{kind: nkSimple, pos: pos, from: from, block: block})
}

// updateNeighbourShapes は BlockState.updateNeighbourShapes:6方向に updateShape を積む。
func (cx *ctx) updateNeighbourShapes(pos [3]int, flags, rec int) {
	state := cx.w.at(pos)
	for _, d := range updateShapeOrder {
		np := rel(pos, d)
		cx.addAndRun(&nupd{kind: nkShape, pos: np, from: pos, dir: Opposite(d), nstate: state, flags: flags, rec: rec})
	}
}

// executeShapeUpdate は NeighborUpdater.executeShapeUpdate と Block.updateOrDestroy。
func (cx *ctx) executeShapeUpdate(u *nupd) {
	s := cx.w.at(u.pos)
	if u.flags&128 != 0 && bname(s) == "redstone_wire" {
		return
	}
	r := cx.shape(s, u.dir, u.nstate, u.pos, u.from)
	if r.FluidTick {
		cx.fluidTicks = append(cx.fluidTicks, u.pos)
	}
	if r.LiquidTick {
		cx.liquidTick(u.pos, s)
	}
	if r.BlockTick > 0 {
		cx.blockTicks = append(cx.blockTicks, Tick{X: u.pos[0], Y: u.pos[1], Z: u.pos[2], Delay: r.BlockTick, Block: bname(s)})
	}
	if r.State == s {
		return
	}
	if isAir(r.State) || (st(r.State).Liquid && !st(s).Liquid) {
		// destroyBlock:水を含んでいたなら水が残る。flags=3
		cx.setBlock(u.pos, r.State, flagUpdateNeighbors|flagUpdateClients, u.rec)
		return
	}
	cx.setBlock(u.pos, r.State, u.flags&^flagSuppressDrops, u.rec)
}

// setBlock は Level.setBlock(pos, state, flags, recursionLeft)。
func (cx *ctx) setBlock(pos [3]int, s uint16, flags, rec int) bool {
	old := cx.w.at(pos)
	if old == s {
		return false
	}
	cx.w.set(pos[0], pos[1], pos[2], s)
	if bname(old) != bname(s) {
		if bname(old) == "moving_piston" {
			cx.removeMoving(pos) // ブロックが変わるとブロックエンティティも消える
		}
		cx.affectNeighborsAfterRemoval(pos, old, flags&flagMovedByPiston != 0)
	}
	if cx.w.at(pos) == s || bname(cx.w.at(pos)) == bname(s) {
		cx.onPlace(pos, s, old, flags&flagMovedByPiston != 0)
	}
	if cx.w.at(pos) != s {
		// 置いたあとの処理でさらに置き換わった(溶岩が固まるなど):Level.markAndNotifyBlock は通知を出さない
		return true
	}
	cx.markAndNotify(pos, old, s, flags, rec)
	return true
}

func (cx *ctx) markAndNotify(pos [3]int, old, s uint16, flags, rec int) {
	if flags&flagUpdateNeighbors != 0 {
		cx.updateNeighborsAt(pos, bname(old))
		if hasAnalogOutputSignal(s) {
			cx.updateNeighbourForOutputSignal(pos, bname(s))
		}
	}
	if flags&flagKnownShape == 0 && rec > 0 {
		i := flags &^ (flagUpdateNeighbors | flagSuppressDrops) // flags & -34
		cx.updateIndirectNeighbourShapes(old, pos, i, rec-1)
		cx.updateNeighbourShapes(pos, i, rec-1)
		cx.updateIndirectNeighbourShapes(cx.w.at(pos), pos, i, rec-1)
	}
}

// setBlockAndUpdate は Level.setBlockAndUpdate(pos, state) = setBlock(pos, state, 3)。
func (cx *ctx) setBlockAndUpdate(pos [3]int, s uint16) bool {
	return cx.setBlock(pos, s, flagUpdateNeighbors|flagUpdateClients, maxRecursion)
}

// settle は、いま pos に s がある(すでに cx.w に置いた)として、そのあとの通知を出す。
func (cx *ctx) settle(pos [3]int, old, s uint16, flags int) {
	if bname(old) != bname(s) {
		cx.affectNeighborsAfterRemoval(pos, old, false)
	}
	cx.onPlace(pos, s, old, false)
	cx.markAndNotify(pos, old, s, flags, maxRecursion)
}

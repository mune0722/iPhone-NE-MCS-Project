package placement

import "sort"

// ピストン(PistonBaseBlock・PistonHeadBlock・MovingPistonBlock・PistonStructureResolver・PistonMovingBlockEntity)の移植。

// 高さの範囲(オーバーワールド。Level.getMinY / getMaxY)。
const (
	worldMinY = -64
	worldMaxY = 319
)

// BlockEvent は ServerLevel.blockEvent で積まれる BlockEventData。
type BlockEvent struct {
	Pos   [3]int
	Block string
	Type  int
	Data  int
}

// MovingPiston は PistonMovingBlockEntity。
type MovingPiston struct {
	Pos        [3]int
	Moved      uint16 // movedState:動かしているブロック(押し出し中のピストンの腕なら piston_head)
	Dir        int    // direction
	Extending  bool
	Source     bool // isSourcePiston:ピストン本体(縮むときの腕)のもの
	Progress   float32
	ProgressO  float32
	LastTicked int64
	removed    bool
}

// PushDirection は getPushDirection。
func (m *MovingPiston) PushDirection() int {
	if m.Extending {
		return m.Dir
	}
	return Opposite(m.Dir)
}

// GetProgress は getProgress(partialTicks)。
func (m *MovingPiston) GetProgress(partial float32) float32 {
	if partial > 1 {
		partial = 1
	}
	return m.ProgressO + (m.Progress-m.ProgressO)*partial
}

// Removed はブロックエンティティがもう無いか。
func (m *MovingPiston) Removed() bool { return m.removed }

type levelStater interface{ LevelState() *LevelState }

// lvl はレベルごとの状態。ティックの操作は ls を持つ。ないときは World が持っていればそれを、無ければ空のもの。
func (cx *ctx) lvl() *LevelState {
	if cx.ls != nil {
		return cx.ls
	}
	if l, ok := cx.w.base.(levelStater); ok {
		if ls := l.LevelState(); ls != nil {
			return ls
		}
	}
	if cx.scratch == nil {
		cx.scratch = &LevelState{}
	}
	return cx.scratch
}

// blockEvent は Level.blockEvent(pos, block, type, data)。
func (cx *ctx) blockEvent(pos [3]int, block string, t, d int) {
	cx.events = append(cx.events, BlockEvent{pos, block, t, d})
}

func (cx *ctx) movingAt(pos [3]int) *MovingPiston {
	return cx.lvl().Moving[pos]
}

// setMoving は Level.setBlockEntity(PistonMovingBlockEntity)。前のものがあれば置き換わる。
func (cx *ctx) setMoving(m *MovingPiston) {
	ls := cx.lvl()
	if ls.Moving == nil {
		ls.Moving = map[[3]int]*MovingPiston{}
	}
	if old := ls.Moving[m.Pos]; old != nil {
		old.removed = true
	}
	ls.Moving[m.Pos] = m
	ls.Order = append(ls.Order, m)
	cx.newMoving = append(cx.newMoving, m)
}

// removeMoving は Level.removeBlockEntity(pos)。
func (cx *ctx) removeMoving(pos [3]int) {
	ls := cx.lvl()
	if m := ls.Moving[pos]; m != nil {
		m.removed = true
		delete(ls.Moving, pos)
	}
}

func airState() uint16 { s, _ := defaultOf("air"); return s }

// removeBlock は Level.removeBlock(pos, movedByPiston):液体が残るなら液体に置き換える(flags = 3、動かされたなら 64 も)。
func (cx *ctx) removeBlock(pos [3]int, moved bool) bool {
	f := flagUpdateNeighbors | flagUpdateClients
	if moved {
		f |= flagMovedByPiston
	}
	return cx.setBlock(pos, LegacyBlock(cx.w.at(pos)), f, maxRecursion)
}

// pistonPushable は PistonBaseBlock.isPushable(state, level, pos, direction, destroyBlocks, connectionDirection)。
// ワールドボーダーは見ない(バニラの既定は十分に広い)。
func pistonPushable(s uint16, pos [3]int, dir int, destroy bool, conn int) bool {
	if pos[1] < worldMinY || pos[1] > worldMaxY {
		return false
	}
	if isAir(s) {
		return true
	}
	if dir == Down && pos[1] == worldMinY {
		return false
	}
	if dir == Up && pos[1] == worldMaxY {
		return false
	}
	name := bname(s)
	if name != "piston" && name != "sticky_piston" {
		if st(s).Hardness == -1 {
			return false
		}
		switch st(s).Push {
		case "immoveable":
			return false
		case "popped":
			return destroy
		case "push":
			return dir == conn
		}
	} else if prop(s, "extended") == "true" {
		return false
	}
	return !st(s).BlockEntity
}

func isStickyBlock(s uint16) bool { n := bname(s); return n == "slime_block" || n == "honey_block" }

func canStickToEachOther(a, b uint16) bool {
	na, nb := bname(a), bname(b)
	if na == "honey_block" && nb == "slime_block" {
		return false
	}
	if na == "slime_block" && nb == "honey_block" {
		return false
	}
	return isStickyBlock(a) || isStickyBlock(b)
}

const pistonMaxPush = 12

// pistonResolver は PistonStructureResolver。
type pistonResolver struct {
	cx        *ctx
	pistonPos [3]int
	extending bool
	startPos  [3]int
	pushDir   int
	pistonDir int
	toPush    [][3]int
	toDestroy [][3]int
}

func (cx *ctx) newResolver(pos [3]int, dir int, extending bool) *pistonResolver {
	r := &pistonResolver{cx: cx, pistonPos: pos, pistonDir: dir, extending: extending}
	if extending {
		r.pushDir = dir
		r.startPos = rel(pos, dir)
	} else {
		r.pushDir = Opposite(dir)
		p := pos
		for i := 0; i < 2; i++ {
			p = rel(p, dir)
		}
		r.startPos = p
	}
	return r
}

func (r *pistonResolver) indexOf(p [3]int) int {
	for i, q := range r.toPush {
		if q == p {
			return i
		}
	}
	return -1
}

func (r *pistonResolver) resolve() bool {
	r.toPush = r.toPush[:0]
	r.toDestroy = r.toDestroy[:0]
	s := r.cx.w.at(r.startPos)
	if !pistonPushable(s, r.startPos, r.pushDir, false, r.pistonDir) {
		if r.extending && st(s).Push == "popped" {
			r.toDestroy = append(r.toDestroy, r.startPos)
			return true
		}
		return false
	}
	if !r.addBlockLine(r.startPos, r.pushDir) {
		return false
	}
	for i := 0; i < len(r.toPush); i++ {
		p := r.toPush[i]
		if isStickyBlock(r.cx.w.at(p)) && !r.addBranchingBlocks(p) {
			return false
		}
	}
	return true
}

func (r *pistonResolver) addBlockLine(pos [3]int, dir int) bool {
	w := r.cx.w
	s := w.at(pos)
	if isAir(s) {
		return true
	}
	if !pistonPushable(s, pos, r.pushDir, false, dir) {
		return true
	}
	if pos == r.pistonPos {
		return true
	}
	if r.indexOf(pos) >= 0 {
		return true
	}
	count := 1
	if count+len(r.toPush) > pistonMaxPush {
		return false
	}
	back := Opposite(r.pushDir)
	for isStickyBlock(s) {
		p := pos
		for i := 0; i < count; i++ {
			p = rel(p, back)
		}
		prev := s
		s = w.at(p)
		if isAir(s) || !canStickToEachOther(prev, s) || !pistonPushable(s, p, r.pushDir, false, back) || p == r.pistonPos {
			break
		}
		count++
		if count+len(r.toPush) > pistonMaxPush {
			return false
		}
	}
	added := 0
	for i := count - 1; i >= 0; i-- {
		p := pos
		for j := 0; j < i; j++ {
			p = rel(p, back)
		}
		r.toPush = append(r.toPush, p)
		added++
	}
	i := 1
	for {
		p := pos
		for j := 0; j < i; j++ {
			p = rel(p, r.pushDir)
		}
		coll := r.indexOf(p)
		if coll > -1 {
			r.reorderListAtCollision(added, coll)
			for j := 0; j <= coll+added; j++ {
				q := r.toPush[j]
				if isStickyBlock(w.at(q)) && !r.addBranchingBlocks(q) {
					return false
				}
			}
			return true
		}
		s = w.at(p)
		if isAir(s) {
			return true
		}
		if !pistonPushable(s, p, r.pushDir, true, r.pushDir) || p == r.pistonPos {
			return false
		}
		if st(s).Push == "popped" {
			r.toDestroy = append(r.toDestroy, p)
			return true
		}
		if len(r.toPush) >= pistonMaxPush {
			return false
		}
		r.toPush = append(r.toPush, p)
		added++
		i++
	}
}

func (r *pistonResolver) reorderListAtCollision(added, coll int) {
	n := len(r.toPush)
	head := append([][3]int(nil), r.toPush[:coll]...)
	last := append([][3]int(nil), r.toPush[n-added:]...)
	mid := append([][3]int(nil), r.toPush[coll:n-added]...)
	r.toPush = r.toPush[:0]
	r.toPush = append(r.toPush, head...)
	r.toPush = append(r.toPush, last...)
	r.toPush = append(r.toPush, mid...)
}

func (r *pistonResolver) addBranchingBlocks(pos [3]int) bool {
	s := r.cx.w.at(pos)
	for d := 0; d < 6; d++ { // Direction.values(): 下・上・北・南・西・東
		if axisOf(d) == axisOf(r.pushDir) {
			continue
		}
		np := rel(pos, d)
		if !canStickToEachOther(r.cx.w.at(np), s) {
			continue
		}
		if !r.addBlockLine(np, d) {
			return false
		}
	}
	return true
}

// pistonNeighborSignal は PistonBaseBlock.getNeighborSignal。
func (cx *ctx) pistonNeighborSignal(pos [3]int, dir int) bool {
	for d := 0; d < 6; d++ {
		if d != dir && cx.hasSignal(rel(pos, d), d) {
			return true
		}
	}
	if cx.hasSignal(pos, Down) {
		return true
	}
	above := rel(pos, Up)
	for d := 0; d < 6; d++ {
		if d != Down && cx.hasSignal(rel(above, d), d) {
			return true
		}
	}
	return false
}

// pistonCheckIfExtend は PistonBaseBlock.checkIfExtend。
func (cx *ctx) pistonCheckIfExtend(pos [3]int, s uint16) {
	dir := dirOf(prop(s, "facing"))
	signal := cx.pistonNeighborSignal(pos, dir)
	extended := prop(s, "extended") == "true"
	if signal && !extended {
		if cx.newResolver(pos, dir, true).resolve() {
			cx.blockEvent(pos, bname(s), 0, dir)
		}
	} else if !signal && extended {
		front := rel(rel(pos, dir), dir)
		fs := cx.w.at(front)
		typ := 1
		if bname(fs) == "moving_piston" && dirOf(prop(fs, "facing")) == dir {
			if m := cx.movingAt(front); m != nil && m.Extending {
				ls := cx.lvl()
				if m.GetProgress(0) < 0.5 || ls.Now == m.LastTicked || ls.Handling {
					typ = 2
				}
			}
		}
		cx.blockEvent(pos, bname(s), typ, dir)
	}
}

func (cx *ctx) pistonOnPlace(pos [3]int, s, old uint16) {
	if bname(old) == bname(s) {
		return
	}
	if cx.movingAt(pos) == nil {
		cx.pistonCheckIfExtend(pos, s)
	}
}

func movingState(dir int, sticky bool) uint16 {
	s, _ := defaultOf("moving_piston")
	s = withDir(s, "facing", dir)
	return with(s, "type", pistonType(sticky))
}

func pistonType(sticky bool) string {
	if sticky {
		return "sticky"
	}
	return "normal"
}

// TriggerEvent は Level.doBlockEvent の中身:pos のブロックが block のときだけ、そのブロックの triggerEvent。成功ならクライアントに知らせる。
func (o *Ops) TriggerEvent(e BlockEvent) bool {
	s := o.cx.w.at(e.Pos)
	if bname(s) != e.Block {
		return false
	}
	switch e.Block {
	case "piston", "sticky_piston":
		return o.cx.pistonTrigger(e.Pos, s, e.Type, e.Data)
	}
	return false
}

// pistonTrigger は PistonBaseBlock.triggerEvent。
func (cx *ctx) pistonTrigger(pos [3]int, s uint16, typ, data int) bool {
	dir := dirOf(prop(s, "facing"))
	sticky := bname(s) == "sticky_piston"
	ext := with(s, "extended", "true")
	signal := cx.pistonNeighborSignal(pos, dir)
	if signal && (typ == 1 || typ == 2) {
		cx.setBlock(pos, ext, flagUpdateClients, maxRecursion)
		return false
	}
	if !signal && typ == 0 {
		return false
	}
	switch typ {
	case 0:
		if !cx.moveBlocks(pos, dir, true, sticky) {
			return false
		}
		cx.setBlock(pos, ext, 67, maxRecursion)
	case 1, 2:
		front := rel(pos, dir)
		if m := cx.movingAt(front); m != nil {
			cx.finalTick(m)
		}
		ms := movingState(dir, sticky)
		cx.setBlock(pos, ms, 276, maxRecursion)
		base, _ := defaultOf(bname(s))
		base = withDir(base, "facing", data&7)
		cx.setMoving(&MovingPiston{Pos: pos, Moved: base, Dir: dir, Extending: false, Source: true})
		cx.updateNeighborsAt(pos, "moving_piston")
		cx.updateNeighbourShapes(pos, 2, maxRecursion)
		if sticky {
			pp := rel(front, dir)
			ps := cx.w.at(pp)
			pulled := false
			if bname(ps) == "moving_piston" {
				if m := cx.movingAt(pp); m != nil && m.Dir == dir && m.Extending {
					cx.finalTick(m)
					pulled = true
				}
			}
			if !pulled {
				pn := bname(ps)
				if typ == 1 && !isAir(ps) && pistonPushable(ps, pp, Opposite(dir), false, dir) &&
					(st(ps).Push == "push_pull" || pn == "piston" || pn == "sticky_piston") {
					cx.moveBlocks(pos, dir, false, sticky)
				} else {
					cx.removeBlock(front, false)
				}
			}
		} else {
			cx.removeBlock(front, false)
		}
	}
	return true
}

// javaHash は BlockPos.hashCode を HashMap の表(16 個)の番号にしたもの。
func javaBucket16(p [3]int) int {
	h := int32((int32(p[1])+int32(p[2])*31)*31 + int32(p[0]))
	h ^= int32(uint32(h) >> 16)
	return int(h & 15)
}

// hashOrder は、最大 12 個(表は 16 のまま)の HashMap<BlockPos, _> の反復順(バケットの番号順、同じバケットでは入れた順)。
func hashOrder(keys [][3]int) [][3]int {
	out := append([][3]int(nil), keys...)
	sort.SliceStable(out, func(i, j int) bool { return javaBucket16(out[i]) < javaBucket16(out[j]) })
	return out
}

// moveBlocks は PistonBaseBlock.moveBlocks。
func (cx *ctx) moveBlocks(pos [3]int, dir int, extending, sticky bool) bool {
	front := rel(pos, dir)
	if !extending && bname(cx.w.at(front)) == "piston_head" {
		cx.setBlock(front, airState(), 276, maxRecursion)
	}
	r := cx.newResolver(pos, dir, extending)
	if !r.resolve() {
		return false
	}
	toPush, toDestroy := r.toPush, r.toDestroy
	states := make([]uint16, len(toPush))
	var keys [][3]int // moved マップのキー(入れた順)
	vals := map[[3]int]uint16{}
	for i, p := range toPush {
		states[i] = cx.w.at(p)
		if _, ok := vals[p]; !ok {
			keys = append(keys, p)
		}
		vals[p] = states[i]
	}
	remove := func(p [3]int) {
		if _, ok := vals[p]; ok {
			delete(vals, p)
			for i, k := range keys {
				if k == p {
					keys = append(keys[:i], keys[i+1:]...)
					break
				}
			}
		}
	}
	arr := make([]uint16, 0, len(toPush)+len(toDestroy))
	d2 := dir
	if !extending {
		d2 = Opposite(dir)
	}
	air := airState()
	for i := len(toDestroy) - 1; i >= 0; i-- {
		p := toDestroy[i]
		s := cx.w.at(p)
		cx.broken = append(cx.broken, Broken{p, s}) // Block.dropResources
		cx.setBlock(p, air, 18, maxRecursion)
		arr = append(arr, s)
	}
	for i := len(toPush) - 1; i >= 0; i-- {
		p := rel(toPush[i], d2)
		s := cx.w.at(toPush[i])
		remove(p)
		ms := movingState(dir, false) // 押されるブロックは既定の type(normal)。sticky になるのは頭と台だけ
		cx.setBlock(p, ms, 324, maxRecursion)
		cx.setMoving(&MovingPiston{Pos: p, Moved: states[i], Dir: dir, Extending: extending})
		arr = append(arr, s)
	}
	if extending {
		head, _ := defaultOf("piston_head")
		head = withDir(head, "facing", dir)
		head = with(head, "type", pistonType(sticky))
		ms := movingState(dir, sticky)
		remove(front)
		cx.setBlock(front, ms, 324, maxRecursion)
		cx.setMoving(&MovingPiston{Pos: front, Moved: head, Dir: dir, Extending: true, Source: true})
	}
	order := hashOrder(keys)
	for _, k := range order {
		cx.setBlock(k, air, 82, maxRecursion)
	}
	for _, k := range order {
		cx.updateIndirectNeighbourShapes(vals[k], k, 2, maxRecursion)
		cx.updateNeighbourShapes(k, 2, maxRecursion)
		cx.updateIndirectNeighbourShapes(air, k, 2, maxRecursion)
	}
	idx := 0
	for i := len(toDestroy) - 1; i >= 0; i-- {
		s := arr[idx]
		idx++
		p := toDestroy[i]
		cx.affectNeighborsAfterRemoval(p, s, false)
		cx.updateIndirectNeighbourShapes(s, p, 2, maxRecursion)
		cx.updateNeighborsAt(p, bname(s))
	}
	for i := len(toPush) - 1; i >= 0; i-- {
		cx.updateNeighborsAt(toPush[i], bname(arr[idx]))
		idx++
	}
	if extending {
		cx.updateNeighborsAt(front, "piston_head")
	}
	return true
}

// updateFromNeighbourShapes は Block.updateFromNeighbourShapes(state, level, pos):6方向の updateShape を順に通した状態。
func (cx *ctx) updateFromNeighbourShapes(s uint16, pos [3]int) uint16 {
	for _, d := range updateShapeOrder {
		np := rel(pos, d)
		r := cx.shape(s, d, cx.w.at(np), pos, np)
		if r.FluidTick {
			cx.fluidTicks = append(cx.fluidTicks, pos)
		}
		if r.LiquidTick {
			cx.liquidTick(pos, s)
		}
		if r.BlockTick > 0 {
			cx.blockTicks = append(cx.blockTicks, Tick{X: pos[0], Y: pos[1], Z: pos[2], Delay: r.BlockTick, Block: bname(s)})
		}
		s = r.State
	}
	return s
}

// finalTick は PistonMovingBlockEntity.finalTick。
func (cx *ctx) finalTick(m *MovingPiston) {
	if m.ProgressO >= 1 {
		return
	}
	m.Progress = 1
	m.ProgressO = m.Progress
	cx.removeMoving(m.Pos)
	if bname(cx.w.at(m.Pos)) == "moving_piston" {
		var s uint16
		if m.Source {
			s = airState()
		} else {
			s = cx.updateFromNeighbourShapes(m.Moved, m.Pos)
		}
		cx.setBlockAndUpdate(m.Pos, s)
		cx.neighborChangedAt(m.Pos, m.Pos, bname(s))
	}
}

// TickMoving は PistonMovingBlockEntity.tick(サーバー側)。エンティティを押す処理は含まない。
func (o *Ops) TickMoving(m *MovingPiston) {
	cx := o.cx
	if m.removed {
		return
	}
	m.LastTicked = cx.lvl().Now
	m.ProgressO = m.Progress
	if m.ProgressO >= 1 {
		cx.removeMoving(m.Pos)
		if bname(cx.w.at(m.Pos)) == "moving_piston" {
			s := cx.updateFromNeighbourShapes(m.Moved, m.Pos)
			if isAir(s) {
				cx.setBlock(m.Pos, m.Moved, 340, maxRecursion)
				cx.updateOrDestroy(m.Moved, s, m.Pos, 3)
			} else {
				if hasProp(s, "waterlogged") && prop(s, "waterlogged") == "true" {
					s = with(s, "waterlogged", "false")
				}
				cx.setBlock(m.Pos, s, 67, maxRecursion)
				cx.neighborChangedAt(m.Pos, m.Pos, bname(s))
			}
		}
		return
	}
	m.Progress += 0.5
	if m.Progress >= 1 {
		m.Progress = 1
	}
}

// updateOrDestroy は Block.updateOrDestroy(old, new, level, pos, flags)。
func (cx *ctx) updateOrDestroy(old, s uint16, pos [3]int, flags int) {
	if old == s {
		return
	}
	if isAir(s) {
		cx.destroyBlock(pos, flags&flagSuppressDrops == 0)
		return
	}
	cx.setBlock(pos, s, flags&^flagSuppressDrops, maxRecursion)
}

// pistonHeadNeighborChanged は PistonHeadBlock.neighborChanged。
func (cx *ctx) pistonHeadNeighborChanged(pos [3]int, s uint16) {
	if cx.canSurvive(s, pos) {
		cx.neighborChangedAt(rel(pos, Opposite(dirOf(prop(s, "facing")))), pos, "piston_head")
	}
}

// pistonHeadFitting は PistonHeadBlock.isFittingBase(head, base)。
func pistonHeadFitting(head, base uint16) bool {
	want := "sticky_piston"
	if prop(head, "type") == "normal" {
		want = "piston"
	}
	return bname(base) == want && prop(base, "extended") == "true" && prop(base, "facing") == prop(head, "facing")
}

// pistonHeadSurvives は PistonHeadBlock.canSurvive。
func (cx *ctx) pistonHeadSurvives(s uint16, pos [3]int) bool {
	b := cx.w.at(rel(pos, Opposite(dirOf(prop(s, "facing")))))
	return pistonHeadFitting(s, b) || (bname(b) == "moving_piston" && prop(b, "facing") == prop(s, "facing"))
}

// pistonHeadRemoved は PistonHeadBlock.affectNeighborsAfterRemoval:根元のピストンも壊す。
func (cx *ctx) pistonHeadRemoved(pos [3]int, old uint16) {
	base := rel(pos, Opposite(dirOf(prop(old, "facing"))))
	if pistonHeadFitting(old, cx.w.at(base)) {
		cx.destroyBlock(base, true)
	}
}

// movingPistonDestroy は MovingPistonBlock.destroy:根元の(伸びた)ピストンを消す。
func (cx *ctx) movingPistonDestroy(s uint16, pos [3]int) {
	b := rel(pos, Opposite(dirOf(prop(s, "facing"))))
	bs := cx.w.at(b)
	if (bname(bs) == "piston" || bname(bs) == "sticky_piston") && prop(bs, "extended") == "true" {
		cx.removeBlock(b, false)
	}
}

// Destroyed は Block.destroy(level, pos, oldState):プレイヤーが壊したあとに呼ばれる。
func (o *Ops) Destroyed(pos [3]int, old uint16) {
	if bname(old) == "moving_piston" {
		o.cx.movingPistonDestroy(old, pos)
	}
}

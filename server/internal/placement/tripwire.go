package placement

// トリップワイヤーフックとトリップワイヤー(TripWireHookBlock・TripWireBlock)。

// scheduleBlockTick は Level.scheduleTick(pos, block, delay)。
func (cx *ctx) scheduleBlockTick(pos [3]int, delay int) { cx.scheduleTick(pos, delay, 0) }

// scheduleTick は Level.scheduleTick(pos, block, delay, priority)。block は pos にいまあるブロック。
func (cx *ctx) scheduleTick(pos [3]int, delay, priority int) {
	cx.blockTicks = append(cx.blockTicks, Tick{X: pos[0], Y: pos[1], Z: pos[2], Delay: delay, Priority: priority, Block: bname(cx.w.at(pos))})
}

// hasScheduledTick は LevelTickAccess.hasScheduledTick(pos, block):この操作の中で予約したもの(と、World が教えてくれる、前から予約済みのもの)。
func (cx *ctx) hasScheduledTick(pos [3]int, block string) bool {
	for _, t := range cx.blockTicks {
		if t.X == pos[0] && t.Y == pos[1] && t.Z == pos[2] && t.Block == block {
			return true
		}
	}
	if tw, ok := cx.w.base.(TickWorld); ok {
		return tw.HasBlockTick(pos[0], pos[1], pos[2], block)
	}
	return false
}

// TickWorld は、予約済みのブロックティックを教えられる World(任意)。
type TickWorld interface {
	HasBlockTick(x, y, z int, block string) bool
}

// tripwireNotifyNeighbors は TripWireHookBlock.notifyNeighbors。
func (cx *ctx) tripwireNotifyNeighbors(pos [3]int, dir int) {
	cx.updateNeighborsAt(pos, "tripwire_hook")
	cx.updateNeighborsAt(rel(pos, Opposite(dir)), "tripwire_hook")
}

// hookCalculateState は TripWireHookBlock.calculateState。wireState は i5 の位置に使う状態(無ければ 0・has=false)。
func (cx *ctx) hookCalculateState(pos [3]int, s uint16, b3, b4 bool, i5 int, wireState uint16, hasWire bool) {
	if !hasProp(s, "facing") {
		return
	}
	facing := dirOf(prop(s, "facing"))
	attached := prop(s, "attached") == "true"
	powered := prop(s, "powered") == "true"
	hookName := bname(s)
	attachedNew := !b3
	poweredNew := false
	dist := 0
	var states [42]uint16
	var have [42]bool
	for i := 1; i < 42; i++ {
		p := pos
		p[0] += Offsets[facing][0] * i
		p[1] += Offsets[facing][1] * i
		p[2] += Offsets[facing][2] * i
		cur := cx.w.at(p)
		if isA(bname(cur), "DiodeBlock") && cx.diodeShouldTurnOn(cur, pos) {
			cx.scheduleTick(pos, 1, 0) // DiodeBlock.setPlacedBy
		}
		if bname(cur) == "tripwire_hook" {
			if dirOf(prop(cur, "facing")) == Opposite(facing) {
				dist = i
			}
			break
		}
		if bname(cur) == "tripwire" || i == i5 {
			if i == i5 && hasWire {
				cur = wireState
			}
			armed := prop(cur, "disarmed") != "true"
			pw := prop(cur, "powered") == "true"
			poweredNew = poweredNew || (armed && pw)
			states[i], have[i] = cur, true
			if i == i5 {
				cx.scheduleBlockTick(pos, 10)
				attachedNew = attachedNew && armed
			}
		} else {
			have[i] = false
			attachedNew = false
		}
	}
	attachedNew = attachedNew && dist > 1
	poweredNew = poweredNew && attachedNew
	base, _ := defaultOf(hookName)
	ns := with(with(base, "attached", boolStr(attachedNew)), "powered", boolStr(poweredNew))
	if dist > 0 {
		op := pos
		op[0] += Offsets[facing][0] * dist
		op[1] += Offsets[facing][1] * dist
		op[2] += Offsets[facing][2] * dist
		opp := Opposite(facing)
		cx.setBlockAndUpdate(op, withDir(ns, "facing", opp))
		cx.tripwireNotifyNeighbors(op, opp)
		if bname(cx.w.at(pos)) != "tripwire_hook" {
			cx.hookOnRemoved(pos, ns)
			return
		}
	}
	if !b3 {
		cx.setBlockAndUpdate(pos, withDir(ns, "facing", facing))
		if b4 {
			cx.tripwireNotifyNeighbors(pos, facing)
		}
	}
	if attached != attachedNew {
		for i := 1; i < dist; i++ {
			p := pos
			p[0] += Offsets[facing][0] * i
			p[1] += Offsets[facing][1] * i
			p[2] += Offsets[facing][2] * i
			if !have[i] {
				continue
			}
			c := bname(cx.w.at(p))
			if c == "tripwire" || c == "tripwire_hook" {
				cx.setBlockAndUpdate(p, with(states[i], "attached", boolStr(attachedNew)))
			}
		}
	}
	_ = powered
}

func (cx *ctx) hookOnRemoved(pos [3]int, s uint16) {
	attached := prop(s, "attached") == "true"
	powered := prop(s, "powered") == "true"
	if attached || powered {
		cx.hookCalculateState(pos, s, true, false, -1, 0, false)
	}
	if powered {
		cx.tripwireNotifyNeighbors(pos, dirOf(prop(s, "facing")))
	}
}

// tripwireUpdateSource は TripWireBlock.updateSource。
func (cx *ctx) tripwireUpdateSource(pos [3]int, s uint16) {
	for _, d := range [2]int{South, West} {
		for i := 1; i < 42; i++ {
			p := pos
			p[0] += Offsets[d][0] * i
			p[1] += Offsets[d][1] * i
			p[2] += Offsets[d][2] * i
			cur := cx.w.at(p)
			if bname(cur) == "tripwire_hook" {
				if dirOf(prop(cur, "facing")) == Opposite(d) {
					cx.hookCalculateState(p, cur, false, true, i, s, true)
				}
				break
			}
			if bname(cur) != "tripwire" {
				break
			}
		}
	}
}

// setPlacedBy は Block.setPlacedBy(BlockItem.place のあとに呼ばれる)。
func (cx *ctx) setPlacedBy(pos [3]int, s uint16) {
	cur := cx.w.at(pos)
	if bname(cur) != bname(s) {
		return
	}
	if bname(cur) == "tripwire_hook" {
		cx.hookCalculateState(pos, cur, false, false, -1, 0, false)
	}
}

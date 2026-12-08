package placement

// ブロックごとの onPlace・affectNeighborsAfterRemoval・neighborChanged・updateIndirectNeighbourShapes。

// onPlace は newState.onPlace(level, pos, oldState, movedByPiston)。
func (cx *ctx) onPlace(pos [3]int, s, old uint16, moved bool) {
	name := bname(s)
	switch {
	case isA(name, "LiquidBlock"):
		// LiquidBlock.onPlace:溶岩が水に触れて固まらなければ、自分の液体ティックを予約する
		if cx.shouldSpreadLiquid(pos, s) {
			cx.liquidTick(pos, s)
		}
	case isA(name, "BaseRailBlock"):
		cx.railOnPlace(pos, s, old, moved)
	case name == "tripwire":
		if bname(old) != name {
			cx.tripwireUpdateSource(pos, s)
		}
	case name == "redstone_wire":
		cx.wireOnPlace(pos, s, old)
	case isA(name, "RedstoneTorchBlock"):
		cx.torchNotifyNeighbors(pos, s)
	case isA(name, "DiodeBlock"):
		cx.diodeUpdateNeighborsInFront(pos, s)
	case isA(name, "PistonBaseBlock"):
		cx.pistonOnPlace(pos, s, old)
	case isA(name, "HopperBlock"):
		// HopperBlock.onPlace:別のブロックから置き換わったときだけ checkPoweredState
		if bname(old) != name {
			cx.hopperCheckPowered(pos, s)
		}
	case name == "tnt":
		// TntBlock.onPlace:別のブロックから置き換わったとき、動力を受けていれば着火して消える
		if bname(old) != name && cx.hasNeighborSignal(pos) && cx.tntPrime(pos) {
			cx.removeBlock(pos, false)
		}
	case name == "frosted_ice":
		// FrostedIceBlock.onPlace:60〜120 tick 後に tick
		cx.scheduleTick(pos, randInt(61)+60, 0)
	case name == "fire":
		cx.fireOnPlace(pos, s, old)
	case isA(name, "FallingBlock"):
		// FallingBlock.onPlace:2 tick 後に落ちるか確かめる(getDelayAfterPlace)
		cx.blockTicks = append(cx.blockTicks, Tick{X: pos[0], Y: pos[1], Z: pos[2], Delay: 2, Block: name})
	case isA(name, "ObserverBlock"):
		if bname(old) != name && isPoweredProp(s) && !cx.hasScheduledTick(pos, name) {
			t := with(s, "powered", "false")
			cx.setBlock(pos, t, 18, maxRecursion)
			cx.observerUpdateNeighborsInFront(pos, t)
		}
	}
}

// affectNeighborsAfterRemoval は oldState.affectNeighborsAfterRemoval(level, pos, movedByPiston)。
func (cx *ctx) affectNeighborsAfterRemoval(pos [3]int, old uint16, moved bool) {
	name := bname(old)
	switch {
	case isA(name, "BaseRailBlock"):
		cx.railRemoved(pos, old, moved)
	case name == "tripwire":
		if !moved {
			cx.tripwireUpdateSource(pos, with(old, "powered", "true"))
		}
	case name == "tripwire_hook":
		if !moved {
			cx.hookOnRemoved(pos, old)
		}
	case name == "redstone_wire":
		if !moved {
			cx.wireRemoved(pos, old)
		}
	case isA(name, "RedstoneTorchBlock"):
		if !moved {
			cx.torchNotifyNeighbors(pos, old)
		}
	case isA(name, "DiodeBlock"):
		if !moved {
			cx.diodeUpdateNeighborsInFront(pos, old)
		}
	case isA(name, "ObserverBlock"):
		if !moved && isPoweredProp(old) && cx.hasScheduledTick(pos, name) {
			cx.observerUpdateNeighborsInFront(pos, with(old, "powered", "false"))
		}
	case isA(name, "PistonHeadBlock"):
		cx.pistonHeadRemoved(pos, old)
	case isA(name, "LeverBlock"), isA(name, "ButtonBlock"):
		if !moved && isPoweredProp(old) {
			cx.leverUpdateNeighbours(pos, old)
		}
	case isA(name, "BasePressurePlateBlock"):
		if !moved && cx.ownSignal(old, pos) > 0 {
			cx.updateNeighborsAt(pos, name)
			cx.updateNeighborsAt(rel(pos, Down), name)
		}
	}
}

// neighborChanged は state.handleNeighborChanged(level, pos, block, orientation, false)。block は変わったブロックの名前。
func (cx *ctx) neighborChanged(pos, from [3]int, block string) {
	s := cx.w.at(pos)
	name := bname(s)
	switch {
	case isA(name, "LiquidBlock"):
		if cx.shouldSpreadLiquid(pos, s) {
			cx.liquidTick(pos, s)
		}
	case isA(name, "BaseRailBlock"):
		cx.railNeighborChanged(pos, s)
	case name == "redstone_wire":
		cx.wireNeighborChanged(pos, s)
	case isA(name, "RedstoneTorchBlock"):
		cx.torchNeighborChanged(pos, s)
	case isA(name, "DiodeBlock"):
		cx.diodeNeighborChanged(pos, s)
	case isA(name, "RedstoneLampBlock"):
		cx.lampNeighborChanged(pos, s)
	case isA(name, "DoorBlock"):
		cx.doorNeighborChanged(pos, s, block)
	case isA(name, "TrapDoorBlock"):
		cx.trapdoorNeighborChanged(pos, s)
	case isA(name, "FenceGateBlock"):
		cx.gateNeighborChanged(pos, s)
	case isA(name, "NoteBlock"):
		cx.noteNeighborChanged(pos, s)
	case isA(name, "DispenserBlock"):
		cx.dispenserNeighborChanged(pos, s)
	case isA(name, "HopperBlock"):
		cx.hopperCheckPowered(pos, s)
	case isA(name, "PistonBaseBlock"):
		cx.pistonCheckIfExtend(pos, s)
	case isA(name, "PistonHeadBlock"):
		cx.pistonHeadNeighborChanged(pos, s)
	case name == "tnt":
		// TntBlock.neighborChanged
		if cx.hasNeighborSignal(pos) && cx.tntPrime(pos) {
			cx.removeBlock(pos, false)
		}
	case name == "frosted_ice":
		// FrostedIceBlock.neighborChanged:変わったのが frosted_ice で、同じ隣が 2 個未満なら melt
		if block == "frosted_ice" && cx.frostedFewerNeighbours(pos, 2) {
			cx.iceMelt(pos)
		}
	}
}

// updateIndirectNeighbourShapes は BlockState.updateIndirectNeighbourShapes。
func (cx *ctx) updateIndirectNeighbourShapes(s uint16, pos [3]int, flags, rec int) {
	if bname(s) == "redstone_wire" {
		cx.wireIndirectShapes(s, pos, flags, rec)
	}
}

// TntRule は ゲームルール tnt_explodes を教えられる World(任意。なければ真)。
type TntRule interface{ TntExplodes() bool }

// tntPrime は TntBlock.prime(level, pos):ゲームルールが偽なら false。真なら着火の要求を積んで true(ブロックの除去は呼び出し側)。
func (cx *ctx) tntPrime(pos [3]int) bool {
	if r, ok := cx.w.base.(TntRule); ok && !r.TntExplodes() {
		return false
	}
	cx.primed = append(cx.primed, pos)
	return true
}

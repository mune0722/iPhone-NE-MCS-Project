package placement

// ブロックごとの onPlace・affectNeighborsAfterRemoval・neighborChanged・updateIndirectNeighbourShapes。

// onPlace は newState.onPlace(level, pos, oldState, movedByPiston)。
func (cx *ctx) onPlace(pos [3]int, s, old uint16, moved bool) {
	name := bname(s)
	switch {
	case isA(name, "BaseRailBlock"):
		cx.railOnPlace(pos, s, old, moved)
	case name == "tripwire":
		if bname(old) != name {
			cx.tripwireUpdateSource(pos, s)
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
	}
}

// neighborChanged は state.handleNeighborChanged(level, pos, block, orientation, false)。from は変わった場所。
func (cx *ctx) neighborChanged(pos, from [3]int) {
	s := cx.w.at(pos)
	name := bname(s)
	switch {
	case isA(name, "BaseRailBlock"):
		cx.railNeighborChanged(pos, s)
	}
}

// updateIndirectNeighbourShapes は BlockState.updateIndirectNeighbourShapes。
func (cx *ctx) updateIndirectNeighbourShapes(s uint16, pos [3]int, flags, rec int) {
}

package placement

// HopperBlock.checkPoweredState:動力を受けていれば enabled=false(Level.setBlock flags 2)。
func (cx *ctx) hopperCheckPowered(pos [3]int, s uint16) {
	enable := !cx.hasNeighborSignal(pos)
	if enable != (prop(s, "enabled") == "true") {
		cx.setBlock(pos, with(s, "enabled", boolStr(enable)), flagUpdateClients, maxRecursion)
	}
}

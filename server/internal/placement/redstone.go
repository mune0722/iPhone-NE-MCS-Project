package placement

// レッドストーン:信号の読み取り(SignalGetter)と、粉・トーチ・リピーター・ランプ・ドアなどの更新。

// directionsAll は Direction.values() の順。
var directionsAll = [6]int{Down, Up, North, South, West, East}

func connectedDirection(s uint16) int {
	switch prop(s, "face") {
	case "ceiling":
		return Down
	case "floor":
		return Up
	}
	return dirOf(prop(s, "facing"))
}

func isPoweredProp(s uint16) bool { return prop(s, "powered") == "true" }

func powerOf(b bool) int {
	if b {
		return 15
	}
	return 0
}

// ownSignal は Block.ownSignal(state, level, pos)。
func (cx *ctx) ownSignal(s uint16, pos [3]int) int {
	name := bname(s)
	switch {
	case isA(name, "PoweredBlock"):
		return 15
	case isA(name, "ButtonBlock"), isA(name, "LeverBlock"), isA(name, "ObserverBlock"), isA(name, "DetectorRailBlock"), isA(name, "TripWireHookBlock"):
		return powerOf(isPoweredProp(s))
	case isA(name, "PressurePlateBlock"):
		return powerOf(isPoweredProp(s))
	case isA(name, "WeightedPressurePlateBlock"), isA(name, "DaylightDetectorBlock"):
		return atoi(prop(s, "power"))
	case isA(name, "DiodeBlock"):
		if isPoweredProp(s) {
			return cx.diodeOutput(s, pos)
		}
		return 0
	case isA(name, "RedstoneTorchBlock"):
		return powerOf(prop(s, "lit") == "true")
	case isA(name, "TargetBlock"):
		return atoi(prop(s, "power"))
	case isA(name, "RedstoneWireBlock"):
		return atoi(prop(s, "power"))
	case isA(name, "LecternBlock"), isA(name, "LightningRodBlock"):
		return powerOf(isPoweredProp(s))
	}
	return 0
}

// diodeOutput は DiodeBlock.getOutputSignal(リピーターは 15。コンパレーターはブロックエンティティの値で、ここでは分からないので 0)。
func (cx *ctx) diodeOutput(s uint16, pos [3]int) int {
	if isA(bname(s), "RepeaterBlock") {
		return 15
	}
	return cx.cmpOutput(pos)
}

// ComparatorWorld は、コンパレーターのブロックエンティティの出力を教えられる World(任意)。
type ComparatorWorld interface {
	ComparatorOutput(x, y, z int) int
}

// blockSignal は BlockState.getSignal(level, pos, dir)。
func (cx *ctx) blockSignal(s uint16, pos [3]int, dir int) int {
	name := bname(s)
	switch {
	case isA(name, "RedstoneWireBlock"):
		if cx.wireNoSignal || dir == Down {
			return 0
		}
		own := atoi(prop(s, "power"))
		if own == 0 {
			return 0
		}
		if dir == Up {
			return own
		}
		t := cx.redstoneState(s, pos, false)
		if prop(t, dirNames[Opposite(dir)]) != "none" {
			return own
		}
		return 0
	case isA(name, "DiodeBlock"), isA(name, "ObserverBlock"):
		if dirOf(prop(s, "facing")) == dir {
			return cx.ownSignal(s, pos)
		}
		return 0
	case isA(name, "RedstoneWallTorchBlock"):
		if dirOf(prop(s, "facing")) != dir {
			return cx.ownSignal(s, pos)
		}
		return 0
	case isA(name, "RedstoneTorchBlock"):
		if dir != Up {
			return cx.ownSignal(s, pos)
		}
		return 0
	}
	return cx.ownSignal(s, pos)
}

// blockDirectSignal は BlockState.getDirectSignal(level, pos, dir)。
func (cx *ctx) blockDirectSignal(s uint16, pos [3]int, dir int) int {
	name := bname(s)
	switch {
	case isA(name, "RedstoneWireBlock"):
		if cx.wireNoSignal {
			return 0
		}
		return cx.blockSignal(s, pos, dir)
	case isA(name, "ButtonBlock"), isA(name, "LeverBlock"):
		if isPoweredProp(s) && connectedDirection(s) == dir {
			return 15
		}
	case isA(name, "BasePressurePlateBlock"):
		if dir == Up {
			return cx.ownSignal(s, pos)
		}
	case isA(name, "DiodeBlock"), isA(name, "ObserverBlock"):
		return cx.blockSignal(s, pos, dir)
	case isA(name, "RedstoneTorchBlock"):
		if dir == Down {
			return cx.blockSignal(s, pos, dir)
		}
	case isA(name, "DetectorRailBlock"):
		if isPoweredProp(s) && dir == Up {
			return 15
		}
	case isA(name, "TrappedChestBlock"):
		if dir == Up {
			return cx.blockSignal(s, pos, dir)
		}
	case isA(name, "TripWireHookBlock"):
		if isPoweredProp(s) && dirOf(prop(s, "facing")) == dir {
			return 15
		}
	case isA(name, "LecternBlock"):
		if dir == Up {
			return cx.blockSignal(s, pos, dir)
		}
	case isA(name, "LightningRodBlock"):
		if isPoweredProp(s) && dirOf(prop(s, "facing")) == dir {
			return 15
		}
	}
	return 0
}

// isSignalSourceState は BlockState.isSignalSource()。
func (cx *ctx) isSignalSourceState(s uint16) bool {
	name := bname(s)
	switch {
	case isA(name, "RedstoneWireBlock"):
		return !cx.wireNoSignal
	case isA(name, "PoweredBlock"), isA(name, "ButtonBlock"), isA(name, "LeverBlock"), isA(name, "BasePressurePlateBlock"),
		isA(name, "DiodeBlock"), isA(name, "ObserverBlock"), isA(name, "RedstoneTorchBlock"), isA(name, "TargetBlock"),
		isA(name, "DaylightDetectorBlock"), isA(name, "DetectorRailBlock"), isA(name, "TrappedChestBlock"),
		isA(name, "TripWireHookBlock"), isA(name, "LecternBlock"), isA(name, "LightningRodBlock"),
		isA(name, "SculkSensorBlock"), isA(name, "JukeboxBlock"):
		return true
	}
	return false
}

func (cx *ctx) getDirectSignal(pos [3]int, dir int) int {
	return cx.blockDirectSignal(cx.w.at(pos), pos, dir)
}

// getDirectSignalTo は SignalGetter.getDirectSignalTo。
func (cx *ctx) getDirectSignalTo(pos [3]int) int {
	i := 0
	for _, d := range [6]int{Down, Up, North, South, West, East} {
		i = max(i, cx.getDirectSignal(rel(pos, d), d))
		if i >= 15 {
			return i
		}
	}
	return i
}

// getSignal は SignalGetter.getSignal(pos, dir)。
func (cx *ctx) getSignal(pos [3]int, dir int) int {
	s := cx.w.at(pos)
	i := cx.blockSignal(s, pos, dir)
	if st(s).Conductor {
		return max(i, cx.getDirectSignalTo(pos))
	}
	return i
}

func (cx *ctx) hasSignal(pos [3]int, dir int) bool { return cx.getSignal(pos, dir) > 0 }

// hasNeighborSignal は SignalGetter.hasNeighborSignal(pos)。
func (cx *ctx) hasNeighborSignal(pos [3]int) bool {
	for _, d := range [6]int{Down, Up, North, South, West, East} {
		if cx.getSignal(rel(pos, d), d) > 0 {
			return true
		}
	}
	return false
}

// getBestNeighborSignal は SignalGetter.getBestNeighborSignal(pos)。
func (cx *ctx) getBestNeighborSignal(pos [3]int) int {
	i := 0
	for _, d := range directionsAll {
		j := cx.getSignal(rel(pos, d), d)
		if j >= 15 {
			return 15
		}
		i = max(i, j)
	}
	return i
}

// getControlInputSignal は SignalGetter.getControlInputSignal(pos, dir, diodeOnly)。
func (cx *ctx) getControlInputSignal(pos [3]int, dir int, diodeOnly bool) int {
	s := cx.w.at(pos)
	if diodeOnly {
		if isA(bname(s), "DiodeBlock") {
			return cx.getDirectSignal(pos, dir)
		}
		return 0
	}
	switch bname(s) {
	case "redstone_block":
		return 15
	case "redstone_wire":
		return atoi(prop(s, "power"))
	}
	if cx.isSignalSourceState(s) {
		return cx.getDirectSignal(pos, dir)
	}
	return 0
}

// ---- 粉 ----

// javaPosHash は BlockPos.hashCode() の HashMap での振り分け(表の大きさ 16)。
func javaBucket(p [3]int) int {
	h := int32((int32(p[1])+int32(p[2])*31)*31 + int32(p[0]))
	h ^= int32(uint32(h) >> 16)
	return int(h & 15)
}

func (cx *ctx) wireBlockSignal(pos [3]int) int {
	cx.wireNoSignal = true
	i := cx.getBestNeighborSignal(pos)
	cx.wireNoSignal = false
	return i
}

func wireSignalOf(s uint16) int {
	if bname(s) == "redstone_wire" {
		return atoi(prop(s, "power"))
	}
	return 0
}

// wireIncoming は RedstoneWireEvaluator.getIncomingWireSignal。
func (cx *ctx) wireIncoming(pos [3]int) int {
	i := 0
	above := cx.w.at(rel(pos, Up))
	for _, d := range horizDirs {
		p := rel(pos, d)
		s := cx.w.at(p)
		i = max(i, wireSignalOf(s))
		if st(s).Conductor && !st(above).Conductor {
			i = max(i, wireSignalOf(cx.w.at(rel(p, Up))))
		} else if !st(s).Conductor {
			i = max(i, wireSignalOf(cx.w.at(rel(p, Down))))
		}
	}
	return max(i-1, 0)
}

// wireUpdatePower は DefaultRedstoneWireEvaluator.updatePowerStrength。
func (cx *ctx) wireUpdatePower(pos [3]int, s uint16) {
	target := cx.wireBlockSignal(pos)
	if target != 15 {
		target = max(target, cx.wireIncoming(pos))
	}
	if atoi(prop(s, "power")) == target {
		return
	}
	if cx.w.at(pos) == s {
		cx.setBlock(pos, with(s, "power", itoa(target)), flagUpdateClients, maxRecursion)
	}
	// HashSet<BlockPos> の反復順(バケット順、同じバケットでは入れた順)
	set := [][3]int{pos}
	for _, d := range directionsAll {
		set = append(set, rel(pos, d))
	}
	var order [][3]int
	for b := 0; b < 16; b++ {
		for _, p := range set {
			if javaBucket(p) == b {
				order = append(order, p)
			}
		}
	}
	for _, p := range order {
		cx.updateNeighborsAt(p, "redstone_wire")
	}
}

func (cx *ctx) wireCheckCornerChangeAt(pos [3]int) {
	if bname(cx.w.at(pos)) != "redstone_wire" {
		return
	}
	cx.updateNeighborsAt(pos, "redstone_wire")
	for _, d := range directionsAll {
		cx.updateNeighborsAt(rel(pos, d), "redstone_wire")
	}
}

func (cx *ctx) wireUpdateNeighborsOfNeighboringWires(pos [3]int) {
	for _, d := range horizDirs {
		cx.wireCheckCornerChangeAt(rel(pos, d))
	}
	for _, d := range horizDirs {
		p := rel(pos, d)
		if st(cx.w.at(p)).Conductor {
			cx.wireCheckCornerChangeAt(rel(p, Up))
		} else {
			cx.wireCheckCornerChangeAt(rel(p, Down))
		}
	}
}

func (cx *ctx) wireOnPlace(pos [3]int, s, old uint16) {
	if bname(old) == "redstone_wire" {
		return
	}
	cx.wireUpdatePower(pos, s)
	for _, d := range [2]int{Up, Down} {
		cx.updateNeighborsAt(rel(pos, d), "redstone_wire")
	}
	cx.wireUpdateNeighborsOfNeighboringWires(pos)
}

func (cx *ctx) wireRemoved(pos [3]int, old uint16) {
	for _, d := range directionsAll {
		cx.updateNeighborsAt(rel(pos, d), "redstone_wire")
	}
	cx.wireUpdatePower(pos, old)
	cx.wireUpdateNeighborsOfNeighboringWires(pos)
}

func (cx *ctx) wireNeighborChanged(pos [3]int, s uint16) {
	if cx.canSurvive(s, pos) {
		cx.wireUpdatePower(pos, s)
		return
	}
	cx.setBlock(pos, LegacyBlock(s), flagUpdateNeighbors|flagUpdateClients, maxRecursion)
}

// updateIndirectNeighbourShapesWire は RedStoneWireBlock.updateIndirectNeighbourShapes。
func (cx *ctx) wireIndirectShapes(s uint16, pos [3]int, flags, rec int) {
	for _, d := range horizDirs {
		if prop(s, dirNames[d]) == "none" {
			continue
		}
		if bname(cx.w.at(rel(pos, d))) == "redstone_wire" {
			continue
		}
		for _, dy := range [2]int{Down, Up} {
			m := rel(rel(pos, d), dy)
			if bname(cx.w.at(m)) != "redstone_wire" {
				continue
			}
			p := rel(m, Opposite(d))
			cx.addAndRun(&nupd{kind: nkShape, pos: m, from: p, dir: Opposite(d), nstate: cx.w.at(p), flags: flags, rec: rec})
		}
	}
}

// ---- トーチ ----

func (cx *ctx) torchNotifyNeighbors(pos [3]int, s uint16) {
	for _, d := range directionsAll {
		cx.updateNeighborsAt(rel(pos, d), bname(s))
	}
}

func (cx *ctx) torchHasNeighborSignal(pos [3]int, s uint16) bool {
	if isA(bname(s), "RedstoneWallTorchBlock") {
		o := Opposite(dirOf(prop(s, "facing")))
		return cx.hasSignal(rel(pos, o), o)
	}
	return cx.hasSignal(rel(pos, Down), Down)
}

func (cx *ctx) torchNeighborChanged(pos [3]int, s uint16) {
	if (prop(s, "lit") == "true") == cx.torchHasNeighborSignal(pos, s) && !cx.willTickThisTick(pos, bname(s)) {
		cx.scheduleTick(pos, 2, 0)
	}
}

func (cx *ctx) willTickThisTick(pos [3]int, block string) bool {
	if tw, ok := cx.w.base.(interface {
		WillTickThisTick(x, y, z int, block string) bool
	}); ok {
		return tw.WillTickThisTick(pos[0], pos[1], pos[2], block)
	}
	return false
}

// ---- リピーター・コンパレーター(DiodeBlock) ----

func diodeDelay(s uint16) int {
	if isA(bname(s), "RepeaterBlock") {
		return atoi(prop(s, "delay")) * 2
	}
	return 2
}

func (cx *ctx) diodeInput(s uint16, pos [3]int) int {
	d := dirOf(prop(s, "facing"))
	p := rel(pos, d)
	i := cx.getSignal(p, d)
	if i < 15 {
		i = max(i, wireSignalOf(cx.w.at(p)))
	}
	if isA(bname(s), "ComparatorBlock") {
		return cx.comparatorInput(s, pos, i)
	}
	return i
}

func (cx *ctx) diodeAlternate(s uint16, pos [3]int) int {
	d := dirOf(prop(s, "facing"))
	cw, ccw := clockwise(d), counterClockwise(d)
	only := isA(bname(s), "RepeaterBlock")
	return max(cx.getControlInputSignal(rel(pos, cw), cw, only), cx.getControlInputSignal(rel(pos, ccw), ccw, only))
}

func (cx *ctx) diodeIsLocked(s uint16, pos [3]int) bool {
	if isA(bname(s), "RepeaterBlock") {
		return cx.diodeAlternate(s, pos) > 0
	}
	return false
}

func (cx *ctx) diodeShouldTurnOn(s uint16, pos [3]int) bool {
	if isA(bname(s), "ComparatorBlock") {
		return cx.comparatorShouldTurnOn(s, pos)
	}
	return cx.diodeInput(s, pos) > 0
}

func (cx *ctx) diodeShouldPrioritize(s uint16, pos [3]int) bool {
	f := dirOf(prop(s, "facing"))
	n := cx.w.at(rel(pos, Opposite(f)))
	return isA(bname(n), "DiodeBlock") && dirOf(prop(n, "facing")) != f
}

func (cx *ctx) diodeUpdateNeighborsInFront(pos [3]int, s uint16) {
	f := dirOf(prop(s, "facing"))
	front := rel(pos, Opposite(f))
	cx.neighborChangedAt(front, pos, bname(s))
	cx.updateNeighborsAtExceptFromFacing(front, bname(s), f)
}

func (cx *ctx) diodeCheckTickOnNeighbor(pos [3]int, s uint16) {
	if isA(bname(s), "ComparatorBlock") {
		cx.comparatorCheckTickOnNeighbor(pos, s)
		return
	}
	if cx.diodeIsLocked(s, pos) {
		return
	}
	if isPoweredProp(s) == cx.diodeShouldTurnOn(s, pos) {
		return
	}
	if cx.willTickThisTick(pos, bname(s)) {
		return
	}
	pr := -1 // HIGH
	if cx.diodeShouldPrioritize(s, pos) {
		pr = -3 // EXTREMELY_HIGH
	} else if isPoweredProp(s) {
		pr = -2 // VERY_HIGH
	}
	cx.scheduleTick(pos, diodeDelay(s), pr)
}

func (cx *ctx) diodeNeighborChanged(pos [3]int, s uint16) {
	if bname(cx.w.at(pos)) != bname(s) {
		return
	}
	if cx.canSurvive(s, pos) {
		cx.diodeCheckTickOnNeighbor(pos, s)
		return
	}
	cx.setBlock(pos, LegacyBlock(s), flagUpdateNeighbors|flagUpdateClients, maxRecursion)
	for _, d := range directionsAll {
		cx.updateNeighborsAt(rel(pos, d), bname(s))
	}
}

// ---- 観察者 ----

func (cx *ctx) observerUpdateNeighborsInFront(pos [3]int, s uint16) {
	f := dirOf(prop(s, "facing"))
	front := rel(pos, Opposite(f))
	cx.neighborChangedAt(front, pos, bname(s))
	cx.updateNeighborsAtExceptFromFacing(front, bname(s), f)
}

// ---- レバー・ボタン・感圧板 ----

func (cx *ctx) leverUpdateNeighbours(pos [3]int, s uint16) {
	cx.updateNeighborsAt(pos, bname(s))
	cx.updateNeighborsAt(rel(pos, Opposite(connectedDirection(s))), bname(s))
}

// ---- 近隣の信号で開閉・点灯するもの ----

func (cx *ctx) lampNeighborChanged(pos [3]int, s uint16) {
	lit := prop(s, "lit") == "true"
	if lit != cx.hasNeighborSignal(pos) {
		if lit {
			cx.scheduleTick(pos, 4, 0)
		} else {
			cx.setBlock(pos, with(s, "lit", boolStr(!lit)), flagUpdateClients, maxRecursion)
		}
	}
}

func (cx *ctx) doorNeighborChanged(pos [3]int, s uint16, block string) {
	other := Up
	if prop(s, "half") != "lower" {
		other = Down
	}
	sig := cx.hasNeighborSignal(pos) || cx.hasNeighborSignal(rel(pos, other))
	if block != bname(s) && sig != isPoweredProp(s) {
		cx.setBlock(pos, with(with(s, "powered", boolStr(sig)), "open", boolStr(sig)), flagUpdateClients, maxRecursion)
		if prop(s, "waterlogged") == "true" {
			cx.fluidTicks = append(cx.fluidTicks, pos)
		}
	}
}

func (cx *ctx) trapdoorNeighborChanged(pos [3]int, s uint16) {
	sig := cx.hasNeighborSignal(pos)
	if sig != isPoweredProp(s) {
		if (prop(s, "open") == "true") != sig {
			s = with(s, "open", boolStr(sig))
		}
		cx.setBlock(pos, with(s, "powered", boolStr(sig)), flagUpdateClients, maxRecursion)
		if prop(s, "waterlogged") == "true" {
			cx.fluidTicks = append(cx.fluidTicks, pos)
		}
	}
}

func (cx *ctx) gateNeighborChanged(pos [3]int, s uint16) {
	sig := cx.hasNeighborSignal(pos)
	if isPoweredProp(s) != sig {
		cx.setBlock(pos, with(with(s, "powered", boolStr(sig)), "open", boolStr(sig)), flagUpdateClients, maxRecursion)
	}
}

func (cx *ctx) noteNeighborChanged(pos [3]int, s uint16) {
	sig := cx.hasNeighborSignal(pos)
	if sig != isPoweredProp(s) {
		cx.setBlock(pos, with(s, "powered", boolStr(sig)), flagUpdateNeighbors|flagUpdateClients, maxRecursion)
	}
}

func (cx *ctx) dispenserNeighborChanged(pos [3]int, s uint16) {
	sig := cx.hasNeighborSignal(pos) || cx.hasNeighborSignal(rel(pos, Up))
	trig := prop(s, "triggered") == "true"
	if sig && !trig {
		cx.scheduleTick(pos, 4, 0)
		cx.setBlock(pos, with(s, "triggered", "true"), flagUpdateClients, maxRecursion)
	} else if !sig && trig {
		cx.setBlock(pos, with(s, "triggered", "false"), flagUpdateClients, maxRecursion)
	}
}

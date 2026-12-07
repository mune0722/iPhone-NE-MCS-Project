package placement

import "strings"

// スケジュールされたブロックティック(Block.tick)の移植。予約の列そのものは internal/ticks。

// Broken は Level.destroyBlock(pos, drop=true) で壊されたブロック(壊す前の状態)。
type Broken struct {
	Pos   [3]int
	State uint16
}

type torchToggle struct {
	pos  [3]int
	when int64
}

// LevelState はレベルごとに持つ状態(RedstoneTorchBlock.RECENT_TOGGLES など)。
type LevelState struct {
	Now     int64 // Level.getGameTime
	toggles []torchToggle
	// Handling は ServerLevel.isHandlingTick:ブロックティック・液体ティック・ランダムティック・ブロックイベントの処理中(エンティティとブロックエンティティの処理中は false)。
	Handling bool
	// Moving は動いているピストンのブロックエンティティ(PistonMovingBlockEntity)。Order はティッカーの登録順。
	Moving map[[3]int]*MovingPiston
	Order  []*MovingPiston
}

// EntityWorld は、エンティティに依存するティック(感圧板・ボタンの矢・トロッコ)のための、World の任意の拡張。
type EntityWorld interface {
	// PlateSignal は BasePressurePlateBlock.getSignalStrength(level, pos) を、block の名前で返す。
	PlateSignal(x, y, z int, block string) int
	// ArrowOnButton はボタンの上に矢があるか(ButtonBlock.checkPressed)。
	ArrowOnButton(x, y, z int) bool
}

// RunBlockTick は ServerLevel.tickBlock(pos, block):pos にあるブロックが block のときだけ、そのティックを処理する。
func RunBlockTick(w World, ls *LevelState, pos [3]int, block string) Result {
	cx := &ctx{w: newOverlay(w), ls: ls}
	s := cx.w.at(pos)
	if bname(s) != block {
		return Result{}
	}
	cx.blockTick(pos, s)
	return cx.result()
}

func (cx *ctx) blockTick(pos [3]int, s uint16) {
	name := bname(s)
	switch {
	case isA(name, "FallingBlock"):
		// FallingBlock.tick:下が空いていて(isFree)、最低の高さ以上なら落ちはじめる
		if fallingIsFree(cx.w.at(rel(pos, Down))) && pos[1] >= worldMinY {
			cx.fall(pos, s)
		}
	case isA(name, "DispenserBlock"):
		// DispenserBlock.tick → dispenseFrom
		cx.dispenses = append(cx.dispenses, pos)
	case name == "fire":
		cx.fireTick(pos, s)
	case name == "open_eyeblossom" || name == "closed_eyeblossom":
		cx.eyeblossomChange(pos, s, true)
	case name == "dried_ghast":
		cx.driedGhastTick(pos, s)
	case isA(name, "RedstoneTorchBlock"):
		cx.torchTick(pos, s)
	case isA(name, "RepeaterBlock"):
		cx.diodeTick(pos, s)
	case isA(name, "ComparatorBlock"):
		cx.comparatorRefresh(pos, s)
	case isA(name, "ObserverBlock"):
		cx.observerTick(pos, s)
	case isA(name, "RedstoneLampBlock"):
		if prop(s, "lit") == "true" && !cx.hasNeighborSignal(pos) {
			cx.setBlock(pos, with(s, "lit", "false"), flagUpdateClients, maxRecursion)
		}
	case name == "tripwire_hook":
		cx.hookCalculateState(pos, s, false, true, -1, 0, false)
	case isA(name, "ButtonBlock"):
		if prop(s, "powered") == "true" {
			cx.buttonCheckPressed(pos, s)
		}
	case isA(name, "BasePressurePlateBlock"):
		if i := cx.ownSignal(s, pos); i > 0 {
			cx.plateCheckPressed(pos, s, i)
		}
	case name == "frosted_ice":
		cx.frostedTick(pos, s)
	case isA(name, "LeavesBlock"):
		cx.setBlockAndUpdate(pos, with(s, "distance", itoa(cx.leafDistance(pos))))
	case isA(name, "ScaffoldingBlock"):
		cx.scaffoldTick(pos, s)
	case isA(name, "FarmlandBlock"):
		if !cx.canSurvive(s, pos) {
			cx.turnToDirt(pos)
		}
	case isA(name, "PathBlock") || isA(name, "DirtPathBlock"):
		cx.turnToDirt(pos)
	case isA(name, "SugarCaneBlock"), isA(name, "CactusBlock"), isA(name, "GrowingPlantBlock"),
		isA(name, "ChorusPlantBlock"), isA(name, "ChorusFlowerBlock"), isA(name, "BambooStalkBlock"):
		if !cx.canSurvive(s, pos) {
			cx.destroyBlock(pos, true)
		}
	}
}

// destroyBlock は Level.destroyBlock(pos, drop):液体を含んでいたなら液体が残る。flags=3。
func (cx *ctx) destroyBlock(pos [3]int, drop bool) bool {
	old := cx.w.at(pos)
	if isAir(old) {
		return false
	}
	if drop {
		cx.broken = append(cx.broken, Broken{pos, old})
	}
	return cx.setBlock(pos, LegacyBlock(old), flagUpdateNeighbors|flagUpdateClients, maxRecursion)
}

func (cx *ctx) turnToDirt(pos [3]int) {
	d, _ := defaultOf("dirt")
	cx.setBlockAndUpdate(pos, d)
}

// RedstoneTorchBlock.isToggledTooFrequently
func (cx *ctx) torchToggledTooFrequently(pos [3]int, add bool) bool {
	if add {
		cx.ls.toggles = append(cx.ls.toggles, torchToggle{pos, cx.ls.Now})
	}
	n := 0
	for _, t := range cx.ls.toggles {
		if t.pos == pos {
			n++
			if n >= 8 {
				return true
			}
		}
	}
	return false
}

// RedstoneTorchBlock.tick
func (cx *ctx) torchTick(pos [3]int, s uint16) {
	has := cx.torchHasNeighborSignal(pos, s)
	for len(cx.ls.toggles) > 0 && cx.ls.Now-cx.ls.toggles[0].when > 60 {
		cx.ls.toggles = cx.ls.toggles[1:]
	}
	if prop(s, "lit") == "true" {
		if has {
			cx.setBlockAndUpdate(pos, with(s, "lit", "false"))
			if cx.torchToggledTooFrequently(pos, true) {
				cx.levelEvent(1502, pos, 0) // 火花と音(焼き切れ)
				cx.scheduleTick(pos, 160, 0)
			}
		}
	} else if !has && !cx.torchToggledTooFrequently(pos, false) {
		cx.setBlockAndUpdate(pos, with(s, "lit", "true"))
	}
}

// DiodeBlock.tick(リピーター)
func (cx *ctx) diodeTick(pos [3]int, s uint16) {
	if cx.diodeIsLocked(s, pos) {
		return
	}
	powered := prop(s, "powered") == "true"
	should := cx.diodeShouldTurnOn(s, pos)
	if powered && !should {
		cx.setBlock(pos, with(s, "powered", "false"), flagUpdateClients, maxRecursion)
	} else if !powered {
		cx.setBlock(pos, with(s, "powered", "true"), flagUpdateClients, maxRecursion)
		if !should {
			cx.scheduleTick(pos, diodeDelay(s), -2) // TickPriority.VERY_HIGH
		}
	}
}

// ObserverBlock.tick
func (cx *ctx) observerTick(pos [3]int, s uint16) {
	if prop(s, "powered") == "true" {
		cx.setBlock(pos, with(s, "powered", "false"), flagUpdateClients, maxRecursion)
	} else {
		cx.setBlock(pos, with(s, "powered", "true"), flagUpdateClients, maxRecursion)
		cx.scheduleTick(pos, 2, 0)
	}
	cx.observerUpdateNeighborsInFront(pos, s)
}

// ButtonBlock.checkPressed(矢で押せるボタンだけ矢を調べる)
func (cx *ctx) buttonCheckPressed(pos [3]int, s uint16) {
	pressed := false
	if buttonArrowActivated(bname(s)) {
		if ew, ok := cx.w.base.(EntityWorld); ok {
			pressed = ew.ArrowOnButton(pos[0], pos[1], pos[2])
		}
	}
	if pressed != (prop(s, "powered") == "true") {
		t := with(s, "powered", boolStr(pressed))
		cx.setBlockAndUpdate(pos, t)
		cx.leverUpdateNeighbours(pos, t)
	}
	if pressed {
		cx.scheduleTick(pos, buttonStay(bname(s)), 0)
	}
}

// BlockSetType.canButtonBeActivatedByArrows:木のボタンだけ。
func buttonArrowActivated(name string) bool {
	return name != "stone_button" && name != "polished_blackstone_button" && !isCopperButton(name)
}

func isCopperButton(name string) bool { return strings.HasSuffix(name, "copper_button") }

// ButtonBlock.ticksToStayPressed:石系は 20、木は 30。
func buttonStay(name string) int {
	if buttonArrowActivated(name) {
		return 30
	}
	return 20
}

// PressurePlateBlock / WeightedPressurePlateBlock.checkPressed(null, ...)
func (cx *ctx) plateCheckPressed(pos [3]int, s uint16, i int) {
	j := 0
	if ew, ok := cx.w.base.(EntityWorld); ok {
		j = ew.PlateSignal(pos[0], pos[1], pos[2], bname(s))
	}
	if i != j {
		t := cx.plateWithSignal(s, j)
		cx.setBlock(pos, t, flagUpdateClients, maxRecursion)
		cx.updateNeighborsAt(pos, bname(s))
		cx.updateNeighborsAt(rel(pos, Down), bname(s))
	}
	if j > 0 {
		cx.scheduleTick(pos, plateDelay(bname(s)), 0)
	}
}

func (cx *ctx) plateWithSignal(s uint16, v int) uint16 {
	if hasProp(s, "power") {
		return with(s, "power", itoa(v))
	}
	return with(s, "powered", boolStr(v > 0))
}

// 感圧板が押されたままのティック数:石・木の板は 20、重量板は 10。
func plateDelay(name string) int {
	if name == "light_weighted_pressure_plate" || name == "heavy_weighted_pressure_plate" {
		return 10
	}
	return 20
}

// ScaffoldingBlock.tick
func (cx *ctx) scaffoldTick(pos [3]int, s uint16) {
	i := scaffoldDistance(cx, pos)
	t := with(s, "distance", itoa(i))
	t = with(t, "bottom", boolStr(i > 0 && !isAs(cx.w.at(rel(pos, Down)), "ScaffoldingBlock")))
	if prop(t, "distance") == "7" {
		if prop(s, "distance") == "7" {
			cx.fall(pos, s) // FallingBlockEntity.fall
		} else {
			cx.destroyBlock(pos, true)
		}
	} else if s != t {
		cx.setBlockAndUpdate(pos, t)
	}
}

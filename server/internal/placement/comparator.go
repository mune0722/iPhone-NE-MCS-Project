package placement

import "math"

// コンパレーター(ComparatorBlock)と、アナログ出力(hasAnalogOutputSignal / getAnalogOutputSignal)。

// CmpOutput はコンパレーターのブロックエンティティ(ComparatorBlockEntity.outputSignal)の更新。
type CmpOutput struct {
	Pos   [3]int
	Value int
}

// BlockEntityWorld は、ブロックエンティティやエンティティの中身に依存するアナログ出力を教えられる World(任意)。
type BlockEntityWorld interface {
	// AnalogOutput は、チェスト・かまど・ホッパー・樽・本棚・ジュークボックスなどの getAnalogOutputSignal(中身から決まるもの)。
	AnalogOutput(x, y, z int, block string) int
	// ItemFrameAnalog は、pos にある、dir の向きに付いた額縁の ItemFrame.getAnalogOutput(無ければ ok=false)。
	ItemFrameAnalog(x, y, z, dir int) (v int, ok bool)
}

// analogBlocks は hasAnalogOutputSignal が true のブロックのクラス。
var analogClasses = []string{
	"AbstractCauldronBlock", "AbstractFurnaceBlock", "BarrelBlock", "BeehiveBlock", "BrewingStandBlock", "CakeBlock",
	"CandleCakeBlock", "ChestBlock", "ChiseledBookShelfBlock", "CommandBlock", "ComparatorBlock", "ComposterBlock",
	"CopperBulbBlock", "CopperGolemStatueBlock", "CrafterBlock", "CreakingHeartBlock", "DecoratedPotBlock",
	"DetectorRailBlock", "DispenserBlock", "EndPortalFrameBlock", "HopperBlock", "JukeboxBlock", "LecternBlock",
	"RespawnAnchorBlock", "SculkSensorBlock", "ShelfBlock", "ShulkerBoxBlock",
}

// hasAnalogOutputSignal は BlockState.hasAnalogOutputSignal。
func hasAnalogOutputSignal(s uint16) bool {
	name := bname(s)
	for _, c := range analogClasses {
		if isA(name, c) {
			return true
		}
	}
	return false
}

// analogOutput は BlockState.getAnalogOutputSignal(level, pos, direction)(状態だけで決まるものは状態から、残りは World に聞く)。
func (cx *ctx) analogOutput(s uint16, pos [3]int) int {
	name := bname(s)
	switch {
	case isA(name, "BeehiveBlock"):
		return atoi(prop(s, "honey_level"))
	case isA(name, "CandleCakeBlock"):
		return (7 - 0) * 2
	case isA(name, "CakeBlock"):
		return (7 - atoi(prop(s, "bites"))) * 2
	case isA(name, "ComposterBlock"), isA(name, "LayeredCauldronBlock"):
		return atoi(prop(s, "level"))
	case isA(name, "LavaCauldronBlock"):
		return 3
	case isA(name, "AbstractCauldronBlock"):
		return 0
	case isA(name, "CopperBulbBlock"):
		if prop(s, "lit") == "true" {
			return 15
		}
		return 0
	case isA(name, "EndPortalFrameBlock"):
		if prop(s, "eye") == "true" {
			return 15
		}
		return 0
	case isA(name, "RespawnAnchorBlock"):
		return int(math.Floor(float64(float32(atoi(prop(s, "charges"))) / 4.0 * 15)))
	case isA(name, "ComparatorBlock"):
		return cx.cmpOutput(pos)
	}
	if bw, ok := cx.w.base.(BlockEntityWorld); ok {
		return bw.AnalogOutput(pos[0], pos[1], pos[2], name)
	}
	return 0
}

// cmpOutput は ComparatorBlock.getOutputSignal(ブロックエンティティの値)。この操作の中での更新を先に見る。
func (cx *ctx) cmpOutput(pos [3]int) int {
	if v, ok := cx.cmp[pos]; ok {
		return v
	}
	if cw, ok := cx.w.base.(ComparatorWorld); ok {
		return cw.ComparatorOutput(pos[0], pos[1], pos[2])
	}
	return 0
}

func (cx *ctx) setCmpOutput(pos [3]int, v int) {
	if cx.cmp == nil {
		cx.cmp = map[[3]int]int{}
	}
	if _, ok := cx.cmp[pos]; !ok {
		cx.cmpLog = append(cx.cmpLog, pos)
	}
	cx.cmp[pos] = v
}

const minInt32 = math.MinInt32

// comparatorInput は ComparatorBlock.getInputSignal(i は DiodeBlock.getInputSignal の値)。
func (cx *ctx) comparatorInput(s uint16, pos [3]int, i int) int {
	d := dirOf(prop(s, "facing"))
	p := rel(pos, d)
	n := cx.w.at(p)
	if hasAnalogOutputSignal(n) {
		return cx.analogOutput(n, p)
	}
	if i < 15 && cx.isRedstoneConductor(n) {
		p2 := rel(p, d)
		n2 := cx.w.at(p2)
		frame := minInt32
		if bw, ok := cx.w.base.(BlockEntityWorld); ok {
			if v, ok := bw.ItemFrameAnalog(p2[0], p2[1], p2[2], d); ok {
				frame = v
			}
		}
		other := minInt32
		if hasAnalogOutputSignal(n2) {
			other = cx.analogOutput(n2, p2)
		}
		if j := max(frame, other); j != minInt32 {
			i = j
		}
	}
	return i
}

// isRedstoneConductor は BlockState.isRedstoneConductor。
func (cx *ctx) isRedstoneConductor(s uint16) bool { return st(s).Conductor }

// calculateOutputSignal は ComparatorBlock.calculateOutputSignal。
func (cx *ctx) comparatorOutputSignal(s uint16, pos [3]int) int {
	i := cx.diodeInput(s, pos)
	if i == 0 {
		return 0
	}
	j := cx.diodeAlternate(s, pos)
	if j > i {
		return 0
	}
	if prop(s, "mode") == "subtract" {
		return i - j
	}
	return i
}

// comparatorShouldTurnOn は ComparatorBlock.shouldTurnOn。
func (cx *ctx) comparatorShouldTurnOn(s uint16, pos [3]int) bool {
	i := cx.diodeInput(s, pos)
	if i == 0 {
		return false
	}
	j := cx.diodeAlternate(s, pos)
	if i > j {
		return true
	}
	return i == j && prop(s, "mode") == "compare"
}

// comparatorCheckTickOnNeighbor は ComparatorBlock.checkTickOnNeighbor。
func (cx *ctx) comparatorCheckTickOnNeighbor(pos [3]int, s uint16) {
	if cx.willTickThisTick(pos, bname(s)) {
		return
	}
	i := cx.comparatorOutputSignal(s, pos)
	j := cx.cmpOutput(pos)
	if i != j || isPoweredProp(s) != cx.comparatorShouldTurnOn(s, pos) {
		pr := 0
		if cx.diodeShouldPrioritize(s, pos) {
			pr = -1 // HIGH
		}
		cx.scheduleTick(pos, 2, pr)
	}
}

// comparatorRefresh は ComparatorBlock.refreshOutputState(tick・モードの切り替えから)。
func (cx *ctx) comparatorRefresh(pos [3]int, s uint16) {
	i := cx.comparatorOutputSignal(s, pos)
	j := cx.cmpOutput(pos)
	cx.setCmpOutput(pos, i)
	if j != i || prop(s, "mode") == "compare" {
		should := cx.comparatorShouldTurnOn(s, pos)
		powered := isPoweredProp(s)
		if powered && !should {
			cx.setBlock(pos, with(s, "powered", "false"), flagUpdateClients, maxRecursion)
		} else if !powered && should {
			cx.setBlock(pos, with(s, "powered", "true"), flagUpdateClients, maxRecursion)
		}
		cx.diodeUpdateNeighborsInFront(pos, s)
	}
}

// updateNeighbourForOutputSignal は Level.updateNeighbourForOutputSignal(pos, block):
// 水平の隣(と、導体ブロックを挟んだ 2 つ先)のコンパレーターに、その場で neighborChanged を出す。
func (cx *ctx) updateNeighbourForOutputSignal(pos [3]int, block string) {
	for _, d := range horizDirs4 {
		p := rel(pos, d)
		n := cx.w.at(p)
		if bname(n) == "comparator" {
			cx.neighborChanged(p, pos, block)
		} else if cx.isRedstoneConductor(n) {
			p = rel(p, d)
			if bname(cx.w.at(p)) == "comparator" {
				cx.neighborChanged(p, pos, block)
			}
		}
	}
}

// Plane.HORIZONTAL の順(北・東・南・西)
var horizDirs4 = [4]int{North, East, South, West}

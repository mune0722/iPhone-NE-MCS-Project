package placement

import "strings"

// ctx は1回の設置の途中経過(バニラの BlockPlaceContext 相当)。
type ctx struct {
	w              *overlay
	c              Click
	item           string
	pos            [3]int // 置く場所
	replaceClicked bool
	hdir           int    // プレイヤーが向いている水平の向き
	looks          [6]int // 向きに近い順(クリックした面の反対を先頭に)
	clicked        [3]int
	fluidTicks     [][3]int
	nstack, nadded []*nupd
	wireNoSignal   bool // RedstoneWireBlock.shouldSignal の否定(粉が信号を出さない間)
	ncount         int
	blockTicks     []Tick
	ls             *LevelState // ティック処理のときだけ(レベルごとの状態)
	broken         []Broken
	falling        []Falling
	liquidTicks    []FluidTick
	cmp            map[[3]int]int // コンパレーターの出力(ブロックエンティティ)の、この操作での更新
	cmpLog         [][3]int
	newMoving      []*MovingPiston
	primed         [][3]int
	levelEvents    []LevelEvent
	sounds         []Sound
	dispenses      [][3]int
	treeGrows      []TreeGrow
	events         []BlockEvent // Level.blockEvent で積んだブロックイベント
	scratch        *LevelState  // ls が無い操作(プレイヤーの設置など)で、World も持っていないときの空の状態
}

func (cx *ctx) cursorY() float64 { return float64(cx.c.Y) + cx.c.CY - float64(cx.pos[1]) } // pos.y からの高さ
func (cx *ctx) cursorX() float64 { return float64(cx.c.X) + cx.c.CX - float64(cx.pos[0]) }
func (cx *ctx) cursorZ() float64 { return float64(cx.c.Z) + cx.c.CZ - float64(cx.pos[2]) }

// canBeReplaced は、いまの状態 s の場所に、このアイテムを置くと置き換えられるか。
func (cx *ctx) canBeReplaced(s uint16) bool {
	name := bname(s)
	same := st(s).Item == cx.item && cx.item != ""
	switch {
	case strings.HasSuffix(name, "_slab") && prop(s, "type") != "double" && same:
		if !cx.replaceClicked {
			return true
		}
		upper := cx.c.CY > 0.5
		f := cx.c.Face
		if prop(s, "type") == "bottom" {
			return f == Up || (upper && isHorizontal(f))
		}
		return f == Down || (!upper && isHorizontal(f))
	case name == "snow":
		// SnowLayerBlock.canBeReplaced:同じアイテムで 8 未満なら、クリックした面が上のときだけ(隣に置くときは常に)。それ以外は 1 層のときだけ
		n := atoi(prop(s, "layers"))
		if same && n < 8 {
			if cx.replaceClicked {
				return cx.c.Face == Up
			}
			return true
		}
		return n == 1
	case strings.HasSuffix(name, "candle") && same:
		return !cx.c.Sneak && atoi(prop(s, "candles")) < 4
	case name == "sea_pickle" && same:
		return !cx.c.Sneak && atoi(prop(s, "pickles")) < 4
	case name == "turtle_egg" && same:
		return !cx.c.Sneak && atoi(prop(s, "eggs")) < 4
	case (name == "pink_petals" || name == "wildflowers") && same:
		return !cx.c.Sneak && atoi(prop(s, "flower_amount")) < 4
	case name == "leaf_litter" && same:
		return !cx.c.Sneak && atoi(prop(s, "segment_amount")) < 4
	case name == "tall_seagrass" || name == "seagrass":
	}
	return st(s).Replaceable && !same
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		n = n*10 + int(c-'0')
	}
	return n
}

// Tick は、そのブロック自身のティックの予約。
type Tick struct {
	X, Y, Z  int
	Delay    int    // 何 tick 後か
	Priority int    // TickPriority(-3 EXTREMELY_HIGH 〜 3 EXTREMELY_LOW。0 が NORMAL)
	Block    string // 予約したブロック
}

// Result は設置や破壊で起こる変化と、予約するティック。
type Result struct {
	Changes    []Change
	FluidTicks [][3]int // 水のティックを予約する場所(水を含むブロック)
	BlockTicks []Tick   // ブロックのティックを予約する場所
	// Broken は destroyBlock(drop=true) で壊したブロック(壊す前の状態)。呼び出し側がドロップを出す。
	Broken []Broken
	// Falling は FallingBlockEntity.fall になる(ブロックはそのまま:エンティティが生まれるときに消える)位置。
	Falling []Falling
	// LiquidTicks は液体ブロック自身の液体ティックの予約(種類は予約した時点のもの。待ち時間は液体の側が次元で決める)。
	LiquidTicks []FluidTick
	// Comparators はコンパレーターのブロックエンティティの出力の更新(変わった順)。
	Comparators []CmpOutput
	// BlockEvents は Level.blockEvent で積まれたブロックイベント(積んだ順)。重複の除去と処理は呼び出し側(ServerLevel.blockEvents)。
	BlockEvents []BlockEvent
	// NewMoving はこの操作で作られた、動くピストンのブロックエンティティ(クライアントに知らせる)。
	NewMoving []*MovingPiston
	// PrimedTnt は TntBlock.prime(火で点いた TNT。ブロックはもう置き換わっている)の位置。
	PrimedTnt [][3]int
	// LevelEvents は Level.levelEvent(type, pos, data) で送る効果(積んだ順)。
	LevelEvents []LevelEvent
	// Sounds は Level.playSound(null, pos, event, BLOCKS, volume, pitch)(ブロックの中心から鳴らす。積んだ順)。
	Sounds []Sound
	// Dispenses は DispenserBlock.tick で呼ばれた dispenseFrom(中身の処理は呼び出し側。ドロッパーも同じ)。
	Dispenses [][3]int
	// TreeGrows は SaplingBlock.advanceTree(stage 1 の苗木が木になろうとした位置と、そのときの状態)。生成は呼び出し側。
	TreeGrows []TreeGrow
}

// TreeGrow は苗木の成長の要求。
type TreeGrow struct {
	Pos   [3]int
	State uint16
}

// Sound は Level.playSound の引数(SoundSource は BLOCKS)。
type Sound struct {
	Name          string
	Pos           [3]int
	Volume, Pitch float32
}

// LevelEvent は Level.levelEvent の引数。
type LevelEvent struct {
	Type int32
	Pos  [3]int
	Data int32
}

// Place は click の結果起こる変化を返す。置けなければ nil。
func Place(w World, c Click) []Change { return PlaceResult(w, c).Changes }

// PlaceResult は Place に、予約するティックも付けたもの。
func PlaceResult(w World, c Click) Result {
	var none Result
	blocks := itemBlocks[c.Item]
	if len(blocks) == 0 {
		return none
	}
	if c.NoGameMaster {
		for _, b := range blocks {
			if isA(b, "CommandBlock") || isA(b, "StructureBlock") || isA(b, "JigsawBlock") || isA(b, "TestBlock") || isA(b, "TestInstanceBlock") {
				return none
			}
		}
	}
	cx := &ctx{w: newOverlay(w), c: c, item: c.Item, clicked: [3]int{c.X, c.Y, c.Z}}
	cx.hdir = HFacing(c.Yaw)
	cx.replaceClicked = true
	cx.replaceClicked = cx.canBeReplaced(cx.w.at(cx.clicked))
	cx.pos = cx.clicked
	if !cx.replaceClicked {
		cx.pos = rel(cx.clicked, c.Face)
	}
	cx.looks = OrderedByNearest(c.Yaw, c.Pitch)
	if !cx.replaceClicked {
		o := Opposite(c.Face)
		i := 0
		for i < 6 && cx.looks[i] != o {
			i++
		}
		if i > 0 {
			copy(cx.looks[1:i+1], cx.looks[0:i])
			cx.looks[0] = o
		}
	}
	old := cx.w.at(cx.pos)
	if !cx.replaceClicked && !cx.canBeReplaced(old) {
		return none
	}
	s, ok := cx.stateFor(blocks)
	if !ok {
		return none
	}
	if powderConcrete(bname(s)) != "" && cx.concreteShouldSolidify(cx.pos, old) {
		s, _ = defaultOf(powderConcrete(bname(s))) // ConcretePowderBlock.getStateForPlacement:水に触れていたらコンクリート
	}
	if hasProp(s, "waterlogged") && prop(s, "type") != "double" {
		s = with(s, "waterlogged", boolStr(isWaterSource(old)))
	}
	if !cx.canSurvive(s, cx.pos) {
		return none
	}
	cx.w.set(cx.pos[0], cx.pos[1], cx.pos[2], s)
	cx.placeExtra(s)
	cx.settle(cx.pos, old, s, flagUpdateNeighbors|flagUpdateClients|8)
	cx.setPlacedBy(cx.pos, s)
	return cx.result()
}

func (cx *ctx) result() Result {
	var out []Change
	for _, k := range cx.w.log {
		out = append(out, Change{k[0], k[1], k[2], cx.w.m[k]})
	}
	return Result{Changes: out, FluidTicks: cx.fluidTicks, BlockTicks: cx.blockTicks, Broken: cx.broken, Falling: cx.falling, LiquidTicks: cx.liquidTicks, Comparators: cx.cmpResult(), BlockEvents: cx.events, NewMoving: cx.newMoving, PrimedTnt: cx.primed, LevelEvents: cx.levelEvents, Sounds: cx.sounds, Dispenses: cx.dispenses, TreeGrows: cx.treeGrows}
}

// Settle は、pos のブロックが(プレイヤーの破壊・コマンド・流体などで)変わったあとの、まわりの形の更新。
// w は変わったあとの世界。バニラの Level.updateNeighbourShapes と同じ順で、連鎖して、変わるところの最終の状態を返す。
func Settle(w World, pos [3]int) Result {
	return SettleFrom(w, pos, w.Get(pos[0], pos[1], pos[2]))
}

// SettleFrom は、pos のブロックが old から変わったあと(w は変わったあとの世界)の通知を出す。
// 古いブロックの後始末(affectNeighborsAfterRemoval)・新しいブロックの onPlace・隣への neighborChanged と updateShape まで。
func SettleFrom(w World, pos [3]int, old uint16) Result {
	cx := &ctx{w: newOverlay(w)}
	cx.settle(pos, old, cx.w.at(pos), flagUpdateNeighbors|flagUpdateClients)
	return cx.result()
}

// UpdateShape は Block.updateShape 1回分:pos にあるブロックの、dir の向きの隣が変わったときの結果。
func UpdateShape(w World, pos [3]int, dir int) ShapeResult {
	cx := &ctx{w: newOverlay(w)}
	np := rel(pos, dir)
	return cx.shape(cx.w.at(pos), dir, cx.w.at(np), pos, np)
}

func (cx *ctx) cmpResult() []CmpOutput {
	var out []CmpOutput
	for _, k := range cx.cmpLog {
		out = append(out, CmpOutput{k, cx.cmp[k]})
	}
	return out
}

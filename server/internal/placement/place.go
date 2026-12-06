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
	blockTicks     []Tick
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
	X, Y, Z int
	Delay   int // 何 tick 後か
}

// Result は設置や破壊で起こる変化と、予約するティック。
type Result struct {
	Changes    []Change
	FluidTicks [][3]int // 水のティックを予約する場所(水を含むブロック)
	BlockTicks []Tick   // ブロックのティックを予約する場所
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
	if hasProp(s, "waterlogged") && prop(s, "type") != "double" {
		s = with(s, "waterlogged", boolStr(isWaterSource(old)))
	}
	if !cx.canSurvive(s, cx.pos) {
		return none
	}
	cx.w.set(cx.pos[0], cx.pos[1], cx.pos[2], s)
	cx.placeExtra(s)
	cx.updateNeighbours(cx.pos, 0)
	return cx.result()
}

// updateNeighbours は、pos の状態が変わったので、まわりの updateShape を呼ぶ(Level.updateNeighbourShapes)。
// 形が変わったブロックは、さらにそのまわりに知らせる。壊れた(空気や水になった)ときも同じ。
func (cx *ctx) updateNeighbours(pos [3]int, depth int) {
	if depth > 64 {
		return
	}
	for _, d := range [6]int{West, East, North, South, Down, Up} {
		np := rel(pos, d)
		n := cx.w.at(np)
		changed := cx.w.at(pos)
		r := cx.shape(n, Opposite(d), changed, np, pos)
		if r.FluidTick {
			cx.fluidTicks = append(cx.fluidTicks, np)
		}
		if r.BlockTick > 0 {
			cx.blockTicks = append(cx.blockTicks, Tick{X: np[0], Y: np[1], Z: np[2], Delay: r.BlockTick})
		}
		if r.State != n {
			cx.w.set(np[0], np[1], np[2], r.State)
			cx.updateNeighbours(np, depth+1)
		}
	}
}

func (cx *ctx) result() Result {
	var out []Change
	for _, k := range cx.w.log {
		out = append(out, Change{k[0], k[1], k[2], cx.w.m[k]})
	}
	return Result{Changes: out, FluidTicks: cx.fluidTicks, BlockTicks: cx.blockTicks}
}

// Settle は、pos のブロックが(プレイヤーの破壊・コマンド・流体などで)変わったあとの、まわりの形の更新。
// w は変わったあとの世界。バニラの Level.updateNeighbourShapes と同じ順で、連鎖して、変わるところの最終の状態を返す。
func Settle(w World, pos [3]int) Result {
	cx := &ctx{w: newOverlay(w)}
	cx.updateNeighbours(pos, 0)
	return cx.result()
}

// UpdateShape は Block.updateShape 1回分:pos にあるブロックの、dir の向きの隣が変わったときの結果。
func UpdateShape(w World, pos [3]int, dir int) ShapeResult {
	cx := &ctx{w: newOverlay(w)}
	np := rel(pos, dir)
	return cx.shape(cx.w.at(pos), dir, cx.w.at(np), pos, np)
}

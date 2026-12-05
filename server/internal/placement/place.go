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
	case name == "snow" && same:
		n := atoi(prop(s, "layers"))
		if n >= 8 {
			return false
		}
		if cx.replaceClicked {
			return cx.c.Face == Up
		}
		return true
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

// Place は click の結果起こる変化を返す。置けなければ nil。
func Place(w World, c Click) []Change {
	blocks := itemBlocks[c.Item]
	if len(blocks) == 0 {
		return nil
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
		return nil
	}
	s, ok := cx.stateFor(blocks)
	if !ok {
		return nil
	}
	if hasProp(s, "waterlogged") && prop(s, "type") != "double" {
		s = with(s, "waterlogged", boolStr(isWaterSource(old)))
	}
	if !cx.canSurvive(s, cx.pos) {
		return nil
	}
	cx.w.set(cx.pos[0], cx.pos[1], cx.pos[2], s)
	cx.placeExtra(s)
	cx.updateNeighbours(cx.pos, 0)
	var out []Change
	for _, k := range cx.w.log {
		out = append(out, Change{k[0], k[1], k[2], cx.w.m[k]})
	}
	return out
}

// updateNeighbours は、pos の状態が変わったので、まわりの updateShape を呼ぶ。
func (cx *ctx) updateNeighbours(pos [3]int, depth int) {
	if depth > 16 {
		return
	}
	for _, d := range [6]int{West, East, North, South, Down, Up} {
		np := rel(pos, d)
		n := cx.w.at(np)
		changed := cx.w.at(pos)
		ns := cx.updateShape(n, Opposite(d), changed, np, pos)
		if ns != n {
			cx.w.set(np[0], np[1], np[2], ns)
			if !isAir(ns) {
				cx.updateNeighbours(np, depth+1)
			}
		}
	}
}

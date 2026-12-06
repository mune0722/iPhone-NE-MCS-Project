package placement

import (
	"math"
	"strings"
)

// 置く向きの決め方(facing など)。ブロック名の末尾か名前で引く。
// 値は: hz=プレイヤーの水平の向き hzo=その反対 face=クリックした面 faceo=その反対 look=向いている方向 looko=その反対
var facingRules = map[string]string{
	"anvil": "cw", "chipped_anvil": "cw", "damaged_anvil": "cw",
	"*_fence_gate": "hz", "*_stairs": "hz", "*_door": "hz", "*_bed": "hz",
	"amethyst_cluster": "face", "large_amethyst_bud": "face", "medium_amethyst_bud": "face", "small_amethyst_bud": "face",
	"barrel": "looko", "*shulker_box": "face",
	"campfire": "hz", "soul_campfire": "hz", "calibrated_sculk_sensor": "hz", "decorated_pot": "hz",
	"dispenser": "looko", "dropper": "looko", "piston": "looko", "sticky_piston": "looko", "observer": "look",
	"end_rod": "face", "*lightning_rod": "face",
}

func dirByRule(cx *ctx, rule string) int {
	switch rule {
	case "hz":
		return cx.hdir
	case "hzo":
		return Opposite(cx.hdir)
	case "face":
		return cx.c.Face
	case "faceo":
		return Opposite(cx.c.Face)
	case "look":
		return OrderedByNearest(cx.c.Yaw, cx.c.Pitch)[0]
	case "looko":
		return Opposite(OrderedByNearest(cx.c.Yaw, cx.c.Pitch)[0])
	case "cw":
		return clockwise(cx.hdir)
	case "ccw":
		return counterClockwise(cx.hdir)
	}
	return cx.hdir
}

func ruleFor(name string) string {
	if r, ok := facingRules[name]; ok {
		return r
	}
	for suf, r := range facingRules {
		if strings.HasPrefix(suf, "*") && strings.HasSuffix(name, suf[1:]) {
			return r
		}
	}
	return "hzo"
}

// wallSuffixes は、壁につくブロック(置く向きを周りとの支えで決める)。
func isWallMount(name string) bool {
	return strings.HasPrefix(name, "wall_") || strings.Contains(name, "_wall_")
}

// stateFor は、アイテムに対応するブロック(複数なら立ち/壁)の置く状態を決める。
func (cx *ctx) stateFor(blocks []string) (uint16, bool) {
	if len(blocks) == 1 {
		return cx.blockState(blocks[0])
	}
	// 立っているものと壁のもの(たいまつ・看板・旗・頭)
	var standing, wall string
	for _, b := range blocks {
		if strings.Contains(b, "wall_") || strings.HasPrefix(b, "wall_") {
			wall = b
		} else {
			standing = b
		}
	}
	if wall == "" || standing == "" {
		return cx.blockState(blocks[0])
	}
	ws, wok := cx.blockState(wall)
	for _, d := range cx.looks {
		if d == Up {
			continue
		}
		var s uint16
		var ok bool
		if d == Down {
			s, ok = cx.blockState(standing)
		} else {
			s, ok = ws, wok
		}
		if ok && cx.canSurvive(s, cx.pos) {
			return s, true
		}
	}
	return 0, false
}

// blockState は1つのブロックの getStateForPlacement 相当。
func (cx *ctx) blockState(name string) (uint16, bool) {
	s, ok := defaultOf(name)
	if !ok {
		return 0, false
	}
	switch {
	case strings.HasSuffix(name, "_stairs"):
		half := "bottom"
		if cx.c.Face == Down || (cx.c.Face != Up && cx.cursorY() > 0.5) {
			half = "top"
		}
		s = withDir(s, "facing", cx.hdir)
		s = with(s, "half", half)
		return with(s, "shape", cx.stairsShape(s, cx.pos)), true
	case strings.HasSuffix(name, "_slab"):
		if sameBlock(cx.w.at(cx.pos), s) {
			return with(s, "type", "double"), true
		}
		t := "top"
		if cx.c.Face != Down && (cx.c.Face == Up || cx.cursorY() <= 0.5) {
			t = "bottom"
		}
		return with(s, "type", t), true
	case strings.HasSuffix(name, "_trapdoor"):
		// TrapDoorBlock.getStateForPlacement: 隣から信号が来ていれば open=powered=true
		if cx.hasNeighborSignal(cx.pos) {
			s = with(with(s, "open", "true"), "powered", "true")
		}
		if !cx.replaceClicked && isHorizontal(cx.c.Face) {
			s = withDir(s, "facing", cx.c.Face)
			if cx.cursorY() > 0.5 {
				return with(s, "half", "top"), true
			}
			return with(s, "half", "bottom"), true
		}
		s = withDir(s, "facing", Opposite(cx.hdir))
		if cx.c.Face == Up {
			return with(s, "half", "bottom"), true
		}
		return with(s, "half", "top"), true
	case strings.HasSuffix(name, "_door"):
		above := rel(cx.pos, Up)
		if !cx.canBeReplaced(cx.w.at(above)) {
			return 0, false
		}
		s = withDir(s, "facing", cx.hdir)
		// DoorBlock.getStateForPlacement: 下か上の段に信号が来ていれば open=powered=true
		sig := boolStr(cx.hasNeighborSignal(cx.pos) || cx.hasNeighborSignal(above))
		s = with(with(s, "open", sig), "powered", sig)
		return with(s, "hinge", cx.doorHinge()), true
	case strings.HasSuffix(name, "_bed"):
		head := rel(cx.pos, cx.hdir)
		if !cx.canBeReplaced(cx.w.at(head)) {
			return 0, false
		}
		s = withDir(s, "facing", cx.hdir)
		return with(s, "part", "foot"), true
	}
	if t, ok, handled := cx.classState(name, s); handled {
		return t, ok
	}
	switch {
	case isWallMount(name) && (strings.HasSuffix(name, "_sign") || strings.HasSuffix(name, "torch") || strings.HasSuffix(name, "banner") || strings.HasSuffix(name, "_head") || strings.HasSuffix(name, "_skull") || strings.HasSuffix(name, "hanging_sign")):
		for _, d := range cx.looks {
			if !isHorizontal(d) {
				continue
			}
			t := withDir(s, "facing", Opposite(d))
			if hasProp(t, "waterlogged") {
				t = with(t, "waterlogged", boolStr(isWaterSource(cx.w.at(cx.pos))))
			}
			if cx.canSurvive(t, cx.pos) {
				return t, true
			}
		}
		return 0, false
	case hasProp(s, "face") && hasProp(s, "facing"):
		for _, d := range cx.looks {
			var t uint16
			if !isHorizontal(d) {
				if d == Up {
					t = with(s, "face", "ceiling")
				} else {
					t = with(s, "face", "floor")
				}
				t = withDir(t, "facing", cx.hdir)
			} else {
				t = with(s, "face", "wall")
				t = withDir(t, "facing", Opposite(d))
			}
			if cx.canSurvive(t, cx.pos) {
				return t, true
			}
		}
		return 0, false
	case name == "snow" || strings.HasSuffix(name, "candle") || name == "sea_pickle" || name == "turtle_egg":
		old := cx.w.at(cx.pos)
		key := map[string]string{"snow": "layers", "sea_pickle": "pickles", "turtle_egg": "eggs"}[name]
		if key == "" {
			key = "candles"
		}
		if sameBlock(old, s) {
			t := with(old, key, itoa(min(atoi(prop(old, key))+1, maxOf(key))))
			return t, true
		}
		return s, true
	case name == "pink_petals" || name == "wildflowers" || name == "leaf_litter":
		key := "flower_amount"
		if name == "leaf_litter" {
			key = "segment_amount"
		}
		old := cx.w.at(cx.pos)
		if sameBlock(old, s) {
			return with(old, key, itoa(min(atoi(prop(old, key))+1, 4))), true
		}
		return withDir(s, "facing", Opposite(cx.hdir)), true
	case strings.HasSuffix(name, "_fence_gate"):
		s = withDir(s, "facing", cx.hdir)
		sig := boolStr(cx.hasNeighborSignal(cx.pos))
		s = with(with(s, "open", sig), "powered", sig)
		inWall := isWall(cx.w.at(rel(cx.pos, clockwise(cx.hdir)))) || isWall(cx.w.at(rel(cx.pos, counterClockwise(cx.hdir))))
		return with(s, "in_wall", boolStr(inWall)), true
	case name == "bell":
		f := cx.c.Face
		if f == Up || f == Down {
			t := withDir(s, "facing", cx.hdir)
			if f == Up {
				return with(t, "attachment", "floor"), true
			}
			return with(t, "attachment", "ceiling"), true
		}
		t := withDir(s, "facing", Opposite(f))
		a, b := rel(cx.pos, f), rel(cx.pos, Opposite(f))
		if sturdy(cx.w.at(a), Opposite(f)) && sturdy(cx.w.at(b), f) {
			return with(t, "attachment", "double_wall"), true
		}
		return with(t, "attachment", "single_wall"), true
	case hasProp(s, "half") && !hasProp(s, "facing") && !hasProp(s, "shape") && !hasProp(s, "hinge"):
		if hasProp(s, "age") && name != "pitcher_crop" {
			return s, true
		}
		if !cx.canBeReplaced(cx.w.at(rel(cx.pos, Up))) {
			return 0, false
		}
		return with(s, "half", "lower"), true
	case strings.HasSuffix(name, "_leaves"):
		return with(s, "persistent", "true"), true
	case name == "rail":
		if cx.hdir == East || cx.hdir == West {
			return with(s, "shape", "east_west"), true
		}
		return s, true
	case name == "powered_rail" || name == "detector_rail" || name == "activator_rail":
		if cx.hdir == East || cx.hdir == West {
			return with(s, "shape", "east_west"), true
		}
		return s, true
	}
	if isFence(s) || isPane(s) || isWall(s) {
		return cx.connectedState(s, cx.pos), true
	}
	if hasProp(s, "axis") && !hasProp(s, "facing") {
		return with(s, "axis", [3]string{"x", "y", "z"}[axisOf(cx.c.Face)]), true
	}
	if hasProp(s, "rotation") {
		if strings.HasSuffix(name, "_head") || strings.HasSuffix(name, "_skull") {
			return with(s, "rotation", itoa(int(math.Floor(float64(cx.c.Yaw*16.0/360.0)+0.5))&15)), true
		}
		return with(s, "rotation", itoa(Rotation16(cx.c.Yaw))), true
	}
	if hasProp(s, "facing") {
		s = withDir(s, "facing", dirByRule(cx, ruleFor(name)))
		if name == "repeater" {
			// RepeaterBlock.getStateForPlacement: 横の信号で固定されるか
			s = with(s, "locked", boolStr(cx.diodeIsLocked(s, cx.pos)))
		}
		return s, true
	}
	if name == "redstone_lamp" {
		return with(s, "lit", boolStr(cx.hasNeighborSignal(cx.pos))), true
	}
	return s, true
}

func maxOf(key string) int {
	switch key {
	case "layers":
		return 8
	}
	return 4
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

func isStairs(s uint16) bool { return strings.HasSuffix(st(s).Block, "_stairs") }

// stairsShape は階段の shape(まわりの階段との角)。
func (cx *ctx) stairsShape(s uint16, pos [3]int) string {
	f := dirOf(prop(s, "facing"))
	half := prop(s, "half")
	n1 := cx.w.at(rel(pos, f))
	if isStairs(n1) && prop(n1, "half") == half {
		d2 := dirOf(prop(n1, "facing"))
		if axisOf(d2) != axisOf(f) && cx.canTakeShape(s, pos, Opposite(d2)) {
			if d2 == counterClockwise(f) {
				return "outer_left"
			}
			return "outer_right"
		}
	}
	n2 := cx.w.at(rel(pos, Opposite(f)))
	if isStairs(n2) && prop(n2, "half") == half {
		d3 := dirOf(prop(n2, "facing"))
		if axisOf(d3) != axisOf(f) && cx.canTakeShape(s, pos, d3) {
			if d3 == counterClockwise(f) {
				return "inner_left"
			}
			return "inner_right"
		}
	}
	return "straight"
}

func (cx *ctx) canTakeShape(s uint16, pos [3]int, d int) bool {
	o := cx.w.at(rel(pos, d))
	return !isStairs(o) || prop(o, "facing") != prop(s, "facing") || prop(o, "half") != prop(s, "half")
}

func (cx *ctx) doorHinge() string {
	dir := cx.hdir
	pos := cx.pos
	above := rel(pos, Up)
	ccw, cwd := counterClockwise(dir), clockwise(dir)
	lp := rel(pos, ccw)
	ls := cx.w.at(lp)
	la := cx.w.at(rel(above, ccw))
	rp := rel(pos, cwd)
	rs := cx.w.at(rp)
	ra := cx.w.at(rel(above, cwd))
	i := 0
	if fullBlock(ls) {
		i--
	}
	if fullBlock(la) {
		i--
	}
	if fullBlock(rs) {
		i++
	}
	if fullBlock(ra) {
		i++
	}
	isDoorLower := func(s uint16) bool {
		return strings.HasSuffix(st(s).Block, "_door") && prop(s, "half") == "lower"
	}
	bl := isDoorLower(ls)
	bl2 := isDoorLower(rs)
	if (!bl || bl2) && i <= 0 {
		if (!bl2 || bl) && i >= 0 {
			j, k := Offsets[dir][0], Offsets[dir][2]
			d := cx.cursorX()
			e := cx.cursorZ()
			if (j < 0 && e < 0.5) || (j > 0 && e > 0.5) || (k < 0 && d > 0.5) || (k > 0 && d < 0.5) {
				return "right"
			}
			return "left"
		}
		return "left"
	}
	return "right"
}

// placeExtra は、2ブロックで1つのもの(ドア・ベッド・背の高い植物)の残りを置く。
func (cx *ctx) placeExtra(s uint16) {
	name := bname(s)
	p := cx.pos
	switch {
	case strings.HasSuffix(name, "_door"):
		u := rel(p, Up)
		cx.w.set(u[0], u[1], u[2], with(s, "half", "upper"))
	case strings.HasSuffix(name, "_bed"):
		h := rel(p, dirOf(prop(s, "facing")))
		cx.w.set(h[0], h[1], h[2], with(s, "part", "head"))
	case hasProp(s, "half") && prop(s, "half") == "lower" && !hasProp(s, "facing"):
		u := rel(p, Up)
		cx.w.set(u[0], u[1], u[2], with(s, "half", "upper"))
	}
}

// Candidates は、facing の決め方の候補ごとの向き(答え合わせで、どの決め方か調べる用)。
func Candidates(c Click) map[string]int {
	cx := &ctx{c: c}
	cx.hdir = HFacing(c.Yaw)
	out := map[string]int{}
	for _, r := range []string{"hz", "hzo", "face", "faceo", "look", "looko", "cw", "ccw"} {
		out[r] = dirByRule(cx, r)
	}
	return out
}

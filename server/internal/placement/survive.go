package placement

import "strings"

func tag(t, name string) bool { return tags[t][name] }

func inTag(t string, s uint16) bool { return tags[t][bname(s)] }

// supportsCenter は、その状態の面 face の真ん中が支えになるか(Block.canSupportCenter)。
func supportsCenter(s uint16, face int) bool {
	if sturdy(s, face) {
		return true
	}
	const lo, hi = 0.4375, 0.5625
	for _, b := range st(s).Collision { // minX,minY,minZ,maxX,maxY,maxZ
		var onPlane bool
		var a1, a2 [2]float64
		switch face {
		case Down:
			onPlane, a1, a2 = b[1] <= 0, [2]float64{b[0], b[3]}, [2]float64{b[2], b[5]}
		case Up:
			onPlane, a1, a2 = b[4] >= 1, [2]float64{b[0], b[3]}, [2]float64{b[2], b[5]}
		case North:
			onPlane, a1, a2 = b[2] <= 0, [2]float64{b[0], b[3]}, [2]float64{b[1], b[4]}
		case South:
			onPlane, a1, a2 = b[5] >= 1, [2]float64{b[0], b[3]}, [2]float64{b[1], b[4]}
		case West:
			onPlane, a1, a2 = b[0] <= 0, [2]float64{b[2], b[5]}, [2]float64{b[1], b[4]}
		case East:
			onPlane, a1, a2 = b[3] >= 1, [2]float64{b[2], b[5]}, [2]float64{b[1], b[4]}
		}
		if onPlane && a1[0] <= lo && a1[1] >= hi && a2[0] <= lo && a2[1] >= hi {
			return true
		}
	}
	return false
}

var torchNames = map[string]bool{"torch": true, "soul_torch": true, "redstone_torch": true, "copper_torch": true}

func isGlassLike(name string) bool { return false }

// canSurvive は、その場所に置いたままでいられるか。
func (cx *ctx) canSurvive(s uint16, pos [3]int) bool {
	name := bname(s)
	w := cx.w
	below := w.at(rel(pos, Down))
	above := w.at(rel(pos, Up))
	_ = above
	switch {
	case torchNames[name]:
		return supportsCenter(below, Up)
	case strings.HasSuffix(name, "wall_torch"):
		f := dirOf(prop(s, "facing"))
		return sturdy(w.at(rel(pos, Opposite(f))), f)
	case strings.HasSuffix(name, "lantern"):
		d := Down
		if prop(s, "hanging") == "true" {
			d = Up
		}
		return supportsCenter(w.at(rel(pos, d)), Opposite(d))
	case strings.HasSuffix(name, "hanging_sign") && !strings.Contains(name, "wall"):
		return supportsCenter(above, Down)
	case strings.HasSuffix(name, "wall_hanging_sign"):
		f := dirOf(prop(s, "facing"))
		for _, d := range []int{clockwise(f), counterClockwise(f)} {
			if sturdy(w.at(rel(pos, d)), Opposite(d)) {
				return true
			}
		}
		return false
	case strings.HasSuffix(name, "wall_head") || strings.HasSuffix(name, "wall_skull"):
		f := dirOf(prop(s, "facing"))
		return !st(w.at(rel(pos, Opposite(f)))).Replaceable
	case strings.HasSuffix(name, "candle"):
		return supportsCenter(below, Up)
	case name == "bell":
		switch prop(s, "attachment") {
		case "floor":
			return supportsCenter(below, Up)
		case "ceiling":
			return supportsCenter(above, Down)
		case "single_wall":
			f := dirOf(prop(s, "facing"))
			return supportsCenter(w.at(rel(pos, f)), Opposite(f))
		}
		return true
	case name == "ladder":
		f := dirOf(prop(s, "facing"))
		return sturdy(w.at(rel(pos, Opposite(f))), f)
	case strings.HasSuffix(name, "_door"):
		if prop(s, "half") == "lower" {
			return sturdy(below, Up)
		}
		return sameBlock(below, s) && prop(below, "half") == "lower"
	case tag("pressure_plates", name):
		return sturdy(below, Up) || supportsCenter(below, Up)
	case name == "repeater" || name == "comparator":
		return sturdy(below, Up)
	case name == "redstone_wire":
		return sturdy(below, Up) || bname(below) == "hopper"
	case tag("rails", name):
		return sturdy(below, Up)
	case tag("wool_carpets", name):
		return !isAir(below)
	case strings.HasSuffix(name, "_button") || name == "lever":
		var d int // つながっている向き
		switch prop(s, "face") {
		case "floor":
			d = Up
		case "ceiling":
			d = Down
		default:
			d = dirOf(prop(s, "facing"))
		}
		return sturdy(w.at(rel(pos, Opposite(d))), d)
	case tag("standing_signs", name):
		return st(below).Solid
	case tag("wall_signs", name):
		f := dirOf(prop(s, "facing"))
		return st(w.at(rel(pos, Opposite(f)))).Solid
	case strings.HasSuffix(name, "_banner") && !strings.Contains(name, "wall"):
		return st(below).Solid
	case strings.HasSuffix(name, "wall_banner"):
		f := dirOf(prop(s, "facing"))
		return st(w.at(rel(pos, Opposite(f)))).Solid
	}
	if t := plantSupport(name); t != "" {
		if strings.HasSuffix(name, "_door") {
			return true
		}
		if hasProp(s, "half") && prop(s, "half") == "upper" {
			return sameBlock(below, s) && prop(below, "half") == "lower"
		}
		return tags[t][bname(below)]
	}
	return true
}

func plantSupport(name string) string {
	switch {
	case name == "short_grass" || name == "fern" || name == "tall_grass" || name == "large_fern" ||
		tag("small_flowers", name) || tag("saplings", name) || tag("flowers", name) && !tag("small_flowers", name):
		return "supports_vegetation"
	case name == "dead_bush" || name == "bush" || name == "firefly_bush" || name == "cactus_flower" && false:
		return "supports_dry_vegetation"
	case tag("crops", name):
		return "supports_crops"
	}
	if _, ok := tags["supports_"+name]; ok {
		return "supports_" + name
	}
	return ""
}

// updateShape は、隣(direction の向き)が変わったときの、このブロックの状態。
func (cx *ctx) updateShape(s uint16, dir int, neighbor uint16, pos, npos [3]int) uint16 {
	if isStairs(s) && isHorizontal(dir) {
		return with(s, "shape", cx.stairsShape(s, pos))
	}
	if isHorizontal(dir) && (isFence(s) || isPane(s)) {
		return with(s, sideProp(dir), boolStr(cx.sideConnects(s, neighbor, dir)))
	}
	if isWall(s) && dir != Down {
		return cx.wallState(s, pos)
	}
	return s
}

func (cx *ctx) sideConnects(s, n uint16, d int) bool {
	if isFence(s) {
		return fenceConnects(s, n, d)
	}
	return paneConnects(n, d)
}

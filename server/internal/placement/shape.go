package placement

import "strings"

var horizDirs = [4]int{North, East, South, West}

func isException(s uint16) bool {
	n := bname(s)
	return tag("leaves", n) || n == "barrier" || n == "carved_pumpkin" || n == "jack_o_lantern" || n == "melon" || n == "pumpkin" || tag("shulker_boxes", n)
}

func isFence(s uint16) bool { return tag("fences", bname(s)) }

func isPane(s uint16) bool {
	n := bname(s)
	return strings.HasSuffix(n, "_pane") || n == "glass_pane" || strings.HasSuffix(n, "iron_bars") || strings.HasSuffix(n, "_bars")
}

func isWall(s uint16) bool { return tag("walls", bname(s)) }

func isGate(s uint16) bool { return strings.HasSuffix(bname(s), "_fence_gate") }

// gateConnects は、フェンスゲートが方向 d の側につながるか(向きの軸が直角か)。
func gateConnects(g uint16, d int) bool {
	return axisOf(dirOf(prop(g, "facing"))) == axisOf(clockwise(d))
}

// fenceConnects は、this がフェンスのとき、d の向きの隣 n につながるか。
func fenceConnects(self, n uint16, d int) bool {
	sturd := sturdy(n, Opposite(d))
	if !isException(n) && sturd {
		return true
	}
	if isFence(n) && tag("wooden_fences", bname(n)) == tag("wooden_fences", bname(self)) {
		return true
	}
	return isGate(n) && gateConnects(n, d)
}

func paneConnects(n uint16, d int) bool {
	return (!isException(n) && sturdy(n, Opposite(d))) || isPane(n) || isWall(n)
}

func wallConnects(n uint16, d int) bool {
	return isWall(n) || (!isException(n) && sturdy(n, Opposite(d))) || isPane(n) || (isGate(n) && gateConnects(n, d))
}

func sideProp(d int) string { return dirNames[d] }

// connectedState は、フェンス・板・壁の4方向のつながりを、まわりから決め直した状態。
func (cx *ctx) connectedState(s uint16, pos [3]int) uint16 {
	switch {
	case isFence(s):
		for _, d := range horizDirs {
			s = with(s, sideProp(d), boolStr(fenceConnects(s, cx.w.at(rel(pos, d)), d)))
		}
	case isPane(s):
		for _, d := range horizDirs {
			s = with(s, sideProp(d), boolStr(paneConnects(cx.w.at(rel(pos, d)), d)))
		}
	case isWall(s):
		return cx.wallState(s, pos)
	}
	return s
}

// boxesOverlap は、ブロック内の箱の集まり a と、箱 t(ブロック内の座標)が重なるか。
func boxesOverlap(boxes [][6]float64, t [6]float64) bool {
	for _, b := range boxes {
		if b[0] < t[3] && b[3] > t[0] && b[1] < t[4] && b[4] > t[1] && b[2] < t[5] && b[5] > t[2] {
			return true
		}
	}
	return false
}

// covers は、箱 t が boxes の合わせたものにすっかり含まれるか(格子で調べる)。
func covers(boxes [][6]float64, t [6]float64) bool {
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			for k := 0; k < 3; k++ {
				x := t[0] + (t[3]-t[0])*(float64(i)+0.5)/3
				y := t[1] + (t[4]-t[1])*(float64(j)+0.5)/3
				z := t[2] + (t[5]-t[2])*(float64(k)+0.5)/3
				in := false
				for _, b := range boxes {
					if x >= b[0] && x <= b[3] && y >= b[1] && y <= b[4] && z >= b[2] && z <= b[5] {
						in = true
						break
					}
				}
				if !in {
					return false
				}
			}
		}
	}
	return true
}

var wallTest = map[int][6]float64{
	North: {0.4375, 0, 0, 0.5625, 1, 0.5625},
	South: {0.4375, 0, 0.4375, 0.5625, 1, 1},
	West:  {0, 0, 0.4375, 0.5625, 1, 0.5625},
	East:  {0.4375, 0, 0.4375, 1, 1, 0.5625},
}
var postTest = [6]float64{0.4375, 0, 0.4375, 0.5625, 1, 0.5625}

func (cx *ctx) wallState(s uint16, pos [3]int) uint16 {
	above := cx.w.at(rel(pos, Up))
	col := st(above).Collision
	side := map[int]string{}
	for _, d := range horizDirs {
		n := cx.w.at(rel(pos, d))
		if !wallConnects(n, d) {
			side[d] = "none"
		} else if boxesOverlap(col, wallTest[d]) {
			side[d] = "tall"
		} else {
			side[d] = "low"
		}
		s = with(s, sideProp(d), side[d])
	}
	// 柱(up)
	up := false
	if isWall(above) && prop(above, "up") == "true" {
		up = true
	} else {
		n, e, so, we := side[North], side[East], side[South], side[West]
		bn, be, bs, bw := n == "none", e == "none", so == "none", we == "none"
		if (bn && bs && bw && be) || bn != bs || bw != be {
			up = true
		} else if (n == "tall" && so == "tall") || (we == "tall" && e == "tall") {
			up = false
		} else {
			up = tag("wall_post_override", bname(above)) || covers(col, postTest)
		}
	}
	return with(s, "up", boolStr(up))
}

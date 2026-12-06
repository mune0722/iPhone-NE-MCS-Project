package placement

import "math"

// Mth.sin / cos と同じ、65536 個の表を引く三角関数(同じ値にそろえるため)。
var sinTable = func() [65536]float32 {
	var t [65536]float32
	for i := range t {
		t[i] = float32(math.Sin(float64(i) / 10430.378350470453))
	}
	return t
}()

// Mth.sin(double) / cos(double)。引数は float から double に広げて渡される。積と 16384.0 の和は融合させない。
func mthSin(f float32) float32 {
	d := float64(f)
	return sinTable[int64(float64(d*10430.378350470453))&0xFFFF]
}

func mthCos(f float32) float32 {
	d := float64(f)
	return sinTable[int64(float64(float64(d*10430.378350470453)+16384.0))&0xFFFF]
}

var horizontal2D = [4]int{South, West, North, East}

// HFacing は、プレイヤーが向いている水平の向き(Direction.fromYRot)。
func HFacing(yaw float32) int {
	return horizontal2D[int(math.Floor(float64(yaw)/90.0+0.5))&3]
}

func isHorizontal(d int) bool { return d >= North }

// axis: 0=x 1=y 2=z
func axisOf(d int) int {
	switch d {
	case Down, Up:
		return 1
	case North, South:
		return 2
	}
	return 0
}

// clockwise は上から見て時計回りに90度(北→東→南→西)。
func clockwise(d int) int {
	switch d {
	case North:
		return East
	case East:
		return South
	case South:
		return West
	case West:
		return North
	}
	return d
}

func counterClockwise(d int) int {
	switch d {
	case North:
		return West
	case West:
		return South
	case South:
		return East
	case East:
		return North
	}
	return d
}

func makeDirs(a, b, c int) [6]int {
	return [6]int{a, b, c, Opposite(c), Opposite(b), Opposite(a)}
}

// OrderedByNearest は、向いている方向に近い順に6方向を並べる(Direction.orderedByNearest)。
func OrderedByNearest(yaw, pitch float32) [6]int {
	f := pitch * float32(0.017453292)
	g := -yaw * float32(0.017453292)
	h := mthSin(f)
	i := mthCos(f)
	j := mthSin(g)
	k := mthCos(g)
	bl := j > 0
	bl2 := h < 0
	bl3 := k > 0
	var l, m, n float32
	if bl {
		l = j
	} else {
		l = -j
	}
	if bl2 {
		m = -h
	} else {
		m = h
	}
	if bl3 {
		n = k
	} else {
		n = -k
	}
	o := l * i
	p := n * i
	dx, dy, dz := West, Down, North
	if bl {
		dx = East
	}
	if bl2 {
		dy = Up
	}
	if bl3 {
		dz = South
	}
	if l > n {
		if m > o {
			return makeDirs(dy, dx, dz)
		}
		if p > m {
			return makeDirs(dx, dz, dy)
		}
		return makeDirs(dx, dy, dz)
	}
	if m > p {
		return makeDirs(dy, dz, dx)
	}
	if o > m {
		return makeDirs(dz, dx, dy)
	}
	return makeDirs(dz, dy, dx)
}

// Rotation16 は看板や頭の向き(0〜15)。
func Rotation16(yaw float32) int {
	return int(math.Floor(float64((180.0+yaw)*16.0/360.0)+0.5)) & 15
}

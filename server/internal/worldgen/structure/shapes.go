package structure

import (
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/placement"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/feature"
)

// 向きの番号は 0=下 1=上 2=北 3=南 4=西 5=東(Direction.get3DDataValue と同じ)。
var shapeDirOff = [6][3]int32{{0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0}}
var shapeDirOpp = [6]int{1, 0, 3, 2, 5, 4}

// Block.UPDATE_SHAPE_ORDER = 西・東・北・南・下・上
var shapeOrder = [6]int{4, 5, 2, 3, 0, 1}

// shapeWorld は placement.World(1 か所だけ状態を差し替えて見せる)。
type shapeWorld struct {
	reg *feature.Region
	at  [3]int32
	s   uint16
	has bool
}

func (w *shapeWorld) Get(x, y, z int) uint16 {
	if w.has && int32(x) == w.at[0] && int32(y) == w.at[1] && int32(z) == w.at[2] {
		return w.s
	}
	return w.reg.State(int32(x), int32(y), int32(z))
}

// updateShapeOf は BlockState.updateShape(s は pos にあるものとして、dir の向きの隣が変わったときの状態)。
func updateShapeOf(reg *feature.Region, s uint16, pos [3]int32, dir int) uint16 {
	w := &shapeWorld{reg: reg, at: pos, s: s, has: true}
	return placement.UpdateShape(w, [3]int{int(pos[0]), int(pos[1]), int(pos[2])}, dir).State
}

// updateFromNeighbourShapes は Block.updateFromNeighbourShapes。
func updateFromNeighbourShapes(reg *feature.Region, s uint16, pos [3]int32) uint16 {
	for _, d := range shapeOrder {
		s = updateShapeOf(reg, s, pos, d)
	}
	return s
}

// updateShapeAtEdge は StructureTemplate.updateShapeAtEdge(置いたブロックの形の縁の面ごとに、内側と外側の両方に updateShape をかける)。
func updateShapeAtEdge(reg *feature.Region, placed [][3]int32) {
	if len(placed) == 0 {
		return
	}
	lo, hi := placed[0], placed[0]
	for _, p := range placed {
		for i := 0; i < 3; i++ {
			lo[i], hi[i] = min(lo[i], p[i]), max(hi[i], p[i])
		}
	}
	sx, sy, sz := hi[0]-lo[0]+1, hi[1]-lo[1]+1, hi[2]-lo[2]+1
	full := make([]bool, int(sx)*int(sy)*int(sz))
	for _, p := range placed {
		full[(int(p[0]-lo[0])*int(sy)+int(p[1]-lo[1]))*int(sz)+int(p[2]-lo[2])] = true
	}
	isFull := func(x, y, z int32) bool {
		if x < 0 || y < 0 || z < 0 || x >= sx || y >= sy || z >= sz {
			return false
		}
		return full[(int(x)*int(sy)+int(y))*int(sz)+int(z)]
	}
	consume := func(d int, x, y, z int32) {
		p := [3]int32{lo[0] + x, lo[1] + y, lo[2] + z}
		q := [3]int32{p[0] + shapeDirOff[d][0], p[1] + shapeDirOff[d][1], p[2] + shapeDirOff[d][2]}
		s1 := reg.State(p[0], p[1], p[2])
		n1 := updateShapeOf(reg, s1, p, d)
		if n1 != s1 {
			reg.SetBlock(p[0], p[1], p[2], n1)
		}
		s2 := reg.State(q[0], q[1], q[2])
		n2 := updateShapeOf(reg, s2, q, shapeDirOpp[d])
		if n2 != s2 {
			reg.SetBlock(q[0], q[1], q[2], n2)
		}
	}
	// DiscreteVoxelShape.forAllFaces: Z 軸(北南)・Y 軸(下上)・X 軸(西東)の順
	type pass struct {
		neg, pos int
		ni, nj   int32
		nk       int32
		at       func(i, j, k int32) (int32, int32, int32)
	}
	passes := []pass{
		{2, 3, sx, sy, sz, func(i, j, k int32) (int32, int32, int32) { return i, j, k }},
		{0, 1, sz, sx, sy, func(i, j, k int32) (int32, int32, int32) { return j, k, i }},
		{4, 5, sy, sz, sx, func(i, j, k int32) (int32, int32, int32) { return k, i, j }},
	}
	for _, ps := range passes {
		for i := int32(0); i < ps.ni; i++ {
			for j := int32(0); j < ps.nj; j++ {
				was := false
				for k := int32(0); k <= ps.nk; k++ {
					cur := false
					if k != ps.nk {
						x, y, z := ps.at(i, j, k)
						cur = isFull(x, y, z)
					}
					if !was && cur {
						x, y, z := ps.at(i, j, k)
						consume(ps.neg, x, y, z)
					} else if was && !cur {
						x, y, z := ps.at(i, j, k-1)
						consume(ps.pos, x, y, z)
					}
					was = cur
				}
			}
		}
	}
}

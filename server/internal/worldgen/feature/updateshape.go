package feature

import (
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
)

// 方向の並び(0..5)= 下,上,北,南,西,東。dirVec / Pos.Rel と同じ。
var oppositeDir = [6]int{dirUp, dirDown, dirSouth, dirNorth, dirEast, dirWest}

// faceFullCollision は Block.isFaceFull(collisionShape, d)(面の断面が単位正方形を覆うか)。
// 正の向きは 0.9999999、負の向きは 1.0E-7 の位置で断面を取る。
func faceFullCollision(st *blockstate.State, d int) bool {
	axis := [6]int{1, 1, 2, 2, 0, 0}[d]
	c := 1.0e-7
	if d == dirUp || d == dirSouth || d == dirEast {
		c = 0.9999999
	}
	a1, a2 := [3]int{1, 0, 0}[axis], [3]int{2, 2, 1}[axis]
	var boxes [][6]float64
	var xs, zs []float64
	for _, b := range st.Collision {
		if b[axis] <= c && c < b[axis+3] {
			boxes = append(boxes, b)
			xs = append(xs, b[a1], b[a1+3])
			zs = append(zs, b[a2], b[a2+3])
		}
	}
	if len(boxes) == 0 {
		return false
	}
	xs = append(xs, 0, 1)
	zs = append(zs, 0, 1)
	covered := func(x, z float64) bool {
		for _, b := range boxes {
			if b[a1] <= x && x < b[a1+3] && b[a2] <= z && z < b[a2+3] {
				return true
			}
		}
		return false
	}
	for _, x0 := range xs {
		for _, x1 := range xs {
			if x0 >= x1 || x0 < 0 || x1 > 1 {
				continue
			}
			for _, z0 := range zs {
				for _, z1 := range zs {
					if z0 >= z1 || z0 < 0 || z1 > 1 {
						continue
					}
					if !covered((x0+x1)/2, (z0+z1)/2) {
						return false
					}
				}
			}
		}
	}
	return true
}

// canAttachTo は MultifaceBlock.canAttachTo(level, dir, pos, state): 隣のブロックの dir の反対側の面が
// 支えの形か衝突の形で全面を覆っているか。
func canAttachTo(s uint16, d int) bool {
	st := &blockstate.States[s]
	o := oppositeDir[d]
	return st.Sturdy[o] == '1' || faceFullCollision(st, o)
}

// vineAcceptable は VineBlock.isAcceptableNeighbour(level, pos, dir) = canAttachTo(level, dir, pos, state(pos))。
func vineAcceptable(reg *Region, p Pos, d int) bool {
	return canAttachTo(reg.State(p.X, p.Y, p.Z), d)
}

var vineFace = map[int]string{dirNorth: "north", dirEast: "east", dirSouth: "south", dirWest: "west"}

// vineCanSupport は VineBlock.canSupportAtFace。
func vineCanSupport(reg *Region, p Pos, d int) bool {
	if d == dirDown {
		return false
	}
	if vineAcceptable(reg, p.Rel(d), d) {
		return true
	}
	if d == dirUp {
		return false
	}
	a := reg.State(p.X, p.Y+1, p.Z)
	return blockstate.States[a].Block == "minecraft:vine" && blockstate.States[a].Props[vineFace[d]] == "true"
}

// vineUpdated は VineBlock.getUpdatedState。
func vineUpdated(reg *Region, s uint16, p Pos) uint16 {
	st := &blockstate.States[s]
	above := p.Above(1)
	if st.Props["up"] == "true" {
		v := "false"
		if vineAcceptable(reg, above, dirDown) {
			v = "true"
		}
		if id, ok := blockstate.With(int32(s), "up", v); ok {
			s = uint16(id)
		}
	}
	for _, d := range horizontalDirs {
		face := vineFace[d]
		if blockstate.States[s].Props[face] != "true" {
			continue
		}
		ok := vineCanSupport(reg, p, d)
		if !ok {
			a := reg.State(above.X, above.Y, above.Z)
			ok = blockstate.States[a].Block == "minecraft:vine" && blockstate.States[a].Props[face] == "true"
		}
		v := "false"
		if ok {
			v = "true"
		}
		if id, ok := blockstate.With(int32(s), face, v); ok {
			s = uint16(id)
		}
	}
	return s
}

func vineHasFaces(s uint16) bool {
	st := &blockstate.States[s]
	for _, f := range []string{"up", "north", "east", "south", "west"} {
		if st.Props[f] == "true" {
			return true
		}
	}
	return false
}

// updateShapeOf は BlockState.updateShape(隣の変化に合わせた状態)のうち、状態が変わりうるものだけを扱う
// (葉・液体などは予約刻を積むだけで状態は変わらない)。dir は pos から見た隣の向き。
func updateShapeOf(reg *Region, s uint16, p Pos, dir int) uint16 {
	st := &blockstate.States[s]
	n := strings.TrimPrefix(st.Block, "minecraft:")
	if n == "vine" {
		if dir == dirDown {
			return s
		}
		u := vineUpdated(reg, s, p)
		if !vineHasFaces(u) {
			return uint16(airID)
		}
		return u
	}
	// VegetationBlock 系(支えるブロックが無くなれば空気になる)。背の高い植物(half)・サトウキビなどは別扱いなので対象外。
	if _, tall := st.Props["half"]; !tall && n != "sugar_cane" && n != "cactus" && n != "spore_blossom" && n != "mangrove_propagule" &&
		survivable(s) && !st.FullCollision && !canSurvive(reg, s, p) {
		return uint16(airID)
	}
	return s
}

// updateShapeAtEdge は StructureTemplate.updateShapeAtEdge(level, 3, shape, minX, minY, minZ)。
// 形(full)の縁の面ごとに、内側と外側の両方のブロックに updateShape をかける。
func (c *treeCtx) updateShapeAtEdge(full []bool, sx, sy, sz, minX, minY, minZ int32) {
	isFull := func(x, y, z int32) bool {
		if x < 0 || y < 0 || z < 0 || x >= sx || y >= sy || z >= sz {
			return false
		}
		return full[(int(x)*int(sy)+int(y))*int(sz)+int(z)]
	}
	consume := func(d int, x, y, z int32) {
		p := Pos{minX + x, minY + y, minZ + z}
		q := p.Rel(d)
		s1 := c.reg.State(p.X, p.Y, p.Z)
		n1 := updateShapeOf(c.reg, s1, p, d)
		if n1 != s1 {
			c.reg.SetBlock(p.X, p.Y, p.Z, n1)
		}
		s2 := c.reg.State(q.X, q.Y, q.Z)
		n2 := updateShapeOf(c.reg, s2, q, oppositeDir[d])
		if n2 != s2 {
			c.reg.SetBlock(q.X, q.Y, q.Z, n2)
		}
	}
	// DiscreteVoxelShape.forAllFaces: Z 軸(北南)・Y 軸(下上)・X 軸(西東)の順に、軸に沿った並びで面を数える
	type pass struct {
		neg, pos int
		ni, nj   int32
		nk       int32
		at       func(i, j, k int32) (int32, int32, int32)
	}
	passes := []pass{
		{dirNorth, dirSouth, sx, sy, sz, func(i, j, k int32) (int32, int32, int32) { return i, j, k }},
		{dirDown, dirUp, sz, sx, sy, func(i, j, k int32) (int32, int32, int32) { return j, k, i }},
		{dirWest, dirEast, sy, sz, sx, func(i, j, k int32) (int32, int32, int32) { return k, i, j }},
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

package feature

import (
	"sort"
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
)

// MarkShape は StructurePiece.placeBlock の markPosForPostProcessing(SHAPE_CHECK_BLOCKS に入るブロックを置いたとき)。
func (r *Region) MarkShape(x, y, z int32) {
	if !r.CanWrite(x, z) || isOutside(y) {
		return
	}
	t := r.chunkAt(x>>4, z>>4)
	t.PostShape = append(t.PostShape, int32(idx(x&15, y, z&15)))
}

// IsShapeCheckBlock は StructurePiece.SHAPE_CHECK_BLOCKS(cave_air・各種フェンス・松明・はしご・鉄格子)。
func IsShapeCheckBlock(s uint16) bool {
	switch blockstate.States[s].Block {
	case "minecraft:cave_air", "minecraft:nether_brick_fence", "minecraft:torch", "minecraft:wall_torch",
		"minecraft:oak_fence", "minecraft:spruce_fence", "minecraft:dark_oak_fence", "minecraft:pale_oak_fence",
		"minecraft:acacia_fence", "minecraft:birch_fence", "minecraft:jungle_fence", "minecraft:ladder", "minecraft:iron_bars":
		return true
	}
	return false
}

// 後処理で隣を調べる順(Block.UPDATE_SHAPE_ORDER = 西・東・北・南・下・上)。
var updateShapeOrder = [6]int{4, 5, 2, 3, 0, 1}

var dirOff = [6][3]int32{{0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0}}
var dirOpp = [6]int{1, 0, 3, 2, 5, 4}
var dirName6 = [6]string{"down", "up", "north", "south", "west", "east"}

func (w *World) stateAt(x, y, z int32) uint16 {
	if isOutside(y) {
		return voidAirID
	}
	return w.Chunk(x>>4, z>>4).State(x&15, y, z&15)
}

func isFenceBlock(b string) bool {
	return strings.HasSuffix(b, "_fence") && b != "minecraft:iron_fence"
}

func fenceConnects(self string, n uint16, dir int) bool {
	ns := &blockstate.States[n]
	nb := ns.Block
	if isFenceBlock(nb) {
		if (nb == "minecraft:nether_brick_fence") == (self == "minecraft:nether_brick_fence") {
			return true
		}
	}
	if strings.HasSuffix(nb, "_fence_gate") {
		// FenceGateBlock.connectsToDirection: ゲートの向きの軸が dir と直交
		f := ns.Props["facing"]
		if dir >= 2 {
			zAxisDir := dir == 2 || dir == 3
			fz := f == "north" || f == "south"
			if zAxisDir != fz {
				return true
			}
		}
	}
	// isExceptionForConnection
	switch {
	case strings.HasSuffix(nb, "_leaves"), nb == "minecraft:barrier", nb == "minecraft:carved_pumpkin", nb == "minecraft:jack_o_lantern",
		nb == "minecraft:melon", nb == "minecraft:pumpkin", strings.HasSuffix(nb, "shulker_box"):
		return false
	}
	return ns.Sturdy[dirOpp[dir]] == '1'
}

// updateFromNeighbourShapes は Block.updateFromNeighbourShapes のうち、構造物が置くフェンス・壁松明に当たる分。
func (w *World) updateFromNeighbourShapes(s uint16, x, y, z int32) uint16 {
	for _, d := range updateShapeOrder {
		st := &blockstate.States[s]
		n := w.stateAt(x+dirOff[d][0], y+dirOff[d][1], z+dirOff[d][2])
		switch {
		case isFenceBlock(st.Block):
			if d >= 2 {
				v := "false"
				if fenceConnects(st.Block, n, d) {
					v = "true"
				}
				if id, ok := blockstate.With(int32(s), dirName6[d], v); ok {
					s = uint16(id)
				}
			}
		case st.Block == "minecraft:wall_torch":
			// WallTorchBlock.updateShape: 支えの向きの隣が変わって生き残れなければ空気
			f := st.Props["facing"]
			if dirName6[dirOpp[d]] == f {
				if blockstate.States[n].Sturdy[dirOf(f)] != '1' {
					return airID
				}
			}
		}
	}
	return s
}

func dirOf(name string) int {
	for i, n := range dirName6 {
		if n == name {
			return i
		}
	}
	return 0
}

// ApplyShapePost は ChunkAccess の後処理のうち構造物が印を付けた位置の updateFromNeighbourShapes(完成したチャンク (cx, cz) に対して)。
func (w *World) ApplyShapePost(cx, cz int32) {
	c := w.Chunk(cx, cz)
	post := append([]int32(nil), c.PostShape...)
	sort.SliceStable(post, func(a, b int) bool { return post[a]>>12 < post[b]>>12 })
	for _, i := range post {
		x, z, y := int32(i&15), int32((i>>4)&15), int32(i>>8)+MinY
		s := c.State(x, y, z)
		if blockstate.States[s].Liquid {
			continue
		}
		n := w.updateFromNeighbourShapes(s, cx*16+x, y, cz*16+z)
		if n != s {
			c.put(x, y, z, n)
		}
	}
	c.PostShape = nil
}

package mob

import (
	"math"
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/chunk"
)

// World はモブから見た世界。読み込まれていないチャンクは loaded=false(当たり判定なし、バニラの getBlockCollisions と同じ)。
type World interface {
	// State は座標のブロックの状態番号。
	State(x, y, z int) (v uint16, loaded bool)
	// GameTime はワールドの時間(tick)。
	GameTime() int64
	// ProjectedFromSky などの光は第 2 段階(自然スポーン)で足す。
}

// st はブロックの状態(範囲外は空気)。
func st(w World, x, y, z int) *blockstate.State {
	if y < chunk.MinY || y >= chunk.MinY+chunk.Height {
		return &blockstate.States[0]
	}
	v, _ := w.State(x, y, z)
	return &blockstate.States[v]
}

// loadedAt はそのブロックのチャンクが読み込まれているか。
func loadedAt(w World, x, y, z int) bool {
	if y < chunk.MinY || y >= chunk.MinY+chunk.Height {
		return true
	}
	_, ok := w.State(x, y, z)
	return ok
}

// blockName はブロックの名前。
func blockName(w World, x, y, z int) string { return st(w, x, y, z).Block }

// friction は Block.getFriction(既定 0.6)。
func friction(s *blockstate.State) float32 {
	switch s.Block {
	case "minecraft:ice", "minecraft:packed_ice", "minecraft:frosted_ice":
		return 0.98
	case "minecraft:blue_ice":
		return 0.989
	case "minecraft:slime_block":
		return 0.8
	}
	return 0.6
}

// speedFactor は Block.getSpeedFactor。
func speedFactor(s *blockstate.State) float32 {
	switch s.Block {
	case "minecraft:soul_sand", "minecraft:honey_block":
		return 0.4
	}
	return 1
}

// jumpFactor は Block.getJumpFactor。
func jumpFactor(s *blockstate.State) float32 {
	if s.Block == "minecraft:honey_block" {
		return 0.5
	}
	return 1
}

// fluidKind は 0 なし 1 水 2 溶岩。
func fluidKind(s *blockstate.State) int {
	if s.Fluid == nil {
		return 0
	}
	if strings.Contains(s.Fluid.Type, "lava") {
		return 2
	}
	return 1
}

// FluidTop は FluidState.getHeight(上が同じ液体なら 1、そうでなければ量/9)。
func fluidHeight(w World, x, y, z int) (kind int, h float32) {
	s := st(w, x, y, z)
	kind = fluidKind(s)
	if kind == 0 {
		return 0, 0
	}
	if u := st(w, x, y+1, z); fluidKind(u) == kind {
		return kind, 1
	}
	return kind, float32(s.Fluid.Amount) / 9
}

// ownHeight は FluidState.getOwnHeight(量/9)。
func ownHeight(s *blockstate.State) float32 {
	if s.Fluid == nil {
		return 0
	}
	return float32(s.Fluid.Amount) / 9
}

// blocksMotion は BlockState.blocksMotion(固体で、液体でない)。
func blocksMotion(s *blockstate.State) bool { return s.Solid && !s.Liquid }

// collisionBoxes はブロックの当たり判定(世界座標)を out に足す。
func collisionBoxes(w World, x, y, z int, out []AABB) []AABB {
	v, ok := w.State(x, y, z)
	if !ok {
		return out
	}
	if y < chunk.MinY || y >= chunk.MinY+chunk.Height {
		return out
	}
	for _, b := range blockstate.States[v].Collision {
		out = append(out, AABB{float64(x) + b[0], float64(y) + b[1], float64(z) + b[2], float64(x) + b[3], float64(y) + b[4], float64(z) + b[5]})
	}
	return out
}

const eps = 1.0e-7

// shapes は箱 bb の範囲にあるブロックの当たり判定。
func shapes(w World, bb AABB) []AABB {
	var out []AABB
	for x := Floor(bb.MinX - eps); x <= Floor(bb.MaxX+eps); x++ {
		for y := Floor(bb.MinY - eps); y <= Floor(bb.MaxY+eps); y++ {
			for z := Floor(bb.MinZ - eps); z <= Floor(bb.MaxZ+eps); z++ {
				out = collisionBoxes(w, x, y, z, out)
			}
		}
	}
	return out
}

// collideAxis は Shapes.collide(axis, box, shapes, d)。
func collideAxis(axis int, bb AABB, s []AABB, d float64) float64 {
	lo := [3]float64{bb.MinX, bb.MinY, bb.MinZ}
	hi := [3]float64{bb.MaxX, bb.MaxY, bb.MaxZ}
	for _, b := range s {
		if math.Abs(d) < eps {
			return 0
		}
		blo := [3]float64{b.MinX, b.MinY, b.MinZ}
		bhi := [3]float64{b.MaxX, b.MaxY, b.MaxZ}
		overlap := true
		for k := 0; k < 3; k++ {
			if k != axis && !(lo[k] < bhi[k]-eps && hi[k] > blo[k]+eps) {
				overlap = false
			}
		}
		if !overlap {
			continue
		}
		if d > 0 {
			if gap := blo[axis] - hi[axis]; gap >= -eps && gap < d {
				d = gap
			}
		} else if gap := bhi[axis] - lo[axis]; gap <= eps && gap > d {
			d = gap
		}
	}
	return d
}

// collideWithShapes は Entity.collideWithShapes(Y → 大きい方の水平軸の順)。
func collideWithShapes(m Vec3, bb AABB, s []AABB) Vec3 {
	if len(s) == 0 {
		return m
	}
	var r Vec3
	order := [3]int{1, 0, 2}
	if math.Abs(m.X) < math.Abs(m.Z) {
		order = [3]int{1, 2, 0}
	}
	for _, ax := range order {
		var d float64
		switch ax {
		case 0:
			d = m.X
		case 1:
			d = m.Y
		default:
			d = m.Z
		}
		if d == 0 {
			continue
		}
		d = collideAxis(ax, bb.Move(r.X, r.Y, r.Z), s, d)
		switch ax {
		case 0:
			r.X = d
		case 1:
			r.Y = d
		default:
			r.Z = d
		}
	}
	return r
}

package server

import (
	"math"
	"strings"
	"sync"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/placement"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

// ベッドから起きる・ベッドにリスポーンするときの立ち位置
// (AbstractBedBlock.findStandUpPosition と DismountHelper.findSafeDismountLocation)と、
// それに使う Mth の数学(sin・cos・atan2)。

// blockAt は座標からブロック状態の番号を返す(範囲の外・読み込み前は空気)。
type blockAt func(x, y, z int) uint16

type vec3 struct{ x, y, z float64 }

type aabb struct{ minX, minY, minZ, maxX, maxY, maxZ float64 }

// --- Mth ---

var (
	sinOnce sync.Once
	sinTab  [65536]float32
)

// mthSin は Mth.sin(double)(SIN[i] = (float)Math.sin(i / 10430.378350470453) の表引き)。
func mthSin(x float64) float32 {
	sinOnce.Do(func() {
		for i := range sinTab {
			sinTab[i] = float32(rng.StrictSin(float64(i) / 10430.378350470453))
		}
	})
	return sinTab[int32(int64(float64(x*10430.378350470453))&65535)]
}

// mthCos は Mth.cos(double)。
func mthCos(x float64) float32 {
	mthSin(0)
	return sinTab[int32(int64(float64(x*10430.378350470453)+16384.0)&65535)]
}

const fracBiasBits = 4805340802404319232 // Mth.FRAC_BIAS の ビット

// fastInvSqrt は Mth.fastInvSqrt(double)。
func fastInvSqrt(d float64) float64 {
	half := float64(0.5 * d)
	bits := uint64(6910469410427058090) - (math.Float64bits(d) >> 1)
	d = math.Float64frombits(bits)
	return float64(d * float64(1.5-float64(float64(half*d)*d)))
}

// mthAtan2 は Mth.atan2(y, x)(表を使う近似。立ち上がったときの向きに使う)。
func mthAtan2(y, x float64) float64 {
	d := float64(float64(x*x) + float64(y*y))
	if math.IsNaN(d) {
		return math.NaN()
	}
	negY := y < 0
	if negY {
		y = -y
	}
	negX := x < 0
	if negX {
		x = -x
	}
	swap := y > x
	if swap {
		x, y = y, x
	}
	inv := fastInvSqrt(d)
	x = float64(x * inv)
	y = float64(y * inv)
	fracBias := math.Float64frombits(fracBiasBits)
	t := fracBias + y
	idx := int32(uint32(math.Float64bits(t)))
	a, c := math.Float64frombits(mthAsinBits[idx]), math.Float64frombits(mthCosBits[idx])
	f := t - fracBias
	e := float64(y*c) - float64(x*f)
	g := float64(float64(float64(6.0+float64(e*e))*e) * 0.16666666666666666)
	r := a + g
	if swap {
		r = 1.5707963267948966 - r
	}
	if negX {
		r = 3.141592653589793 - r
	}
	if negY {
		r = -r
	}
	return r
}

// wrapDegrees は Mth.wrapDegrees(double)。
func wrapDegrees(d float64) float64 {
	d = math.Mod(d, 360.0)
	if d >= 180.0 {
		d -= 360.0
	}
	if d < -180.0 {
		d += 360.0
	}
	return d
}

// wrapDegreesF は Mth.wrapDegrees(float)。
func wrapDegreesF(f float32) float32 {
	f = float32(math.Mod(float64(f), 360.0))
	if f >= 180.0 {
		f -= 360.0
	}
	if f < -180.0 {
		f += 360.0
	}
	return f
}

// lookAtYaw は「立ち位置 from から 地点 to(ブロックの下の中心)を向く」ときの向き
// (RespawnPosAngle.calculateLookAtYaw と LivingEntity.stopSleeping の同じ式)。
func lookAtYaw(from vec3, bx, by, bz int) float32 {
	dx, dy, dz := float64(bx)+0.5-from.x, float64(by)-from.y, float64(bz)+0.5-from.z
	l := math.Sqrt(float64(float64(float64(dx*dx)+float64(dy*dy)) + float64(dz*dz)))
	if l < 1.0e-5 {
		dx, dz = 0, 0
	} else {
		dx, dz = dx/l, dz/l
	}
	return float32(wrapDegrees(float64(mthAtan2(dz, dx)*57.2957763671875) - 90.0))
}

// --- 向き(placement の番号: 2 北 3 南 4 西 5 東) ---

func clockWise(d int) int {
	switch d {
	case placement.North:
		return placement.East
	case placement.East:
		return placement.South
	case placement.South:
		return placement.West
	default:
		return placement.North
	}
}

func step(d int) (int, int) { return placement.Offsets[d][0], placement.Offsets[d][2] }

// isFacingAngle は Direction.isFacingAngle(float)。
func isFacingAngle(d int, yaw float32) bool {
	f := float32(yaw * 0.017453292)
	f1 := -mthSin(float64(f))
	f2 := mthCos(float64(f))
	sx, sz := step(d)
	return float32(float32(float32(sx)*f1)+float32(float32(sz)*f2)) > 0
}

// --- ブロックの当たり判定 ---

func blockNameOf(id uint16) string { return blockstate.States[id].Block }

// shapeMaxY は VoxelShape.max(Y)(空なら -∞)。
func shapeMaxY(id uint16) float64 {
	m := math.Inf(-1)
	for _, b := range blockstate.States[id].Collision {
		m = math.Max(m, b[4])
	}
	return m
}

// largeCollision は BlockState.hasLargeCollisionShape(1 ブロックの枠からはみ出す形)。
func largeCollision(id uint16) bool {
	for _, b := range blockstate.States[id].Collision {
		for i := 0; i < 3; i++ {
			if b[i] < 0 || b[i+3] > 1 {
				return true
			}
		}
	}
	return false
}

// climbable は #minecraft:climbable。
var climbable = map[string]bool{
	"minecraft:cave_vines": true, "minecraft:cave_vines_plant": true, "minecraft:ladder": true, "minecraft:scaffolding": true,
	"minecraft:twisting_vines": true, "minecraft:twisting_vines_plant": true, "minecraft:vine": true,
	"minecraft:weeping_vines": true, "minecraft:weeping_vines_plant": true,
}

// nonClimbableShapeMaxY は DismountHelper.nonClimbableShape の max(Y)(はしご・つる・開いたトラップドアは形なし)。
func nonClimbableShapeMaxY(id uint16) float64 {
	st := &blockstate.States[id]
	if climbable[st.Block] || (strings.HasSuffix(st.Block, "_trapdoor") && st.Props["open"] == "true") {
		return math.Inf(-1)
	}
	return shapeMaxY(id)
}

// boxHitsBlocks は、箱が当たり判定のあるブロックに(体積をもって)重なるか
// (BlockCollisions: 箱の周りを 1 ブロック広げた範囲を、面の外側は大きな形だけ・辺は動くピストンだけ、角は無視して調べる)。
func boxHitsBlocks(at blockAt, b aabb) bool {
	x0, y0, z0 := int(math.Floor(b.minX-1.0e-7))-1, int(math.Floor(b.minY-1.0e-7))-1, int(math.Floor(b.minZ-1.0e-7))-1
	x1, y1, z1 := int(math.Floor(b.maxX+1.0e-7))+1, int(math.Floor(b.maxY+1.0e-7))+1, int(math.Floor(b.maxZ+1.0e-7))+1
	for x := x0; x <= x1; x++ {
		for y := y0; y <= y1; y++ {
			for z := z0; z <= z1; z++ {
				n := 0
				for _, e := range [3]bool{x == x0 || x == x1, y == y0 || y == y1, z == z0 || z == z1} {
					if e {
						n++
					}
				}
				if n == 3 {
					continue
				}
				id := at(x, y, z)
				st := &blockstate.States[id]
				if len(st.Collision) == 0 {
					continue
				}
				if n == 1 && !largeCollision(id) {
					continue
				}
				if n == 2 && st.Block != "minecraft:moving_piston" {
					continue
				}
				if st.FullCollision { // Shapes.block() は箱と素直に比べる
					if b.minX < float64(x+1) && b.maxX > float64(x) && b.minY < float64(y+1) && b.maxY > float64(y) && b.minZ < float64(z+1) && b.maxZ > float64(z) {
						return true
					}
					continue
				}
				for _, c := range st.Collision {
					// 形どうしの重なりは、座標が 1e-7 以内なら同じとみなして比べる(Shapes のマージ)
					if math.Min(b.maxX, float64(x)+c[3])-math.Max(b.minX, float64(x)+c[0]) > 1.0e-7 &&
						math.Min(b.maxY, float64(y)+c[4])-math.Max(b.minY, float64(y)+c[1]) > 1.0e-7 &&
						math.Min(b.maxZ, float64(z)+c[5])-math.Max(b.minZ, float64(z)+c[2]) > 1.0e-7 {
						return true
					}
				}
			}
		}
	}
	return false
}

// isBlockDangerous は EntityType.PLAYER.isBlockDangerous(燃えているブロック・ウィザーローズ・甘いベリー・サボテン・粉雪)。
func isBlockDangerous(id uint16) bool {
	st := &blockstate.States[id]
	switch st.Block {
	case "minecraft:fire", "minecraft:soul_fire", "minecraft:lava", "minecraft:magma_block", "minecraft:lava_cauldron",
		"minecraft:wither_rose", "minecraft:sweet_berry_bush", "minecraft:cactus", "minecraft:powder_snow":
		return true
	case "minecraft:campfire", "minecraft:soul_campfire":
		return st.Props["lit"] == "true" // CampfireBlock.isLitCampfire
	}
	return false
}

// playerWidth・playerHeight は EntityType.PLAYER の大きさ(float)。
const (
	playerWidth  = float32(0.6)
	playerHeight = float32(1.8)
)

// playerBox は EntityDimensions.makeBoundingBox(足元の中心)。
func playerBox(v vec3) aabb {
	hw := float64(playerWidth / 2)
	return aabb{v.x - hw, v.y, v.z - hw, v.x + hw, v.y + float64(playerHeight), v.z + hw}
}

// findSafeDismountLocation は DismountHelper.findSafeDismountLocation(プレイヤー)。
func findSafeDismountLocation(at blockAt, x, y, z int, dangerous bool) (vec3, bool) {
	if dangerous && isBlockDangerous(at(x, y, z)) {
		return vec3{}, false
	}
	// BlockGetter.getBlockFloorHeight(足元のブロックの形が空なら、その下の形の高さ − 1)
	floor := nonClimbableShapeMaxY(at(x, y, z))
	if math.IsInf(floor, -1) {
		if below := nonClimbableShapeMaxY(at(x, y-1, z)); below >= 1.0 {
			floor = below - 1.0
		}
	}
	if math.IsInf(floor, 0) || !(floor < 1.0) { // isBlockFloorValid
		return vec3{}, false
	}
	if dangerous && floor <= 0 && isBlockDangerous(at(x, y-1, z)) {
		return vec3{}, false
	}
	v := vec3{float64(x) + 0.5, float64(y) + floor, float64(z) + 0.5}
	if boxHitsBlocks(at, playerBox(v)) {
		return vec3{}, false
	}
	// BlockTags.INVALID_SPAWN_INSIDE(プレイヤーだけ)
	for _, id := range [2]uint16{at(x, y, z), at(x, y+1, z)} {
		if b := blockstate.States[id].Block; b == "minecraft:end_portal" || b == "minecraft:end_gateway" {
			return vec3{}, false
		}
	}
	return v, true // ワールドボーダーは無い(広大)ので範囲外にならない
}

// standUpAtOffsets は AbstractBedBlock.findStandUpPositionAtOffset。
func standUpAtOffsets(at blockAt, bx, by, bz int, offsets [][2]int, dangerous bool) (vec3, bool) {
	for _, o := range offsets {
		if v, ok := findSafeDismountLocation(at, bx+o[0], by, bz+o[1], dangerous); ok {
			return v, true
		}
	}
	return vec3{}, false
}

// bedSurroundOffsets は bedSurroundStandUpOffsets(f: ベッドの向き、d: 立つ側の向き)。
func bedSurroundOffsets(f, d int) [][2]int {
	fx, fz := step(f)
	dx, dz := step(d)
	return [][2]int{
		{dx, dz}, {dx - fx, dz - fz}, {dx - fx*2, dz - fz*2}, {-fx * 2, -fz * 2}, {-dx - fx*2, -dz - fz*2},
		{-dx - fx, -dz - fz}, {-dx, -dz}, {-dx + fx, -dz + fz}, {fx, fz}, {dx + fx, dz + fz},
	}
}

// bedAboveOffsets は bedAboveStandUpOffsets。
func bedAboveOffsets(f int) [][2]int {
	fx, fz := step(f)
	return [][2]int{{0, 0}, {-fx, -fz}}
}

func isBedBlock(id uint16) bool {
	b := blockstate.States[id].Block
	return strings.HasSuffix(b, "_bed")
}

// findStandUpPosition は AbstractBedBlock.findStandUpPosition(EntityType.PLAYER, level, pos, facing, yaw)。
// facing はベッドの向き(頭の側へ)、yaw は今の向き(右・左のどちら側を先に調べるか)。
func findStandUpPosition(at blockAt, bx, by, bz int, facing int, yaw float32) (vec3, bool) {
	cw := clockWise(facing)
	d := cw
	if isFacingAngle(cw, yaw) {
		d = cw ^ 1 // getOpposite
	}
	if isBedBlock(at(bx, by-1, bz)) { // 二段ベッド
		return findBunkBedStandUpPosition(at, bx, by, bz, facing, d)
	}
	offs := append(bedSurroundOffsets(facing, d), bedAboveOffsets(facing)...)
	if v, ok := standUpAtOffsets(at, bx, by, bz, offs, true); ok {
		return v, true
	}
	return standUpAtOffsets(at, bx, by, bz, offs, false)
}

func findBunkBedStandUpPosition(at blockAt, bx, by, bz int, facing, d int) (vec3, bool) {
	sur := bedSurroundOffsets(facing, d)
	above := bedAboveOffsets(facing)
	for _, dangerous := range []bool{true, false} {
		if v, ok := standUpAtOffsets(at, bx, by, bz, sur, dangerous); ok {
			return v, true
		}
		if v, ok := standUpAtOffsets(at, bx, by-1, bz, sur, dangerous); ok {
			return v, true
		}
		if v, ok := standUpAtOffsets(at, bx, by, bz, above, dangerous); ok {
			return v, true
		}
	}
	return vec3{}, false
}

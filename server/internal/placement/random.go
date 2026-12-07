package placement

import (
	"math/rand/v2"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
)

// ランダムティック(BlockBehaviour.randomTick)の移植。どのブロックが対象か(isRandomlyTicking)は呼び出し側が決める。
// 乱数は LevelState.Rand(バニラの RandomSource とは列が違うので、乱数を使うブロックはバニラと同じ結果にはならない)。

// LightWorld は光を引ける World(任意)。
type LightWorld interface {
	RawBrightness(x, y, z, amount int) int // LevelReader.getRawBrightness(pos, amount)
	SkyDarken() int                        // Level.getSkyDarken
	BlockBrightness(x, y, z int) int       // Level.getBrightness(LightLayer.BLOCK, pos)
	RainingAt(x, y, z int) bool            // Level.isRainingAt(pos)
}

func (cx *ctx) blockBrightness(pos [3]int) int {
	if l, ok := cx.w.base.(LightWorld); ok {
		return l.BlockBrightness(pos[0], pos[1], pos[2])
	}
	return 0
}

func (cx *ctx) rainingAt(pos [3]int) bool {
	if l, ok := cx.w.base.(LightWorld); ok {
		return l.RainingAt(pos[0], pos[1], pos[2])
	}
	return false
}

// randInt は RandomSource.nextInt(n)。
func randInt(n int) int { return rand.IntN(n) }

// rawBrightness は getRawBrightness(pos, amount)。光を引けない World では 0。
func (cx *ctx) rawBrightness(pos [3]int, amount int) int {
	if l, ok := cx.w.base.(LightWorld); ok {
		return l.RawBrightness(pos[0], pos[1], pos[2], amount)
	}
	return 0
}

// maxLocalRawBrightness は getMaxLocalRawBrightness(pos) = getRawBrightness(pos, skyDarken)。
func (cx *ctx) maxLocalRawBrightness(pos [3]int) int {
	if l, ok := cx.w.base.(LightWorld); ok {
		return l.RawBrightness(pos[0], pos[1], pos[2], l.SkyDarken())
	}
	return 0
}

// RandomTick は pos のブロックの randomTick。そのブロックがランダムティックを受けないなら何もしない。
func (o *Ops) RandomTick(pos [3]int) {
	s := o.cx.w.at(pos)
	if !st(s).RandomTick {
		return
	}
	o.cx.randomTick(pos, s)
}

func (cx *ctx) randomTick(pos [3]int, s uint16) {
	name := bname(s)
	switch {
	case isA(name, "LeavesBlock"):
		// LeavesBlock.randomTick:枯れる葉(persistent でなく distance == 7)はドロップして消える
		if prop(s, "persistent") == "false" && prop(s, "distance") == "7" {
			cx.broken = append(cx.broken, Broken{pos, s})
			cx.removeBlock(pos, false)
		}
	case name == "wheat" || name == "carrots" || name == "potatoes":
		cx.cropRandomTick(pos, s, 7)
	case name == "beetroots":
		// BeetrootBlock.randomTick:3 回に 1 回だけ CropBlock.randomTick(最大の age は 3)
		if randInt(3) != 0 {
			cx.cropRandomTick(pos, s, 3)
		}
	case isA(name, "FarmlandBlock"):
		cx.farmlandRandomTick(pos, s)
	case name == "grass_block" || name == "mycelium":
		cx.spreadingRandomTick(pos, s)
	case name == "snow":
		// SnowLayerBlock.randomTick:明かりの光が 11 より明るいと溶ける(ドロップして消える)
		if cx.blockBrightness(pos) > 11 {
			cx.broken = append(cx.broken, Broken{pos, s})
			cx.removeBlock(pos, false)
		}
	case name == "ice":
		// IceBlock.randomTick:明かりの光 > 11 − 光の減衰 なら melt(オーバーワールドでは水になる)
		if cx.blockBrightness(pos) > 11-st(s).Damp {
			cx.setBlockAndUpdate(pos, waterBlock)
			cx.neighborChangedAt(pos, pos, "water")
		}
	case isA(name, "SugarCaneBlock"):
		// SugarCaneBlock.randomTick:上が空気で、高さ 3 未満なら成長(age 15 で 1 つ伸びる)
		above := rel(pos, Up)
		if !isAir(cx.w.at(above)) {
			return
		}
		h := 1
		for p := pos; ; h++ {
			p = rel(p, Down)
			if bname(cx.w.at(p)) != name {
				break
			}
		}
		if h >= 3 {
			return
		}
		if age := atoi(prop(s, "age")); age == 15 {
			cx.setBlockAndUpdate(above, s0(name))
			cx.setBlock(pos, with(s, "age", "0"), 260, maxRecursion)
		} else {
			cx.setBlock(pos, with(s, "age", itoa(age+1)), 260, maxRecursion)
		}
	}
}

// s0 はブロックの既定の状態。
func s0(name string) uint16 { s, _ := defaultOf(name); return s }

// cropGrowthSpeed は CropBlock.getGrowthSpeed(block, level, pos)。
func (cx *ctx) cropGrowthSpeed(name string, pos [3]int) float32 {
	speed := float32(1)
	below := rel(pos, Down)
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			var f float32
			b := cx.w.at([3]int{below[0] + dx, below[1], below[2] + dz})
			if tag("grows_crops", bname(b)) {
				f = 1
				if hasProp(b, "moisture") && atoi(prop(b, "moisture")) > 0 {
					f = 3
				}
			}
			if dx != 0 || dz != 0 {
				f /= 4
			}
			speed += f
		}
	}
	same := func(p [3]int) bool { return bname(cx.w.at(p)) == name }
	n, s, w, e := rel(pos, North), rel(pos, South), rel(pos, West), rel(pos, East)
	if (same(w) || same(e)) && (same(n) || same(s)) {
		speed /= 2
	} else if same(rel(w, North)) || same(rel(e, North)) || same(rel(w, South)) || same(rel(e, South)) {
		speed /= 2
	}
	return speed
}

// cropRandomTick は CropBlock.randomTick:明るさ 9 以上で、成長の速さに応じた確率で age が 1 進む(flags 2)。
func (cx *ctx) cropRandomTick(pos [3]int, s uint16, maxAge int) {
	if cx.rawBrightness(pos, 0) < 9 {
		return
	}
	age := atoi(prop(s, "age"))
	if age >= maxAge {
		return
	}
	f := cx.cropGrowthSpeed(bname(s), pos)
	if randInt(int(25/f)+1) == 0 {
		cx.setBlock(pos, with(s, "age", itoa(age+1)), 2, maxRecursion)
	}
}

// farmlandRandomTick は FarmlandBlock.randomTick。
func (cx *ctx) farmlandRandomTick(pos [3]int, s uint16) {
	m := atoi(prop(s, "moisture"))
	if !cx.farmlandNearWater(pos) && !cx.rainingAt(rel(pos, Up)) {
		if m > 0 {
			cx.setBlock(pos, with(s, "moisture", itoa(m-1)), 2, maxRecursion)
		} else if !tag("maintains_farmland", bname(cx.w.at(rel(pos, Up)))) {
			cx.turnToDirt(pos)
		}
	} else if m < 7 {
		cx.setBlock(pos, with(s, "moisture", "7"), 2, maxRecursion)
	}
}

// farmlandNearWater は FarmlandBlock.isNearWater:x ±4・y 0〜1・z ±4 に水(水を含むブロックも)があるか。
func (cx *ctx) farmlandNearWater(pos [3]int) bool {
	for x := -4; x <= 4; x++ {
		for y := 0; y <= 1; y++ {
			for z := -4; z <= 4; z++ {
				if fluidIsWater(cx.w.at([3]int{pos[0] + x, pos[1] + y, pos[2] + z})) {
					return true
				}
			}
		}
	}
	return false
}

// spreadCanStayAlive は SpreadingSnowyBlock.canStayAlive(state, level, pos)。
func (cx *ctx) spreadCanStayAlive(s uint16, pos [3]int) bool {
	above := cx.w.at(rel(pos, Up))
	if bname(above) == "snow" && prop(above, "layers") == "1" {
		return true
	}
	if f := st(above).Fluid; f != nil && f.Amount == 8 {
		return false
	}
	// LightEngine.getLightDampeningInto(state, above, UP, above の減衰)
	d := st(above).Damp
	if !(blockstate.ShapeFree(s) && blockstate.ShapeFree(above)) && blockstate.EdgeBlocked(s, above, 1) {
		d = 15
	}
	return d < 15
}

// spreadingRandomTick は SpreadingSnowyBlock.randomTick(草・菌糸):覆われたら土に戻り、明るければ周りの土に広がる。
func (cx *ctx) spreadingRandomTick(pos [3]int, s uint16) {
	if !cx.spreadCanStayAlive(s, pos) {
		cx.setBlockAndUpdate(pos, s0("dirt"))
		return
	}
	if cx.maxLocalRawBrightness(rel(pos, Up)) < 9 {
		return
	}
	def := s0(bname(s))
	for i := 0; i < 4; i++ {
		p := [3]int{pos[0] + randInt(3) - 1, pos[1] + randInt(5) - 3, pos[2] + randInt(3) - 1}
		t := cx.w.at(p)
		if bname(t) != "dirt" || !cx.spreadCanStayAlive(def, p) {
			continue
		}
		if f := st(cx.w.at(rel(p, Up))).Fluid; f != nil && fluidIsWater(cx.w.at(rel(p, Up))) {
			continue
		}
		cx.setBlockAndUpdate(p, with(def, "snowy", boolStr(tag("snow", bname(cx.w.at(rel(p, Up)))))))
	}
}

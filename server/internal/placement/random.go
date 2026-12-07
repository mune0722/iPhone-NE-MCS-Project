package placement

import (
	"math/rand/v2"
	"strings"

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
	Raining() bool                         // Level.isRaining
	Difficulty() int                       // Level.getDifficulty().getId()
	CanSpreadFireAround(x, y, z int) bool  // ServerLevel.canSpreadFireAround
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
	case name == "kelp" || name == "weeping_vines" || name == "twisting_vines" || name == "cave_vines":
		cx.growingHeadRandomTick(pos, s)
	case copperAge(name) >= 0:
		cx.copperRandomTick(pos, s)
	case name == "nether_wart":
		// NetherWartBlock.randomTick:age < 3 で 1/10 で進む
		if age := atoi(prop(s, "age")); age < 3 && randInt(10) == 0 {
			cx.setBlock(pos, with(s, "age", itoa(age+1)), 2, maxRecursion)
		}
	case name == "cocoa":
		// CocoaBlock.randomTick:1/5 で age < 2 なら進む
		if randInt(5) == 0 {
			if age := atoi(prop(s, "age")); age < 2 {
				cx.setBlock(pos, with(s, "age", itoa(age+1)), 2, maxRecursion)
			}
		}
	case name == "sweet_berry_bush":
		// SweetBerryBushBlock.randomTick:age < 3 で 1/5、上の明るさが 9 以上なら進む
		if age := atoi(prop(s, "age")); age < 3 && randInt(5) == 0 && cx.rawBrightness(rel(pos, Up), 0) >= 9 {
			cx.setBlock(pos, with(s, "age", itoa(age+1)), 2, maxRecursion)
		}
	case name == "redstone_ore" || name == "deepslate_redstone_ore":
		// RedStoneOreBlock.randomTick:光っていたら消える
		if prop(s, "lit") == "true" {
			cx.setBlockAndUpdate(pos, with(s, "lit", "false"))
		}
	case name == "lava":
		cx.lavaRandomTick(pos)
	case isA(name, "CactusBlock"):
		cx.cactusRandomTick(pos, s)
	case isA(name, "BambooStalkBlock"):
		cx.bambooRandomTick(pos, s)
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

// growingHeadRandomTick は GrowingPlantHeadBlock.randomTick:age が 25 未満で、確率に当たり、伸びる先が空いていれば 1 つ伸びる。
func (cx *ctx) growingHeadRandomTick(pos [3]int, s uint16) {
	name := bname(s)
	dir, prob := Down, 0.1
	switch name {
	case "kelp":
		dir, prob = Up, 0.14
	case "twisting_vines":
		dir = Up
	}
	age := atoi(prop(s, "age"))
	if age >= 25 || rand.Float64() >= prob {
		return
	}
	np := rel(pos, dir)
	t := cx.w.at(np)
	ok := false
	if name == "kelp" {
		ok = bname(t) == "water" // BlockState.is(Blocks.WATER)
	} else {
		ok = isAir(t) // NetherVines.isValidGrowthState / CaveVinesBlock.canGrowInto
	}
	if !ok {
		return
	}
	n := with(s, "age", itoa(age+1)) // BlockState.cycle(AGE)
	if name == "cave_vines" {
		n = with(n, "berries", boolStr(rand.Float32() < 0.11))
	}
	cx.setBlockAndUpdate(np, n)
}

// copperAge は WeatheringCopper.WeatherState の番号(0 通常・1 exposed・2 weathered・3 oxidized)。銅の風化するブロックでなければ -1。
func copperAge(name string) int {
	if strings.HasPrefix(name, "waxed_") {
		return -1
	}
	age, base := 0, name
	for i, p := range []string{"exposed_", "weathered_", "oxidized_"} {
		if strings.HasPrefix(name, p) {
			age, base = i+1, strings.TrimPrefix(name, p)
		}
	}
	if base == "copper_block" {
		base = "copper"
	}
	// 風化する種類か:exposed_ 付きの同じ種類があること(銅鉱石・粗銅ブロックなどは対象外)
	if _, ok := blockstate.Blocks["minecraft:exposed_"+base]; !ok {
		return -1
	}
	return age
}

// copperNext は WeatheringCopper.getNext:同じ種類で 1 段階進んだブロックの名前。無ければ ""。
func copperNext(name string) string {
	age := copperAge(name)
	base := name
	for _, p := range []string{"exposed_", "weathered_", "oxidized_"} {
		base = strings.TrimPrefix(base, p)
	}
	if base == "copper_block" {
		base = "copper"
	}
	pre := []string{"", "exposed_", "weathered_", "oxidized_"}
	if age >= 3 {
		return ""
	}
	n := pre[age+1] + base
	if _, ok := blockstate.Blocks["minecraft:"+n]; !ok {
		return ""
	}
	return n
}

// copperRandomTick は ChangeOverTimeBlock.changeOverTime:5.7% の確率で、まわり(マンハッタン距離 4)の風化の進み具合から次へ進む。
func (cx *ctx) copperRandomTick(pos [3]int, s uint16) {
	if rand.Float32() >= 0.05688889 {
		return
	}
	age := copperAge(bname(s))
	older, same := 0, 0
	for dx := -4; dx <= 4; dx++ {
		for dy := -4; dy <= 4; dy++ {
			for dz := -4; dz <= 4; dz++ {
				if abs(dx)+abs(dy)+abs(dz) > 4 || (dx == 0 && dy == 0 && dz == 0) {
					continue
				}
				o := copperAge(bname(cx.w.at([3]int{pos[0] + dx, pos[1] + dy, pos[2] + dz})))
				if o < 0 {
					continue
				}
				if o < age {
					return
				}
				if o > age {
					older++
				} else {
					same++
				}
			}
		}
	}
	f := float32(older+1) / float32(older+same+1)
	mod := float32(1)
	if age == 0 {
		mod = 0.75
	}
	if rand.Float32() >= f*f*mod {
		return
	}
	next := copperNext(bname(s))
	if next == "" {
		return
	}
	if id, ok := blockstate.ID("minecraft:"+next, st(s).Props); ok {
		cx.setBlockAndUpdate(pos, uint16(id))
	}
}

func abs(a int) int {
	if a < 0 {
		return -a
	}
	return a
}

func lavaFlammable(s uint16) bool { return st(s).LavaIgnites }

func (cx *ctx) lavaFlammableAt(pos [3]int) bool {
	if pos[1] < worldMinY || pos[1] > worldMaxY {
		return false // 高さの外
	}
	return lavaFlammable(cx.w.at(pos))
}

// lavaRandomTick は LavaFluid.randomTick:火を広げる(canSpreadFireAround のとき)。
func (cx *ctx) lavaRandomTick(pos [3]int) {
	if l := cx.lw(); l != nil && !l.CanSpreadFireAround(pos[0], pos[1], pos[2]) {
		return
	}
	if i := randInt(3); i > 0 {
		p := pos
		for j := 0; j < i; j++ {
			p = [3]int{p[0] + randInt(3) - 1, p[1] + 1, p[2] + randInt(3) - 1}
			t := cx.w.at(p)
			if isAir(t) {
				for d := 0; d < 6; d++ {
					if q := rel(p, d); q[1] >= worldMinY && q[1] <= worldMaxY && lavaFlammable(cx.w.at(q)) {
						cx.setBlockAndUpdate(p, cx.fireStateWithAge(p, 0))
						return
					}
				}
			} else if tag("blocks_lava_fire_spread", bname(t)) {
				return
			}
		}
		return
	}
	for j := 0; j < 3; j++ {
		p := [3]int{pos[0] + randInt(3) - 1, pos[1], pos[2] + randInt(3) - 1}
		a := rel(p, Up)
		if isAir(cx.w.at(a)) && p[1] >= worldMinY && p[1] <= worldMaxY && lavaFlammable(cx.w.at(p)) {
			cx.setBlockAndUpdate(a, cx.fireStateWithAge(a, 0))
		}
	}
}

// cactusRandomTick は CactusBlock.randomTick。
// 上が空気でなければ何もしない。高さは下の cactus を数える(3 に達し age==15 なら return)。
// age==8 で花が置けるなら確率(高さ 3 以上 0.25・それ以外 0.1)で cactus_flower、age==15 で高さ 3 未満なら 1 つ伸びる。age<15 なら age+1(flags 260)。
func (cx *ctx) cactusRandomTick(pos [3]int, s uint16) {
	above := rel(pos, Up)
	if !isAir(cx.w.at(above)) {
		return
	}
	age := atoi(prop(s, "age"))
	h := 1
	for bname(cx.w.at([3]int{pos[0], pos[1] - h, pos[2]})) == "cactus" {
		h++
		if h == 3 && age == 15 {
			return
		}
	}
	if age == 8 && cx.canSurvive(s0("cactus"), above) {
		chance := 0.1
		if h >= 3 {
			chance = 0.25
		}
		if rand.Float64() <= chance {
			cx.setBlockAndUpdate(above, s0("cactus_flower"))
		}
	} else if age == 15 && h < 3 {
		cx.setBlockAndUpdate(above, s0("cactus"))
		cx.setBlock(pos, with(s, "age", "0"), 260, maxRecursion)
		// level.neighborChanged(s, above, this):CactusBlock は neighborChanged を上書きしないので何も起きない
	}
	if age < 15 {
		cx.setBlock(pos, with(s, "age", itoa(age+1)), 260, maxRecursion)
	}
}

// bambooHeightBelow は BambooStalkBlock.getHeightBelowUpToMax(最大 16)。
func (cx *ctx) bambooHeightBelow(pos [3]int) int {
	i := 0
	for i < 16 && bname(cx.w.at([3]int{pos[0], pos[1] - (i + 1), pos[2]})) == "bamboo" {
		i++
	}
	return i
}

// bambooRandomTick は BambooStalkBlock.randomTick:stage==0・1/3・上が空気・上の明るさ 9 以上・高さ(下の竹 + 1)< 16 で growBamboo。
func (cx *ctx) bambooRandomTick(pos [3]int, s uint16) {
	if prop(s, "stage") != "0" {
		return
	}
	above := rel(pos, Up)
	if randInt(3) == 0 && isAir(cx.w.at(above)) && cx.rawBrightness(above, 0) >= 9 {
		if h := cx.bambooHeightBelow(pos) + 1; h < 16 {
			cx.growBamboo(s, pos, h)
		}
	}
}

// growBamboo は BambooStalkBlock.growBamboo(state, level, pos, random, height)。
func (cx *ctx) growBamboo(s uint16, pos [3]int, height int) {
	pb := rel(pos, Down)
	pb2 := [3]int{pos[0], pos[1] - 2, pos[2]}
	below, below2 := cx.w.at(pb), cx.w.at(pb2)
	leaves := "none"
	if height >= 1 {
		if bname(below) != "bamboo" || prop(below, "leaves") == "none" {
			leaves = "small"
		} else if bname(below) == "bamboo" && prop(below, "leaves") != "none" {
			leaves = "large"
			if bname(below2) == "bamboo" {
				cx.setBlockAndUpdate(pb, with(below, "leaves", "small"))
				cx.setBlockAndUpdate(pb2, with(below2, "leaves", "none"))
			}
		}
	}
	age := "0"
	if prop(s, "age") == "1" || bname(below2) == "bamboo" {
		age = "1"
	}
	stage := "0"
	if (height >= 11 && rand.Float32() < 0.25) || height == 15 {
		stage = "1"
	}
	n := with(with(with(s0("bamboo"), "age", age), "leaves", leaves), "stage", stage)
	cx.setBlockAndUpdate(rel(pos, Up), n)
}

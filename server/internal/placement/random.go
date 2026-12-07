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
	case isA(name, "IceBlock"):
		// IceBlock.randomTick(frosted_ice も継承):明かりの光 > 11 − 光の減衰 なら melt
		if cx.blockBrightness(pos) > 11-st(s).Damp {
			cx.iceMelt(pos)
		}
	case isA(name, "NyliumBlock"):
		// NyliumBlock.randomTick:上が光を通さなくなったらネザーラックに戻る
		if !cx.canBeNylium(s, pos) {
			cx.setBlockAndUpdate(pos, s0("netherrack"))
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
	case name == "melon_stem" || name == "pumpkin_stem":
		cx.stemRandomTick(pos, s)
	case isA(name, "MushroomBlock"):
		cx.mushroomRandomTick(pos, s)
	case isA(name, "VineBlock"):
		cx.vineRandomTick(pos, s)
	case isA(name, "ChorusFlowerBlock"):
		cx.chorusRandomTick(pos, s)
	case isA(name, "MangrovePropaguleBlock"):
		// MangrovePropaguleBlock.randomTick:植わっていれば 1/7 で成長、ぶら下がりなら age を進める(flags 2)
		if prop(s, "hanging") != "true" {
			if randInt(7) == 0 {
				cx.advanceTree(pos, s)
			}
		} else if prop(s, "age") != "4" {
			cx.setBlock(pos, with(s, "age", itoa(atoi(prop(s, "age"))+1)), 2, maxRecursion)
		}
	case isA(name, "SpeleothemBlock"):
		cx.speleothemRandomTick(pos, s)
	case isA(name, "SaplingBlock"):
		// SaplingBlock.randomTick:上の明るさ 9 以上で 1/7
		if cx.maxLocalRawBrightness(rel(pos, Up)) >= 9 && randInt(7) == 0 {
			cx.advanceTree(pos, s)
		}
	case name == "budding_amethyst":
		cx.buddingAmethystRandomTick(pos)
	case name == "torchflower_crop":
		// TorchflowerCropBlock.randomTick:1/3 で CropBlock.randomTick(最大の age は 2。2 になると torchflower)
		if randInt(3) == 0 && cx.rawBrightness(pos, 0) >= 9 {
			if age := atoi(prop(s, "age")); age < 2 {
				if randInt(int(25/cx.cropGrowthSpeed(name, pos)+1)) == 0 {
					if age+1 == 2 {
						cx.setBlock(pos, s0("torchflower"), 2, maxRecursion)
					} else {
						cx.setBlock(pos, with(s, "age", "1"), 2, maxRecursion)
					}
				}
			}
		}
	case name == "pitcher_crop":
		cx.pitcherRandomTick(pos, s)
	case name == "turtle_egg":
		cx.turtleEggRandomTick(pos, s)
	case name == "open_eyeblossom" || name == "closed_eyeblossom":
		cx.eyeblossomChange(pos, s, false)
	case name == "dried_ghast":
		// DriedGhastBlock.randomTick:水を含むか水分があれば、5000 tick 後の tick を(なければ)予約する
		if prop(s, "waterlogged") == "true" || atoi(prop(s, "hydration")) > 0 {
			if !cx.hasScheduledTick(pos, name) {
				cx.blockTicks = append(cx.blockTicks, Tick{X: pos[0], Y: pos[1], Z: pos[2], Delay: 5000, Block: name})
			}
		}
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
	return cx.lightDampeningUp(s, above) < 15
}

// lightDampeningUp は LightEngine.getLightDampeningInto(state, above, UP, above の減衰)。
func (cx *ctx) lightDampeningUp(s, above uint16) int {
	d := st(above).Damp
	if !(blockstate.ShapeFree(s) && blockstate.ShapeFree(above)) && blockstate.EdgeBlocked(s, above, 1) {
		d = 15
	}
	return d
}

// canBeNylium は NyliumBlock.canBeNylium。
func (cx *ctx) canBeNylium(s uint16, pos [3]int) bool {
	return cx.lightDampeningUp(s, cx.w.at(rel(pos, Up))) < 15
}

// iceMelt は IceBlock.melt(オーバーワールドでは water_evaporates でないので水になる)。
func (cx *ctx) iceMelt(pos [3]int) {
	cx.setBlockAndUpdate(pos, waterBlock)
	cx.neighborChangedAt(pos, pos, "water")
}

// frostedFewerNeighbours は FrostedIceBlock.fewerNeigboursThan:同じ frosted_ice の隣が max 個未満。
func (cx *ctx) frostedFewerNeighbours(pos [3]int, max int) bool {
	n := 0
	for d := 0; d < 6; d++ {
		if bname(cx.w.at(rel(pos, d))) == "frosted_ice" {
			n++
			if n >= max {
				return false
			}
		}
	}
	return true
}

// frostedSlightlyMelt は FrostedIceBlock.slightlyMelt:age < 3 なら age+1(flags 2)で false、そうでなければ melt して true。
func (cx *ctx) frostedSlightlyMelt(s uint16, pos [3]int) bool {
	if age := atoi(prop(s, "age")); age < 3 {
		cx.setBlock(pos, with(s, "age", itoa(age+1)), 2, maxRecursion)
		return false
	}
	cx.iceMelt(pos)
	return true
}

// frostedTick は FrostedIceBlock.tick(オーバーワールドとして、明るさは getMaxLocalRawBrightness)。
func (cx *ctx) frostedTick(pos [3]int, s uint16) {
	if (randInt(3) == 0 || cx.frostedFewerNeighbours(pos, 4)) &&
		cx.maxLocalRawBrightness(pos) > 11-atoi(prop(s, "age"))-st(s).Damp && cx.frostedSlightlyMelt(s, pos) {
		for d := 0; d < 6; d++ {
			np := rel(pos, d)
			n := cx.w.at(np)
			if bname(n) == "frosted_ice" && !cx.frostedSlightlyMelt(n, np) {
				cx.scheduleTick(np, randInt(21)+20, 0)
			}
		}
		return
	}
	cx.scheduleTick(pos, randInt(21)+20, 0)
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

// stemRandomTick は StemBlock.randomTick:明るさ 9 以上で、成長の速さに応じた確率で age が進み、
// 最大(7)なら水平のランダムな向きの隣に実(空気で、下が fruitSupportBlocks)を置いて自分を attached_*_stem(facing = その向き)にする。
func (cx *ctx) stemRandomTick(pos [3]int, s uint16) {
	if cx.rawBrightness(pos, 0) < 9 {
		return
	}
	name := bname(s)
	f := cx.cropGrowthSpeed(name, pos)
	if randInt(int(25/f)+1) != 0 {
		return
	}
	age := atoi(prop(s, "age"))
	if age < 7 {
		cx.setBlock(pos, with(s, "age", itoa(age+1)), 2, maxRecursion)
		return
	}
	d := horizDirs4[randInt(4)] // Direction.Plane.HORIZONTAL.getRandomDirection
	target := rel(pos, d)
	below := cx.w.at(rel(target, Down))
	fruit, attached := "melon", "attached_melon_stem"
	if name == "pumpkin_stem" {
		fruit, attached = "pumpkin", "attached_pumpkin_stem"
	}
	if isAir(cx.w.at(target)) && tag("supports_"+name+"_fruit", bname(below)) {
		cx.setBlockAndUpdate(target, s0(fruit))
		cx.setBlockAndUpdate(pos, withDir(s0(attached), "facing", d))
	}
}

// mushroomRandomTick は MushroomBlock.randomTick:1/25 で、周囲 9x3x9 の同じキノコが 4 個以下なら、
// 4 回ランダムに (±1, 縦 nextInt(2)-nextInt(2), ±1) ずらして生き残れる空きマスへ移ってから、最後の位置に置く(flags 2)。
func (cx *ctx) mushroomRandomTick(pos [3]int, s uint16) {
	if randInt(25) != 0 {
		return
	}
	n := 0
	for x := pos[0] - 4; x <= pos[0]+4; x++ {
		for y := pos[1] - 1; y <= pos[1]+1; y++ {
			for z := pos[2] - 4; z <= pos[2]+4; z++ {
				if bname(cx.w.at([3]int{x, y, z})) == bname(s) {
					n++
				}
			}
		}
	}
	if n > 4 {
		return
	}
	off := func(p [3]int) [3]int {
		dx := randInt(3) - 1
		dy := randInt(2) - randInt(2)
		dz := randInt(3) - 1
		return [3]int{p[0] + dx, p[1] + dy, p[2] + dz}
	}
	p := off(pos)
	for i := 0; i < 4; i++ {
		if isAir(cx.w.at(p)) && cx.canSurvive(s, p) {
			pos = p
		}
		p = off(pos)
	}
	if isAir(cx.w.at(p)) && cx.canSurvive(s, p) {
		cx.setBlock(p, s, 2, maxRecursion)
	}
}

// vineAccept は VineBlock.isAcceptableNeighbour(level, p, d)。
func (cx *ctx) vineAccept(p [3]int, d int) bool { return multifaceAttach(cx.w.at(p), d) }

// vineCanSpread は VineBlock.canSpread:周囲 9x3x9 のツタが 4 個以下。
func (cx *ctx) vineCanSpread(pos [3]int) bool {
	n := 0
	for x := pos[0] - 4; x <= pos[0]+4; x++ {
		for y := pos[1] - 1; y <= pos[1]+1; y++ {
			for z := pos[2] - 4; z <= pos[2]+4; z++ {
				if isAs(cx.w.at([3]int{x, y, z}), "VineBlock") && bname(cx.w.at([3]int{x, y, z})) == "vine" {
					n++
				}
			}
		}
	}
	return n <= 4
}

func vineHasHorizontal(s uint16) bool {
	for _, d := range horizDirs {
		if prop(s, dirNames[d]) == "true" {
			return true
		}
	}
	return false
}

// vineRandomTick は VineBlock.randomTick(spreadVines ゲームルールは既定の true として扱う)。
// 1/4 で、Direction.getRandom(nextInt(6))の向きに広がる。
func (cx *ctx) vineRandomTick(pos [3]int, s uint16) {
	if randInt(4) != 0 {
		return
	}
	dir := [6]int{Down, Up, North, South, West, East}[randInt(6)]
	above := rel(pos, Up)
	vine := s0("vine")
	if isHorizontal(dir) && prop(s, dirNames[dir]) != "true" {
		if !cx.vineCanSpread(pos) {
			return
		}
		p7 := rel(pos, dir)
		if isAir(cx.w.at(p7)) {
			cw, ccw := clockwise(dir), counterClockwise(dir)
			b11, b12 := prop(s, dirNames[cw]) == "true", prop(s, dirNames[ccw]) == "true"
			p13, p14 := rel(p7, cw), rel(p7, ccw)
			opp := Opposite(dir)
			switch {
			case b11 && cx.vineAccept(p13, cw):
				cx.setBlock(p7, with(vine, dirNames[cw], "true"), 2, maxRecursion)
			case b12 && cx.vineAccept(p14, ccw):
				cx.setBlock(p7, with(vine, dirNames[ccw], "true"), 2, maxRecursion)
			case b11 && isAir(cx.w.at(p13)) && cx.vineAccept(rel(pos, cw), opp):
				cx.setBlock(p13, with(vine, dirNames[opp], "true"), 2, maxRecursion)
			case b12 && isAir(cx.w.at(p14)) && cx.vineAccept(rel(pos, ccw), opp):
				cx.setBlock(p14, with(vine, dirNames[opp], "true"), 2, maxRecursion)
			case rand.Float32() < 0.05 && cx.vineAccept(rel(p7, Up), Up):
				cx.setBlock(p7, with(vine, "up", "true"), 2, maxRecursion)
			}
		} else if cx.vineAccept(p7, dir) {
			cx.setBlock(pos, with(s, dirNames[dir], "true"), 2, maxRecursion)
		}
		return
	}
	if dir == Up && pos[1] < worldMaxY {
		if cx.vineSupport(pos, Up) {
			cx.setBlock(pos, with(s, "up", "true"), 2, maxRecursion)
			return
		}
		if isAir(cx.w.at(above)) {
			if !cx.vineCanSpread(pos) {
				return
			}
			n := s
			for _, d := range horizDirs {
				if rand.IntN(2) == 0 || !cx.vineAccept(rel(above, d), d) {
					n = with(n, dirNames[d], "false")
				}
			}
			if vineHasHorizontal(n) {
				cx.setBlock(above, n, 2, maxRecursion)
			}
		}
		return
	}
	if pos[1] > worldMinY {
		pb := rel(pos, Down)
		b := cx.w.at(pb)
		if isAir(b) || bname(b) == "vine" {
			base := b
			if isAir(b) {
				base = vine
			}
			n := base
			for _, d := range horizDirs {
				if rand.IntN(2) == 0 && prop(s, dirNames[d]) == "true" {
					n = with(n, dirNames[d], "true")
				}
			}
			if base != n && vineHasHorizontal(n) {
				cx.setBlock(pb, n, 2, maxRecursion)
			}
		}
	}
}

// playSound は Level.playSound(null, pos, event, BLOCKS, volume, pitch)。
func (cx *ctx) playSound(name string, pos [3]int, volume, pitch float32) {
	cx.sounds = append(cx.sounds, Sound{name, pos, volume, pitch})
}

// ClockWorld は時計(overworld の clock の ticks)を教える World(タイムラインの環境属性に使う)。
type ClockWorld interface{ ClockTicks() int64 }

func (cx *ctx) clockTicks() int64 {
	if c, ok := cx.w.base.(ClockWorld); ok {
		return c.ClockTicks()
	}
	return 0
}

// levelEvent は Level.levelEvent(type, pos, data)。
func (cx *ctx) levelEvent(typ int32, pos [3]int, data int32) {
	cx.levelEvents = append(cx.levelEvents, LevelEvent{typ, pos, data})
}

// chorusConnections は ChorusPlantBlock.getStateWithConnections(下は end_stone にもつながる)。
func (cx *ctx) chorusConnections(pos [3]int) uint16 {
	s := s0("chorus_plant")
	for i := 0; i < 6; i++ {
		n := bname(cx.w.at(rel(pos, i)))
		s = with(s, dirNames[i], boolStr(n == "chorus_plant" || n == "chorus_flower" || (i == Down && n == "end_stone")))
	}
	return s
}

// chorusAllNeighborsEmpty は ChorusFlowerBlock.allNeighborsEmpty(except 以外の水平 4 方向が空気)。
func (cx *ctx) chorusAllNeighborsEmpty(pos [3]int, except int) bool {
	for _, d := range horizDirs {
		if d != except && !isAir(cx.w.at(rel(pos, d))) {
			return false
		}
	}
	return true
}

func (cx *ctx) chorusPlaceGrown(pos [3]int, age int) {
	cx.setBlock(pos, with(s0("chorus_flower"), "age", itoa(age)), 2, maxRecursion)
	cx.levelEvent(1033, pos, 0)
}

func (cx *ctx) chorusPlaceDead(pos [3]int) {
	cx.setBlock(pos, with(s0("chorus_flower"), "age", "5"), 2, maxRecursion)
	cx.levelEvent(1034, pos, 0)
}

// chorusRandomTick は ChorusFlowerBlock.randomTick。
func (cx *ctx) chorusRandomTick(pos [3]int, s uint16) {
	above := rel(pos, Up)
	if !isAir(cx.w.at(above)) || above[1] > worldMaxY {
		return
	}
	age := atoi(prop(s, "age"))
	if age >= 5 {
		return
	}
	grow, onEndStone := false, false
	below := cx.w.at(rel(pos, Down))
	if inTag("supports_chorus_flower", below) {
		grow = true
	} else if bname(below) == "chorus_plant" {
		h := 1
		for i := 0; i < 4; i++ {
			b := cx.w.at([3]int{pos[0], pos[1] - (h + 1), pos[2]})
			if bname(b) == "chorus_plant" {
				h++
			} else {
				if inTag("supports_chorus_flower", b) {
					onEndStone = true
				}
				break
			}
		}
		if h < 2 {
			grow = true
		} else {
			bound := 4
			if onEndStone {
				bound = 5
			}
			if h <= randInt(bound) {
				grow = true
			}
		}
	} else if isAir(below) {
		grow = true
	}
	if grow && cx.chorusAllNeighborsEmpty(above, -1) && isAir(cx.w.at(rel(above, Up))) {
		cx.setBlock(pos, cx.chorusConnections(pos), 2, maxRecursion)
		cx.chorusPlaceGrown(above, age)
	} else if age < 4 {
		n := randInt(4)
		if onEndStone {
			n++
		}
		spread := false
		for i := 0; i < n; i++ {
			d := horizDirs4[randInt(4)] // Direction.Plane.HORIZONTAL.getRandomDirection
			p := rel(pos, d)
			if isAir(cx.w.at(p)) && isAir(cx.w.at(rel(p, Down))) && cx.chorusAllNeighborsEmpty(p, Opposite(d)) {
				cx.chorusPlaceGrown(p, age+1)
				spread = true
			}
		}
		if spread {
			cx.setBlock(pos, cx.chorusConnections(pos), 2, maxRecursion)
		} else {
			cx.chorusPlaceDead(pos)
		}
	} else {
		cx.chorusPlaceDead(pos)
	}
}

// advanceTree は SaplingBlock.advanceTree:stage 0 なら 1 にする(flags 260)。stage 1 なら木の生成を求める。
func (cx *ctx) advanceTree(pos [3]int, s uint16) {
	if prop(s, "stage") == "0" {
		cx.setBlock(pos, with(s, "stage", "1"), 260, maxRecursion)
		return
	}
	cx.treeGrows = append(cx.treeGrows, TreeGrow{pos, s})
}

// buddingAmethystRandomTick は BuddingAmethystBlock.randomTick:1/5 で、ランダムな隣(Direction.values() の順の添字)に芽を出す・育てる。
func (cx *ctx) buddingAmethystRandomTick(pos [3]int) {
	if randInt(5) != 0 {
		return
	}
	d := randInt(6)
	np := rel(pos, d)
	n := cx.w.at(np)
	next := ""
	grows := func(name string) bool { return bname(n) == name && prop(n, "facing") == dirNames[d] }
	switch {
	case isAir(n) || (bname(n) == "water" && st(n).Fluid != nil && st(n).Fluid.Amount == 8):
		next = "small_amethyst_bud"
	case grows("small_amethyst_bud"):
		next = "medium_amethyst_bud"
	case grows("medium_amethyst_bud"):
		next = "large_amethyst_bud"
	case grows("large_amethyst_bud"):
		next = "amethyst_cluster"
	}
	if next == "" {
		return
	}
	t := withDir(s0(next), "facing", d)
	cx.setBlockAndUpdate(np, with(t, "waterlogged", boolStr(st(n).Fluid != nil && (st(n).Fluid.Type == "minecraft:water" || st(n).Fluid.Type == "minecraft:flowing_water"))))
}

package placement

import (
	"math"
	"math/rand/v2"
)

// PitcherCropBlock・TurtleEggBlock・EyeblossomBlock・DriedGhastBlock の randomTick / tick。

// pitcherRandomTick は PitcherCropBlock.randomTick(isRandomlyTicking: 下の半分で最大の age でないとき):
// 成長の速さに応じた確率で grow(level, state, pos, 1)。
func (cx *ctx) pitcherRandomTick(pos [3]int, s uint16) {
	if prop(s, "half") != "lower" || atoi(prop(s, "age")) >= 4 {
		return
	}
	if randInt(int(25/cx.cropGrowthSpeed("pitcher_crop", pos))+1) == 0 {
		cx.pitcherGrow(pos, s, 1)
	}
}

// pitcherGrow は PitcherCropBlock.grow(level, state, pos, increase)。
func (cx *ctx) pitcherGrow(pos [3]int, s uint16, inc int) {
	age := min(atoi(prop(s, "age"))+inc, 4)
	if !cx.pitcherCanGrow(pos, s, age) {
		return
	}
	n := with(s, "age", itoa(age))
	cx.setBlock(pos, n, 2, maxRecursion)
	if age >= 3 { // isDouble
		cx.setBlockAndUpdate(rel(pos, Up), with(n, "half", "upper"))
	}
}

// pitcherCanGrow は PitcherCropBlock.canGrow:最大の age でなく、明るさ(CropBlock.hasSufficientLight)が 8 以上で、上が高さの範囲内で、
// 2 段になるなら上が空気かピッチャープラント。
func (cx *ctx) pitcherCanGrow(pos [3]int, s uint16, newAge int) bool {
	if atoi(prop(s, "age")) >= 4 || cx.rawBrightness(pos, 0) < 8 || rel(pos, Up)[1] >= worldMinY+384 {
		return false
	}
	if newAge >= 3 {
		a := cx.w.at(rel(pos, Up))
		return isAir(a) || bname(a) == "pitcher_crop"
	}
	return true
}

// turtleEggHatchChance は環境属性 TURTLE_EGG_HATCH_CHANCE(day タイムラインの track: 21062 で 1.0、21905 で 0.002、定数の補間。周期 24000)。
func turtleEggHatchChance(clock int64) float32 {
	t := clock % 24000
	if t < 0 {
		t += 24000
	}
	if t >= 21062 && t < 21905 {
		return 1.0
	}
	return 0.002
}

// turtleEggRandomTick は TurtleEggBlock.randomTick:孵化の確率に当たって砂の上なら、割れていき、最後に孵る(ウミガメの実体はまだない)。
func (cx *ctx) turtleEggRandomTick(pos [3]int, s uint16) {
	chance := turtleEggHatchChance(cx.clockTicks())
	if !(chance > 0 && rand.Float32() < chance) {
		return
	}
	if !tag("sand", bname(cx.w.at(rel(pos, Down)))) {
		return
	}
	pitch := 0.9 + rand.Float32()*0.2
	if hatch := atoi(prop(s, "hatch")); hatch < 2 {
		cx.playSound("minecraft:block.turtle_egg.crack", pos, 0.7, pitch)
		cx.setBlock(pos, with(s, "hatch", itoa(hatch+1)), 2, maxRecursion)
		return
	}
	cx.playSound("minecraft:block.turtle_egg.hatch", pos, 0.7, pitch)
	cx.removeBlock(pos, false)
	for i := 0; i < atoi(prop(s, "eggs")); i++ {
		cx.levelEvent(2001, pos, int32(s))
		// ここで Turtle を作る(setAge(-24000)・setHomePos・snapTo)。ウミガメの実体は未実装
	}
}

// eyeblossomOpenNow は環境属性 EYEBLOSSOM_OPEN(day タイムラインの track: 12600 で真、23401 で偽)。
func eyeblossomOpenNow(clock int64) bool {
	t := clock % 24000
	if t < 0 {
		t += 24000
	}
	return t >= 12600 && t < 23401
}

// eyeblossomChange は EyeblossomBlock.randomTick(short = false)/ tick(short = true):
// 開き具合が今の時間と違えば入れ替え、まわりの同じ花に距離に応じた遅れで tick を予約し、切り替わる音を鳴らす。
func (cx *ctx) eyeblossomChange(pos [3]int, s uint16, short bool) {
	open := bname(s) == "open_eyeblossom"
	if eyeblossomOpenNow(cx.clockTicks()) == open {
		return
	}
	next := "open_eyeblossom"
	snd := "minecraft:block.eyeblossom.open"
	if open {
		next = "closed_eyeblossom"
		snd = "minecraft:block.eyeblossom.close"
	}
	cx.setBlockAndUpdate(pos, s0(next))
	for x := -3; x <= 3; x++ {
		for y := -2; y <= 2; y++ {
			for z := -3; z <= 3; z++ {
				p := [3]int{pos[0] + x, pos[1] + y, pos[2] + z}
				if cx.w.at(p) != s {
					continue
				}
				d := math.Sqrt(float64(x*x + y*y + z*z))
				lo, hi := int(d*5), int(d*10)
				delay := lo + randInt(hi-lo+1)
				cx.blockTicks = append(cx.blockTicks, Tick{X: p[0], Y: p[1], Z: p[2], Delay: delay, Block: bname(s)})
			}
		}
	}
	if !short {
		snd += "_long"
	}
	cx.playSound(snd, pos, 1, 1)
}

// driedGhastTick は DriedGhastBlock.tick:水を含んでいれば水分を 1 上げて(最大になっていればガストリングが生まれる。実体は未実装)、
// 含んでいなければ水分を 1 下げる。
func (cx *ctx) driedGhastTick(pos [3]int, s uint16) {
	h := atoi(prop(s, "hydration"))
	if prop(s, "waterlogged") == "true" {
		if h < 3 {
			cx.playSound("minecraft:block.dried_ghast.transition", pos, 1, 1)
			cx.setBlock(pos, with(s, "hydration", itoa(h+1)), 2, maxRecursion)
		}
		return
	}
	if h > 0 {
		cx.setBlock(pos, with(s, "hydration", itoa(h-1)), 2, maxRecursion)
	}
}

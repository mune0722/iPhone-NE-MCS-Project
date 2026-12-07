package placement

import "math/rand/v2"

// FireBlock(火の延焼・燃え尽き)の移植。燃えやすさの表は FireBlock.bootStrap(fire_table.go)。
// 次元は今はオーバーワールド(infiniburn_overworld、INCREASED_FIRE_BURNOUT は false)。
// ネザーゲートの生成(BaseFireBlock.onPlace の inPortalDimension)は未実装。

func (cx *ctx) lw() LightWorld {
	l, _ := cx.w.base.(LightWorld)
	return l
}

func (cx *ctx) isRaining() bool {
	if l := cx.lw(); l != nil {
		return l.Raining()
	}
	return false
}

func fireBurnOdds(s uint16) int {
	if prop(s, "waterlogged") == "true" {
		return 0
	}
	return fireOdds[bname(s)][1]
}

func fireIgniteOdds(s uint16) int {
	if prop(s, "waterlogged") == "true" {
		return 0
	}
	return fireOdds[bname(s)][0]
}

// fireCanBurn は FireBlock.canBurn(state) = getIgniteOdds(state) > 0。
func fireCanBurn(s uint16) bool { return fireIgniteOdds(s) > 0 }

// fireValidLocation は FireBlock.isValidFireLocation:どれかの隣が燃えるブロックか。
func (cx *ctx) fireValidLocation(pos [3]int) bool {
	for d := 0; d < 6; d++ {
		if fireCanBurn(cx.w.at(rel(pos, d))) {
			return true
		}
	}
	return false
}

// fireSurvives は FireBlock.canSurvive。
func (cx *ctx) fireSurvives(pos [3]int) bool {
	return sturdy(cx.w.at(rel(pos, Down)), Up) || cx.fireValidLocation(pos)
}

// fireIgniteOddsAround は FireBlock.getIgniteOdds(level, pos):空気のとき、隣の燃えやすさの最大。
func (cx *ctx) fireIgniteOddsAround(pos [3]int) int {
	if !isAir(cx.w.at(pos)) {
		return 0
	}
	m := 0
	for d := 0; d < 6; d++ {
		m = max(m, fireIgniteOdds(cx.w.at(rel(pos, d))))
	}
	return m
}

// fireStateWithAge は FireBlock.getStateWithAge(level, pos, age) = BaseFireBlock.getState(level, pos)(火なら age を設定)。
func (cx *ctx) fireStateWithAge(pos [3]int, age int) uint16 {
	below := cx.w.at(rel(pos, Down))
	if tag("soul_fire_base_blocks", bname(below)) {
		return s0("soul_fire")
	}
	s := s0("fire")
	if !fireCanBurn(below) && !sturdy(below, Up) {
		for _, d := range []int{North, East, South, West, Up} {
			s = with(s, dirNames[d], boolStr(fireCanBurn(cx.w.at(rel(pos, d)))))
		}
	}
	return with(s, "age", itoa(age))
}

func (cx *ctx) fireNearRain(pos [3]int) bool {
	for _, p := range [][3]int{pos, rel(pos, West), rel(pos, East), rel(pos, North), rel(pos, South)} {
		if cx.rainingAt(p) {
			return true
		}
	}
	return false
}

func fireTickDelay() int { return 30 + rand.IntN(10) }

// fireOnPlace は FireBlock.onPlace(BaseFireBlock.onPlace のあと、次の tick を予約)。
func (cx *ctx) fireOnPlace(pos [3]int, s, old uint16) {
	if bname(old) != bname(s) && !cx.fireSurvives(pos) {
		cx.removeBlock(pos, false)
	}
	cx.blockTicks = append(cx.blockTicks, Tick{X: pos[0], Y: pos[1], Z: pos[2], Delay: fireTickDelay(), Block: bname(s)})
}

// fireCheckBurnOut は FireBlock.checkBurnOut。
func (cx *ctx) fireCheckBurnOut(pos [3]int, chance, age int) {
	s := cx.w.at(pos)
	if rand.IntN(chance) >= fireBurnOdds(s) {
		return
	}
	if rand.IntN(age+10) < 5 && !cx.rainingAt(pos) {
		cx.setBlockAndUpdate(pos, cx.fireStateWithAge(pos, min(age+rand.IntN(5)/4, 15)))
	} else {
		cx.removeBlock(pos, false)
	}
	if bname(s) == "tnt" {
		cx.primed = append(cx.primed, pos)
	}
}

// fireTick は FireBlock.tick。
func (cx *ctx) fireTick(pos [3]int, s uint16) {
	cx.blockTicks = append(cx.blockTicks, Tick{X: pos[0], Y: pos[1], Z: pos[2], Delay: fireTickDelay(), Block: bname(s)})
	if l := cx.lw(); l != nil && !l.CanSpreadFireAround(pos[0], pos[1], pos[2]) {
		return
	}
	if !cx.fireSurvives(pos) {
		cx.removeBlock(pos, false)
	}
	below := cx.w.at(rel(pos, Down))
	infinite := tag("infiniburn_overworld", bname(below))
	age := atoi(prop(s, "age"))
	if !infinite && cx.isRaining() && cx.fireNearRain(pos) && rand.Float32() < 0.2+float32(age)*0.03 {
		cx.removeBlock(pos, false)
		return
	}
	n := min(15, age+rand.IntN(3)/2)
	if age != n {
		s = with(s, "age", itoa(n))
		cx.setBlock(pos, s, 260, maxRecursion)
	}
	if !infinite {
		if !cx.fireValidLocation(pos) {
			if !sturdy(below, Up) || age > 3 {
				cx.removeBlock(pos, false)
			}
			return
		}
		if age == 15 && rand.IntN(4) == 0 && !fireCanBurn(below) {
			cx.removeBlock(pos, false)
			return
		}
	}
	for _, e := range []struct{ d, c int }{{East, 300}, {West, 300}, {Down, 250}, {Up, 250}, {North, 300}, {South, 300}} {
		cx.fireCheckBurnOut(rel(pos, e.d), e.c, age)
	}
	diff := 0
	if l := cx.lw(); l != nil {
		diff = l.Difficulty()
	}
	for x := -1; x <= 1; x++ {
		for z := -1; z <= 1; z++ {
			for y := -1; y <= 4; y++ {
				if x == 0 && y == 0 && z == 0 {
					continue
				}
				rate := 100
				if y > 1 {
					rate += (y - 1) * 100
				}
				p := [3]int{pos[0] + x, pos[1] + y, pos[2] + z}
				odds := cx.fireIgniteOddsAround(p)
				if odds <= 0 {
					continue
				}
				adj := (odds + 40 + diff*7) / (age + 30)
				if adj <= 0 || rand.IntN(rate) > adj {
					continue
				}
				if cx.isRaining() && cx.fireNearRain(p) {
					continue
				}
				cx.setBlockAndUpdate(p, cx.fireStateWithAge(p, min(15, age+rand.IntN(5)/4)))
			}
		}
	}
}

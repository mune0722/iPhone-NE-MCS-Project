package placement

// 液体ブロック(LiquidBlock)まわり:onPlace・neighborChanged・updateShape での液体ティックの予約と、溶岩が固まる反応。

// FluidTick は液体ティックの予約 1 件。Lava=false なら水。Source は予約した時点で水源(液体の型が「水源」か「流れる水」か)。
type FluidTick struct {
	Pos    [3]int
	Lava   bool
	Source bool
}

// fluidIsSource は FluidState.isSource(水を含むブロックの水も含む)。
func fluidIsSource(s uint16) bool {
	f := st(s).Fluid
	return f != nil && f.Source
}

func fluidIsLava(s uint16) bool {
	f := st(s).Fluid
	return f != nil && (f.Type == "minecraft:lava" || f.Type == "minecraft:flowing_lava")
}

// fluidIsWater は水(流れる水も)の液体状態を持つか(水を含むブロックも)。
func fluidIsWater(s uint16) bool {
	f := st(s).Fluid
	return f != nil && (f.Type == "minecraft:water" || f.Type == "minecraft:flowing_water")
}

// liquidTick は level.scheduleTick(pos, fluid, delay):pos にある液体ブロックの液体の型で予約する。
func (cx *ctx) liquidTick(pos [3]int, s uint16) {
	cx.liquidTicks = append(cx.liquidTicks, FluidTick{Pos: pos, Lava: fluidIsLava(s), Source: fluidIsSource(s)})
}

// shouldSpreadLiquid は LiquidBlock.shouldSpreadLiquid:溶岩が水(または青氷+ソウルソイル)に触れると固まる。
// 固まったら false(その場でブロックを置き換えている)。
func (cx *ctx) shouldSpreadLiquid(pos [3]int, s uint16) bool {
	if !fluidIsLava(s) {
		return true
	}
	soulSoil := bname(cx.w.at(rel(pos, Down))) == "soul_soil"
	// バニラは DOWN, SOUTH, NORTH, EAST, WEST の反対側を見る(つまり上・北・南・西・東。真下の水では固まらない)
	for _, d := range [5]int{Up, North, South, West, East} {
		np := rel(pos, d)
		n := cx.w.at(np)
		if fluidIsWater(n) {
			to := "cobblestone"
			if fluidIsSource(cx.w.at(pos)) {
				to = "obsidian"
			}
			t, _ := defaultOf(to)
			cx.setBlockAndUpdate(pos, t)
			return false
		}
		if soulSoil && bname(n) == "blue_ice" {
			t, _ := defaultOf("basalt")
			cx.setBlockAndUpdate(pos, t)
			return false
		}
	}
	return true
}

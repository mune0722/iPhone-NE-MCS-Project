package placement

import "github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"

// ShapeResult は Block.updateShape の結果。
type ShapeResult struct {
	State      uint16 // 新しい状態。壊れるなら、その場所に残るもの(空気、水を含んでいたなら水)
	FluidTick  bool   // 水のティックを予約する(水を含むブロック)
	LiquidTick bool   // 液体ブロック自身の液体ティックを予約する
	BlockTick  int    // そのブロック自身のティックを何 tick 後に予約するか(0 なら予約なし)
}

var waterBlock = func() uint16 {
	id, _ := blockstate.ID("minecraft:water", map[string]string{"level": "0"})
	return uint16(id)
}()

// LegacyBlock は、ブロックを壊したあとにその場所に残るもの(水を含んでいたなら水、そうでなければ空気)。
func LegacyBlock(s uint16) uint16 {
	if isWaterSource(s) {
		return waterBlock
	}
	return air
}

// attachDirection は、その状態が支えにしている向き(クラスごと)。「その向きの隣が変わって、置いていられなくなったら壊れる」ブロック用。
func attachDirection(s uint16) (int, bool) {
	name := bname(s)
	f := func() int { return dirOf(prop(s, "facing")) }
	switch {
	case isA(name, "WallTorchBlock"), isA(name, "RedstoneWallTorchBlock"), isA(name, "LadderBlock"),
		isA(name, "WallSignBlock"), isA(name, "WallBannerBlock"), isA(name, "BaseCoralWallFanBlock"),
		isA(name, "AmethystClusterBlock"), isA(name, "TripWireHookBlock"), isA(name, "ShelfMushroomBlock"):
		return Opposite(f()), true
	case isA(name, "FaceAttachedHorizontalDirectionalBlock"):
		switch prop(s, "face") {
		case "floor":
			return Down, true
		case "ceiling":
			return Up, true
		}
		return Opposite(f()), true
	case isA(name, "BaseTorchBlock"), isA(name, "CakeBlock"), isA(name, "CandleCakeBlock"), isA(name, "BasePressurePlateBlock"),
		isA(name, "BannerBlock"), isA(name, "StandingSignBlock"), isA(name, "BaseCoralPlantTypeBlock"), isA(name, "CandleBlock"),
		isA(name, "DiodeBlock"):
		return Down, true
	case isA(name, "CeilingHangingSignBlock"), isA(name, "HangingRootsBlock"), isA(name, "SporeBlossomBlock"):
		return Up, true
	case isA(name, "LanternBlock"):
		if prop(s, "hanging") == "true" {
			return Up, true
		}
		return Down, true
	case isA(name, "BellBlock"):
		switch prop(s, "attachment") {
		case "floor":
			return Down, true
		case "ceiling":
			return Up, true
		case "single_wall":
			return Opposite(f()), true
		}
		return 0, false
	}
	return 0, false
}

// shape は Block.updateShape:pos にある s の、dir の向きの隣(状態 n)が変わったときの結果。
func (cx *ctx) shape(s uint16, dir int, n uint16, pos, npos [3]int) ShapeResult {
	r := ShapeResult{State: s}
	name := bname(s)
	if isAir(s) {
		return r
	}
	if st(s).Liquid {
		// LiquidBlock.updateShape:自分か隣が水源(水を含むブロックも)なら、自分の液体ティックを予約する
		if fluidIsSource(s) || fluidIsSource(n) {
			r.LiquidTick = true
		}
		return r
	}
	broken := func() ShapeResult {
		r.State = LegacyBlock(s)
		r.FluidTick = isWaterSource(s)
		return r
	}
	if hasProp(s, "waterlogged") && prop(s, "waterlogged") == "true" {
		r.FluidTick = true
	}
	if d, ok := attachDirection(s); ok {
		if dir == d && !cx.canSurvive(s, pos) {
			return broken()
		}
	}
	switch {
	case powderConcrete(name) != "":
		// ConcretePowderBlock.updateShape:水に触れたらコンクリートになる
		if cx.concreteTouchesLiquid(pos) {
			c, _ := defaultOf(powderConcrete(name))
			r.State = c
			return r
		}
		r.BlockTick = 2
		return r
	case name == "fire":
		// FireBlock.updateShape:足場も燃える隣も無ければ消え、あれば周りの燃えるブロックに合わせて向きを決め直す
		if cx.fireSurvives(pos) {
			r.State = cx.fireStateWithAge(pos, atoi(prop(s, "age")))
		} else {
			r.State = airState()
		}
		return r
	case name == "piston_head":
		// PistonHeadBlock.updateShape:根元の向きの隣が変わって、根元が無くなっていたら消える
		if Opposite(dir) == dirOf(prop(s, "facing")) && !cx.canSurvive(s, pos) {
			r.State = airState()
		}
		return r
	case isA(name, "WallHangingSignBlock"):
		if axisOf(dir) == axisOf(clockwise(dirOf(prop(s, "facing")))) && !cx.canSurvive(s, pos) {
			return broken()
		}
	case isA(name, "ObserverBlock"):
		// ObserverBlock.updateShape:正面の隣が変わったら、2 tick 後に信号を出す
		if dirOf(prop(s, "facing")) == dir && !isPoweredProp(s) && !cx.hasScheduledTick(pos, name) {
			r.BlockTick = 2
		}
		return r
	case name == "tripwire":
		// TripWireBlock.updateShape:横の隣とのつながりだけ決め直す
		if isHorizontal(dir) {
			c := (bname(n) == "tripwire_hook" && dirOf(prop(n, "facing")) == Opposite(dir)) || bname(n) == "tripwire"
			r.State = with(s, dirNames[dir], boolStr(c))
		}
		return r
	case isA(name, "BedBlock"):
		// BedBlock.updateShape:相方の向きの隣だけ見て、相方が(別の側の)ベッドでなければ消える
		f := dirOf(prop(s, "facing"))
		toward := f
		if prop(s, "part") != "foot" {
			toward = Opposite(f)
		}
		if dir == toward {
			if isAs(n, "BedBlock") && prop(n, "part") != prop(s, "part") {
				r.State = with(s, "occupied", prop(n, "occupied"))
			} else {
				r.State = 0
			}
		}
		return r
	case isA(name, "DoorBlock"):
		upper := prop(s, "half") == "upper"
		if axisOf(dir) == 1 && upper == (dir == Down) {
			if isAs(n, "DoorBlock") && prop(n, "half") != prop(s, "half") {
				r.State = with(n, "half", prop(s, "half"))
				return r
			}
			return broken()
		}
		if !upper && dir == Down && !cx.canSurvive(s, pos) {
			return broken()
		}
	case isA(name, "DoublePlantBlock"):
		lower := prop(s, "half") == "lower"
		if axisOf(dir) == 1 && lower == (dir == Up) && (!sameBlock(n, s) || prop(n, "half") == prop(s, "half")) {
			return broken()
		}
		if lower && dir == Down && !cx.canSurvive(s, pos) {
			return broken()
		}
		if !cx.canSurvive(s, pos) {
			return broken()
		}
		if isA(name, "TallSeagrassBlock") {
			r.FluidTick = true
		}
	case isA(name, "SugarCaneBlock") || isA(name, "CactusBlock"):
		if !cx.canSurvive(s, pos) {
			r.BlockTick = 1
		}
	case isA(name, "SeagrassBlock"):
		if !cx.canSurvive(s, pos) {
			return broken()
		}
		r.FluidTick = true
	case isA(name, "MossyCarpetBlock"):
		if !cx.canSurvive(s, pos) {
			return broken()
		}
		t := cx.mossyUpdated(s, pos, false)
		if !mossyHasFaces(t) {
			return broken()
		}
		r.State = t
		return r
	case isA(name, "VineBlock"):
		if dir == Down {
			return r
		}
		t := s
		for d := 1; d < 6; d++ {
			if prop(t, dirNames[d]) != "true" {
				continue
			}
			if !cx.vineSupport(pos, d) {
				t = with(t, dirNames[d], "false")
			}
		}
		any := false
		for d := 1; d < 6; d++ {
			any = any || prop(t, dirNames[d]) == "true"
		}
		if !any {
			return broken()
		}
		r.State = t
		return r
	case isA(name, "MultifaceBlock"):
		if prop(s, dirNames[dir]) == "true" && !multifaceAttach(n, dir) {
			t := with(s, dirNames[dir], "false")
			any := false
			for d := 0; d < 6; d++ {
				any = any || hasProp(t, dirNames[d]) && prop(t, dirNames[d]) == "true"
			}
			if !any {
				return broken()
			}
			r.State = t
		}
		return r
	case isA(name, "VegetationBlock"), isA(name, "CarpetBlock"), isA(name, "SnowLayerBlock"), isA(name, "FrogspawnBlock"):
		if !cx.canSurvive(s, pos) {
			return broken()
		}
	case isA(name, "LeavesBlock"):
		d := 7
		if inTag("logs", n) {
			d = 0
		} else if hasProp(n, "distance") {
			d = atoi(prop(n, "distance"))
		}
		if d+1 != 1 || atoi(prop(s, "distance")) != d+1 {
			r.BlockTick = 1
		}
	case isA(name, "ScaffoldingBlock"):
		r.BlockTick = 1
	case isA(name, "FallingBlock"):
		r.BlockTick = 2
	case isA(name, "FarmlandBlock") || isA(name, "PathBlock"):
		if dir == Up && !cx.canSurvive(s, pos) {
			r.BlockTick = 1
		}
	case isA(name, "GrowingPlantBlock"):
		g := growthDir(name)
		if dir == Opposite(g) && !cx.canSurvive(s, pos) {
			r.BlockTick = 1
		}
		if isA(name, "GrowingPlantHeadBlock") && dir == g && (sameBlock(n, s) || bname(n) == name+"_plant") {
			// GrowingPlantHeadBlock.updateShape:先に頭が伸びたら、いまの頭は体になる(洞窟のツタは実の有無を引き継ぐ)
			b, _ := defaultOf(name + "_plant")
			if hasProp(s, "berries") {
				b = with(b, "berries", prop(s, "berries"))
			}
			r.State = b
			return r
		}
		if name == "kelp" || name == "kelp_plant" {
			r.FluidTick = true // scheduleFluidTicks:水の tick を予約する
		}
		if strings_HasSuffix(name, "_plant") && dir == g && !sameBlock(n, s) && bname(n) != trimPlant(name) {
			h, _ := defaultOf(trimPlant(name))
			r.State = h
			return r
		}
	case isA(name, "ChorusPlantBlock"):
		if !cx.canSurvive(s, pos) {
			r.BlockTick = 1
		}
		if dir >= 0 {
			c := bname(n) == "chorus_plant" || bname(n) == "chorus_flower" || (dir == Down && bname(n) == "end_stone")
			r.State = with(s, dirNames[dir], boolStr(c))
		}
		return r
	case isA(name, "ChorusFlowerBlock"):
		if dir != Up && !cx.canSurvive(s, pos) {
			r.BlockTick = 1
		}
	case isA(name, "FenceGateBlock"):
		if axisOf(dir) == axisOf(clockwise(dirOf(prop(s, "facing")))) {
			in := isWall(n) || isWall(cx.w.at(rel(pos, Opposite(dir))))
			r.State = with(s, "in_wall", boolStr(in))
		}
		return r
	case isA(name, "ChestBlock"):
		r.State = cx.chestShape(s, dir, n)
		return r
	case isA(name, "RedstoneWireBlock"):
		if dir == Down {
			return r
		}
		wasDot := wireDot(s)
		t := cx.redstoneState(s, pos, wasDot)
		if dir == Up {
			return r
		}
		r.State = t
		return r
	}
	if t := cx.updateShape(r.State, dir, n, pos, npos); t != r.State {
		r.State = t
	}
	return r
}

func trimPlant(name string) string {
	if len(name) > 6 && name[len(name)-6:] == "_plant" {
		return name[:len(name)-6]
	}
	return name
}

func strings_HasSuffix(s, suf string) bool { return len(s) >= len(suf) && s[len(s)-len(suf):] == suf }

func chestConnected(s uint16) int {
	f := dirOf(prop(s, "facing"))
	if prop(s, "type") == "left" {
		return clockwise(f)
	}
	return counterClockwise(f)
}

// chestShape は ChestBlock.updateShape(隣の箱との合体・分離)。
func (cx *ctx) chestShape(s uint16, dir int, n uint16) uint16 {
	if sameBlock(n, s) && isHorizontal(dir) {
		t := prop(n, "type")
		if prop(s, "type") == "single" && t != "single" && prop(s, "facing") == prop(n, "facing") && chestConnected(n) == Opposite(dir) {
			o := "left"
			if t == "left" {
				o = "right"
			}
			return with(s, "type", o)
		}
		return s
	}
	if prop(s, "type") != "single" && chestConnected(s) == dir {
		return with(s, "type", "single")
	}
	return s
}

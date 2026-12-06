package placement

import "strings"

// バニラの Java クラスの継承(classes_gen.go)にもとづく振る舞いの判定。
// 名前の末尾などで推測すると別のブロックに当たってしまうので(sea_lantern が lantern に当たるなど)、
// クラスで引く。

var extraClassState []func(cx *ctx, name string, s uint16) (uint16, bool, bool)

var chainCache = map[string][]string{}

// chainOf はブロック名のクラスの並び(葉から順)。
func chainOf(name string) []string {
	if c, ok := chainCache[name]; ok {
		return c
	}
	c := strings.Split(blockChain[name], ":")
	chainCache[name] = c
	return c
}

func isA(name, cls string) bool {
	for _, c := range chainOf(name) {
		if c == cls {
			return true
		}
	}
	return false
}

func isAs(s uint16, cls string) bool { return isA(bname(s), cls) }

// Light は明るさを返せる World(任意)。なければ 15(明るい)として扱う。
type Light interface {
	RawBrightness(x, y, z int) int
}

func (cx *ctx) brightness(pos [3]int) int {
	if l, ok := cx.w.base.(Light); ok {
		return l.RawBrightness(pos[0], pos[1], pos[2])
	}
	return 15
}

// collisionFaceFull は、当たり判定の面 d が丸ごと埋まっているか(Block.isFaceFull)。
func collisionFaceFull(s uint16, d int) bool {
	const e = 0.0005
	var t [6]float64
	switch d {
	case Down:
		t = [6]float64{0, 0, 0, 1, e, 1}
	case Up:
		t = [6]float64{0, 1 - e, 0, 1, 1, 1}
	case North:
		t = [6]float64{0, 0, 0, 1, 1, e}
	case South:
		t = [6]float64{0, 0, 1 - e, 1, 1, 1}
	case West:
		t = [6]float64{0, 0, 0, e, 1, 1}
	default:
		t = [6]float64{1 - e, 0, 0, 1, 1, 1}
	}
	b := st(s).Collision
	return len(b) > 0 && covers(b, t)
}

func isLava(s uint16) bool {
	f := st(s).Fluid
	return f != nil && f.Type == "minecraft:lava"
}

func isWater(s uint16) bool {
	f := st(s).Fluid
	return f != nil && f.Type == "minecraft:water"
}

func fullWater(s uint16) bool { return isWater(s) && st(s).Fluid.Source }

// supportTagFor は、Vegetation 系のブロックが乗れる下のブロックのタグ。
func vegetationMayPlaceOn(name string, below uint16, cx *ctx, pos [3]int) bool {
	switch {
	case isA(name, "SeagrassBlock") || isA(name, "TallSeagrassBlock"):
		return sturdy(below, Up) && !inTag("cannot_support_seagrass", below)
	case isA(name, "LilyPadBlock"):
		above := cx.w.at(rel(pos, Up))
		return (isWater(below) || inTag("supports_lily_pad", below)) && st(above).Fluid == nil
	case isA(name, "AzaleaBlock"):
		return inTag("supports_azalea", below)
	case isA(name, "WitherRoseBlock"):
		return inTag("supports_wither_rose", below)
	case isA(name, "NetherSproutsBlock"):
		return inTag("supports_nether_sprouts", below)
	case isA(name, "NetherRootsBlock"):
		return inTag("supports_"+name, below)
	case isA(name, "NetherFungusBlock"):
		return inTag("supports_"+name, below)
	case isA(name, "NetherWartBlock"):
		return inTag("supports_nether_wart", below)
	case isA(name, "CropBlock") || isA(name, "PitcherCropBlock"):
		return inTag("supports_crops", below)
	case isA(name, "AttachedStemBlock"):
		return inTag("supports_"+strings.TrimPrefix(name, "attached_")+"_fruit", below)
	case isA(name, "StemBlock"):
		return inTag("supports_"+name, below)
	case isA(name, "MangrovePropaguleBlock"):
		return inTag("supports_mangrove_propagule", below)
	case isA(name, "SmallDripleafBlock"):
		return inTag("supports_small_dripleaf", below) || fullWater(cx.w.at(pos)) && inTag("supports_vegetation", below)
	case isA(name, "CactusFlowerBlock"):
		return inTag("support_override_cactus_flower", below) || supportsCenter(below, Up)
	case isA(name, "SeaPickleBlock"):
		return len(st(below).Collision) > 0 && collisionFaceFull(below, Up) || sturdy(below, Up) || seaPickleFace(below)
	case isA(name, "MushroomBlock"):
		return st(below).Occlude
	case isA(name, "DryVegetationBlock"):
		return inTag("supports_dry_vegetation", below)
	}
	return inTag("supports_vegetation", below)
}

// seaPickleFace は、上の面に当たり判定が何かある(空でない)か。
func seaPickleFace(below uint16) bool {
	for _, b := range st(below).Collision {
		if b[4] >= 1 {
			return true
		}
	}
	return false
}

// growthDir は GrowingPlant 系の育つ向き。
func growthDir(name string) int {
	switch name {
	case "kelp", "kelp_plant", "twisting_vines", "twisting_vines_plant":
		return Up
	}
	return Down
}

func multifaceAttach(s uint16, d int) bool {
	// 隣 s の、d の向きの面(= d の反対側)が、丸ごと埋まっているか
	return sturdy(s, Opposite(d)) || collisionFaceFull(s, Opposite(d))
}

// canSurviveClass は、クラスにもとづく canSurvive。handled=false なら呼び出し側の別の規則に任せる。
func (cx *ctx) canSurviveClass(s uint16, pos [3]int) (ok, handled bool) {
	name := bname(s)
	w := cx.w
	below := w.at(rel(pos, Down))
	above := w.at(rel(pos, Up))
	facing := func() int { return dirOf(prop(s, "facing")) }
	switch {
	case isA(name, "CactusBlock"):
		for _, d := range horizDirs {
			n := w.at(rel(pos, d))
			if st(n).Solid || isLava(n) {
				return false, true
			}
		}
		return (sameBlock(below, s) || inTag("supports_cactus", below)) && !st(above).Liquid, true
	case isA(name, "SugarCaneBlock"):
		if sameBlock(below, s) {
			return true, true
		}
		if inTag("supports_sugar_cane", below) {
			bp := rel(pos, Down)
			for _, d := range horizDirs {
				n := w.at(rel(bp, d))
				if isWater(n) || inTag("supports_sugar_cane_adjacently", n) {
					return true, true
				}
			}
		}
		return false, true
	case isA(name, "CakeBlock") || isA(name, "CandleCakeBlock"):
		return st(below).Solid, true
	case isA(name, "CarpetBlock"):
		return !isAir(below), true
	case isA(name, "MossyCarpetBlock"):
		if prop(s, "bottom") == "true" {
			return !isAir(below), true
		}
		return sameBlock(below, s) && prop(below, "bottom") == "true", true
	case isA(name, "LeafLitterBlock"):
		return sturdy(below, Up), true
	case isA(name, "SnowLayerBlock"):
		if inTag("cannot_support_snow_layer", below) {
			return false, true
		}
		if inTag("support_override_snow_layer", below) {
			return true, true
		}
		return collisionFaceFull(below, Up) || sameBlock(below, s) && prop(below, "layers") == "8", true
	case isA(name, "HangingRootsBlock"):
		return sturdy(above, Down), true
	case isA(name, "SporeBlossomBlock"):
		return supportsCenter(above, Down) && !isWater(w.at(pos)), true
	case isA(name, "HangingMossBlock"):
		return multifaceAttach(above, Up) || sameBlock(above, s), true
	case isA(name, "LanternBlock"):
		d := Down
		if prop(s, "hanging") == "true" {
			d = Up
		}
		return supportsCenter(w.at(rel(pos, d)), Opposite(d)), true
	case isA(name, "CandleBlock"):
		return supportsCenter(below, Up), true
	case isA(name, "LadderBlock"), isA(name, "TripWireHookBlock"), isA(name, "ShelfMushroomBlock"),
		isA(name, "BaseCoralWallFanBlock"), isA(name, "AmethystClusterBlock"):
		f := facing()
		if isA(name, "TripWireHookBlock") && !isHorizontal(f) {
			return false, true
		}
		return sturdy(w.at(rel(pos, Opposite(f))), f), true
	case isA(name, "BaseCoralPlantTypeBlock"):
		return sturdy(below, Up), true
	case isA(name, "MultifaceBlock"):
		any := false
		for d := 0; d < 6; d++ {
			if prop(s, dirNames[d]) != "true" {
				continue
			}
			if !multifaceAttach(w.at(rel(pos, d)), d) {
				return false, true
			}
			any = true
		}
		return any, true
	case isA(name, "VineBlock"):
		return vineFaces(cx, s, pos) > 0, true
	case isA(name, "GrowingPlantBlock"):
		g := growthDir(name)
		bp := rel(pos, Opposite(g))
		b := w.at(bp)
		if isA(name, "KelpBlock") || isA(name, "KelpPlantBlock") {
			if inTag("cannot_support_kelp", b) {
				return false, true
			}
		}
		if sameBlock(b, s) {
			return true, true
		}
		head, body := name, name
		switch {
		case strings.HasSuffix(name, "_plant"):
			head = strings.TrimSuffix(name, "_plant")
		default:
			body = name + "_plant"
		}
		if bname(b) == head || bname(b) == body {
			return true, true
		}
		return sturdy(b, g), true
	case isA(name, "TallSeagrassBlock"):
		if prop(s, "half") == "upper" {
			return sameBlock(below, s) && prop(below, "half") == "lower", true
		}
		return vegetationMayPlaceOn(name, below, cx, pos) && fullWater(w.at(pos)), true
	case isA(name, "DoublePlantBlock"):
		if prop(s, "half") == "upper" {
			if isA(name, "SmallDripleafBlock") || true {
				return sameBlock(below, s) && prop(below, "half") == "lower", true
			}
		}
		return vegetationMayPlaceOn(name, below, cx, pos), true
	case isA(name, "BambooStalkBlock") || isA(name, "BambooSaplingBlock"):
		return inTag("supports_bamboo", below), true
	case isA(name, "BigDripleafBlock"):
		return isAs(below, "BigDripleafBlock") || bname(below) == "big_dripleaf_stem" || inTag("supports_big_dripleaf", below), true
	case isA(name, "BigDripleafStemBlock"):
		a := bname(above)
		return (sameBlock(below, s) || inTag("supports_big_dripleaf", below)) && (sameBlock(above, s) || a == "big_dripleaf"), true
	case isA(name, "CocoaBlock"):
		return inTag("supports_cocoa", w.at(rel(pos, facing()))), true
	case isA(name, "ChorusFlowerBlock"):
		if bname(below) == "chorus_plant" || inTag("supports_chorus_flower", below) {
			return true, true
		}
		if !isAir(below) {
			return false, true
		}
		seen := false
		for _, d := range horizDirs {
			n := w.at(rel(pos, d))
			if bname(n) == "chorus_plant" {
				if seen {
					return false, true
				}
				seen = true
			} else if !isAir(n) {
				return false, true
			}
		}
		return seen, true
	case isA(name, "ChorusPlantBlock"):
		flag := !isAir(above) && !isAir(below)
		for _, d := range horizDirs {
			n := w.at(rel(pos, d))
			if sameBlock(n, s) {
				if flag {
					return false, true
				}
				nb := w.at(rel(rel(pos, d), Down))
				if sameBlock(nb, s) || inTag("supports_chorus_plant", nb) {
					return true, true
				}
			}
		}
		return sameBlock(below, s) || inTag("supports_chorus_plant", below), true
	case isA(name, "SpeleothemBlock"):
		return speleothemValid(cx, pos, dirOf(prop(s, "vertical_direction")), s), true
	case isA(name, "FarmlandBlock") || isA(name, "PathBlock"):
		return !st(above).Solid || isA(bname(above), "FenceGateBlock") || (isA(name, "FarmlandBlock") && inTag("maintains_farmland", above)), true
	case isA(name, "MushroomBlock"):
		if inTag("overrides_mushroom_light_requirement", below) {
			return true, true
		}
		return cx.brightness(pos) < 13 && vegetationMayPlaceOn(name, below, cx, pos), true
	case isA(name, "FrogspawnBlock"):
		return (isWater(below) || inTag("supports_frogspawn", below)) && st(above).Fluid == nil, true
	case isA(name, "MangrovePropaguleBlock") && prop(s, "hanging") == "true":
		return inTag("supports_hanging_mangrove_propagule", above), true
	case isA(name, "VegetationBlock"):
		return vegetationMayPlaceOn(name, below, cx, pos), true
	}
	return false, false
}

// vineFaces は、いま付いていられる面の数(Vine.getUpdatedState の hasFaces 相当)。
func vineFaces(cx *ctx, s uint16, pos [3]int) int {
	n := 0
	for d := 1; d < 6; d++ {
		if prop(s, dirNames[d]) != "true" {
			continue
		}
		if vineCanSupport(cx, pos, d) {
			n++
			continue
		}
		if d >= North { // 上の vine の同じ面で支えられる
			u := cx.w.at(rel(pos, Up))
			if sameBlock(u, s) && prop(u, dirNames[d]) == "true" {
				n++
			}
		}
	}
	if prop(s, "up") == "true" && n == 0 && false {
		return 0
	}
	return n
}

func vineCanSupport(cx *ctx, pos [3]int, d int) bool {
	if d == Down {
		return false
	}
	n := cx.w.at(rel(pos, d))
	return multifaceAttach(n, d)
}

// classState は、クラスごとの getStateForPlacement。handled=false なら従来の規則に任せる。
func (cx *ctx) classState(name string, s uint16) (uint16, bool, bool) {
	old := cx.w.at(cx.pos)
	for _, f := range extraClassState {
		if t, ok, handled := f(cx, name, s); handled {
			return t, ok, true
		}
	}
	switch {
	case isA(name, "LadderBlock") || isA(name, "TripWireHookBlock") || isA(name, "ShelfMushroomBlock") || isA(name, "BaseCoralWallFanBlock"):
		if isA(name, "LadderBlock") && !cx.replaceClicked {
			n := cx.w.at(rel(cx.clicked, Opposite(cx.c.Face)))
			if bname(n) == name && dirOf(prop(n, "facing")) == cx.c.Face {
				return 0, false, true
			}
		}
		for _, d := range cx.looks {
			if !isHorizontal(d) {
				continue
			}
			t := withDir(s, "facing", Opposite(d))
			if hasProp(t, "waterlogged") {
				t = with(t, "waterlogged", boolStr(isWaterSource(old)))
			}
			if cx.canSurvive(t, cx.pos) {
				return t, true, true
			}
		}
		return 0, false, true
	case isA(name, "KelpBlock") || isA(name, "SeagrassBlock"):
		if !fullWater(old) {
			return 0, false, true
		}
		if isA(name, "KelpBlock") {
			return s, true, true
		}
		return s, true, true
	case isA(name, "GrowingPlantHeadBlock") || isA(name, "GrowingPlantBodyBlock"):
		head := strings.TrimSuffix(name, "_plant")
		g := growthDir(name)
		n := cx.w.at(rel(cx.pos, g))
		if bname(n) == head || bname(n) == head+"_plant" {
			b, _ := defaultOf(head + "_plant")
			return b, true, true
		}
		h, _ := defaultOf(head)
		return h, true, true
	case isA(name, "MultifaceBlock") && !isA(name, "VineBlock"):
		for _, d := range cx.looks {
			if !multifaceFaceOK(s, d) {
				continue
			}
			if sameBlock(old, s) && prop(old, dirNames[d]) == "true" {
				continue
			}
			if !multifaceAttach(cx.w.at(rel(cx.pos, d)), d) {
				continue
			}
			var t uint16
			switch {
			case sameBlock(old, s):
				t = old
			case isWaterSource(old):
				t = with(s, "waterlogged", "true")
			default:
				t = s
			}
			return with(t, dirNames[d], "true"), true, true
		}
		return 0, false, true
	case isA(name, "ChestBlock"):
		// ChestBlock.getStateForPlacement
		partner := func(d int) int {
			n := cx.w.at(rel(cx.pos, d))
			if sameBlock(n, s) && prop(n, "type") == "single" {
				return dirOf(prop(n, "facing"))
			}
			return -1
		}
		f := Opposite(cx.hdir)
		typ := "single"
		sneak := cx.c.Sneak
		face := cx.c.Face
		if isHorizontal(face) && sneak {
			d := partner(Opposite(face))
			if d >= 0 && axisOf(d) != axisOf(face) {
				f = d
				if counterClockwise(d) == Opposite(face) {
					typ = "right"
				} else {
					typ = "left"
				}
			}
		}
		if typ == "single" && !sneak {
			if f == partner(clockwise(f)) {
				typ = "left"
			} else if f == partner(counterClockwise(f)) {
				typ = "right"
			}
		}
		t := with(withDir(s, "facing", f), "type", typ)
		return with(t, "waterlogged", boolStr(isWaterSource(old))), true, true
	case isA(name, "LanternBlock"):
		for _, d := range cx.looks {
			if d != Up && d != Down {
				continue
			}
			t := with(s, "hanging", boolStr(d == Up))
			if cx.canSurvive(t, cx.pos) {
				return with(t, "waterlogged", boolStr(isWater(old))), true, true
			}
		}
		return 0, false, true
	case isA(name, "LeavesBlock"):
		t := with(s, "persistent", "true")
		t = with(t, "waterlogged", boolStr(isWater(old)))
		return with(t, "distance", itoa(cx.leafDistance(cx.pos))), true, true
	case isA(name, "CocoaBlock"):
		for _, d := range cx.looks {
			if !isHorizontal(d) {
				continue
			}
			t := withDir(s, "facing", d)
			if cx.canSurvive(t, cx.pos) {
				return t, true, true
			}
		}
		return 0, false, true
	case isA(name, "BambooStalkBlock"):
		if st(old).Fluid != nil {
			return 0, false, true
		}
		below := cx.w.at(rel(cx.pos, Down))
		if !inTag("supports_bamboo", below) {
			return 0, false, true
		}
		switch bname(below) {
		case "bamboo_sapling":
			return with(s, "age", "0"), true, true
		case "bamboo":
			a := "0"
			if atoi(prop(below, "age")) > 0 {
				a = "1"
			}
			return with(s, "age", a), true, true
		}
		if bname(cx.w.at(rel(cx.pos, Up))) == "bamboo" {
			return with(s, "age", "0"), true, true
		}
		sp, _ := defaultOf("bamboo_sapling")
		return sp, true, true
	case isA(name, "BigDripleafBlock"):
		below := cx.w.at(rel(cx.pos, Down))
		f := Opposite(cx.hdir)
		if bname(below) == "big_dripleaf" || bname(below) == "big_dripleaf_stem" {
			f = dirOf(prop(below, "facing"))
		}
		t := withDir(s, "facing", f)
		return with(t, "waterlogged", boolStr(isWaterSource(old))), true, true
	case isA(name, "ChorusPlantBlock"):
		p := cx.pos
		for i := 0; i < 6; i++ {
			n := cx.w.at(rel(p, i))
			c := bname(n) == "chorus_plant" || bname(n) == "chorus_flower" || (i == Down && bname(n) == "end_stone")
			s = with(s, dirNames[i], boolStr(c))
		}
		return s, true, true
	case isA(name, "FarmlandBlock") || isA(name, "PathBlock"):
		if cx.canSurvive(s, cx.pos) {
			return s, true, true
		}
		d, _ := defaultOf("dirt")
		return d, true, true
	case isA(name, "SpeleothemBlock"):
		vd := Down
		for _, d := range OrderedByNearest(cx.c.Yaw, cx.c.Pitch) {
			if d == Up || d == Down {
				vd = d
				break
			}
		}
		tip := Opposite(vd)
		if !speleothemValid(cx, cx.pos, tip, s) {
			tip = Opposite(tip)
			if !speleothemValid(cx, cx.pos, tip, s) {
				return 0, false, true
			}
		}
		t := with(s, "vertical_direction", dirNames[tip])
		t = with(t, "thickness", cx.speleothemThickness(cx.pos, tip, s, !cx.c.Sneak))
		return with(t, "waterlogged", boolStr(isWater(old))), true, true
	case isA(name, "RedstoneWireBlock"):
		return cx.redstoneState(s, cx.pos, false), true, true
	case isA(name, "MossyCarpetBlock"):
		return cx.mossyUpdated(s, cx.pos, true), true, true
	case isA(name, "VineBlock"):
		t := s
		own := sameBlock(old, s)
		if own {
			t = old
		}
		for _, d := range cx.looks {
			if d == Down {
				continue
			}
			if own && prop(old, dirNames[d]) == "true" {
				continue
			}
			if cx.vineSupport(cx.pos, d) {
				return with(t, dirNames[d], "true"), true, true
			}
		}
		if own {
			return t, true, true
		}
		return 0, false, true
	}
	return 0, false, false
}

func multifaceFaceOK(s uint16, d int) bool { return hasProp(s, dirNames[d]) }

// vineSupport は Vine.canSupportAtFace。
func (cx *ctx) vineSupport(pos [3]int, d int) bool {
	if d == Down {
		return false
	}
	if multifaceAttach(cx.w.at(rel(pos, d)), d) {
		return true
	}
	if d >= North {
		u := cx.w.at(rel(pos, Up))
		return isAs(u, "VineBlock") && prop(u, dirNames[d]) == "true"
	}
	return false
}

// mossyUpdated は MossyCarpetBlock.getUpdatedState。
func (cx *ctx) mossyUpdated(s uint16, pos [3]int, placing bool) uint16 {
	flag := placing || prop(s, "bottom") == "true"
	for _, d := range horizDirs {
		p := dirNames[d]
		side := "none"
		if multifaceAttach(cx.w.at(rel(pos, d)), d) {
			if flag {
				side = "low"
			} else {
				side = prop(s, p)
			}
		}
		if side == "low" {
			u := cx.w.at(rel(pos, Up))
			if bname(u) == bname(s) && prop(u, p) != "none" && prop(u, "bottom") != "true" {
				side = "tall"
			}
		}
		if prop(s, "bottom") != "true" {
			b := cx.w.at(rel(pos, Down))
			if bname(b) == bname(s) && prop(b, p) == "none" {
				side = "none"
			}
		}
		s = with(s, p, side)
	}
	return s
}

func mossyHasFaces(s uint16) bool {
	if prop(s, "bottom") == "true" {
		return true
	}
	for _, d := range horizDirs {
		if prop(s, dirNames[d]) != "none" {
			return true
		}
	}
	return false
}

func scaffoldDistance(cx *ctx, pos [3]int) int {
	b := cx.w.at(rel(pos, Down))
	d := 7
	if isAs(b, "ScaffoldingBlock") {
		d = atoi(prop(b, "distance"))
	} else if sturdy(b, Up) {
		return 0
	}
	for _, h := range horizDirs {
		n := cx.w.at(rel(pos, h))
		if !isAs(n, "ScaffoldingBlock") {
			continue
		}
		d = min(d, atoi(prop(n, "distance"))+1)
		if d == 1 {
			break
		}
	}
	return d
}

// instrumentOf は note block の楽器の名前と、頭(上に置いたときだけ鳴るもの)かどうか。
func instrumentOf(s uint16) (string, bool) {
	ins, ok := blockInstrument[bname(s)]
	if !ok {
		ins = "harp"
	}
	switch ins {
	case "zombie", "skeleton", "creeper", "dragon", "wither_skeleton", "piglin", "custom_head":
		return ins, true
	}
	return ins, false
}

func init() {
	extraClassState = append(extraClassState, func(cx *ctx, name string, s uint16) (uint16, bool, bool) {
		switch {
		case isA(name, "HopperBlock"):
			f := Opposite(cx.c.Face)
			if f == Up || f == Down {
				f = Down
			}
			return withDir(s, "facing", f), true, true
		case isA(name, "CrafterBlock"):
			front := Opposite(OrderedByNearest(cx.c.Yaw, cx.c.Pitch)[0])
			top := Up
			switch front {
			case Down:
				top = Opposite(cx.hdir)
			case Up:
				top = cx.hdir
			}
			return with(s, "orientation", dirNames[front]+"_"+dirNames[top]), true, true
		case isA(name, "NoteBlock"):
			ins, top := instrumentOf(cx.w.at(rel(cx.pos, Up)))
			if !top {
				ins, top = instrumentOf(cx.w.at(rel(cx.pos, Down)))
				if top {
					ins = "harp"
				}
			}
			return with(s, "instrument", ins), true, true
		case isA(name, "ScaffoldingBlock"):
			d := scaffoldDistance(cx, cx.pos)
			s = with(s, "distance", itoa(d))
			s = with(s, "waterlogged", boolStr(isWater(cx.w.at(cx.pos))))
			bottom := d > 0 && !isAs(cx.w.at(rel(cx.pos, Down)), "ScaffoldingBlock")
			return with(s, "bottom", boolStr(bottom)), true, true
		}
		return 0, false, false
	})
}

// leafDistance は LeavesBlock.updateDistance(近くの丸太までの距離、7 が最大)。
func (cx *ctx) leafDistance(pos [3]int) int {
	d := 7
	for i := 0; i < 6; i++ {
		n := cx.w.at(rel(pos, i))
		v := 7
		switch {
		case inTag("logs", n):
			v = 0
		case hasProp(n, "distance"):
			v = atoi(prop(n, "distance"))
		}
		d = min(d, v+1)
		if d == 1 {
			break
		}
	}
	return d
}

func speleothemDir(n, s uint16, d int) bool {
	return inTag("speleothems", n) && hasProp(n, "vertical_direction") && dirOf(prop(n, "vertical_direction")) == d
}

func speleothemValid(cx *ctx, pos [3]int, d int, s uint16) bool {
	n := cx.w.at(rel(pos, Opposite(d)))
	return sturdy(n, d) || speleothemDir(n, s, d) && sameBlock(n, s)
}

func (cx *ctx) speleothemThickness(pos [3]int, d int, s uint16, merge bool) string {
	n := cx.w.at(rel(pos, d))
	if speleothemDir(n, s, Opposite(d)) && sameBlock(n, s) {
		if merge || prop(n, "thickness") == "tip_merge" {
			return "tip_merge"
		}
		return "tip"
	}
	if !speleothemDir(n, s, d) {
		return "tip"
	}
	if t := prop(n, "thickness"); t == "tip" || t == "tip_merge" {
		return "frustum"
	}
	m := cx.w.at(rel(pos, Opposite(d)))
	if !speleothemDir(m, s, d) {
		return "base"
	}
	return "middle"
}

// shouldRedstoneWireConnectTo は BlockBehaviour.shouldRedstoneWireConnectTo。d<0 は向きなし(null)。
func shouldWireConnect(n uint16, d int) bool {
	name := bname(n)
	switch {
	case isA(name, "RedstoneWireBlock"):
		return true
	case isA(name, "RepeaterBlock"):
		f := dirOf(prop(n, "facing"))
		return d >= 0 && (f == d || Opposite(f) == d)
	case isA(name, "ObserverBlock"):
		return d >= 0 && dirOf(prop(n, "facing")) == d
	}
	return st(n).SignalSource && d >= 0
}

func (cx *ctx) wireSide(pos [3]int, d int, ignoreAbove bool) string {
	sp := rel(pos, d)
	n := cx.w.at(sp)
	if ignoreAbove {
		ok := isA(bname(n), "TrapDoorBlock") || sturdy(n, Up) || bname(n) == "hopper"
		if ok && shouldWireConnect(cx.w.at(rel(sp, Up)), -1) {
			if sturdy(n, Opposite(d)) {
				return "up"
			}
			return "side"
		}
	}
	if shouldWireConnect(n, d) || !st(n).Conductor && shouldWireConnect(cx.w.at(rel(sp, Down)), -1) {
		return "side"
	}
	return "none"
}

func wireConnected(s uint16, d int) bool { return prop(s, dirNames[d]) != "none" }

func wireDot(s uint16) bool {
	for _, d := range horizDirs {
		if wireConnected(s, d) {
			return false
		}
	}
	return true
}

// redstoneState は RedStoneWireBlock.getConnectionState(周りから、つながり方を決め直す)。
func (cx *ctx) redstoneState(s uint16, pos [3]int, wasDot bool) uint16 {
	base, _ := defaultOf("redstone_wire")
	t := with(base, "power", prop(s, "power"))
	ignoreAbove := !st(cx.w.at(rel(pos, Up))).Conductor
	for _, d := range horizDirs {
		t = with(t, dirNames[d], cx.wireSide(pos, d, ignoreAbove))
	}
	if wasDot && wireDot(t) {
		return t
	}
	n, so, e, w := wireConnected(t, North), wireConnected(t, South), wireConnected(t, East), wireConnected(t, West)
	nsNone, ewNone := !n && !so, !e && !w
	if !w && nsNone {
		t = with(t, "west", "side")
	}
	if !e && nsNone {
		t = with(t, "east", "side")
	}
	if !n && ewNone {
		t = with(t, "north", "side")
	}
	if !so && ewNone {
		t = with(t, "south", "side")
	}
	return t
}

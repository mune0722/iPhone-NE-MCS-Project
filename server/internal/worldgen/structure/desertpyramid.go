package structure

import (
	"sort"
	"sync"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/feature"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

// desertPyramid は DesertPyramidPiece。
type desertPyramid struct {
	scattered
	hasPlacedChest [4]bool
	suspicious     [][3]int32 // potentialSuspiciousSandWorldPositions
	collapsedRoof  [3]int32   // randomCollapsedRoofPos(BlockPos.ZERO)
}

func newDesertPyramid(rnd feature.Random, x, z int32) *Piece {
	dir := randomHorizontal(rnd)
	d := &desertPyramid{scattered: scattered{21, 15, 21, -1}}
	p := &Piece{BB: makeScatteredBB(x, 64, z, dir, 21, 15, 21), Impl: d}
	p.Orient.set(dir, true)
	return p
}

func (d *desertPyramid) Tag() (string, map[string]any) {
	return "minecraft:tedp", d.tag(map[string]any{
		"hasPlacedChest0": b8(d.hasPlacedChest[0]), "hasPlacedChest1": b8(d.hasPlacedChest[1]),
		"hasPlacedChest2": b8(d.hasPlacedChest[2]), "hasPlacedChest3": b8(d.hasPlacedChest[3]),
	})
}

func (d *desertPyramid) MoveExtra(dx, dy, dz int32) {}

type desertStates struct {
	air, sandstone, cut, chis, slab, plate, tnt, sand, susp, orange, blue uint16
	stN, stS, stE, stW, stCCW                                             uint16
}

var (
	desertOnce sync.Once
	desertSt   desertStates
)

func desert() *desertStates {
	desertOnce.Do(func() {
		s := &desertSt
		s.air, s.sandstone, s.cut, s.chis = mustID("air"), mustID("sandstone"), mustID("cut_sandstone"), mustID("chiseled_sandstone")
		s.slab, s.plate, s.tnt = mustID("sandstone_slab"), mustID("stone_pressure_plate"), mustID("tnt")
		s.sand, s.susp = mustID("sand"), mustID("suspicious_sand")
		s.orange, s.blue = mustID("orange_terracotta"), mustID("blue_terracotta")
		s.stN = mustID("sandstone_stairs", "facing", "north")
		s.stS = mustID("sandstone_stairs", "facing", "south")
		s.stE = mustID("sandstone_stairs", "facing", "east")
		s.stW = mustID("sandstone_stairs", "facing", "west")
	})
	return &desertSt
}

func (d *desertPyramid) PostProcess(e *pieceEnv) {
	if !d.updateHeightPositionToLowestGroundHeight(e, -e.rnd.NextIntN(3)) {
		return
	}
	s := desert()
	w, dp := d.width, d.depth
	sandstone, air, cut, chis := s.sandstone, s.air, s.cut, s.chis
	orange, blue := s.orange, s.blue
	stN, stS, stE, stW := s.stN, s.stS, s.stE, s.stW
	e.generateBox(0, -4, 0, w-1, 0, dp-1, sandstone, sandstone, false)
	for i := int32(1); i <= 9; i++ {
		e.generateBox(i, i, i, w-1-i, i, dp-1-i, sandstone, sandstone, false)
		e.generateBox(i+1, i, i+1, w-2-i, i, dp-2-i, air, air, false)
	}
	for x := int32(0); x < w; x++ {
		for z := int32(0); z < dp; z++ {
			e.fillColumnDown(sandstone, x, -5, z)
		}
	}
	e.generateBox(0, 0, 0, 4, 9, 4, sandstone, air, false)
	e.generateBox(1, 10, 1, 3, 10, 3, sandstone, sandstone, false)
	e.placeBlock(stN, 2, 10, 0)
	e.placeBlock(stS, 2, 10, 4)
	e.placeBlock(stE, 0, 10, 2)
	e.placeBlock(stW, 4, 10, 2)
	e.generateBox(w-5, 0, 0, w-1, 9, 4, sandstone, air, false)
	e.generateBox(w-4, 10, 1, w-2, 10, 3, sandstone, sandstone, false)
	e.placeBlock(stN, w-3, 10, 0)
	e.placeBlock(stS, w-3, 10, 4)
	e.placeBlock(stE, w-5, 10, 2)
	e.placeBlock(stW, w-1, 10, 2)
	e.generateBox(8, 0, 0, 12, 4, 4, sandstone, air, false)
	e.generateBox(9, 1, 0, 11, 3, 4, air, air, false)
	e.placeBlock(cut, 9, 1, 1)
	e.placeBlock(cut, 9, 2, 1)
	e.placeBlock(cut, 9, 3, 1)
	e.placeBlock(cut, 10, 3, 1)
	e.placeBlock(cut, 11, 3, 1)
	e.placeBlock(cut, 11, 2, 1)
	e.placeBlock(cut, 11, 1, 1)
	e.generateBox(4, 1, 1, 8, 3, 3, sandstone, air, false)
	e.generateBox(4, 1, 2, 8, 2, 2, air, air, false)
	e.generateBox(12, 1, 1, 16, 3, 3, sandstone, air, false)
	e.generateBox(12, 1, 2, 16, 2, 2, air, air, false)
	e.generateBox(5, 4, 5, w-6, 4, dp-6, sandstone, sandstone, false)
	e.generateBox(9, 4, 9, 11, 4, 11, air, air, false)
	e.generateBox(8, 1, 8, 8, 3, 8, cut, cut, false)
	e.generateBox(12, 1, 8, 12, 3, 8, cut, cut, false)
	e.generateBox(8, 1, 12, 8, 3, 12, cut, cut, false)
	e.generateBox(12, 1, 12, 12, 3, 12, cut, cut, false)
	e.generateBox(1, 1, 5, 4, 4, 11, sandstone, sandstone, false)
	e.generateBox(w-5, 1, 5, w-2, 4, 11, sandstone, sandstone, false)
	e.generateBox(6, 7, 9, 6, 7, 11, sandstone, sandstone, false)
	e.generateBox(w-7, 7, 9, w-7, 7, 11, sandstone, sandstone, false)
	e.generateBox(5, 5, 9, 5, 7, 11, cut, cut, false)
	e.generateBox(w-6, 5, 9, w-6, 7, 11, cut, cut, false)
	e.placeBlock(air, 5, 5, 10)
	e.placeBlock(air, 5, 6, 10)
	e.placeBlock(air, 6, 6, 10)
	e.placeBlock(air, w-6, 5, 10)
	e.placeBlock(air, w-6, 6, 10)
	e.placeBlock(air, w-7, 6, 10)
	e.generateBox(2, 4, 4, 2, 6, 4, air, air, false)
	e.generateBox(w-3, 4, 4, w-3, 6, 4, air, air, false)
	e.placeBlock(stN, 2, 4, 5)
	e.placeBlock(stN, 2, 3, 4)
	e.placeBlock(stN, w-3, 4, 5)
	e.placeBlock(stN, w-3, 3, 4)
	e.generateBox(1, 1, 3, 2, 2, 3, sandstone, sandstone, false)
	e.generateBox(w-3, 1, 3, w-2, 2, 3, sandstone, sandstone, false)
	e.placeBlock(sandstone, 1, 1, 2)
	e.placeBlock(sandstone, w-2, 1, 2)
	e.placeBlock(s.slab, 1, 2, 2)
	e.placeBlock(s.slab, w-2, 2, 2)
	e.placeBlock(stW, 2, 1, 2)
	e.placeBlock(stE, w-3, 1, 2)
	e.generateBox(4, 3, 5, 4, 3, 17, sandstone, sandstone, false)
	e.generateBox(w-5, 3, 5, w-5, 3, 17, sandstone, sandstone, false)
	e.generateBox(3, 1, 5, 4, 2, 16, air, air, false)
	e.generateBox(w-6, 1, 5, w-5, 2, 16, air, air, false)
	for i := int32(5); i <= 17; i += 2 {
		e.placeBlock(cut, 4, 1, i)
		e.placeBlock(chis, 4, 2, i)
		e.placeBlock(cut, w-5, 1, i)
		e.placeBlock(chis, w-5, 2, i)
	}
	for _, c := range [][2]int32{{10, 7}, {10, 8}, {9, 9}, {11, 9}, {8, 10}, {12, 10}, {7, 10}, {13, 10}, {9, 11}, {11, 11}, {10, 12}, {10, 13}} {
		e.placeBlock(orange, c[0], 0, c[1])
	}
	e.placeBlock(blue, 10, 0, 10)
	for i := int32(0); i <= w-1; i += w - 1 {
		e.placeBlock(cut, i, 2, 1)
		e.placeBlock(orange, i, 2, 2)
		e.placeBlock(cut, i, 2, 3)
		e.placeBlock(cut, i, 3, 1)
		e.placeBlock(orange, i, 3, 2)
		e.placeBlock(cut, i, 3, 3)
		e.placeBlock(orange, i, 4, 1)
		e.placeBlock(chis, i, 4, 2)
		e.placeBlock(orange, i, 4, 3)
		e.placeBlock(cut, i, 5, 1)
		e.placeBlock(orange, i, 5, 2)
		e.placeBlock(cut, i, 5, 3)
		e.placeBlock(orange, i, 6, 1)
		e.placeBlock(chis, i, 6, 2)
		e.placeBlock(orange, i, 6, 3)
		e.placeBlock(orange, i, 7, 1)
		e.placeBlock(orange, i, 7, 2)
		e.placeBlock(orange, i, 7, 3)
		e.placeBlock(cut, i, 8, 1)
		e.placeBlock(cut, i, 8, 2)
		e.placeBlock(cut, i, 8, 3)
	}
	for i := int32(2); i <= w-3; i += w - 5 {
		e.placeBlock(cut, i-1, 2, 0)
		e.placeBlock(orange, i, 2, 0)
		e.placeBlock(cut, i+1, 2, 0)
		e.placeBlock(cut, i-1, 3, 0)
		e.placeBlock(orange, i, 3, 0)
		e.placeBlock(cut, i+1, 3, 0)
		e.placeBlock(orange, i-1, 4, 0)
		e.placeBlock(chis, i, 4, 0)
		e.placeBlock(orange, i+1, 4, 0)
		e.placeBlock(cut, i-1, 5, 0)
		e.placeBlock(orange, i, 5, 0)
		e.placeBlock(cut, i+1, 5, 0)
		e.placeBlock(orange, i-1, 6, 0)
		e.placeBlock(chis, i, 6, 0)
		e.placeBlock(orange, i+1, 6, 0)
		e.placeBlock(orange, i-1, 7, 0)
		e.placeBlock(orange, i, 7, 0)
		e.placeBlock(orange, i+1, 7, 0)
		e.placeBlock(cut, i-1, 8, 0)
		e.placeBlock(cut, i, 8, 0)
		e.placeBlock(cut, i+1, 8, 0)
	}
	e.generateBox(8, 4, 0, 12, 6, 0, cut, cut, false)
	e.placeBlock(air, 8, 6, 0)
	e.placeBlock(air, 12, 6, 0)
	e.placeBlock(orange, 9, 5, 0)
	e.placeBlock(chis, 10, 5, 0)
	e.placeBlock(orange, 11, 5, 0)
	e.generateBox(8, -14, 8, 12, -11, 12, cut, cut, false)
	e.generateBox(8, -10, 8, 12, -10, 12, chis, chis, false)
	e.generateBox(8, -9, 8, 12, -9, 12, cut, cut, false)
	e.generateBox(8, -8, 8, 12, -1, 12, sandstone, sandstone, false)
	e.generateBox(9, -11, 9, 11, -1, 11, air, air, false)
	e.placeBlock(s.plate, 10, -11, 10)
	e.generateBox(9, -13, 9, 11, -13, 11, s.tnt, air, false)
	e.placeBlock(air, 8, -11, 10)
	e.placeBlock(air, 8, -10, 10)
	e.placeBlock(chis, 7, -10, 10)
	e.placeBlock(cut, 7, -11, 10)
	e.placeBlock(air, 12, -11, 10)
	e.placeBlock(air, 12, -10, 10)
	e.placeBlock(chis, 13, -10, 10)
	e.placeBlock(cut, 13, -11, 10)
	e.placeBlock(air, 10, -11, 8)
	e.placeBlock(air, 10, -10, 8)
	e.placeBlock(chis, 10, -10, 7)
	e.placeBlock(cut, 10, -11, 7)
	e.placeBlock(air, 10, -11, 12)
	e.placeBlock(air, 10, -10, 12)
	e.placeBlock(chis, 10, -10, 13)
	e.placeBlock(cut, 10, -11, 13)
	for _, dir := range [4]Direction{North, East, South, West} {
		k := dataValue2D(dir)
		if !d.hasPlacedChest[k] {
			st := dirStep[dir]
			d.hasPlacedChest[k] = e.createChest(10+st[0]*2, -11, 10+st[2]*2, "chests/desert_pyramid")
		}
	}
	d.addCellar(e)
}

func (d *desertPyramid) addCellar(e *pieceEnv) {
	pos := [3]int32{16, -4, 13}
	d.addCellarStairs(e, pos)
	d.addCellarRoom(e, pos)
}

func (d *desertPyramid) addCellarStairs(e *pieceEnv, p [3]int32) {
	s := desert()
	x, y, z := p[0], p[1], p[2]
	st := uint16(RotateState(int32(s.stN), RotCCW90))
	e.placeBlock(st, 13, -1, 17)
	e.placeBlock(st, 14, -2, 17)
	e.placeBlock(st, 15, -3, 17)
	sand, sandstone := s.sand, s.sandstone
	// WorldGenLevel.getRandom().nextBoolean()(バニラはシードで決まらない乱数。こちらは位置から決める)
	wp := e.worldPos(x, y, z)
	b := levelRandom(e.reg.Seed(), wp).NextBoolean()
	e.placeBlock(sand, x-4, y+4, z+4)
	e.placeBlock(sand, x-3, y+4, z+4)
	e.placeBlock(sand, x-2, y+4, z+4)
	e.placeBlock(sand, x-1, y+4, z+4)
	e.placeBlock(sand, x, y+4, z+4)
	e.placeBlock(sand, x-2, y+3, z+4)
	if b {
		e.placeBlock(sand, x-1, y+3, z+4)
		e.placeBlock(sandstone, x, y+3, z+4)
	} else {
		e.placeBlock(sandstone, x-1, y+3, z+4)
		e.placeBlock(sand, x, y+3, z+4)
	}
	e.placeBlock(sand, x-1, y+2, z+4)
	e.placeBlock(sandstone, x, y+2, z+4)
	e.placeBlock(sand, x, y+1, z+4)
}

func (d *desertPyramid) addCellarRoom(e *pieceEnv, p [3]int32) {
	s := desert()
	x, y, z := p[0], p[1], p[2]
	cut, chis := s.cut, s.chis
	e.generateBox(x-3, y+1, z-3, x-3, y+1, z+2, cut, cut, true)
	e.generateBox(x+3, y+1, z-3, x+3, y+1, z+2, cut, cut, true)
	e.generateBox(x-3, y+1, z-3, x+3, y+1, z-2, cut, cut, true)
	e.generateBox(x-3, y+1, z+3, x+3, y+1, z+3, cut, cut, true)
	e.generateBox(x-3, y+2, z-3, x-3, y+2, z+2, chis, chis, true)
	e.generateBox(x+3, y+2, z-3, x+3, y+2, z+2, chis, chis, true)
	e.generateBox(x-3, y+2, z-3, x+3, y+2, z-2, chis, chis, true)
	e.generateBox(x-3, y+2, z+3, x+3, y+2, z+3, chis, chis, true)
	e.generateBox(x-3, -1, z-3, x-3, -1, z+2, cut, cut, true)
	e.generateBox(x+3, -1, z-3, x+3, -1, z+2, cut, cut, true)
	e.generateBox(x-3, -1, z-3, x+3, -1, z-2, cut, cut, true)
	e.generateBox(x-3, -1, z+3, x+3, -1, z+3, cut, cut, true)
	d.placeSandBox(e, x-2, y+1, z-2, x+2, y+3, z+2)
	d.placeCollapsedRoof(e, x-2, y+4, z-2, x+2, z+2)
	orange, blue := s.orange, s.blue
	e.placeBlock(blue, x, y, z)
	e.placeBlock(orange, x+1, y, z-1)
	e.placeBlock(orange, x+1, y, z+1)
	e.placeBlock(orange, x-1, y, z-1)
	e.placeBlock(orange, x-1, y, z+1)
	e.placeBlock(orange, x+2, y, z)
	e.placeBlock(orange, x-2, y, z)
	e.placeBlock(orange, x, y, z+2)
	e.placeBlock(orange, x, y, z-2)
	e.placeBlock(orange, x+3, y, z)
	d.placeSand(e, x+3, y+1, z)
	d.placeSand(e, x+3, y+2, z)
	e.placeBlock(cut, x+4, y+1, z)
	e.placeBlock(chis, x+4, y+2, z)
	e.placeBlock(orange, x-3, y, z)
	d.placeSand(e, x-3, y+1, z)
	d.placeSand(e, x-3, y+2, z)
	e.placeBlock(cut, x-4, y+1, z)
	e.placeBlock(chis, x-4, y+2, z)
	e.placeBlock(orange, x, y, z+3)
	d.placeSand(e, x, y+1, z+3)
	d.placeSand(e, x, y+2, z+3)
	e.placeBlock(orange, x, y, z-3)
	d.placeSand(e, x, y+1, z-3)
	d.placeSand(e, x, y+2, z-3)
	e.placeBlock(cut, x, y+1, z-4)
	e.placeBlock(chis, x, -2, z-4)
}

func (d *desertPyramid) placeSand(e *pieceEnv, x, y, z int32) {
	d.suspicious = append(d.suspicious, e.worldPos(x, y, z))
}

func (d *desertPyramid) placeSandBox(e *pieceEnv, x0, y0, z0, x1, y1, z1 int32) {
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			for z := z0; z <= z1; z++ {
				d.placeSand(e, x, y, z)
			}
		}
	}
}

func (d *desertPyramid) placeCollapsedRoof(e *pieceEnv, x0, y, z0, x1, z1 int32) {
	s := desert()
	for x := x0; x <= x1; x++ {
		for z := z0; z <= z1; z++ {
			// WorldGenLevel.getRandom().nextFloat() < 0.33f(位置から決める。上の注を参照)
			wp := e.worldPos(x, y, z)
			if levelRandom(e.reg.Seed(), wp).NextFloat() < 0.33 {
				e.placeBlock(s.sandstone, x, y, z)
			} else {
				e.placeBlock(s.sand, x, y, z)
			}
		}
	}
	// RandomSource.createThreadLocalInstance(seed).forkPositional().at(角の位置)
	r := rng.NewLegacy(e.reg.Seed()).ForkPositional().At(e.worldPos(x0, y, z0)[0], e.worldPos(x0, y, z0)[1], e.worldPos(x0, y, z0)[2])
	xx := r.NextIntN(x1-x0+1) + x0
	zz := r.NextIntN(z1-z0+1) + z0
	d.collapsedRoof = [3]int32{e.worldX(xx, zz), e.worldY(y), e.worldZ(xx, zz)}
}

// desertAfterPlace は DesertPyramidStructure.afterPlace(疑わしい砂を置く)。
func desertAfterPlace(reg *feature.Region, _ feature.Random, clip BBox, s *Start) {
	set := map[[3]int32]bool{}
	var list [][3]int32
	add := func(p [3]int32) {
		if !set[p] {
			set[p] = true
			list = append(list, p)
		}
	}
	placeSusp := func(p [3]int32) {
		if clip.inside(p) {
			reg.SetBlock(p[0], p[1], p[2], desert().susp)
			reg.SetBlockEntity(p[0], p[1], p[2], map[string]any{
				"id": "minecraft:brushable_block", "LootTable": "minecraft:archaeology/desert_pyramid",
				"LootTableSeed": blockPosAsLong(p),
			})
		}
	}
	for _, pc := range s.Pieces {
		d, ok := pc.Impl.(*desertPyramid)
		if !ok {
			continue
		}
		for _, p := range d.suspicious {
			add(p)
		}
		placeSusp(d.collapsedRoof)
	}
	// SortedArraySet(Comparator = BlockPos の並び: Y→Z→X?)に集めて shuffle
	sort.Slice(list, func(i, j int) bool { return blockPosLess(list[i], list[j]) })
	bb := s.BBox()
	c := [3]int32{bb.MinX + (bb.MaxX-bb.MinX+1)/2, bb.MinY + (bb.MaxY-bb.MinY+1)/2, bb.MinZ + (bb.MaxZ-bb.MinZ+1)/2}
	r := rng.NewLegacy(reg.Seed()).ForkPositional().At(c[0], c[1], c[2])
	// Util.shuffle(list, random): 後ろから i = size..2 で swap(i-1, nextInt(i))
	for i := len(list); i > 1; i-- {
		j := int(r.NextIntN(int32(i)))
		list[i-1], list[j] = list[j], list[i-1]
	}
	n := min(len(set), int(r.NextIntN(3))+5) // nextInt(5, 8)
	for _, p := range list {
		if n > 0 {
			n--
			placeSusp(p)
		} else if clip.inside(p) {
			reg.SetBlock(p[0], p[1], p[2], desert().sand)
		}
	}
}

func blockPosAsLong(p [3]int32) int64 {
	return (int64(p[0])&0x3FFFFFF)<<38 | (int64(p[2])&0x3FFFFFF)<<12 | int64(p[1])&0xFFF
}

func blockPosLess(a, b [3]int32) bool {
	if a[1] != b[1] {
		return a[1] < b[1]
	}
	if a[2] != b[2] {
		return a[2] < b[2]
	}
	return a[0] < b[0]
}

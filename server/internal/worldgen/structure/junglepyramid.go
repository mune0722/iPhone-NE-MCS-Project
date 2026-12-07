package structure

import (
	"sync"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/feature"
)

// junglePyramid は JungleTemplePiece(ジャングルの神殿)。
type junglePyramid struct {
	scattered
	placedMainChest, placedHiddenChest, placedTrap1, placedTrap2 bool
}

func newJunglePyramid(rnd feature.Random, x, z int32) *Piece {
	dir := randomHorizontal(rnd)
	j := &junglePyramid{scattered: scattered{12, 10, 15, -1}}
	p := &Piece{BB: makeScatteredBB(x, 64, z, dir, 12, 10, 15), Impl: j}
	p.Orient.set(dir, true)
	return p
}

func (j *junglePyramid) Tag() (string, map[string]any) {
	return "minecraft:tejp", j.tag(map[string]any{
		"placedMainChest": b8(j.placedMainChest), "placedHiddenChest": b8(j.placedHiddenChest),
		"placedTrap1": b8(j.placedTrap1), "placedTrap2": b8(j.placedTrap2),
	})
}

func (j *junglePyramid) MoveExtra(dx, dy, dz int32) {}

type jungleStates struct {
	air, cobble, mossy                              uint16
	stE, stW, stS, stN                              uint16
	chis, wire, vine                                uint16
	hookE, hookW, hookN, hookS                      uint16
	twEW, twNS                                      uint16
	wireNS, wireNW, wireEW, wireWS, wireNSup, wire4 uint16
	vineS, vineE, lever, pistonUp, pistonW, repeat  uint16
}

var (
	jungleOnce sync.Once
	jungleSt   jungleStates
)

func jungle() *jungleStates {
	jungleOnce.Do(func() {
		s := &jungleSt
		s.air, s.cobble, s.mossy = mustID("air"), mustID("cobblestone"), mustID("mossy_cobblestone")
		s.stE = mustID("cobblestone_stairs", "facing", "east")
		s.stW = mustID("cobblestone_stairs", "facing", "west")
		s.stS = mustID("cobblestone_stairs", "facing", "south")
		s.stN = mustID("cobblestone_stairs", "facing", "north")
		s.chis = mustID("chiseled_stone_bricks")
		s.hookE = mustID("tripwire_hook", "facing", "east", "attached", "true")
		s.hookW = mustID("tripwire_hook", "facing", "west", "attached", "true")
		s.hookN = mustID("tripwire_hook", "facing", "north", "attached", "true")
		s.hookS = mustID("tripwire_hook", "facing", "south", "attached", "true")
		s.twEW = mustID("tripwire", "east", "true", "west", "true", "attached", "true")
		s.twNS = mustID("tripwire", "north", "true", "south", "true", "attached", "true")
		s.wireNS = mustID("redstone_wire", "north", "side", "south", "side")
		s.wireNW = mustID("redstone_wire", "north", "side", "west", "side")
		s.wireEW = mustID("redstone_wire", "east", "side", "west", "side")
		s.wireWS = mustID("redstone_wire", "west", "side", "south", "side")
		s.wireNSup = mustID("redstone_wire", "north", "side", "south", "up")
		s.wire4 = mustID("redstone_wire", "north", "side", "south", "side", "east", "side", "west", "side")
		s.vineS = mustID("vine", "south", "true")
		s.vineE = mustID("vine", "east", "true")
		s.lever = mustID("lever", "facing", "north", "face", "wall")
		s.pistonUp = mustID("sticky_piston", "facing", "up")
		s.pistonW = mustID("sticky_piston", "facing", "west")
		s.repeat = mustID("repeater", "facing", "north")
	})
	return &jungleSt
}

// mossStone は JungleTemplePiece$MossStoneSelector(0.4 未満の nextFloat で丸石、そうでなければ苔むした丸石)。
func (e *pieceEnv) mossStone() uint16 {
	if e.rnd.NextFloat() < 0.4 {
		return jungle().cobble
	}
	return jungle().mossy
}

// generateBoxSel は StructurePiece.generateBox(..., skipAir, random, selector)。
func (e *pieceEnv) generateBoxSel(x0, y0, z0, x1, y1, z1 int32, skipAir bool, sel func() uint16) {
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			for z := z0; z <= z1; z++ {
				if skipAir && isAirState(e.getBlock(x, y, z)) {
					continue
				}
				e.placeBlock(sel(), x, y, z)
			}
		}
	}
}

// createDispenser は StructurePiece.createDispenser。
func (e *pieceEnv) createDispenser(x, y, z int32, dir Direction, loot string) bool {
	p := e.worldPos(x, y, z)
	if !e.clip.inside(p) || blockstate_is(e.reg.State(p[0], p[1], p[2]), "minecraft:dispenser") {
		return false
	}
	id := mustID("dispenser", "facing", dirNames[dir])
	e.placeBlock(id, x, y, z)
	e.reg.SetBlockEntity(p[0], p[1], p[2], map[string]any{
		"id": "minecraft:dispenser", "LootTable": "minecraft:" + loot, "LootTableSeed": e.rnd.NextLong(),
	})
	return true
}

func (j *junglePyramid) PostProcess(e *pieceEnv) {
	if !j.updateAverageGroundHeight(e, 0) {
		return
	}
	s := jungle()
	w, d := j.width, j.depth
	air := s.air
	m := func() uint16 { return e.mossStone() }
	box := func(x0, y0, z0, x1, y1, z1 int32) { e.generateBoxSel(x0, y0, z0, x1, y1, z1, false, m) }
	box(0, -4, 0, w-1, 0, d-1)
	box(2, 1, 2, 9, 2, 2)
	box(2, 1, 12, 9, 2, 12)
	box(2, 1, 3, 2, 2, 11)
	box(9, 1, 3, 9, 2, 11)
	box(1, 3, 1, 10, 6, 1)
	box(1, 3, 13, 10, 6, 13)
	box(1, 3, 2, 1, 6, 12)
	box(10, 3, 2, 10, 6, 12)
	box(2, 3, 2, 9, 3, 12)
	box(2, 6, 2, 9, 6, 12)
	box(3, 7, 3, 8, 7, 11)
	box(4, 8, 4, 7, 8, 10)
	e.generateAirBox(3, 1, 3, 8, 2, 11)
	e.generateAirBox(4, 3, 6, 7, 3, 9)
	e.generateAirBox(2, 4, 2, 9, 5, 12)
	e.generateAirBox(4, 6, 5, 7, 6, 9)
	e.generateAirBox(5, 7, 6, 6, 7, 8)
	e.generateAirBox(5, 1, 2, 6, 2, 2)
	e.generateAirBox(5, 2, 12, 6, 2, 12)
	e.generateAirBox(5, 5, 1, 6, 5, 1)
	e.generateAirBox(5, 5, 13, 6, 5, 13)
	e.placeBlock(air, 1, 5, 5)
	e.placeBlock(air, 10, 5, 5)
	e.placeBlock(air, 1, 5, 9)
	e.placeBlock(air, 10, 5, 9)
	for i := int32(0); i <= 14; i += 14 {
		box(2, 4, i, 2, 5, i)
		box(4, 4, i, 4, 5, i)
		box(7, 4, i, 7, 5, i)
		box(9, 4, i, 9, 5, i)
	}
	box(5, 6, 0, 6, 6, 0)
	for i := int32(0); i <= 11; i += 11 {
		for k := int32(2); k <= 12; k += 2 {
			box(i, 4, k, i, 5, k)
		}
		box(i, 6, 5, i, 6, 5)
		box(i, 6, 9, i, 6, 9)
	}
	box(2, 7, 2, 2, 9, 2)
	box(9, 7, 2, 9, 9, 2)
	box(2, 7, 12, 2, 9, 12)
	box(9, 7, 12, 9, 9, 12)
	box(4, 9, 4, 4, 9, 4)
	box(7, 9, 4, 7, 9, 4)
	box(4, 9, 10, 4, 9, 10)
	box(7, 9, 10, 7, 9, 10)
	box(5, 9, 7, 6, 9, 7)
	stE, stW, stS, stN := s.stE, s.stW, s.stS, s.stN
	e.placeBlock(stN, 5, 9, 6)
	e.placeBlock(stN, 6, 9, 6)
	e.placeBlock(stS, 5, 9, 8)
	e.placeBlock(stS, 6, 9, 8)
	e.placeBlock(stN, 4, 0, 0)
	e.placeBlock(stN, 5, 0, 0)
	e.placeBlock(stN, 6, 0, 0)
	e.placeBlock(stN, 7, 0, 0)
	e.placeBlock(stN, 4, 1, 8)
	e.placeBlock(stN, 4, 2, 9)
	e.placeBlock(stN, 4, 3, 10)
	e.placeBlock(stN, 7, 1, 8)
	e.placeBlock(stN, 7, 2, 9)
	e.placeBlock(stN, 7, 3, 10)
	box(4, 1, 9, 4, 1, 9)
	box(7, 1, 9, 7, 1, 9)
	box(4, 1, 10, 7, 2, 10)
	box(5, 4, 5, 6, 4, 5)
	e.placeBlock(stE, 4, 4, 5)
	e.placeBlock(stW, 7, 4, 5)
	for i := int32(0); i < 4; i++ {
		e.placeBlock(stS, 5, 0-i, 6+i)
		e.placeBlock(stS, 6, 0-i, 6+i)
		e.generateAirBox(5, 0-i, 7+i, 6, 0-i, 9+i)
	}
	e.generateAirBox(1, -3, 12, 10, -1, 13)
	e.generateAirBox(1, -3, 1, 3, -1, 13)
	e.generateAirBox(1, -3, 1, 9, -1, 5)
	for i := int32(1); i <= 13; i += 2 {
		box(1, -3, i, 1, -2, i)
	}
	for i := int32(2); i <= 12; i += 2 {
		box(1, -1, i, 3, -1, i)
	}
	box(2, -2, 1, 5, -2, 1)
	box(7, -2, 1, 9, -2, 1)
	box(6, -3, 1, 6, -3, 1)
	box(6, -1, 1, 6, -1, 1)
	e.placeBlock(s.hookE, 1, -3, 8)
	e.placeBlock(s.hookW, 4, -3, 8)
	e.placeBlock(s.twEW, 2, -3, 8)
	e.placeBlock(s.twEW, 3, -3, 8)
	for z := int32(7); z >= 2; z-- {
		e.placeBlock(s.wireNS, 5, -3, z)
	}
	e.placeBlock(s.wireNW, 5, -3, 1)
	e.placeBlock(s.wireEW, 4, -3, 1)
	e.placeBlock(s.mossy, 3, -3, 1)
	if !j.placedTrap1 {
		j.placedTrap1 = e.createDispenser(3, -2, 1, North, "chests/jungle_temple_dispenser")
	}
	e.placeBlock(s.vineS, 3, -2, 2)
	e.placeBlock(s.hookN, 7, -3, 1)
	e.placeBlock(s.hookS, 7, -3, 5)
	e.placeBlock(s.twNS, 7, -3, 2)
	e.placeBlock(s.twNS, 7, -3, 3)
	e.placeBlock(s.twNS, 7, -3, 4)
	e.placeBlock(s.wireEW, 8, -3, 6)
	e.placeBlock(s.wireWS, 9, -3, 6)
	e.placeBlock(s.wireNSup, 9, -3, 5)
	e.placeBlock(s.mossy, 9, -3, 4)
	e.placeBlock(s.wireNS, 9, -2, 4)
	if !j.placedTrap2 {
		j.placedTrap2 = e.createDispenser(9, -2, 3, West, "chests/jungle_temple_dispenser")
	}
	e.placeBlock(s.vineE, 8, -1, 3)
	e.placeBlock(s.vineE, 8, -2, 3)
	if !j.placedMainChest {
		j.placedMainChest = e.createChest(8, -3, 3, "chests/jungle_temple")
	}
	e.placeBlock(s.mossy, 9, -3, 2)
	e.placeBlock(s.mossy, 8, -3, 1)
	e.placeBlock(s.mossy, 4, -3, 5)
	e.placeBlock(s.mossy, 5, -2, 5)
	e.placeBlock(s.mossy, 5, -1, 5)
	e.placeBlock(s.mossy, 6, -3, 5)
	e.placeBlock(s.mossy, 7, -2, 5)
	e.placeBlock(s.mossy, 7, -1, 5)
	e.placeBlock(s.mossy, 8, -3, 5)
	box(9, -1, 1, 9, -1, 5)
	e.generateAirBox(8, -3, 8, 10, -1, 10)
	e.placeBlock(s.chis, 8, -2, 11)
	e.placeBlock(s.chis, 9, -2, 11)
	e.placeBlock(s.chis, 10, -2, 11)
	e.placeBlock(s.lever, 8, -2, 12)
	e.placeBlock(s.lever, 9, -2, 12)
	e.placeBlock(s.lever, 10, -2, 12)
	box(8, -3, 8, 8, -3, 10)
	box(10, -3, 8, 10, -3, 10)
	e.placeBlock(s.mossy, 10, -2, 9)
	e.placeBlock(s.wireNS, 8, -2, 9)
	e.placeBlock(s.wireNS, 8, -2, 10)
	e.placeBlock(s.wire4, 10, -1, 9)
	e.placeBlock(s.pistonUp, 9, -2, 8)
	e.placeBlock(s.pistonW, 10, -2, 8)
	e.placeBlock(s.pistonW, 10, -1, 8)
	e.placeBlock(s.repeat, 10, -2, 10)
	if !j.placedHiddenChest {
		j.placedHiddenChest = e.createChest(9, -3, 10, "chests/jungle_temple")
	}
}

package structure

import (
	"sync"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/feature"
)

// swampHut は SwampHutPiece(沼地の小屋)。魔女と猫のエンティティはまだ置けない(置いたことの印だけ立てる)。
type swampHut struct {
	scattered
	spawnedWitch, spawnedCat bool
}

func newSwampHut(rnd feature.Random, x, z int32) *Piece {
	dir := randomHorizontal(rnd)
	h := &swampHut{scattered: scattered{7, 7, 9, -1}}
	p := &Piece{BB: makeScatteredBB(x, 64, z, dir, 7, 7, 9), Impl: h}
	p.Orient.set(dir, true)
	return p
}

func (h *swampHut) Tag() (string, map[string]any) {
	return "minecraft:tesh", h.tag(map[string]any{"Witch": b8(h.spawnedWitch), "Cat": b8(h.spawnedCat)})
}

func (h *swampHut) MoveExtra(dx, dy, dz int32) {}

type swampStates struct {
	air, planks, log, fence, mushroom, table, cauldron uint16
	stN, stE, stW, stS, stNOR, stNOL, stSOL, stSOR     uint16
}

var (
	swampOnce sync.Once
	swampSt   swampStates
)

func swamp() *swampStates {
	swampOnce.Do(func() {
		s := &swampSt
		s.air, s.planks, s.log, s.fence = mustID("air"), mustID("spruce_planks"), mustID("oak_log"), mustID("oak_fence")
		s.mushroom, s.table, s.cauldron = mustID("potted_red_mushroom"), mustID("crafting_table"), mustID("cauldron")
		s.stN = mustID("spruce_stairs", "facing", "north")
		s.stE = mustID("spruce_stairs", "facing", "east")
		s.stW = mustID("spruce_stairs", "facing", "west")
		s.stS = mustID("spruce_stairs", "facing", "south")
		s.stNOR = mustID("spruce_stairs", "facing", "north", "shape", "outer_right")
		s.stNOL = mustID("spruce_stairs", "facing", "north", "shape", "outer_left")
		s.stSOL = mustID("spruce_stairs", "facing", "south", "shape", "outer_left")
		s.stSOR = mustID("spruce_stairs", "facing", "south", "shape", "outer_right")
	})
	return &swampSt
}

func (h *swampHut) PostProcess(e *pieceEnv) {
	if !h.updateAverageGroundHeight(e, 0) {
		return
	}
	s := swamp()
	pl, lg := s.planks, s.log
	e.generateBox(1, 1, 1, 5, 1, 7, pl, pl, false)
	e.generateBox(1, 4, 2, 5, 4, 7, pl, pl, false)
	e.generateBox(2, 1, 0, 4, 1, 0, pl, pl, false)
	e.generateBox(2, 2, 2, 3, 3, 2, pl, pl, false)
	e.generateBox(1, 2, 3, 1, 3, 6, pl, pl, false)
	e.generateBox(5, 2, 3, 5, 3, 6, pl, pl, false)
	e.generateBox(2, 2, 7, 4, 3, 7, pl, pl, false)
	e.generateBox(1, 0, 2, 1, 3, 2, lg, lg, false)
	e.generateBox(5, 0, 2, 5, 3, 2, lg, lg, false)
	e.generateBox(1, 0, 7, 1, 3, 7, lg, lg, false)
	e.generateBox(5, 0, 7, 5, 3, 7, lg, lg, false)
	e.placeBlock(s.fence, 2, 3, 2)
	e.placeBlock(s.fence, 3, 3, 7)
	e.placeBlock(s.air, 1, 3, 4)
	e.placeBlock(s.air, 5, 3, 4)
	e.placeBlock(s.air, 5, 3, 5)
	e.placeBlock(s.mushroom, 1, 3, 5)
	e.placeBlock(s.table, 3, 2, 6)
	e.placeBlock(s.cauldron, 4, 2, 6)
	e.placeBlock(s.fence, 1, 2, 1)
	e.placeBlock(s.fence, 5, 2, 1)
	e.generateBox(0, 4, 1, 6, 4, 1, s.stN, s.stN, false)
	e.generateBox(0, 4, 2, 0, 4, 7, s.stE, s.stE, false)
	e.generateBox(6, 4, 2, 6, 4, 7, s.stW, s.stW, false)
	e.generateBox(0, 4, 8, 6, 4, 8, s.stS, s.stS, false)
	e.placeBlock(s.stNOR, 0, 4, 1)
	e.placeBlock(s.stNOL, 6, 4, 1)
	e.placeBlock(s.stSOL, 0, 4, 8)
	e.placeBlock(s.stSOR, 6, 4, 8)
	for z := int32(2); z <= 7; z += 5 {
		for x := int32(1); x <= 5; x += 4 {
			e.fillColumnDown(lg, x, -1, z)
		}
	}
	if !h.spawnedWitch && e.clip.inside(e.worldPos(2, 2, 5)) {
		h.spawnedWitch = true // 魔女(エンティティは未対応)
	}
	if !h.spawnedCat && e.clip.inside(e.worldPos(2, 2, 5)) {
		h.spawnedCat = true // 猫(エンティティは未対応)
	}
}

package structure

import (
	"sync"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/feature"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/terrain"
)

// ---- SinglePieceStructure / ScatteredFeaturePiece の共通部分 ----

// singlePiece は SinglePieceStructure(幅・奥行きと、ピースを作る関数)。
type singlePiece struct {
	width, depth int32
	make         func(rnd feature.Random, x, z int32) *Piece
	multi        func(s *Structure, c *GenContext, rnd feature.Random, x, z int32) []*Piece // 複数のピースを作る構造物(make の代わり)
	afterPlace   func(reg *feature.Region, rnd feature.Random, clip BBox, s *Start)
	heightmap    func(s *Structure) terrain.Heightmap // 開始位置の高さ(nil なら WORLD_SURFACE_WG)
}

var singlePieces = map[string]*singlePiece{
	"desert_pyramid": {21, 21, newDesertPyramid, nil, desertAfterPlace, nil},
	"jungle_temple":  {12, 15, newJunglePyramid, nil, nil, nil},
	"igloo":          {0, 0, nil, newIglooPieces, nil, nil},
	"ocean_ruin":     {0, 0, nil, newOceanRuinPieces, nil, func(*Structure) terrain.Heightmap { return terrain.OceanFloorWG }},
	"shipwreck":      {0, 0, nil, newShipwreckPieces, nil, shipwreckHeightmap},
	"swamp_hut":      {0, 0, newSwampHut, nil, nil, nil},
}

// scatteredGenerate は SinglePieceStructure.findGenerationPoint(+ Structure.onTopOfChunkCenter)。
func scatteredGenerate(c *GenContext, sp *singlePiece, st *Structure) (px, py, pz int32, pieces []*Piece, ok bool) {
	mx, mz := c.ChunkX*16+8, c.ChunkZ*16+8 // ChunkPos.getMiddleBlockX/Z
	// couldValidBiomeExistOnTopOfChunkCenter = couldStructureExistInColumn(中央, getMinY()-1, getMaxY())
	if !c.couldStructureExistInColumn(mx, mz, worldMinY-1, worldMaxY) {
		return
	}
	// getLowestY(width, depth) = 4 隅(最小ブロック座標から)の WORLD_SURFACE_WG の getFirstOccupiedHeight の最小
	x0, z0 := c.ChunkX*16, c.ChunkZ*16
	h := func(x, z int32) int32 { return c.World.BaseHeight(x, z, terrain.WorldSurfaceWG) - 1 }
	if sp.width != 0 { // SwampHutStructure は onTopOfChunkCenter(getLowestY の検査なし)
		low := min(min(h(x0, z0), h(x0, z0+sp.depth)), min(h(x0+sp.width, z0), h(x0+sp.width, z0+sp.depth)))
		if low < 63 { // ChunkGenerator.getSeaLevel
			return
		}
	}
	// onTopOfChunkCenterWithoutBiomeCheck: 開始位置は (中央, 中央の getFirstOccupiedHeight)
	hm := terrain.WorldSurfaceWG
	if sp.heightmap != nil {
		hm = sp.heightmap(st)
	}
	py = c.World.BaseHeight(mx, mz, hm) - 1
	px, pz = mx, mz
	rnd := feature.Random(c.Random)
	if sp.multi != nil {
		pieces = sp.multi(st, c, rnd, x0, z0)
	} else {
		pieces = []*Piece{sp.make(rnd, x0, z0)}
	}
	return px, py, pz, pieces, true
}

// scattered は ScatteredFeaturePiece の状態(Width/Height/Depth/HPos)。
type scattered struct {
	width, height, depth int32
	hpos                 int32
}

func (s *scattered) tag(m map[string]any) map[string]any {
	m["Width"], m["Height"], m["Depth"], m["HPos"] = s.width, s.height, s.depth, s.hpos
	return m
}

// updateAverageGroundHeight は ScatteredFeaturePiece.updateAverageGroundHeight(chunkBB の中の列だけ。
// 高さは MOTION_BLOCKING_NO_LEAVES。一度決まったら以後は何もしない)。
func (s *scattered) updateAverageGroundHeight(e *pieceEnv, offset int32) bool {
	if s.hpos >= 0 {
		return true
	}
	var sum, n int32
	b := e.p.BB
	for z := b.MinZ; z <= b.MaxZ; z++ {
		for x := b.MinX; x <= b.MaxX; x++ {
			if e.clip.inside([3]int32{x, 64, z}) {
				sum += e.reg.Height(feature.MotionBlockingNoLeaves, x, z)
				n++
			}
		}
	}
	if n == 0 {
		return false
	}
	s.hpos = sum / n
	e.p.BB = e.p.BB.Moved(0, s.hpos-e.p.BB.MinY+offset, 0)
	return true
}

// updateHeightPositionToLowestGroundHeight は ScatteredFeaturePiece.updateHeightPositionToLowestGroundHeight
// (ピースの全列の MOTION_BLOCKING_NO_LEAVES の最小。chunkBB には縛られない)。
func (s *scattered) updateHeightPositionToLowestGroundHeight(e *pieceEnv, offset int32) bool {
	if s.hpos >= 0 {
		return true
	}
	low := int32(worldMaxY + 1)
	found := false
	b := e.p.BB
	for z := b.MinZ; z <= b.MaxZ; z++ {
		for x := b.MinX; x <= b.MaxX; x++ {
			low = min(low, e.reg.Height(feature.MotionBlockingNoLeaves, x, z))
			found = true
		}
	}
	if !found {
		return false
	}
	s.hpos = low
	e.p.BB = e.p.BB.Moved(0, s.hpos-e.p.BB.MinY+offset, 0)
	return true
}

// randomHorizontal は StructurePiece.getRandomHorizontalDirection(Direction.Plane.HORIZONTAL の順 北・東・南・西)。
func randomHorizontal(rnd feature.Random) Direction {
	return [4]Direction{North, East, South, West}[rnd.NextIntN(4)]
}

// makeScatteredBB は StructurePiece.makeBoundingBox(x, y, z, 向き, 幅, 高さ, 奥行き)。
func makeScatteredBB(x, y, z int32, dir Direction, w, h, d int32) BBox {
	if dir == North || dir == South {
		return BBox{x, y, z, x + w - 1, y + h - 1, z + d - 1}
	}
	return BBox{x, y, z, x + d - 1, y + h - 1, z + w - 1}
}

// fillColumnDown は StructurePiece.fillColumnDown。
func (e *pieceEnv) fillColumnDown(s uint16, x, y, z int32) {
	p := e.worldPos(x, y, z)
	for e.clip.inside(p) && isReplaceableByStructures(e.reg.State(p[0], p[1], p[2])) && p[1] > feature.MinY+1 {
		e.reg.SetBlock(p[0], p[1], p[2], s)
		p[1]--
	}
}

var chestStateOnce sync.Once
var chestState uint16

// createChest は StructurePiece.createChest(戦利品表つきのチェストを置く。乱数は LootTableSeed に 1 つ)。
func (e *pieceEnv) createChest(x, y, z int32, loot string) bool {
	p := e.worldPos(x, y, z)
	if !e.clip.inside(p) || blockstate.States[e.reg.State(p[0], p[1], p[2])].Block == "minecraft:chest" {
		return false
	}
	chestStateOnce.Do(func() { chestState = mustID("chest") })
	s := e.reorient(p, chestState)
	e.reg.SetBlock(p[0], p[1], p[2], s)
	e.reg.SetBlockEntity(p[0], p[1], p[2], map[string]any{
		"id": "minecraft:chest", "LootTable": "minecraft:" + loot, "LootTableSeed": e.rnd.NextLong(),
	})
	return true
}

// levelRandom は WorldGenLevel.getRandom()(バニラはサーバーのレベルの乱数で、シードから決まらない)。
// こちらは位置から決まる乱数で代える(置くブロックが砂か砂岩かの違いだけ)。
func levelRandom(seed int64, p [3]int32) *rng.Legacy {
	return rng.NewLegacy(rng.GetSeed(p[0], p[1], p[2]) ^ seed ^ 0x5DEECE66D)
}

// structTypeOf は構造物名から type(登録名と type が同じものだけ)。
func structTypeOf(name string) string {
	if st, err := GetStructure(name); err == nil {
		return st.Type
	}
	return ""
}

func blockstate_is(s uint16, block string) bool { return blockstate.States[s].Block == block }

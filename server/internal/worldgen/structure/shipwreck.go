package structure

import (
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/feature"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/terrain"
)

// ---- 難破船(ShipwreckStructure / ShipwreckPieces) ----

var shipwreckPivot = [3]int32{4, 0, 15}

var shipwreckBeached = []string{
	"with_mast", "sideways_full", "sideways_fronthalf", "sideways_backhalf", "rightsideup_full",
	"rightsideup_fronthalf", "rightsideup_backhalf", "with_mast_degraded", "rightsideup_full_degraded",
	"rightsideup_fronthalf_degraded", "rightsideup_backhalf_degraded",
}

var shipwreckOcean = []string{
	"with_mast", "upsidedown_full", "upsidedown_fronthalf", "upsidedown_backhalf", "sideways_full",
	"sideways_fronthalf", "sideways_backhalf", "rightsideup_full", "rightsideup_fronthalf", "rightsideup_backhalf",
	"with_mast_degraded", "upsidedown_full_degraded", "upsidedown_fronthalf_degraded", "upsidedown_backhalf_degraded",
	"sideways_full_degraded", "sideways_fronthalf_degraded", "sideways_backhalf_degraded",
	"rightsideup_full_degraded", "rightsideup_fronthalf_degraded", "rightsideup_backhalf_degraded",
}

var shipwreckLoot = map[string]string{
	"map_chest":      "minecraft:chests/shipwreck_map",
	"treasure_chest": "minecraft:chests/shipwreck_treasure",
	"supply_chest":   "minecraft:chests/shipwreck_supply",
}

func shipwreckHeightmap(s *Structure) terrain.Heightmap {
	if b, _ := s.Raw["is_beached"].(bool); b {
		return terrain.WorldSurfaceWG
	}
	return terrain.OceanFloorWG
}

type shipwreckPiece struct {
	templatePiece
	beached  bool
	adjusted bool // heightAdjusted
	tplSize  [3]int32
}

func (w *shipwreckPiece) Tag() (string, map[string]any) {
	return "minecraft:wreck", map[string]any{
		"Template": w.templatePiece.name, "Rot": w.rot.String(), "IsBeached": b8(w.beached),
	}
}

func (w *shipwreckPiece) MoveExtra(dx, dy, dz int32) {}

func newShipwreckPiece(name string, pos [3]int32, rot Rotation, beached bool) *Piece {
	w := &shipwreckPiece{beached: beached}
	w.templatePiece = templatePiece{
		name: "shipwreck/" + name, rot: rot, pivot: shipwreckPivot, waterlog: true,
		processors: []processor{blockIgnore{[]string{"minecraft:air", "minecraft:structure_block"}}},
		data:       w.dataMarker,
	}
	p := newTemplatePiece(&w.templatePiece, pos)
	if tpl, err := LoadTemplate(w.templatePiece.name); err == nil && tpl != nil {
		w.tplSize = tpl.Size
	}
	p.Impl = w
	return p
}

func (w *shipwreckPiece) tooBig() bool { return w.tplSize[0] > 32 || w.tplSize[1] > 32 }

func (w *shipwreckPiece) beachedPosition(lowest int32, rnd feature.Random) int32 {
	return lowest - w.tplSize[1]/2 - rnd.NextIntN(3)
}

// dataMarker は ShipwreckPiece.handleDataMarker(目印の下のチェストに戦利品表を設定する)。
func (w *shipwreckPiece) dataMarker(e *pieceEnv, meta string, pos [3]int32) {
	loot, ok := shipwreckLoot[meta]
	if !ok {
		return
	}
	if be := e.reg.BlockEntity(pos[0], pos[1]-1, pos[2]); be != nil {
		be["LootTable"] = loot
		be["LootTableSeed"] = e.rnd.NextLong()
	}
}

// PostProcess は ShipwreckPiece.postProcess(生成時に高さを決められなかった小さい船は、ここで地形の高さに合わせる)。
func (w *shipwreckPiece) PostProcess(e *pieceEnv) {
	if !w.adjusted && !w.tooBig() {
		hm := feature.OceanFloorWG
		if w.beached {
			hm = feature.WorldSurfaceWG
		}
		lowest := int32(worldMaxY + 1)
		var sum int32
		n := w.tplSize[0] * w.tplSize[2]
		if n == 0 {
			sum = e.reg.Height(hm, e.p.X, e.p.Z)
		} else {
			for x := e.p.X; x <= e.p.X+w.tplSize[0]-1; x++ {
				for z := e.p.Z; z <= e.p.Z+w.tplSize[2]-1; z++ {
					h := e.reg.Height(hm, x, z)
					sum += h
					lowest = min(lowest, h)
				}
			}
			sum /= n
		}
		y := sum
		if w.beached {
			y = w.beachedPosition(lowest, e.rnd)
		}
		e.p.Y = y
		w.adjusted = true
	}
	w.templatePiece.place(e)
}

// newShipwreckPieces は ShipwreckStructure.generatePieces(+ addRandomPiece)。
func newShipwreckPieces(s *Structure, c *GenContext, rnd feature.Random, x, z int32) []*Piece {
	rot := [4]Rotation{RotNone, RotCW90, RotCW180, RotCCW90}[rnd.NextIntN(4)]
	beached, _ := s.Raw["is_beached"].(bool)
	list := shipwreckOcean
	if beached {
		list = shipwreckBeached
	}
	p := newShipwreckPiece(list[rnd.NextIntN(int32(len(list)))], [3]int32{x, 90, z}, rot, beached)
	w := p.Impl.(*shipwreckPiece)
	if w.tooBig() {
		bb := p.BB
		xs, zs := bb.MaxX-bb.MinX+1, bb.MaxZ-bb.MinZ+1
		h := func(px, pz int32) int32 { return c.World.BaseHeight(px, pz, terrain.WorldSurfaceWG) - 1 }
		corners := [4]int32{h(bb.MinX, bb.MinZ), h(bb.MinX, bb.MinZ+zs), h(bb.MinX+xs, bb.MinZ), h(bb.MinX+xs, bb.MinZ+zs)}
		var y int32
		if beached {
			y = w.beachedPosition(min(min(corners[0], corners[1]), min(corners[2], corners[3])), rnd)
		} else {
			y = (corners[0] + corners[1] + corners[2] + corners[3]) / 4
		}
		p.Y = y
		w.adjusted = true
	}
	return []*Piece{p}
}

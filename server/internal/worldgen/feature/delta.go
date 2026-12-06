package feature

import "github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"

func init() { featureTypes["delta_feature"] = parseDelta }

// delta は DeltaFeature(ネザーの溶岩の三角州)。
type delta struct {
	contents, rim uint16
	size, rimSize IntProvider
}

func parseDelta(m map[string]any) Feature {
	return &delta{ParseState(m["contents"]), ParseState(m["rim"]), ParseIntProvider(m["size"]), ParseIntProvider(m["rim_size"])}
}

var deltaCannotReplace = map[string]bool{
	"minecraft:bedrock": true, "minecraft:nether_bricks": true, "minecraft:nether_brick_fence": true,
	"minecraft:nether_brick_stairs": true, "minecraft:nether_wart": true, "minecraft:chest": true, "minecraft:spawner": true,
}

func (d *delta) isClear(reg *Region, p Pos) bool {
	s := &blockstate.States[reg.State(p.X, p.Y, p.Z)]
	if s.Block == blockstate.States[d.contents].Block || deltaCannotReplace[s.Block] {
		return false
	}
	for dir := 0; dir < 6; dir++ {
		q := p.Rel(dir)
		air := blockstate.States[reg.State(q.X, q.Y, q.Z)].Air
		if (air && dir != dirUp) || (!air && dir == dirUp) {
			return false
		}
	}
	return true
}

func (d *delta) Place(reg *Region, r Random, origin Pos) bool {
	placed := false
	rimSpawn := r.NextDouble() < 0.9
	var rx, rz int32
	if rimSpawn {
		rx = d.rimSize.Sample(r)
	}
	if rimSpawn {
		rz = d.rimSize.Sample(r)
	}
	rim := rimSpawn && rx != 0 && rz != 0
	sx := d.size.Sample(r)
	sz := d.size.Sample(r)
	maxR := max(sx, sz)
	manhattanOrdered(origin, sx, 0, sz, func(p Pos) bool {
		if abs32(p.X-origin.X)+abs32(p.Y-origin.Y)+abs32(p.Z-origin.Z) > maxR {
			return false
		}
		if !d.isClear(reg, p) {
			return true
		}
		if rim {
			placed = true
			reg.SetBlock(p.X, p.Y, p.Z, d.rim)
		}
		q := p.Add(rx, 0, rz)
		if d.isClear(reg, q) {
			placed = true
			reg.SetBlock(q.X, q.Y, q.Z, d.contents)
		}
		return true
	})
	return placed
}

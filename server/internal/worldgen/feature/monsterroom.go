package feature

import "github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"

func init() { featureTypes["monster_room"] = func(map[string]any) Feature { return monsterRoom{} } }

// monsterRoom は MonsterRoomFeature(ダンジョン)。スポナーとチェストはブロックエンティティも置く。
type monsterRoom struct{}

var monsterRoomMobs = [4]string{"minecraft:skeleton", "minecraft:zombie", "minecraft:zombie", "minecraft:spider"}

func (monsterRoom) Place(reg *Region, r Random, origin Pos) bool {
	cannot := BlockTag("features_cannot_replace")
	caveAir, _ := blockstate.ID("minecraft:cave_air", nil)
	cobble, _ := blockstate.ID("minecraft:cobblestone", nil)
	mossy, _ := blockstate.ID("minecraft:mossy_cobblestone", nil)
	chestDef, _ := blockstate.ID("minecraft:chest", nil)
	spawner, _ := blockstate.ID("minecraft:spawner", nil)
	st := func(p Pos) uint16 { return reg.State(p.X, p.Y, p.Z) }
	solid := func(p Pos) bool { return blockstate.States[st(p)].Solid }
	empty := func(p Pos) bool { return blockstate.States[st(p)].Air }
	isChest := func(s uint16) bool { return blockstate.States[s].Block == "minecraft:chest" }
	safeSet := func(p Pos, s uint16) {
		if !cannot[st(p)] {
			reg.SetBlock(p.X, p.Y, p.Z, s)
		}
	}

	xr := r.NextIntN(2) + 2
	xmin, xmax := -xr-1, xr+1
	zr := r.NextIntN(2) + 2
	zmin, zmax := -zr-1, zr+1
	count := 0
	for x := xmin; x <= xmax; x++ {
		for y := int32(-1); y <= 4; y++ {
			for z := zmin; z <= zmax; z++ {
				p := origin.Add(x, y, z)
				sol := solid(p)
				if y == -1 && !sol {
					return false
				}
				if y == 4 && !sol {
					return false
				}
				if (x == xmin || x == xmax || z == zmin || z == zmax) && y == 0 && empty(p) && empty(p.Above(1)) {
					count++
				}
			}
		}
	}
	if count < 1 || count > 5 {
		return false
	}
	for x := xmin; x <= xmax; x++ {
		for y := int32(3); y >= -1; y-- {
			for z := zmin; z <= zmax; z++ {
				p := origin.Add(x, y, z)
				cur := st(p)
				if x == xmin || y == -1 || z == zmin || x == xmax || y == 4 || z == zmax {
					if p.Y >= MinY && !solid(p.Below(1)) {
						reg.SetBlock(p.X, p.Y, p.Z, uint16(caveAir))
					} else if blockstate.States[cur].Solid && !isChest(cur) {
						if y == -1 && r.NextIntN(4) != 0 {
							safeSet(p, uint16(mossy))
						} else {
							safeSet(p, uint16(cobble))
						}
					}
				} else if !isChest(cur) && blockstate.States[cur].Block != "minecraft:spawner" {
					safeSet(p, uint16(caveAir))
				}
			}
		}
	}
	for i := 0; i < 2; i++ {
		for j := 0; j < 3; j++ {
			x := origin.X + r.NextIntN(xr*2+1) - xr
			z := origin.Z + r.NextIntN(zr*2+1) - zr
			p := Pos{x, origin.Y, z}
			if !empty(p) {
				continue
			}
			n := 0
			for _, d := range horizontalDirs {
				if solid(p.Rel(d)) {
					n++
				}
			}
			if n != 1 {
				continue
			}
			safeSet(p, reorientChest(reg, p, uint16(chestDef)))
			seed := r.NextLong()
			if isChest(st(p)) {
				reg.SetBlockEntity(p.X, p.Y, p.Z, map[string]any{
					"id": "minecraft:chest", "LootTable": "minecraft:chests/simple_dungeon", "LootTableSeed": seed,
				})
			}
			break
		}
	}
	safeSet(origin, uint16(spawner))
	mob := monsterRoomMobs[r.NextIntN(4)]
	if blockstate.States[st(origin)].Block == "minecraft:spawner" {
		reg.SetBlockEntity(origin.X, origin.Y, origin.Z, map[string]any{
			"id": "minecraft:mob_spawner", "Delay": int16(20), "MinSpawnDelay": int16(200), "MaxSpawnDelay": int16(800),
			"SpawnCount": int16(4), "MaxNearbyEntities": int16(6), "RequiredPlayerRange": int16(16), "SpawnRange": int16(4),
			"SpawnData":       map[string]any{"entity": map[string]any{"id": mob}},
			"SpawnPotentials": []any{},
		})
	}
	return true
}

// reorientChest は StructurePiece.reorient(level, pos, チェストの既定の状態)。
func reorientChest(reg *Region, p Pos, def uint16) uint16 {
	solidRender := func(q Pos) bool { return isSolidRender(reg.State(q.X, q.Y, q.Z)) }
	dir := -1
	for _, d := range horizontalDirs {
		s := reg.State(p.Rel(d).X, p.Rel(d).Y, p.Rel(d).Z)
		if blockstate.States[s].Block == "minecraft:chest" {
			return def
		}
		if isSolidRender(s) {
			if dir == -1 {
				dir = d
			} else {
				dir = -1
				break
			}
		}
	}
	facing := func(d int) uint16 {
		id, _ := blockstate.With(int32(def), "facing", dirName(d))
		return uint16(id)
	}
	if dir != -1 {
		return facing(opposite(dir))
	}
	d := 2 // 既定のチェストの向きは北
	if solidRender(p.Rel(d)) {
		d = opposite(d)
	}
	if solidRender(p.Rel(d)) {
		d = clockWise(d)
	}
	if solidRender(p.Rel(d)) {
		d = opposite(d)
	}
	return facing(d)
}

package server

import (
	mrand "math/rand/v2"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/chunk"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/mob"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/registry"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

var biomeByID map[uint16]string

func biomeNameOf(id uint16) string {
	if biomeByID == nil {
		biomeByID = map[uint16]string{}
		for n, v := range registry.Entries["minecraft:worldgen/biome"] {
			biomeByID[uint16(v)] = n
		}
	}
	return biomeByID[id]
}

// spawnForGeneration は生成したてのチャンクのモブ(ChunkGenerator.spawnOriginalMobs → NaturalSpawner.spawnMobsForChunkGeneration)。
// 乱数は WorldgenRandom(LegacyRandomSource).setDecorationSeed(seed, minX, minZ)。バイオームは (minX, 最上段, minZ) の場所。
func (s *Server) spawnForGeneration(cx, cz int) {
	if !s.rules.Bool("spawn_mobs") {
		return
	}
	c := s.level.Peek(cx, cz)
	if c == nil {
		return
	}
	biome := "minecraft:plains"
	if b := c.Biomes[chunk.Sections-1]; b != nil {
		biome = biomeNameOf(b[3<<4]) // 最上段の 4×4×4 のうち y=3, z=0, x=0
	}
	bs, ok := mob.BiomeSpawns[biome]
	if !ok {
		return
	}
	r := rng.NewLegacy(0)
	r.SetSeed(s.cfg.Seed)
	a := r.NextLong() | 1
	b := r.NextLong() | 1
	r.SetSeed((int64(cx<<4)*a + int64(cz<<4)*b) ^ s.cfg.Seed)

	lr := rng.NewLegacy(mrand.Int64()) // finalizeSpawn はレベルの乱数(非決定的)
	g := &mob.WorldGenSpawner{
		W: mobWorld{s},
		Light: func(x, y, z int) int { // getRawBrightness(pos, 0)
			col := s.level.Peek(x>>4, z>>4)
			if col == nil || y < chunk.MinY || y >= chunk.MinY+chunk.Height {
				return 0
			}
			sec := col.Sections[(y-chunk.MinY)>>4]
			if sec == nil {
				return 15
			}
			sky, blk := sec.Light(x, y, z)
			return max(int(sky), int(blk))
		},
		Create: func(t *mob.Type, x, y, z float64, yaw float32) *mob.Mob { return s.newMob(t, x, y, z, yaw, 0) },
		Add: func(m *mob.Mob, grp *mob.AgeableGroup) {
			m.FinalizeSpawnGroup(lr, grp)
			s.registerMob(m)
		},
	}
	g.SpawnForChunkGeneration(r, cx, cz, bs)
}

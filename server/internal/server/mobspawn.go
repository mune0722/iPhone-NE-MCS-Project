package server

import (
	mrand "math/rand/v2"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/chunk"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/mob"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/registry"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/structure"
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
			s.finalizeMob(m, lr, grp)
			s.registerMob(m)
		},
	}
	g.SpawnForChunkGeneration(r, cx, cz, bs)
}

// biomeAt は座標のバイオーム名(読み込まれていなければ plains)。
func (s *Server) biomeAt(x, y, z int) string {
	c := s.level.Peek(x>>4, z>>4)
	if c == nil || y < chunk.MinY || y >= chunk.MinY+chunk.Height {
		return "minecraft:plains"
	}
	b := c.Biomes[(y-chunk.MinY)>>4]
	if b == nil {
		return "minecraft:plains"
	}
	return biomeNameOf(b[((y&15)>>2)<<4|((z&15)>>2)<<2|((x&15)>>2)])
}

// finalizeMob は Mob.finalizeSpawn(種類ごとの分を含む)。
func (s *Server) finalizeMob(m *mob.Mob, lr *rng.Legacy, grp *mob.AgeableGroup) {
	if m.T.Cat == mob.CatMonster {
		s.finalizeHostile(m, lr, true)
		return
	}
	m.FinalizeSpawnGroup(lr, grp)
	biome := s.biomeAt(floorI(m.X), floorI(m.Y), floorI(m.Z))
	if sd, ok := m.Kind.(*mob.SheepData); ok {
		sd.Color = sheepColorFor(biome, lr)
	}
	if m.T == mob.Pig || m.T == mob.Cow || m.T == mob.Chicken {
		// Pig/Cow/Chicken.finalizeSpawn: 群系の条件で変種、音の変種はレジストリから一様に
		m.SetVariant(mob.SelectVariant(inBiomeTag("spawns_cold_variant_farm_animals", biome), inBiomeTag("spawns_warm_variant_farm_animals", biome)))
		m.SoundVariant = mob.PickSoundVariant(m.T, func(n int) int { return int(lr.NextIntN(int32(n))) })
	}
}

type wEntry struct {
	color string
	w     int
}

// weightedColor は WeightedList.getRandomOrThrow(nextInt(合計) から累積で選ぶ)。
func weightedColor(l []wEntry, r *rng.Legacy) string {
	t := 0
	for _, e := range l {
		t += e.w
	}
	i := int(r.NextIntN(int32(t)))
	for _, e := range l {
		i -= e.w
		if i < 0 {
			return e.color
		}
	}
	return l[len(l)-1].color
}

// commonColors は SheepColorSpawnRules.commonColors(c が 499、pink が 1)。
func commonColors(c string, r *rng.Legacy) string {
	return weightedColor([]wEntry{{c, 499}, {"pink", 1}}, r)
}

func inBiomeTag(tag, biome string) bool {
	for _, b := range structure.BiomeTag(tag) {
		if b == biome || "minecraft:"+b == biome {
			return true
		}
	}
	return false
}

// sheepColorFor は SheepColorSpawnRules.getSheepColor(暖かい群系・寒い群系・それ以外で重みが違う)。
func sheepColorFor(biome string, r *rng.Legacy) string {
	var list []wEntry
	common := ""
	switch {
	case inBiomeTag("spawns_warm_variant_farm_animals", biome):
		list, common = []wEntry{{"gray", 5}, {"light_gray", 5}, {"white", 5}, {"black", 3}}, "brown"
	case inBiomeTag("spawns_cold_variant_farm_animals", biome):
		list, common = []wEntry{{"light_gray", 5}, {"gray", 5}, {"white", 5}, {"brown", 3}}, "black"
	default:
		list, common = []wEntry{{"black", 5}, {"gray", 5}, {"light_gray", 5}, {"brown", 3}}, "white"
	}
	// 外側の重み付きリストで選び、「commonColors」を引いたときだけ内側の抽選をもう一度行う
	list = append(list, wEntry{"\x00common", 82})
	c := weightedColor(list, r)
	if c == "\x00common" {
		return commonColors(common, r)
	}
	return c
}

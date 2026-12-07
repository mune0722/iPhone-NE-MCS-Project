package mob

// 生成時のモブのスポーン(NaturalSpawner.spawnMobsForChunkGeneration)。26.3 の javap の通り。
// 要確認: WeightedList.getRandom の細部(要素が 1 つのとき)、ServerLevelAccessor.noCollision の対象に他のモブを含めない近似、
// 未対応の種類(馬・オオカミ・ウサギなど)は、種類を選ぶ乱数までは消費して、その群れは出さない。

import (
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/chunk"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

// SpawnEntry は MobSpawnSettings.SpawnerData(count が Uniform なら Min < Max。定数なら Min == Max で乱数を使わない)。
type SpawnEntry struct {
	Type     string
	Weight   int
	Min, Max int
}

// BiomeSpawn は 1 つのバイオームの creature の出現リストと、生成時のスポーンの確率。
type BiomeSpawn struct {
	Probability float32
	Creature    []SpawnEntry
}

// AgeableGroup は AgeableMob.AgeableMobGroupData(babySpawnChance 0.05)。
type AgeableGroup struct{ Size int }

// heightNoLeaves は Heightmap MOTION_BLOCKING_NO_LEAVES(上から見て最初に「動きを止める or 流体」で葉でないブロックの y+1。なければ最低高度)。
func heightNoLeaves(w World, x, z int) int {
	for y := chunk.MinY + chunk.Height - 1; y >= chunk.MinY; y-- {
		s := st(w, x, y, z)
		if (blocksMotion(s) || s.Fluid != nil) && !inTag("block", "leaves", s.Block) {
			return y + 1
		}
	}
	return chunk.MinY
}

func isBurningBlock(s *blockstate.State) bool {
	return inTag("block", "fire", s.Block) || s.Block == "minecraft:lava" || s.Block == "minecraft:magma_block" ||
		(inTag("block", "campfires", s.Block) && s.Props["lit"] == "true") || s.Block == "minecraft:lava_cauldron"
}

// isBlockDangerous は EntityType.isBlockDangerous(動物は fireImmune でも immuneTo でもない)。
func isBlockDangerous(s *blockstate.State) bool {
	if isBurningBlock(s) {
		return true
	}
	switch s.Block {
	case "minecraft:wither_rose", "minecraft:sweet_berry_bush", "minecraft:cactus", "minecraft:powder_snow":
		return true
	}
	return false
}

// isValidEmptySpawnBlock は NaturalSpawner.isValidEmptySpawnBlock。
func isValidEmptySpawnBlock(s *blockstate.State) bool {
	if s.FullCollision || s.SignalSource || s.Fluid != nil || inTag("block", "prevent_mob_spawning_inside", s.Block) {
		return false
	}
	return !isBlockDangerous(s)
}

// onGroundOK は SpawnPlacementTypes.ON_GROUND.isSpawnPositionOk(足元が上面の頑丈な発光 14 未満のブロックで、足と頭の場所が空いている)。
func onGroundOK(w World, x, y, z int) bool {
	below := st(w, x, y-1, z)
	if !(len(below.Sturdy) > 1 && below.Sturdy[1] == '1') || below.Emit >= 14 {
		return false
	}
	return isValidEmptySpawnBlock(st(w, x, y, z)) && isValidEmptySpawnBlock(st(w, x, y+1, z))
}

// WorldGenSpawner は生成時スポーンに世界が渡すもの。
type WorldGenSpawner struct {
	W      World
	Light  func(x, y, z int) int                            // getRawBrightness(pos, 0)
	Create func(t *Type, x, y, z float64, yaw float32) *Mob // まだ世界に入れない
	Add    func(m *Mob, g *AgeableGroup)                    // finalizeSpawn して世界へ入れる
}

func weightedPick(l []SpawnEntry, r rng.Source) (SpawnEntry, bool) {
	total := 0
	for _, e := range l {
		total += e.Weight
	}
	if total <= 0 {
		return SpawnEntry{}, false
	}
	i := int(r.NextIntN(int32(total)))
	for _, e := range l {
		i -= e.Weight
		if i < 0 {
			return e, true
		}
	}
	return SpawnEntry{}, false
}

// SpawnForChunkGeneration は 1 チャンクの生成時スポーン。
// r は WorldgenRandom(LegacyRandomSource).setDecorationSeed(seed, minX, minZ) 済みのもの。
func (g *WorldGenSpawner) SpawnForChunkGeneration(r rng.Source, cx, cz int, bs BiomeSpawn) {
	if len(bs.Creature) == 0 {
		return
	}
	minX, minZ := cx<<4, cz<<4
	for r.NextFloat() < bs.Probability {
		e, ok := weightedPick(bs.Creature, r)
		if !ok {
			continue
		}
		count := e.Min
		if e.Max > e.Min {
			count = int(r.NextIntN(int32(e.Max-e.Min+1))) + e.Min
		}
		var group *AgeableGroup
		x := minX + int(r.NextIntN(16))
		z := minZ + int(r.NextIntN(16))
		sx, sz := x, z
		t := Types[e.Type]
		for i := 0; i < count; i++ {
			success := false
			for attempts := 0; !success && attempts < 4; attempts++ {
				if t == nil { // 未対応の種類
					break
				}
				y := heightNoLeaves(g.W, x, z)
				if isPath := isPathfindable(st(g.W, x, y-1, z)); isPath { // ON_GROUND.adjustSpawnPosition
					y--
				}
				placed := false
				if onGroundOK(g.W, x, y, z) {
					w := float64(t.Width)
					xx := clampF(float64(x), float64(minX)+w, float64(minX)+16-w)
					zz := clampF(float64(z), float64(minZ)+w, float64(minZ)+16-w)
					if !noCollision(g.W, spawnAABB(t, xx, float64(y), zz)) {
						continue // バニラは continue で位置をずらさず次の試行へ
					}
					bx, bz := Floor(xx), Floor(zz)
					if g.animalRules(bx, y, bz) {
						m := g.Create(t, xx, float64(y), zz, r.NextFloat()*360)
						if m != nil && m.CheckSpawnRulesWalk() && g.noLiquidIn(m) {
							if group == nil {
								group = &AgeableGroup{}
							}
							g.Add(m, group)
							placed = true
						}
					}
				}
				success = placed
				x += int(r.NextIntN(5)) - int(r.NextIntN(5))
				z += int(r.NextIntN(5)) - int(r.NextIntN(5))
				for x < minX || x >= minX+16 || z < minZ || z >= minZ+16 {
					x = sx + int(r.NextIntN(5)) - int(r.NextIntN(5))
					z = sz + int(r.NextIntN(5)) - int(r.NextIntN(5))
				}
			}
		}
	}
}

func clampF(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// spawnAABB は EntityType.getSpawnAABB。
func spawnAABB(t *Type, x, y, z float64) AABB {
	h := float64(float32(t.Width) / 2)
	return AABB{x - h, y, z - h, x + h, y + float64(t.Height), z + h}
}

// animalRules は Animal.checkAnimalSpawnRules(CHUNK_GENERATION は明るさの条件を無視しない)。
func (g *WorldGenSpawner) animalRules(x, y, z int) bool {
	return inTag("block", "animals_spawnable_on", st(g.W, x, y-1, z).Block) && g.Light(x, y, z) > 8
}

// noLiquidIn は Mob.checkSpawnObstruction の !containsAnyLiquid(要確認: isUnobstructed のエンティティとの重なりは見ない)。
func (g *WorldGenSpawner) noLiquidIn(m *Mob) bool {
	b := m.Box()
	for x := Floor(b.MinX); x <= Floor(b.MaxX-1e-9); x++ {
		for y := Floor(b.MinY); y <= Floor(b.MaxY-1e-9); y++ {
			for z := Floor(b.MinZ); z <= Floor(b.MaxZ-1e-9); z++ {
				if st(g.W, x, y, z).Fluid != nil {
					return false
				}
			}
		}
	}
	return true
}

// CheckSpawnRulesWalk は PathfinderMob.checkSpawnRules(歩く先としての価値が 0 以上)。
func (m *Mob) CheckSpawnRulesWalk() bool {
	return m.walkTargetValue(Pos3{Floor(m.X), Floor(m.Y), Floor(m.Z)}) >= 0
}

package mob

// 自然スポーン(NaturalSpawner / MobCategory)のうち、世界に依らない部分。26.3 の javap の通り。
// 要確認: 構造物ごとの出現リスト(ChunkGenerator.getMobsAt: 砦・海底神殿・砦の遺跡・沼の小屋など)と
// 群系の spawn_costs(PotentialCalculator)は未対応。MobCategory 以外の mob_cap の上書きもない。

// Category は MobCategory(宣言順)。
type Category int

const (
	CatMonster Category = iota
	CatCreature
	CatAmbient
	CatAxolotls
	CatUndergroundWater
	CatWaterCreature
	CatWaterAmbient
	CatMisc
)

// SpawningCategories は NaturalSpawner.SPAWNING_CATEGORIES(MISC 以外)。
var SpawningCategories = []Category{CatMonster, CatCreature, CatAmbient, CatAxolotls, CatUndergroundWater, CatWaterCreature, CatWaterAmbient}

var catInfo = [...]struct {
	max        int
	friendly   bool
	persistent bool
	despawn    int
}{
	{70, false, false, 128},
	{10, true, true, 128},
	{15, true, false, 128},
	{5, true, false, 128},
	{5, true, false, 128},
	{5, true, false, 128},
	{20, true, false, 64},
	{-1, true, true, 128},
}

// MaxPerChunk は getMaxInstancesPerChunk。
func (c Category) MaxPerChunk() int { return catInfo[c].max }

// IsFriendly は isFriendly。
func (c Category) IsFriendly() bool { return catInfo[c].friendly }

// IsPersistent は isPersistent。
func (c Category) IsPersistent() bool { return catInfo[c].persistent }

// DespawnDistance は getDespawnDistance。
func (c Category) DespawnDistance() int { return catInfo[c].despawn }

// NoDespawnDistance は getNoDespawnDistance(どの種類も 32)。
func (c Category) NoDespawnDistance() int { return 32 }

// MagicNumber は NaturalSpawner.MAGIC_NUMBER((int)Math.pow(17, 2))。
const MagicNumber = 289

// BiomeSpawnList はバイオームの、そのカテゴリの出現リスト。
func BiomeSpawnList(biome string, c Category) []SpawnEntry {
	if c < 0 || int(c) >= 7 {
		return nil
	}
	return NaturalSpawns[biome][c]
}

// PickSpawn は WeightedList.getRandom(合計の重みで nextInt)。
func PickSpawn(l []SpawnEntry, r interface{ NextIntN(int32) int32 }) (SpawnEntry, bool) {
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

// OnGroundOK は SpawnPlacementTypes.ON_GROUND.isSpawnPositionOk。
func OnGroundOK(w World, x, y, z int) bool { return onGroundOK(w, x, y, z) }

// NoCollision は ServerLevelAccessor.noCollision(AABB)(ブロックとの重なりだけ)。
func NoCollision(w World, b AABB) bool { return noCollision(w, b) }

// SpawnBox は EntityType.getSpawnAABB。
func SpawnBox(t *Type, x, y, z float64) AABB { return spawnAABB(t, x, y, z) }

// NoLiquidAt は Mob.checkSpawnObstruction の液体の部分。
func (m *Mob) NoLiquid() bool {
	b := m.Box()
	for x := Floor(b.MinX); x <= Floor(b.MaxX-1e-9); x++ {
		for y := Floor(b.MinY); y <= Floor(b.MaxY-1e-9); y++ {
			for z := Floor(b.MinZ); z <= Floor(b.MaxZ-1e-9); z++ {
				if st(m.W, x, y, z).Fluid != nil {
					return false
				}
			}
		}
	}
	return true
}

// CheckSpawnRules は Mob.checkSpawnRules(LevelAccessor, reason)。PathfinderMob は歩く先の価値が 0 以上、Monster は明るさの負の値。
func (m *Mob) CheckSpawnRules() bool {
	return m.WalkTargetValue(Pos3{Floor(m.X), Floor(m.Y), Floor(m.Z)}) >= 0
}

// WalkTargetValue は PathfinderMob.getWalkTargetValue(Monster は -getPathfindingCostFromLightLevels、動物は草の上が 10)。
func (m *Mob) WalkTargetValue(p Pos3) float32 {
	if m.T.Cat == CatMonster {
		return -m.pathfindingCostFromLightLevels(p.X, p.Y, p.Z)
	}
	return m.walkTargetValue(p)
}

// RemoveWhenFarAway は Mob.removeWhenFarAway(動物は消えない)。
func (m *Mob) RemoveWhenFarAway(d float64) bool {
	if m.T.Cat != CatMonster && m.T.Cat != CatAmbient {
		return false
	}
	return true
}

// MaxSpawnClusterSize は Mob.getMaxSpawnClusterSize。
func (m *Mob) MaxSpawnClusterSize() int { return 4 }

// InTag はタグ(kind は "block" など)に入っているか。
func InTag(kind, tag, name string) bool { return inTag(kind, tag, name) }

// IsRedstoneConductor は BlockState.isRedstoneConductor。
func IsRedstoneConductor(w World, x, y, z int) bool { return st(w, x, y, z).Conductor }

// IsMaxGroupSizeReached は Mob.isMaxGroupSizeReached(既定は偽)。
func (m *Mob) IsMaxGroupSizeReached(n int) bool { return false }

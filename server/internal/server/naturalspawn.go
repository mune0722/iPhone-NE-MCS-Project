package server

import (
	mrand "math/rand/v2"
	"sort"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/chunk"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/mob"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

// 自然スポーン: ServerChunkCache.tickChunks → NaturalSpawner(26.3 の javap の通り)。
// 要確認: ・観戦者もスポーン用のチャンクの数え方(DistanceManager)に入れている ・構造物の出現リストと spawn_costs は未対応
// ・BlockState.isValidSpawn の個別の上書き(葉・氷・ガラスなど)は ON_GROUND の既定(上面が頑丈で発光 14 未満)だけ。

type spawnState struct {
	chunkCount int
	counts     [8]int
	local      map[int32]*[8]int
	near       map[[2]int][]*Player
}

// spawnRand は ServerLevel.random(非決定的でよい)。
func (s *Server) spawnRand() *rng.Legacy {
	if s.mh.rnd == nil {
		s.mh.rnd = rng.NewLegacy(mrand.Int64())
	}
	return s.mh.rnd
}

// playersCloseForSpawning は ChunkMap.getPlayersCloseForSpawning(チャンクの中心から 128 ブロック未満の観戦者でない人)。
func (st *spawnState) playersClose(s *Server, cx, cz int) []*Player {
	k := [2]int{cx, cz}
	if l, ok := st.near[k]; ok {
		return l
	}
	var l []*Player
	for _, p := range s.players {
		if !p.joined || p.gamemode == 3 {
			continue
		}
		dx, dz := float64(cx*16+8)-p.x, float64(cz*16+8)-p.z
		if dx*dx+dz*dz < 16384 {
			l = append(l, p)
		}
	}
	sort.Slice(l, func(i, j int) bool { return l[i].eid < l[j].eid })
	st.near[k] = l
	return l
}

func (st *spawnState) localCan(s *Server, c mob.Category, cx, cz int) bool {
	for _, p := range st.playersClose(s, cx, cz) {
		cnt := st.local[p.eid]
		if cnt == nil || cnt[c] < c.MaxPerChunk() {
			return true
		}
	}
	return false
}

func (st *spawnState) add(s *Server, c mob.Category, cx, cz int) {
	st.counts[c]++
	for _, p := range st.playersClose(s, cx, cz) {
		if st.local[p.eid] == nil {
			st.local[p.eid] = &[8]int{}
		}
		st.local[p.eid][c]++
	}
}

// tickNaturalSpawning は ServerChunkCache.tickChunks のうち自然スポーンの部分。
func (s *Server) tickNaturalSpawning() {
	if !s.rules.Bool("spawn_mobs") {
		return
	}
	// DistanceManager の natural spawn チャンク(プレイヤーのチャンクから 8 チャンク以内)
	cand := map[[2]int]bool{}
	for _, p := range s.players {
		if !p.joined {
			continue
		}
		pcx, pcz := floorI(p.x)>>4, floorI(p.z)>>4
		for dx := -8; dx <= 8; dx++ {
			for dz := -8; dz <= 8; dz++ {
				cand[[2]int{pcx + dx, pcz + dz}] = true
			}
		}
	}
	if len(cand) == 0 {
		return
	}
	st := &spawnState{chunkCount: len(cand), local: map[int32]*[8]int{}, near: map[[2]int][]*Player{}}
	for _, e := range s.mh.ents { // createState
		m := e.m
		if m.Removed || m.Persistent || m.T.Cat == mob.CatMisc {
			continue
		}
		cx, cz := floorI(m.X)>>4, floorI(m.Z)>>4
		if s.level.Peek(cx, cz) == nil {
			continue
		}
		st.add(s, m.T.Cat, cx, cz)
	}
	spawnEnemies := s.world.difficulty != 0
	time400 := s.world.gameTime%400 == 0
	var cats []mob.Category // getFilteredSpawningCategories
	for _, c := range mob.SpawningCategories {
		if (spawnEnemies || c.IsFriendly()) && (time400 || !c.IsPersistent()) &&
			st.counts[c] < c.MaxPerChunk()*st.chunkCount/mob.MagicNumber {
			cats = append(cats, c)
		}
	}
	if len(cats) == 0 {
		return
	}
	var chunks [][2]int // collectSpawningChunks
	for k := range cand {
		if s.level.Peek(k[0], k[1]) == nil || len(st.playersClose(s, k[0], k[1])) == 0 {
			continue
		}
		chunks = append(chunks, k)
	}
	sort.Slice(chunks, func(i, j int) bool {
		if chunks[i][0] != chunks[j][0] {
			return chunks[i][0] < chunks[j][0]
		}
		return chunks[i][1] < chunks[j][1]
	})
	r := s.spawnRand()
	for i := len(chunks) - 1; i > 0; i-- { // Util.shuffle
		j := int(r.NextIntN(int32(i + 1)))
		chunks[i], chunks[j] = chunks[j], chunks[i]
	}
	for _, k := range chunks {
		for _, c := range cats { // spawnForChunk
			if st.localCan(s, c, k[0], k[1]) {
				s.spawnCategoryForChunk(c, k[0], k[1], st)
			}
		}
	}
}

// worldSurfaceY は Heightmap WORLD_SURFACE の値(空気でない一番上のブロックの y + 1。なければ最下層)。
func worldSurfaceY(col *chunk.Column, x, z int) int {
	for si := chunk.Sections - 1; si >= 0; si-- {
		if col.Sections[si] == nil {
			continue
		}
		for y := chunk.MinY + si*16 + 15; y >= chunk.MinY+si*16; y-- {
			if v := col.Get(x&15, y, z&15); v != 0 && !isAirState(v) {
				return y + 1
			}
		}
	}
	return chunk.MinY
}

// spawnCategoryForChunk は NaturalSpawner.spawnCategoryForChunk。
func (s *Server) spawnCategoryForChunk(c mob.Category, cx, cz int, st *spawnState) {
	col := s.level.Peek(cx, cz)
	if col == nil {
		return
	}
	r := s.spawnRand()
	x := cx<<4 + int(r.NextIntN(16))
	z := cz<<4 + int(r.NextIntN(16))
	h := worldSurfaceY(col, x, z) + 1
	y := int(r.NextIntN(int32(h-chunk.MinY+1))) + chunk.MinY // Mth.randomBetweenInclusive(random, minY, h)
	if y < chunk.MinY+1 {
		return
	}
	s.spawnCategoryForPosition(c, cx, cz, x, y, z, st)
}

// nearestPlayerNoSpectator は Level.getNearestPlayer(x, y, z, -1, false)。
func (s *Server) nearestPlayerNoSpectator(x, y, z float64) (*Player, float64) {
	var best *Player
	bd := 0.0
	ids := make([]int32, 0, len(s.players))
	for id := range s.players {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		p := s.players[id]
		if !p.joined || p.gamemode == 3 || p.sv.dead {
			continue
		}
		dx, dy, dz := p.x-x, p.y-y, p.z-z
		if d := dx*dx + dy*dy + dz*dz; best == nil || d < bd {
			best, bd = p, d
		}
	}
	return best, bd
}

// spawnCategoryForPosition は NaturalSpawner.spawnCategoryForPosition(26.3 の javap の通り)。
func (s *Server) spawnCategoryForPosition(c mob.Category, cx, cz, px, y, pz int, st *spawnState) {
	w := mobWorld{s}
	r := s.spawnRand()
	if mob.IsRedstoneConductor(w, px, y, pz) {
		return
	}
	spawned := 0
	for g := 0; g < 3; g++ {
		x, z := px, pz
		var data *mob.SpawnEntry
		var group *mob.AgeableGroup
		count := mthCeilF(r.NextFloat() * 4)
		groupCount := 0
		for i := 0; i < count; i++ {
			x += int(r.NextIntN(6)) - int(r.NextIntN(6))
			z += int(r.NextIntN(6)) - int(r.NextIntN(6))
			xd, zd := float64(x)+0.5, float64(z)+0.5
			p, d := s.nearestPlayerNoSpectator(xd, float64(y), zd)
			if p == nil || !s.rightDistanceToPlayerAndSpawn(cx, cz, x, y, z, d) {
				continue
			}
			if data == nil {
				l := mob.BiomeSpawnList(s.biomeAt(x, y, z), c)
				e, ok := mob.PickSpawn(l, r)
				if !ok {
					break
				}
				data = &e
				count = e.Min
				if e.Max > e.Min {
					count = int(r.NextIntN(int32(e.Max-e.Min+1))) + e.Min
				}
			}
			t := mob.Types[data.Type]
			if t == nil || !s.validSpawnPositionForType(t, x, y, z, d) {
				continue
			}
			m := s.newMob(t, xd, float64(y), zd, r.NextFloat()*360, 0)
			if d > float64(t.Cat.DespawnDistance()*t.Cat.DespawnDistance()) && m.RemoveWhenFarAway(d) {
				continue
			}
			if !m.CheckSpawnRules() || !m.NoLiquid() {
				continue
			}
			s.finalizeMobNatural(m, r, &group)
			s.registerMob(m)
			spawned++
			groupCount++
			st.add(s, t.Cat, floorI(m.X)>>4, floorI(m.Z)>>4)
			if spawned >= m.MaxSpawnClusterSize() {
				return
			}
			if m.IsMaxGroupSizeReached(groupCount) {
				break
			}
		}
	}
}

func mthCeilF(f float32) int {
	i := int(f)
	if f > float32(i) {
		return i + 1
	}
	return i
}

func isAirState(v uint16) bool { return blockstate.States[v].Air }

// rightDistanceToPlayerAndSpawn は isRightDistanceToPlayerAndSpawnPoint(プレイヤーから 24 ブロック以内・スポーン地点から 24 ブロック以内は不可)。
func (s *Server) rightDistanceToPlayerAndSpawn(cx, cz, x, y, z int, d float64) bool {
	if d <= 576 {
		return false
	}
	sx, sy, sz := s.spawnPoint()
	// BlockPos.closerToCenterThan: 中心(ブロックの角 +0.5)との距離の 2 乗が 24² 未満
	cxp, cyp, czp := float64(floorI(sx))+0.5, float64(floorI(sy))+0.5, float64(floorI(sz))+0.5
	ddx, ddy, ddz := cxp-(float64(x)+0.5), cyp-float64(y), czp-(float64(z)+0.5)
	if ddx*ddx+ddy*ddy+ddz*ddz < 24*24 {
		return false
	}
	pcx, pcz := x>>4, z>>4
	if pcx == cx && pcz == cz {
		return true
	}
	return s.level.Peek(pcx, pcz) != nil // ServerLevel.canSpawnEntitiesInChunk(読み込み済み。ワールドボーダーは要確認)
}

// validSpawnPositionForType は isValidSpawnPostitionForType(MISC は不可、遠くには出ない種類は despawn 距離まで)。
func (s *Server) validSpawnPositionForType(t *mob.Type, x, y, z int, d float64) bool {
	if t.Cat == mob.CatMisc {
		return false
	}
	if t.Cat != mob.CatCreature { // canSpawnFarFromPlayer は CREATURE と MISC の既定
		if dd := t.Cat.DespawnDistance(); d > float64(dd*dd) {
			return false
		}
	}
	w := mobWorld{s}
	if !mob.OnGroundOK(w, x, y, z) { // SpawnPlacements.isSpawnPositionOk
		return false
	}
	if !s.checkSpawnRules(t, x, y, z) {
		return false
	}
	return mob.NoCollision(w, mob.SpawnBox(t, float64(x)+0.5, float64(y), float64(z)+0.5))
}

// rawBrightness は getRawBrightness(pos, 0)(空と明かりの大きい方。範囲外の空は 15)。
func (s *Server) lightAt(x, y, z int) (sky, blk int) {
	col := s.level.Peek(x>>4, z>>4)
	if col == nil || y < chunk.MinY || y >= chunk.MinY+chunk.Height {
		return 0, 0
	}
	sec := col.Sections[(y-chunk.MinY)>>4]
	if sec == nil {
		return 15, 0
	}
	a, b := sec.Light(x, y, z)
	return int(a), int(b)
}

// checkSpawnRules は SpawnPlacements.checkSpawnRules(NATURAL)。
func (s *Server) checkSpawnRules(t *mob.Type, x, y, z int) bool {
	if t.Cat == mob.CatMonster && s.world.difficulty == 0 {
		return false
	}
	r := s.spawnRand()
	switch t.Cat {
	case mob.CatCreature: // Animal.checkAnimalSpawnRules
		sky, blk := s.lightAt(x, y, z)
		below := mobWorld{s}.stateAt(x, y-1, z)
		return mob.InTag("block", "animals_spawnable_on", below.Block) && max(sky, blk) > 8
	case mob.CatMonster: // Monster.checkMonsterSpawnRules
		return s.isDarkEnoughToSpawn(x, y, z, r) && s.validSpawnBelow(x, y, z)
	}
	return false
}

// isDarkEnoughToSpawn は Monster.isDarkEnoughToSpawn。
func (s *Server) isDarkEnoughToSpawn(x, y, z int, r *rng.Legacy) bool {
	sky, blk := s.lightAt(x, y, z)
	if sky > int(r.NextIntN(32)) {
		return false
	}
	if blk > 0 { // monster_spawn_block_light_limit(オーバーワールドは 0)
		return false
	}
	var light int
	if s.world.thundering { // getMaxLocalRawBrightness(pos, 10)
		light = max(blk, sky-10)
	} else {
		light = mobWorld{s}.MaxLocalRawBrightness(x, y, z)
	}
	return light <= int(r.NextIntN(8)) // monster_spawn_light_level: uniform 0..7
}

// validSpawnBelow は Mob.checkMobSpawnRules(足元の BlockState.isValidSpawn)。ON_GROUND の確認で済んでいるので常に真。
func (s *Server) validSpawnBelow(x, y, z int) bool { return true }

// finalizeMobNatural は Mob.finalizeSpawn(NATURAL)。
func (s *Server) finalizeMobNatural(m *mob.Mob, r *rng.Legacy, group **mob.AgeableGroup) {
	if *group == nil {
		*group = &mob.AgeableGroup{}
	}
	s.finalizeMob(m, r, *group)
}

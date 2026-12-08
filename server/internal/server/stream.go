package server

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/chunk"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/command"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/level"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/placement"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/registry"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

const (
	ChunksPerTick = 16   // 1 tick に送るチャンクの数(1人あたり)
	UnloadEvery   = 100  // 使われていないチャンクを外す間隔(tick)
	SaveEvery     = 1200 // 自動保存の間隔(tick)
)

var itemNames = func() map[int32]string {
	m := map[int32]string{}
	for name, id := range vanilla.Registries["minecraft:item"] {
		m[id] = name
	}
	return m
}()

func itemID(name string) int32 {
	id, ok := vanilla.Registries["minecraft:item"]["minecraft:"+name]
	if !ok {
		panic("アイテムが見つからない: " + name)
	}
	return id
}

func stateName(v uint16) string {
	s := &blockstate.States[v]
	return strings.TrimPrefix(s.Block, "minecraft:")
}

// --- 参加 ---

func (s *Server) spawnPoint() (float64, float64, float64) {
	if sp := s.spawn; sp != nil {
		return float64(sp.x) + 0.5, float64(sp.y), float64(sp.z) + 0.5
	}
	x, z := s.level.Spawn()
	h := s.level.Height(x, z)
	if h < level.SeaLevel {
		h = level.SeaLevel
	}
	return float64(x) + 0.5, float64(h + 1), float64(z) + 0.5
}

func (s *Server) join(p *Player) {
	p.opLevel = s.opLevelOf(p.uuid)
	p.eid = s.nextEID
	s.nextEID++
	p.x, p.y, p.z = s.spawnPoint()
	if !s.loadPlayer(p) && p.gamemode == 1 {
		p.initInventory() // 試験用の持ち物(バニラは空。初めて入ったクリエイティブのときだけ)
	}
	s.players[p.eid] = p

	lg := proto.NewPacket(proto.PLogin)
	lg.I32(p.eid)
	lg.Bool(false) // ハードコア
	lg.VarInt(1)
	lg.String("minecraft:overworld")
	lg.VarInt(20)
	lg.VarInt(int32(s.cfg.ViewDistance))
	lg.VarInt(int32(s.cfg.ViewDistance))
	lg.Bool(s.rules.Bool("reduced_debug_info"))
	lg.Bool(!s.rules.Bool("immediate_respawn"))
	lg.Bool(s.rules.Bool("limited_crafting"))
	s.writeSpawnInfo(lg, p)
	lg.Bool(false)
	lg.Bool(false)
	p.send(lg.Frame())
	// PlayerList.placeNewPlayer の順: ログイン → 難易度 → 能力 → 持っているスロット → レシピ → 権限レベル → コマンド
	p.send(s.world.difficultyPacket())
	ab := proto.NewPacket(proto.PAbilities)
	ab.I8(abilitiesFor(p.gamemode))
	ab.F32(0.05)
	ab.F32(0.1)
	p.send(ab.Frame())
	hs := proto.NewPacket(proto.PHeldSlot)
	hs.VarInt(int32(p.held))
	p.send(hs.Frame())
	p.send(updateRecipesPacket())
	p.sendEntityEvent(24 + p.opLevel)
	p.send(command.CommandsPacket(p.opLevel)) // sendPlayerPermissionLevel → Commands.sendCommands

	sp := proto.NewPacket(proto.PSpawnPosition)
	sp.String("minecraft:overworld")
	sx, sz := s.level.Spawn()
	sp.Position(sx, int(p.y), sz)
	sp.F32(0)
	sp.F32(0)
	p.send(sp.Frame())

	gs := proto.NewPacket(proto.PGameState)
	gs.U8(13) // チャンク待ち開始
	gs.F32(0)
	p.send(gs.Frame())

	p.centerX, p.centerZ = chunkOf(p.x), chunkOf(p.z)
	s.recenter(p)
	s.sendChunks(p, 64) // 足元を先に

	p.teleport()
	hp := proto.NewPacket(proto.PUpdateHealth)
	hp.F32(20)
	hp.VarInt(20)
	hp.F32(5)
	p.send(hp.Frame())
	p.sendInventory()

	for _, o := range s.players {
		p.send(infoPacket(o))
		if o != p {
			o.send(infoPacket(p))
			p.send(spawnPacket(o))
			o.send(spawnPacket(p))
			if o.sleeping() {
				p.send(sleepDataPacket(o))
			}
		}
	}
	p.send(s.border.initPacket(s.world.gameTime))
	for _, b := range s.world.joinPackets() {
		p.send(b)
	}
	// ServerTickRateManager.updateJoiningPlayer
	tst, tsp := s.tr.packets()
	p.send(tst)
	p.send(tsp)
	s.sendItems(p)
	s.sendFallings(p)
	s.sendTnts(p)
	s.sendArrows(p)
	s.sendOrbs(p)
	s.sendMobs(p)
	p.sendAllEffects()
	p.sendHealth()
	s.initAdvancements(p)
	s.sendInitialRecipeBook(p)
	p.joined = true
	s.restoreRootVehicle(p)
	s.bossBarsOnJoin(p)
	s.updateSleepingPlayerList() // onTrackingStart
	s.Logs.Info("%s が参加しました(%s)", p.name, p.addr)
	s.chat(fmt.Sprintf("%s が参加しました", p.name), "yellow")
}

func chunkOf(v float64) int { return int(floor(v)) >> 4 }

// recenter は中心のチャンクを伝え、送るチャンクの順番待ちを作り直し、範囲外を破棄させる。
func (s *Server) recenter(p *Player) {
	vp := proto.NewPacket(proto.PViewPosition)
	vp.VarInt(int32(p.centerX))
	vp.VarInt(int32(p.centerZ))
	p.send(vp.Frame())

	r := s.cfg.ViewDistance
	in := func(cx, cz int) bool {
		dx, dz := cx-p.centerX, cz-p.centerZ
		return dx >= -r && dx <= r && dz >= -r && dz <= r
	}
	for k := range p.chunks {
		if !in(k[0], k[1]) {
			fg := proto.NewPacket(proto.PForgetChunk)
			fg.I64(int64(uint64(uint32(k[1]))<<32 | uint64(uint32(k[0])))) // ChunkPos: z が上位
			p.send(fg.Frame())
			delete(p.chunks, k)
		}
	}
	p.queue = p.queue[:0]
	for dz := -r; dz <= r; dz++ {
		for dx := -r; dx <= r; dx++ {
			k := [2]int{p.centerX + dx, p.centerZ + dz}
			if !p.chunks[k] {
				p.queue = append(p.queue, k)
			}
		}
	}
	sort.Slice(p.queue, func(i, j int) bool {
		a, b := p.queue[i], p.queue[j]
		da := (a[0]-p.centerX)*(a[0]-p.centerX) + (a[1]-p.centerZ)*(a[1]-p.centerZ)
		db := (b[0]-p.centerX)*(b[0]-p.centerX) + (b[1]-p.centerZ)*(b[1]-p.centerZ)
		return da < db
	})
}

func (s *Server) sendChunks(p *Player, max int) {
	if len(p.queue) == 0 {
		return
	}
	// 用意できたもの(近い順)から送り、まだのものは裏の生成に頼む。
	t0 := time.Now()
	var ready []*chunk.Column
	rest := p.queue[:0]
	requested := 0
	for _, k := range p.queue {
		if len(ready) < max {
			if c := s.level.Peek(k[0], k[1]); c != nil {
				ready = append(ready, c)
				p.chunks[k] = true
				continue
			}
		}
		if requested < 4*level.GenWorkers {
			s.level.Request(k[0], k[1])
			requested++
		}
		rest = append(rest, k)
	}
	p.queue = rest
	if len(ready) == 0 {
		return
	}
	p.send(proto.NewPacket(proto.PChunkBatchStart).Frame())
	for _, c := range ready {
		p.send(c.Packet(proto.PMapChunk, registry.PlainsIndex))
	}
	bd := proto.NewPacket(proto.PChunkBatchDone)
	bd.VarInt(int32(len(ready)))
	p.send(bd.Frame())
	s.stats.chunkSend(len(ready), time.Since(t0))
}

// --- 1 tick ---

func (s *Server) step(run bool) {
	s.tick++
	t0 := time.Now()
	for _, p := range s.players {
		if !p.joined {
			continue
		}
		if cx, cz := chunkOf(p.x), chunkOf(p.z); cx != p.centerX || cz != p.centerZ {
			p.centerX, p.centerZ = cx, cz
			s.recenter(p)
		}
		s.sendChunks(p, ChunksPerTick)
		s.tickAdvancements(p)
	}
	s.ensureForcedLoaded()
	if run {
		s.fl.RandomTickSpeed = int(s.rules.Int("random_tick_speed"))
		s.fl.Tick()
		s.flushFluid()
		s.tickWorld()
		s.tickFurnaces()
		s.tickFalling()
		s.tickTnt()
		s.tickArrows()
		s.tickArrowPickup()
		s.tickItems()
		s.tickBlockEntities()
		s.tickOrbs()
		s.tickMobs()
	}
	s.lightStep()
	if s.tick%UnloadEvery == 0 {
		r := s.cfg.ViewDistance + 2
		dropped := map[[2]int]bool{}
		err := s.level.Unload(func(cx, cz int) bool {
			if s.forced["minecraft:overworld"][packChunk(cx, cz)] {
				return true
			}
			for _, p := range s.players {
				if dx, dz := cx-p.centerX, cz-p.centerZ; dx >= -r && dx <= r && dz >= -r && dz <= r {
					return true
				}
			}
			dropped[[2]int{cx, cz}] = true
			return false
		})
		if len(dropped) > 0 {
			s.saveMobs(dropped)
		}
		if err != nil {
			s.Logs.Err("チャンクの保存に失敗: %v", err)
		}
	}
	if s.tick%SaveEvery == 0 {
		s.saveAllPlayers()
		s.saveMobs(nil)
		if err := s.world.save(s.cfg.WorldDir); err != nil {
			s.Logs.Err("時計・天気の保存に失敗: %v", err)
		}
		if n, err := s.level.SaveAll(); err != nil {
			s.Logs.Err("自動保存に失敗: %v", err)
		} else if n > 0 {
			s.Logs.Info("自動保存: チャンク %d 個", n)
		}
	}
	if s.tick%KeepAliveEvery == 0 {
		for _, p := range s.players {
			p.keepAlive()
		}
	}
	s.syncPlayers()
	s.stats.sendTime(time.Since(t0))
}

// --- 光(区画バッチ) ---

const (
	LightBudget     = 25 * time.Millisecond // 1 tick で光に使う時間の目安
	LightMaxBatches = 8
)

func (s *Server) lightStep() {
	eng := s.current()
	t0 := time.Now()
	var changed [][2]int
	var total level.LightStats
	for b := 0; b < LightMaxBatches && s.level.PendingLight() > 0; b++ {
		tb := time.Now()
		ch, st, err := s.level.LightStep(eng, s.batch, 1)
		if err != nil {
			s.Logs.Err("%s でエラー: %v → CPU 版に切り替えます", eng.Name(), err)
			s.useCPU = true
			return
		}
		s.stats.engine(time.Since(tb), eng == s.cpu)
		changed = append(changed, ch...)
		total.Sections += st.Sections
		total.Batches += st.Batches
		if time.Since(t0) > LightBudget {
			break
		}
	}
	total.Pending = s.level.PendingLight()
	s.lastLight = total
	s.engineName = eng.Name()
	// 比較モード: 同じ入力を CPU 版でも計算して結果と速さを比べる
	if s.compare && eng != s.cpu && s.tick%CompareEvery == 0 {
		in := s.level.SampleLightInput(s.batch)
		if in != nil {
			o1, err1 := eng.Tick(in)
			tc := time.Now()
			o2, err2 := s.cpu.Tick(in)
			cpuTime := time.Since(tc)
			if err1 == nil && err2 == nil {
				bad := 0
				for i := range o1 {
					if o1[i] != o2[i] {
						bad++
					}
				}
				s.stats.compared(cpuTime, bad)
				if bad > 0 {
					s.Logs.Warn("比較: NE と CPU の光が %d セル違います", bad)
				}
			}
		}
	}
	if len(changed) == 0 {
		return
	}
	seen := map[[2]int]bool{}
	for _, k := range changed {
		if seen[k] {
			continue
		}
		seen[k] = true
		c := s.level.Peek(k[0], k[1])
		if c == nil {
			continue
		}
		lp := proto.NewPacket(proto.PUpdateLight)
		lp.VarInt(int32(k[0]))
		lp.VarInt(int32(k[1]))
		c.WriteLight(lp)
		frame := lp.Frame()
		for _, p := range s.players {
			if p.joined && p.chunks[k] {
				p.send(frame)
			}
		}
	}
}

// --- ブロック操作 ---

var faces = [6][3]int{{0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0}}

var (
	stAir      = uint16(0)
	stWater, _ = blockstate.ID("minecraft:water", map[string]string{"level": "0"})
	stLava, _  = blockstate.ID("minecraft:lava", map[string]string{"level": "0"})
	stFarm, _  = blockstate.ID("minecraft:farmland", nil)
)

// blockUpdate は1ブロックの今の状態と、そのチャンクの光を、チャンクを持っている全員に送る。
func (s *Server) blockUpdate(x, y, z int, c *chunk.Column) {
	pk := proto.NewPacket(proto.PBlockChange)
	pk.Position(x, y, z)
	pk.VarInt(int32(s.level.Get(x, y, z)))
	frame := pk.Frame()
	k := [2]int{x >> 4, z >> 4}
	for _, p := range s.players {
		if p.joined && p.chunks[k] {
			p.send(frame)
		}
	}
}

// fluidWorld は Level を液体の計算が使う形にする。
type fluidWorld struct{ l *level.Level }

func (w fluidWorld) Get(x, y, z int) uint16    { return w.l.Get(x, y, z) }
func (w fluidWorld) Set(x, y, z int, v uint16) { w.l.Set(x, y, z, v) }
func (w fluidWorld) IsLoaded(cx, cz int) bool  { return w.l.Peek(cx, cz) != nil }

// flushFluid は、液体の計算や設置・破壊でブロックが変わった場所を、チャンクを持っている全員に送る。
func (s *Server) flushFluid() {
	defer s.flushMoving()
	if len(s.flChanged) == 0 {
		return
	}
	seen := make(map[[3]int]bool, len(s.flChanged))
	for _, p := range s.flChanged {
		if seen[p] {
			continue
		}
		seen[p] = true
		s.ensureBlockEntity(p[0], p[1], p[2])
		s.blockUpdate(p[0], p[1], p[2], nil)
	}
	s.flChanged = s.flChanged[:0]
}

func (s *Server) dig(p *Player, x, y, z int) {
	old := s.level.Get(x, y, z)
	if blockstate.States[old].Liquid { // 水・溶岩はそのまま(バケツで取る処理は未実装)
		s.blockUpdate(x, y, z, nil)
		return
	}
	p.addExhaustion(0.005)           // Block.playerDestroy の空腹
	s.dropBlockLoot(p, x, y, z, old) // サバイバルなら、壊す前の状態でドロップを決める
	if blockstate.States[old].BlockEntity {
		s.removeBlockEntity(x, y, z, true) // チェストなどの中身をばらまく
	}
	if p.gamemode == 0 && item.HasCorrectToolForDrops(itemNames[p.inv[36+p.held].id], blockstate.States[old].Block, blockstate.States[old].NeedsTool) {
		// spawnAfterBreak の経験値(シルクタッチは未対応。Block.popExperience: ブロックの中心から)
		if xp := blockExperience(blockstate.States[old].Block); xp > 0 {
			s.awardExperience(float64(x)+0.5, float64(y)+0.5, float64(z)+0.5, xp)
		}
	}
	if p.gamemode != 1 {
		s.mineBlock(p, old) // 道具の耐久値(落とす物は減る前の道具で決めている)
	}
	s.fl.Destroy(x, y, z) // 水を含むブロックなら水が残る。周りに液体ティックを予約する
	s.stats.edit()
	s.Logs.Info("%s が %s を壊しました (%d, %d, %d)", p.name, stateName(old), x, y, z)
	s.flushFluid()
}

func (s *Server) place(p *Player, x, y, z, face int, cur [3]float64) {
	item := itemNames[p.inv[36+p.held].id]
	name := strings.TrimPrefix(item, "minecraft:")
	cur0 := s.level.Get(x, y, z)
	// ブロックを使う(useWithoutItem):しゃがんで何か持っているとき以外
	if !(p.sneak && !p.inv[36+p.held].empty()) {
		if isBedBlock(cur0) && p.gamemode != 3 && !p.sv.dead {
			s.useBed(p, x, y, z)
			return
		}
		switch stateName(cur0) {
		case "crafting_table":
			p.openCraftingTable()
			return
		case "stonecutter":
			s.openStonecutter(p, x, y, z)
			return
		case "smithing_table":
			s.openSmithingTable(p, x, y, z)
			return
		case "enchanting_table":
			s.openEnchantingTable(p, x, y, z)
			return
		case "grindstone":
			s.openGrindstone(p, x, y, z)
			return
		case "brewing_stand":
			s.openBrewStand(p, x, y, z)
			return
		case "hopper":
			s.openHopper(p, x, y, z)
			return
		case "anvil", "chipped_anvil", "damaged_anvil":
			s.openAnvil(p, x, y, z)
			return
		}
		if _, ok := furnaceKinds[blockstate.BlockEntityType(cur0)]; ok {
			s.openFurnace(p, x, y, z)
			return
		}
		if s.fl.Use(x, y, z, placement.HFacing(p.yaw)) { // レバー・ボタン・ドア・トラップドア・フェンスゲート
			s.flushFluid()
			return
		}
		if bt := blockstate.BlockEntityType(cur0); bt == "minecraft:dispenser" || bt == "minecraft:dropper" {
			s.openDispenser(p, x, y, z)
			return
		}
		if blockstate.BlockEntityType(cur0) == "minecraft:chest" || blockstate.BlockEntityType(cur0) == "minecraft:trapped_chest" {
			s.openChest(p, x, y, z)
			return
		}
	}
	if strings.HasSuffix(name, "_hoe") { // クワで耕す
		if b := stateName(cur0); b == "grass_block" || b == "dirt" || b == "dirt_path" {
			s.level.Set(x, y, z, uint16(stFarm))
			s.blockUpdate(x, y, z, s.level.Column(x>>4, z>>4))
		}
		return
	}
	if face < 0 || face > 5 {
		return
	}
	var changes []placement.Change
	var placed placement.Result
	switch name {
	case "water_bucket", "lava_bucket":
		tx, ty, tz := x+faces[face][0], y+faces[face][1], z+faces[face][2]
		if blockstate.States[cur0].Replaceable {
			tx, ty, tz = x, y, z
		}
		v := uint16(stWater)
		if name == "lava_bucket" {
			v = uint16(stLava)
		}
		if blockstate.States[s.level.Get(tx, ty, tz)].Replaceable {
			changes = []placement.Change{{X: tx, Y: ty, Z: tz, State: v}}
		}
	default:
		placed = placement.PlaceResult(s.fl.View(), placement.Click{
			Item: item, X: x, Y: y, Z: z, Face: face, CX: cur[0], CY: cur[1], CZ: cur[2],
			Yaw: p.yaw, Pitch: p.pitch, Sneak: p.sneak, PX: p.x, PY: p.y, PZ: p.z,
		})
		changes = placed.Changes
	}
	if len(changes) == 0 {
		// 置けなかった: クライアントの見た目を元に戻す
		tx, ty, tz := x+faces[face][0], y+faces[face][1], z+faces[face][2]
		s.blockUpdate(x, y, z, s.level.Column(x>>4, z>>4))
		s.blockUpdate(tx, ty, tz, s.level.Column(tx>>4, tz>>4))
		return
	}
	if len(placed.Changes) > 0 {
		// 近隣更新(形・信号・液体のティックの予約)は PlaceResult の中で済んでいる。結果をそのまま反映する
		s.fl.ApplyResult(placed)
	}
	for _, ch := range changes {
		if ch.Y < chunk.MinY || ch.Y >= chunk.MinY+chunk.Height {
			continue
		}
		if len(placed.Changes) == 0 {
			s.fl.SetBlock(ch.X, ch.Y, ch.Z, ch.State) // バケツ: 隣の液体に知らせ、水・溶岩なら流れ始める
		}
		s.stats.edit()
		s.Logs.Info("%s が %s を置きました (%d, %d, %d)", p.name, stateName(ch.State), ch.X, ch.Y, ch.Z)
	}
	s.flushFluid()
	s.blockUpdate(x, y, z, s.level.Column(x>>4, z>>4))
}

// --- 統計 ---

func (s *Server) publish() {
	a := s.stats
	st := Stats{
		Running: true, Port: s.cfg.Port, Version: proto.Version, Tick: s.tick,
		Engine: s.engineName, EngineIsCPU: a.engCPU, EngineMs: a.lastEng, SendMs: a.lastSend,
		Compare: s.compare, CompareCPUMs: a.cmpCPU, CompareMismatch: a.cmpBad, CompareRuns: a.cmpRuns,
		FluidPending: s.fl.Pending(), FluidTicks: s.fl.Stats.Ticks,
		LightSections: s.lastLight.Sections, LightPending: s.lastLight.Pending, LightBatches: s.lastLight.Batches,
		LightBatchSize: s.batch,
		EditsTotal:     a.edits, Cells: s.level.Count() * 16 * chunk.Height * 16,
		LoadedChunks: s.level.Count(), GeneratedChunks: s.level.Generated, ReadChunks: s.level.Loaded,
		ChunksSent: a.chunksSent, ChunkMs: a.chunkMs,
	}
	if n := len(a.tickStamps); n > 1 {
		if span := a.tickStamps[n-1].Sub(a.tickStamps[0]).Seconds(); span > 0 {
			st.TPS = float64(n-1) / span
		}
	}
	st.MSPT = avg(a.tickTimes)
	for _, v := range a.engTimes {
		st.EngineMsMax = max(st.EngineMsMax, v)
	}
	if st.MSPT > 0 {
		st.EngineShare = avg(a.engTimes) * float64(max(1, s.lastLight.Batches)) / st.MSPT
	}
	st.CellsPerSec = float64(s.lastLight.Sections*4096) * st.TPS
	st.History = append([]float64(nil), a.engTimes...)
	st.HistoryMSPT = append([]float64(nil), a.tickTimes...)
	for _, p := range s.players {
		st.Players = append(st.Players, PlayerInfo{p.name, p.addr, p.x, p.y, p.z, int(p.ping.Load())})
	}
	sort.Slice(st.Players, func(i, j int) bool { return st.Players[i].Name < st.Players[j].Name })
	s.snapMu.Lock()
	s.snap = st
	s.snapMu.Unlock()
}

package server

import (
	"math"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/command"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/placement"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

// ベッド(AbstractBedBlock / BedBlock / StrawBedBlock)・睡眠(ServerPlayer.startSleepInBed ほか)・夜飛ばし(ServerLevel.tick)・
// リスポーン地点(RespawnConfig)。オーバーワールドの次元タイプ(bed_rule / straw_bed_rule)だけを扱う。
// 未対応: 近くのモンスターで眠れない判定(モブがない)・統計と実績・村人・リスポーンアンカー・
// ネザーとエンドのベッドの爆発。

var pAnimate = vanilla.Packet("play", "clientbound", "animate")

// respawnConfig は ServerPlayer.RespawnConfig(オーバーワールドだけなので次元は持たない)。
type respawnConfig struct {
	x, y, z    int
	yaw, pitch float32
	forced     bool
}

// sleepStatus は SleepStatus(updateSleepingPlayerList のときだけ数え直す)。
type sleepStatus struct{ active, sleeping int }

// ceilF は Mth.ceil(float)。
func ceilF(f float32) int {
	i := int(f)
	if f > float32(i) {
		return i + 1
	}
	return i
}

// needed は SleepStatus.sleepersNeeded。
func (st *sleepStatus) needed(pct int) int {
	return max(1, ceilF(float32(st.active*pct)/100))
}

// bedRule はベッドのブロックごとの BedRule(オーバーワールドの bed_rule / straw_bed_rule)。
type bedRule struct {
	canSetSpawn    bool // ALWAYS のとき true(NEVER は false)
	destroyOnLeave bool
}

func bedRuleOf(id uint16) bedRule {
	if blockstate.States[id].Block == "minecraft:straw_bed" {
		return bedRule{canSetSpawn: false, destroyOnLeave: true}
	}
	return bedRule{canSetSpawn: true}
}

// canSleep は BedRule.canSleep(どちらも WHEN_DARK = Level.isDarkOutside)。
func (s *Server) bedCanSleep() bool { return s.world.isDarkOutside() }

var facingIndex = map[string]int{"north": placement.North, "south": placement.South, "west": placement.West, "east": placement.East}

func (p *Player) sleeping() bool { return p.sleepPos != nil }

// canSleepThroughNights は ServerLevel.canSleepThroughNights(ゲームルール players_sleeping_percentage <= 100)。
func (s *Server) canSleepThroughNights() bool { return s.world.playersSleepingPercentage <= 100 }

func overlayChat(m command.Msg) []byte {
	pk := proto.NewPacket(proto.PSystemChat)
	pk.Write(command.Encode(m))
	pk.Bool(true)
	return pk.Frame()
}

func translateMsg(key string, with ...any) command.Msg {
	if len(with) == 0 {
		return command.Msg{"translate": key}
	}
	return command.Msg{"translate": key, "with": append([]any{}, with...)}
}

// --- 睡眠の状況(SleepStatus と ServerLevel.updateSleepingPlayerList / announceSleepStatus) ---

func (s *Server) joinedPlayers() []*Player {
	var out []*Player
	for _, p := range s.players {
		if p.joined {
			out = append(out, p)
		}
	}
	return out
}

func (s *Server) updateSleepingPlayerList() {
	players := s.joinedPlayers()
	if len(players) == 0 {
		return
	}
	st := &s.sleep
	prevActive, prevSleeping := st.active, st.sleeping
	st.active, st.sleeping = 0, 0
	for _, p := range players {
		if p.gamemode != 3 {
			st.active++
			if p.sleeping() {
				st.sleeping++
			}
		}
	}
	if (prevSleeping > 0 || st.sleeping > 0) && (prevActive != st.active || prevSleeping != st.sleeping) {
		s.announceSleepStatus()
	}
}

func (s *Server) announceSleepStatus() {
	if !s.canSleepThroughNights() {
		return
	}
	pct := s.world.playersSleepingPercentage
	var m command.Msg
	if s.sleep.sleeping >= s.sleep.needed(pct) {
		m = translateMsg("sleep.skipping_night")
	} else {
		m = translateMsg("sleep.players_sleeping", int32(s.sleep.sleeping), int32(s.sleep.needed(pct)))
	}
	pk := overlayChat(m)
	for _, p := range s.joinedPlayers() {
		p.send(pk)
	}
}

// tickSleepSkip は ServerLevel.tick の「全員が寝たら朝にする」部分(天気の更新の後・updateSkyBrightness の前)。
func (s *Server) tickSleepSkip() {
	w := s.world
	pct := w.playersSleepingPercentage
	need := s.sleep.needed(pct)
	if s.sleep.sleeping < need {
		return
	}
	deep := 0
	for _, p := range s.joinedPlayers() {
		if p.sleeping() && p.sleepCount >= 100 { // isSleepingLongEnough
			deep++
		}
	}
	if deep < need {
		return
	}
	if w.advanceTime {
		c := w.clocks["minecraft:overworld"]
		if t, ok := command.WakeUpFromSleep(c.ticks); ok {
			c.ticks, c.partial = t, 0
			s.broadcastJoined(w.setTimePacket([]string{"minecraft:overworld"}))
		}
	}
	s.wakeUpAllPlayers()
	if w.advanceWeather && w.isRaining() { // resetWeatherCycle
		w.rainTime, w.raining, w.thunderTime, w.thundering = 0, false, 0, false
	}
}

// wakeUpAllPlayers は ServerLevel.wakeUpAllPlayers。
func (s *Server) wakeUpAllPlayers() {
	s.sleep.sleeping = 0
	for _, p := range s.joinedPlayers() {
		if p.sleeping() {
			s.stopSleepInBed(p, false, false)
		}
	}
}

// --- ベッドのブロック ---

type bedPos struct {
	x, y, z int
	id      uint16
}

// bedHead はクリックしたベッドの頭の側(AbstractBedBlock.useWithoutItem の前半)。ベッドとして使えないなら ok=false。
func (s *Server) bedHead(x, y, z int) (bedPos, bool) {
	id := s.peekBlock(x, y, z)
	st := &blockstate.States[id]
	if !isBedBlock(id) {
		return bedPos{}, false
	}
	f := facingIndex[st.Props["facing"]]
	fx, fz := step(f)
	head := st.Props["part"] == "head"
	// 相方(足 → 向きの先、頭 → 逆)。同じブロックで、部位が逆でなければ何もしない
	nx, nz := x+fx, z+fz
	if head {
		nx, nz = x-fx, z-fz
	}
	nid := s.peekBlock(nx, y, nz)
	if blockstate.States[nid].Block != st.Block || blockstate.States[nid].Props["part"] == st.Props["part"] {
		return bedPos{}, false
	}
	if head {
		return bedPos{x, y, z, id}, true
	}
	return bedPos{nx, y, nz, nid}, true
}

// useBed は AbstractBedBlock.useWithoutItem(ブロックを使う)。
func (s *Server) useBed(p *Player, x, y, z int) {
	h, ok := s.bedHead(x, y, z)
	if !ok {
		return // CONSUME(何も起きない)
	}
	if blockstate.States[h.id].Props["occupied"] == "true" {
		p.send(overlayChat(translateMsg("block.minecraft.bed.occupied")))
		return
	}
	if key := s.startSleepInBed(p, h); key != "" {
		p.send(overlayChat(translateMsg(key)))
	}
}

// bedInRange は ServerPlayer.bedInRange。
func (p *Player) bedInRange(x, y, z int) bool {
	return math.Abs(p.x-(float64(x)+0.5)) <= 3 && math.Abs(p.y-float64(y)) <= 2 && math.Abs(p.z-(float64(z)+0.5)) <= 3
}

// startSleepInBed は ServerPlayer.startSleepInBed。返すのは出すメッセージの翻訳キー(なければ "")。
func (s *Server) startSleepInBed(p *Player, h bedPos) string {
	if p.sleeping() || p.sv.dead { // OTHER_PROBLEM(メッセージなし)
		return ""
	}
	st := &blockstate.States[h.id]
	f := facingIndex[st.Props["facing"]]
	fx, fz := step(f)
	if !p.bedInRange(h.x, h.y, h.z) && !p.bedInRange(h.x-fx, h.y, h.z-fz) {
		return "block.minecraft.bed.too_far_away"
	}
	suffocating := func(x, y, z int) bool { return blockstate.Suffocating(s.peekBlock(x, y, z)) }
	if suffocating(h.x, h.y+1, h.z) || suffocating(h.x-fx, h.y+1, h.z-fz) {
		return "block.minecraft.bed.obstructed"
	}
	rule := bedRuleOf(h.id)
	if rule.canSetSpawn {
		s.setRespawnPosition(p, &respawnConfig{h.x, h.y, h.z, wrapDegreesF(p.yaw), clampF32(p.pitch, -90, 90), false}, true)
	}
	if !s.bedCanSleep() {
		return "block.minecraft.bed.no_sleep"
	}
	// 近くにモンスターがいると眠れない判定は、モブがないので未対応。
	if !s.startSleeping(p, h) {
		return ""
	}
	if !s.canSleepThroughNights() {
		p.send(overlayChat(translateMsg("sleep.not_possible")))
	}
	s.updateSleepingPlayerList()
	return ""
}

// setRespawnPosition は ServerPlayer.setRespawnPosition(場所が変わったら set_spawn を出す)。
func (s *Server) setRespawnPosition(p *Player, c *respawnConfig, showMessage bool) {
	if showMessage && c != nil && (p.respawn == nil || p.respawn.x != c.x || p.respawn.y != c.y || p.respawn.z != c.z) {
		p.send(systemChat(translateMsg("block.minecraft.set_spawn")))
	}
	p.respawn = c
}

// sleepHeight は AbstractBedBlock.getSleepHeight(ベッドの形の上端。わらのベッドの頭は足の側の形を使う)。
func (s *Server) sleepHeight(x, y, z int) (float64, bool) {
	id := s.peekBlock(x, y, z)
	if !isBedBlock(id) {
		return 0, false
	}
	st := &blockstate.States[id]
	if st.Block == "minecraft:straw_bed" && st.Props["part"] == "head" {
		f := facingIndex[st.Props["facing"]]
		fx, fz := step(f)
		fid := s.peekBlock(x-fx, y, z-fz)
		fs := &blockstate.States[fid]
		if fs.Block != st.Block || fs.Props["part"] != "foot" {
			return 0, false
		}
		id = fid
	}
	m := shapeMaxY(id)
	if math.IsInf(m, -1) {
		return 0, false
	}
	return m, true
}

// setBedOccupied は BedBlock.setOccupied(頭に設定し、足は updateShape で同じ値になる)。
func (s *Server) setBedOccupied(h bedPos, occupied bool) {
	v := "false"
	if occupied {
		v = "true"
	}
	st := &blockstate.States[h.id]
	f := facingIndex[st.Props["facing"]]
	fx, fz := step(f)
	set := func(x, z int) {
		cur := s.peekBlock(x, h.y, z)
		if blockstate.States[cur].Block != st.Block {
			return
		}
		if n, ok := blockstate.With(int32(cur), "occupied", v); ok {
			s.fl.SetBlock(x, h.y, z, uint16(n))
		}
	}
	set(h.x, h.z)
	set(h.x-fx, h.z-fz)
	s.stats.edit()
	s.flushFluid()
}

// startSleeping は Player.startSleepInBed → LivingEntity.startSleeping と ServerPlayer.startSleeping。
func (s *Server) startSleeping(p *Player, h bedPos) bool {
	height, ok := s.sleepHeight(h.x, h.y, h.z)
	if !ok {
		return false
	}
	s.setBedOccupied(h, true)
	p.sleepPos = &[3]int{h.x, h.y, h.z}
	p.x, p.y, p.z = float64(h.x)+0.5, float64(h.y)+height+0.125, float64(h.z)+0.5
	p.sleepCount = 0
	p.stopUsing()
	s.sendSleepData(p)
	p.teleport()
	s.Logs.Info("%s がベッドで眠り始めました (%d, %d, %d)", p.name, h.x, h.y, h.z)
	return true
}

// setPosToBed は LivingEntity.setPosToBed(毎 tick、眠っている間の位置を決める)。ベッドがなければ false。
func (s *Server) setPosToBed(p *Player) bool {
	sp := p.sleepPos
	height, ok := s.sleepHeight(sp[0], sp[1], sp[2])
	if !ok {
		return false
	}
	p.x, p.y, p.z = float64(sp[0])+0.5, float64(sp[1])+height+0.125, float64(sp[2])+0.5
	return true
}

// stopSleepInBed は ServerPlayer.stopSleepInBed(forceful, updateList)。
func (s *Server) stopSleepInBed(p *Player, forceful, updateList bool) {
	if !p.sleeping() {
		return
	}
	an := proto.NewPacket(pAnimate)
	an.VarInt(p.eid)
	an.U8(0) // WAKE_UP
	s.broadcastJoined(an.Frame())
	s.stopSleeping(p)
	if updateList {
		s.updateSleepingPlayerList()
	}
	if forceful {
		p.sleepCount = 0
	} else {
		p.sleepCount = 100
	}
	if p.joined {
		p.teleport()
	}
}

// stopSleeping は LivingEntity.stopSleeping(ベッドを空け、起き上がる場所に立つ)。
func (s *Server) stopSleeping(p *Player) {
	sp := *p.sleepPos
	p.sleepPos = nil
	id := s.peekBlock(sp[0], sp[1], sp[2])
	if isBedBlock(id) {
		st := &blockstate.States[id]
		facing := facingIndex[st.Props["facing"]]
		h := bedPos{sp[0], sp[1], sp[2], id}
		s.setBedOccupied(h, false)
		if bedRuleOf(id).destroyOnLeave { // わらのベッドは起きると壊れる(足の側も一緒に消える)
			fx, fz := step(facing)
			s.fl.SetBlock(sp[0], sp[1], sp[2], 0)
			s.fl.SetBlock(sp[0]-fx, sp[1], sp[2]-fz, 0)
			s.stats.edit()
			s.flushFluid()
		}
		at := func(x, y, z int) uint16 { return s.peekBlock(x, y, z) }
		v, found := findStandUpPosition(at, sp[0], sp[1], sp[2], facing, p.yaw)
		if !found {
			v = vec3{float64(sp[0]) + 0.5, float64(sp[1]+1) + 0.1, float64(sp[2]) + 0.5}
		}
		p.yaw = lookAtYaw(v, sp[0], sp[1], sp[2])
		p.pitch = 0
		p.x, p.y, p.z = v.x, v.y, v.z
		p.moved = true
	}
	s.sendSleepData(p)
}

// sendSleepData は姿勢(DATA_POSE)と寝ているベッドの場所(SLEEPING_POS)を全員に送る。
func (s *Server) sendSleepData(p *Player) {
	s.broadcastJoined(sleepDataPacket(p))
}

func sleepDataPacket(p *Player) []byte {
	pk := proto.NewPacket(pEntityData)
	pk.VarInt(p.eid)
	pk.U8(6) // DATA_POSE
	pk.VarInt(20)
	if p.sleeping() {
		pk.VarInt(2) // SLEEPING
	} else {
		pk.VarInt(0) // STANDING
	}
	pk.U8(14) // SLEEPING_POS(OPTIONAL_BLOCK_POS)
	pk.VarInt(11)
	if p.sleeping() {
		pk.Bool(true)
		pk.Position(p.sleepPos[0], p.sleepPos[1], p.sleepPos[2])
	} else {
		pk.Bool(false)
	}
	pk.U8(0xff)
	return pk.Frame()
}

// tickSleeping は Player.tick の眠りの部分と LivingEntity.baseTick / tick のベッドの確認。
func (s *Server) tickSleeping(p *Player) {
	if p.sleeping() {
		p.sleepCount = min(p.sleepCount+1, 100)
		sp := p.sleepPos
		if id := s.peekBlock(sp[0], sp[1], sp[2]); isBedBlock(id) && !s.bedCanSleep() {
			s.stopSleepInBed(p, false, true)
			return
		}
		if !s.setPosToBed(p) {
			s.stopSleepInBed(p, true, true)
		}
		return
	}
	if p.sleepCount > 0 {
		p.sleepCount++
		if p.sleepCount >= 110 {
			p.sleepCount = 0
		}
	}
}

// --- リスポーン ---

// findRespawn は ServerPlayer.findRespawnAndUseSpawnBlock(ベッドとリスポーンが強制の場所。アンカーは未対応)。
// 見つからなければ ok=false。
func (s *Server) findRespawn(c *respawnConfig) (pos vec3, yaw, pitch float32, ok bool) {
	id := s.peekBlock(c.x, c.y, c.z)
	if isBedBlock(id) && bedRuleOf(id).canSetSpawn {
		at := func(x, y, z int) uint16 { return s.peekBlock(x, y, z) }
		st := &blockstate.States[id]
		v, found := findStandUpPosition(at, c.x, c.y, c.z, facingIndex[st.Props["facing"]], c.yaw)
		if !found {
			return vec3{}, 0, 0, false
		}
		return v, lookAtYaw(v, c.x, c.y, c.z), 0, true
	}
	if !c.forced {
		return vec3{}, 0, 0, false
	}
	possible := func(id uint16) bool { st := &blockstate.States[id]; return !st.Solid && !st.Liquid }
	if possible(id) && possible(s.peekBlock(c.x, c.y+1, c.z)) {
		return vec3{float64(c.x) + 0.5, float64(c.y) + 0.1, float64(c.z) + 0.5}, c.yaw, c.pitch, true
	}
	return vec3{}, 0, 0, false
}

func (r *respawnConfig) nbt() map[string]any {
	m := map[string]any{
		"dimension": "minecraft:overworld",
		"pos":       []int32{int32(r.x), int32(r.y), int32(r.z)},
		"yaw":       r.yaw,
		"pitch":     r.pitch,
	}
	if r.forced {
		m["forced"] = int8(1)
	}
	return m
}

func respawnFromNBT(v any) *respawnConfig {
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	if d, _ := m["dimension"].(string); d != "" && d != "minecraft:overworld" {
		return nil // 他の次元はない
	}
	pos, ok := m["pos"].([]int32)
	if !ok || len(pos) != 3 {
		return nil
	}
	yaw, _ := m["yaw"].(float32)
	pitch, _ := m["pitch"].(float32)
	forced, _ := m["forced"].(int8)
	return &respawnConfig{int(pos[0]), int(pos[1]), int(pos[2]), wrapDegreesF(yaw), clampF32(pitch, -90, 90), forced != 0}
}

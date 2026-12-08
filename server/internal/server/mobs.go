package server

import (
	"math"
	mrand "math/rand/v2"
	"sort"
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/chunk"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/command"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/mob"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/registry"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

var (
	pMoveEntityPos    = vanilla.Packet("play", "clientbound", "move_entity_pos")
	pMoveEntityPosRot = vanilla.Packet("play", "clientbound", "move_entity_pos_rot")
	pMoveEntityRot    = vanilla.Packet("play", "clientbound", "move_entity_rot")
	pRotateHead       = vanilla.Packet("play", "clientbound", "rotate_head")
	pPositionSync     = vanilla.Packet("play", "clientbound", "entity_position_sync")
	pSoundEntity      = vanilla.Packet("play", "clientbound", "sound_entity")
)

// mobHost は動物(モブ)の置き場。tick ループの中だけで触る。
type mobHost struct {
	ents  map[int32]*mobEntry
	atk   map[int32]*attackState // プレイヤーごとの攻撃の状態(実体番号)
	rnd   *rng.Legacy            // 自然スポーンの乱数
	exSrc *mob.Mob               // 爆発させたモブ(ダメージの原因)
	exMob bool                   // いまの爆発はモブ(クリーパー)のもの

	written map[[2]int]bool // entities に中身を書いてあるチャンク(空になったら空で上書きする)
}

// mobEntry は 1 匹と、その追跡の状態(ServerEntity)。
type mobEntry struct {
	m    *mob.Mob
	seen map[int32]bool // 見えているプレイヤー(実体番号)

	// ServerEntity
	tickCount     int
	teleportDelay int
	wasOnGround   bool
	baseX, baseY  float64 // positionCodec の基準
	baseZ         float64
	lastYRot      int8
	lastXRot      int8
	lastHeadRot   int8
	lastMotion    mob.Vec3
}

// mobWorld は mob.World を満たす世界(読み込み済みのチャンクだけ見る)。
type mobWorld struct{ s *Server }

func (w mobWorld) State(x, y, z int) (uint16, bool) {
	if y < chunk.MinY || y >= chunk.MinY+chunk.Height {
		return 0, true
	}
	c := w.s.level.Peek(x>>4, z>>4)
	if c == nil {
		return 0, false
	}
	return c.Get(x&15, y, z&15), true
}

func (w mobWorld) GameTime() int64 { return w.s.tick }

// mobSink は mob.Sink(モブから見たサーバー)。
type mobSink struct{ s *Server }

func (k mobSink) DamageEvent(m *mob.Mob, src mob.DamageSource) {
	pk := proto.NewPacket(pDamageEvent)
	pk.VarInt(m.ID)
	pk.VarInt(registry.Entries["minecraft:damage_type"][src.Type])
	if src.Attacker != 0 {
		pk.VarInt(src.Attacker + 1)
	} else {
		pk.VarInt(0)
	}
	if src.Direct != 0 {
		pk.VarInt(src.Direct + 1)
	} else {
		pk.VarInt(0)
	}
	pk.Bool(src.HasPos)
	if src.HasPos {
		pk.F64(src.X)
		pk.F64(src.Y)
		pk.F64(src.Z)
	}
	k.s.broadcastJoined(pk.Frame())
}

func (k mobSink) EntityEvent(m *mob.Mob, ev int8) {
	pk := proto.NewPacket(pEntityEvent)
	pk.I32(m.ID)
	pk.I8(ev)
	k.s.broadcastJoined(pk.Frame())
}

// Sound は ClientboundSoundEntityPacket(音源は NEUTRAL = 6)。
func (k mobSink) Sound(m *mob.Mob, name string, volume, pitch float32) {
	id, ok := vanilla.Registries["minecraft:sound_event"][name]
	if !ok {
		return
	}
	pk := proto.NewPacket(pSoundEntity)
	pk.VarInt(id + 1)
	pk.VarInt(6)
	pk.VarInt(m.ID)
	pk.F32(volume)
	pk.F32(pitch)
	pk.I64(mrand.Int64())
	k.s.broadcastJoined(pk.Frame())
}

// SoundAt は mob.PosSound(Entity.playSound: Level.playSound(null, x, y, z, ...) の ClientboundSoundPacket。音源は NEUTRAL)。
func (k mobSink) SoundAt(m *mob.Mob, name string, volume, pitch float32) {
	id, ok := vanilla.Registries["minecraft:sound_event"][name]
	if !ok {
		return
	}
	pk := proto.NewPacket(pSound)
	pk.VarInt(id + 1)
	pk.VarInt(6)
	pk.I32(int32(floorF(m.X * 8)))
	pk.I32(int32(floorF(m.Y * 8)))
	pk.I32(int32(floorF(m.Z * 8)))
	pk.F32(volume)
	pk.F32(pitch)
	pk.I64(mrand.Int64())
	b := pk.Frame()
	r := float64(16)
	if volume > 1 {
		r = float64(16 * volume)
	}
	for _, p := range k.s.players { // PlayerList.broadcast: 音の届く距離(音量 1 以下は 16 ブロック)
		if !p.joined {
			continue
		}
		dx, dy, dz := p.x-m.X, p.y-m.Y, p.z-m.Z
		if dx*dx+dy*dy+dz*dz < r*r {
			p.send(b)
		}
	}
}

func (k mobSink) Died(m *mob.Mob, src mob.DamageSource) { k.s.mobDied(m, src) }

// Summon は /summon(SummonCommand.createEntity)。NBT の指定がなければ Mob.finalizeSpawn まで行い、
// 指定があれば finalizeSpawn をせずに NBT を読み込む(EntityType.loadEntityRecursive)。位置は読み込み後に pos へ置く。
func (w cmdWorld) Summon(id string, pos command.Vec3, nbt any) (command.Entity, bool) {
	if !strings.Contains(id, ":") {
		id = "minecraft:" + id
	}
	t, _ := nbt.(map[string]any)
	if t == nil {
		m := w.s.summonMob(id, pos.X, pos.Y, pos.Z)
		if m == nil {
			return nil, false
		}
		return cmdMob{w.s, m}, true
	}
	mt := mob.Types[id]
	if mt == nil {
		return nil, false
	}
	m := w.s.newMob(mt, pos.X, pos.Y, pos.Z, 0, 0)
	m.FromNBT(t)
	m.SetPos(pos.X, pos.Y, pos.Z)
	m.OldX, m.OldY, m.OldZ = pos.X, pos.Y, pos.Z
	if l, ok := t["Tags"].([]any); ok {
		for _, x := range l {
			if s, ok := x.(string); ok {
				w.s.addTag(m.UUID, s)
			}
		}
	}
	w.s.registerMob(m)
	return cmdMob{w.s, m}, true
}

func (s *Server) summonMob(kind string, x, y, z float64) *mob.Mob {
	t := mob.Types[kind]
	if t == nil {
		return nil
	}
	return s.addMob(t, x, y, z, 0, 0, true)
}

// addMob は動物を世界に入れる。finalize なら Mob.finalizeSpawn も行う。
func (s *Server) addMob(t *mob.Type, x, y, z float64, yaw, pitch float32, finalize bool) *mob.Mob {
	m := s.newMob(t, x, y, z, yaw, pitch)
	if finalize {
		s.finalizeMob(m, rng.NewLegacy(mrand.Int64()), nil)
	}
	s.registerMob(m)
	return m
}

// newMob はモブを作る(まだ世界には入れない)。
func (s *Server) newMob(t *mob.Type, x, y, z float64, yaw, pitch float32) *mob.Mob {
	id := s.nextEID
	s.nextEID++
	m := mob.New(t, mobWorld{s}, id, mrand.Int64())
	m.S = mobSink{s}
	m.SetPos(x, y, z)
	m.SetYawPitch(yaw, pitch)
	m.YHeadRot, m.YBodyRot = yaw, yaw
	m.OldX, m.OldY, m.OldZ = x, y, z
	return m
}

// registerMob はモブを世界に入れる(ServerLevel.addFreshEntity)。
func (s *Server) registerMob(m *mob.Mob) {
	if s.mh.ents == nil {
		s.mh.ents = map[int32]*mobEntry{}
	}
	if s.mh.written == nil {
		s.mh.written = map[[2]int]bool{}
	}
	e := &mobEntry{m: m, seen: map[int32]bool{}, wasOnGround: m.OnGround}
	e.baseX, e.baseY, e.baseZ = m.X, m.Y, m.Z
	e.lastYRot, e.lastXRot = mob.PackDegrees(m.Yaw), mob.PackDegrees(m.Pitch)
	e.lastHeadRot = mob.PackDegrees(m.YHeadRot)
	s.mh.ents[m.ID] = e
}

// mobPlayerRange は ChunkMap.TrackedEntity.updatePlayer の見える範囲(円の半径)。
func (s *Server) mobRange(m *mob.Mob) float64 {
	r := m.T.TrackRange * 16
	return float64(min(r, s.cfg.ViewDistance*16))
}

// tickMobs は追跡(ServerEntity.sendChanges)のあと、モブを 1 tick 進める(ChunkMap.tick は entity の tick より先)。
func (s *Server) tickMobs() {
	s.loadFreshMobs()
	s.tickNaturalSpawning()
	for _, p := range s.players {
		if p.joined {
			s.tickAttackState(p)
		}
	}
	for id, e := range s.mh.ents {
		m := e.m
		s.updateMobTracking(e)
		if len(e.seen) > 0 {
			s.sendMobChanges(e)
		}
		m.Difficulty = s.world.difficulty
		if _, loaded := (mobWorld{s}).State(floorI(m.X), 0, floorI(m.Z)); loaded {
			if s.isPassenger(m.ID) { // Entity.rideTick: 速度を 0 にしてから tick
				m.VX, m.VY, m.VZ = 0, 0, 0
			}
			m.Tick()
		}
		if m.Removed {
			s.removeMob(e)
			delete(s.mh.ents, id)
		}
	}
	s.tickRiding()
}

func floorI(v float64) int { return int(math.Floor(v)) }

// updateMobTracking はプレイヤーごとに見える・見えないを更新する(addPairing / removePairing)。
func (s *Server) updateMobTracking(e *mobEntry) {
	m := e.m
	for pid := range e.seen {
		if _, ok := s.players[pid]; !ok {
			delete(e.seen, pid)
		}
	}
	for _, p := range s.players {
		if !p.joined {
			continue
		}
		vis := s.mobVisibleTo(m, p)
		if vis && !e.seen[p.eid] {
			e.seen[p.eid] = true
			s.sendMobPairing(e, p)
		} else if !vis && e.seen[p.eid] {
			delete(e.seen, p.eid)
			pk := proto.NewPacket(proto.PEntityDestroy)
			pk.VarInt(1)
			pk.VarInt(m.ID)
			p.send(pk.Frame())
		}
	}
}

func (s *Server) removeMob(e *mobEntry) {
	s.rideRemoved(e.m.ID)
	pk := proto.NewPacket(proto.PEntityDestroy)
	pk.VarInt(1)
	pk.VarInt(e.m.ID)
	for pid := range e.seen {
		if p := s.players[pid]; p != nil {
			p.send(pk.Frame())
		}
	}
}

// sendMobs は参加した人に、見える範囲のモブを見せる(ChunkMap.addEntity 済みのエンティティへの updatePlayer)。
func (s *Server) sendMobs(p *Player) {
	ids := make([]int32, 0, len(s.mh.ents))
	for id := range s.mh.ents {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(a, b int) bool { return ids[a] < ids[b] })
	for _, id := range ids {
		e := s.mh.ents[id]
		if !e.seen[p.eid] && s.mobVisibleTo(e.m, p) {
			e.seen[p.eid] = true
			s.sendMobPairing(e, p)
		}
	}
}

// mobVisibleTo は TrackedEntity.updatePlayer の可視判定(円の範囲内で、チャンクを送ってある)。
func (s *Server) mobVisibleTo(m *mob.Mob, p *Player) bool {
	rng := s.mobRange(m)
	dx, dz := p.x-m.X, p.z-m.Z
	return dx*dx+dz*dz <= rng*rng && p.chunks[[2]int{floorI(m.X) >> 4, floorI(m.Z) >> 4}]
}

func (s *Server) sendToSeen(e *mobEntry, b []byte) {
	for pid := range e.seen {
		if p := s.players[pid]; p != nil {
			p.send(b)
		}
	}
}

// sendMobPairing は ServerEntity.sendPairingData:add_entity と、既定値でないエンティティデータ。
func (s *Server) sendMobPairing(e *mobEntry, p *Player) {
	m := e.m
	m.UpdateData()
	pk := proto.NewPacket(proto.PSpawnEntity)
	pk.VarInt(m.ID)
	pk.UUID(m.UUID)
	pk.VarInt(m.T.ID)
	pk.F64(m.X)
	pk.F64(m.Y)
	pk.F64(m.Z)
	pk.LpVec3(e.lastMotion.X, e.lastMotion.Y, e.lastMotion.Z)
	pk.I8(mob.PackDegrees(m.Pitch))
	pk.I8(mob.PackDegrees(m.Yaw))
	pk.I8(mob.PackDegrees(m.YHeadRot))
	pk.VarInt(0)
	p.send(pk.Frame())
	if ids := m.Data.NonDefault(); len(ids) > 0 {
		p.send(mobDataPacket(m, ids))
	}
	var sl []int
	for i, n := range m.Equip {
		if n != "" {
			sl = append(sl, i)
		}
	}
	if len(sl) > 0 {
		p.send(s.equipmentPacket(m, sl))
	}
	if len(s.ride.pas[m.ID]) > 0 {
		p.send(s.passengersPacket(m.ID))
	}
	if v, ok := s.ride.veh[m.ID]; ok {
		p.send(s.passengersPacket(v))
	}
}

// mobDataPacket は set_entity_data(ids の分)。
func mobDataPacket(m *mob.Mob, ids []int) []byte {
	pk := proto.NewPacket(pEntityData)
	pk.VarInt(m.ID)
	for _, id := range ids {
		v := m.Data.Vals[id]
		pk.U8(uint8(id))
		pk.VarInt(v.Ser)
		writeDataValue(pk, v)
	}
	pk.U8(0xff)
	return pk.Frame()
}

// writeDataValue は serializer ごとの値の書き方(EntityDataSerializers)。
func writeDataValue(pk *proto.W, v mob.DataVal) {
	switch x := v.V.(type) {
	case int8:
		pk.I8(x)
	case int32:
		pk.VarInt(x)
	case float32:
		pk.F32(x)
	case bool:
		pk.Bool(x)
	default:
		panic("未対応のエンティティデータの型")
	}
}

// sendMobChanges は ServerEntity.sendChanges(バイトコードの流れのとおり)。
func (s *Server) sendMobChanges(e *mobEntry) {
	m := e.m
	m.UpdateData()
	const period = 3 // UpdateInterval.periodic(updateInterval)
	if m.SyncPosition {
		e.tickCount = e.tickCount/period*period + period
		m.SyncPosition = false
	}
	if m.NeedsSync || e.tickCount%period == 0 || m.Data.IsDirty() {
		yRot, xRot := mob.PackDegrees(m.Yaw), mob.PackDegrees(m.Pitch)
		rot := absI(int(yRot)-int(e.lastYRot)) >= 1 || absI(int(xRot)-int(e.lastXRot)) >= 1
		if s.isPassenger(m.ID) { // ServerEntity.sendChanges: 乗っている間は向きだけ送る
			if rot {
				rp := proto.NewPacket(pMoveEntityRot)
				rp.VarInt(m.ID)
				rp.Bool(m.OnGround)
				rp.I8(yRot)
				rp.I8(xRot)
				s.sendToSeen(e, rp.Frame())
				e.lastYRot, e.lastXRot = yRot, xRot
			}
			e.baseX, e.baseY, e.baseZ = m.X, m.Y, m.Z
			s.sendMobData(e)
			m.NeedsSync = false
			e.tickCount++
			return
		}
		e.teleportDelay++
		dx, dy, dz := m.X-e.baseX, m.Y-e.baseY, m.Z-e.baseZ
		posChanged := dx*dx+dy*dy+dz*dz >= 7.62939453125e-6
		pos := posChanged || e.tickCount%60 == 0
		pk, hasPos, hasRot := s.mobMovePacket(e, pos, rot, yRot, xRot)
		// 速度(trackDelta は動物では true)
		mv := mob.Vec3{X: m.VX, Y: m.VY, Z: m.VZ}
		d := mv.DistanceSqr(e.lastMotion)
		if d > 1e-7 || (d > 0 && mv.LengthSqr() == 0) {
			e.lastMotion = mv
			s.sendToSeen(e, motionPacket(m.ID, mv))
		}
		if pk != nil {
			s.sendToSeen(e, pk)
		}
		s.sendMobData(e)
		s.sendMobEquipment(e)
		if hasPos {
			e.baseX, e.baseY, e.baseZ = m.X, m.Y, m.Z
		}
		if hasRot {
			e.lastYRot, e.lastXRot = yRot, xRot
		}
		if h := mob.PackDegrees(m.YHeadRot); absI(int(h)-int(e.lastHeadRot)) >= 1 {
			hp := proto.NewPacket(pRotateHead)
			hp.VarInt(m.ID)
			hp.I8(h)
			s.sendToSeen(e, hp.Frame())
			e.lastHeadRot = h
		}
		m.NeedsSync = false
	}
	e.tickCount++
	if m.SyncVelocity {
		m.SyncVelocity = false
		s.sendToSeen(e, motionPacket(m.ID, mob.Vec3{X: m.VX, Y: m.VY, Z: m.VZ}))
	}
}

func absI(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func motionPacket(id int32, v mob.Vec3) []byte {
	pk := proto.NewPacket(pEntityMotion)
	pk.VarInt(id)
	pk.LpVec3(v.X, v.Y, v.Z)
	return pk.Frame()
}

func (s *Server) sendMobData(e *mobEntry) {
	if ids := e.m.Data.TakeDirty(); len(ids) > 0 {
		s.sendToSeen(e, mobDataPacket(e.m, ids))
	}
}

func encode4096(v float64) int64 { return int64(math.Floor(v*4096 + 0.5)) } // Math.round

// mobMovePacket は ServerEntity.createMovePacket(位置の経路は直線だけ)。
func (s *Server) mobMovePacket(e *mobEntry, pos, rot bool, yRot, xRot int8) (b []byte, hasPos, hasRot bool) {
	m := e.m
	sync := func() ([]byte, bool, bool) {
		pk := proto.NewPacket(pPositionSync)
		pk.VarInt(m.ID)
		pk.VarInt(0) // PositionPath.Type.LINEAR
		pk.F64(m.X)
		pk.F64(m.Y)
		pk.F64(m.Z)
		pk.F32(m.Yaw)
		pk.F32(m.Pitch)
		pk.Bool(m.OnGround)
		return pk.Frame(), true, true
	}
	if e.teleportDelay > 400 || e.wasOnGround != m.OnGround {
		e.wasOnGround = m.OnGround
		e.teleportDelay = 0
		return sync()
	}
	if pos {
		ax := encode4096(m.X) - encode4096(e.baseX)
		ay := encode4096(m.Y) - encode4096(e.baseY)
		az := encode4096(m.Z) - encode4096(e.baseZ)
		if ax < -32768 || ax > 32767 || ay < -32768 || ay > 32767 || az < -32768 || az > 32767 {
			return sync()
		}
		if rot {
			pk := proto.NewPacket(pMoveEntityPosRot)
			pk.VarInt(m.ID)
			pk.VarInt(vecDeltaProps(m.OnGround))
			pk.I16(int16(ax))
			pk.I16(int16(ay))
			pk.I16(int16(az))
			pk.I8(yRot)
			pk.I8(xRot)
			return pk.Frame(), true, true
		}
		pk := proto.NewPacket(pMoveEntityPos)
		pk.VarInt(m.ID)
		pk.VarInt(vecDeltaProps(m.OnGround))
		pk.I16(int16(ax))
		pk.I16(int16(ay))
		pk.I16(int16(az))
		return pk.Frame(), true, false
	}
	if rot {
		pk := proto.NewPacket(pMoveEntityRot)
		pk.VarInt(m.ID)
		pk.Bool(m.OnGround)
		pk.I8(yRot)
		pk.I8(xRot)
		return pk.Frame(), false, true
	}
	return nil, false, false
}

// vecDeltaProps は ClientboundMoveEntityPacket の props(onGround | stepCount << 1。直線は 0 歩)。
func vecDeltaProps(onGround bool) int32 {
	if onGround {
		return 1
	}
	return 0
}

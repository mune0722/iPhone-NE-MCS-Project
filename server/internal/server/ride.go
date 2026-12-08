package server

import (
	"math"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/command"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/mob"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

// 乗り物と乗客(Entity.startRiding / stopRiding / positionRider)。
// 関係は実体番号で持つ(passengers はバニラと同じ順: プレイヤーが先頭に入る)。

var pSetPassengers = vanilla.Packet("play", "clientbound", "set_passengers")

type rideState struct {
	veh  map[int32]int32   // 乗客 → 乗り物
	pas  map[int32][]int32 // 乗り物 → 乗客(順あり)
	sent map[int32][]int32 // ServerEntity.lastPassengers(最後に送った並び)
	cd   map[int32]int     // 乗り物ごとの boardingCooldown
}

func (r *rideState) init() {
	if r.veh == nil {
		r.veh, r.pas, r.sent, r.cd = map[int32]int32{}, map[int32][]int32{}, map[int32][]int32{}, map[int32]int{}
	}
}

// rideEnt は実体番号からエンティティ(いなければ nil)。
func (s *Server) rideEnt(id int32) command.Entity {
	if p := s.players[id]; p != nil && p.joined {
		return cmdPlayer{p}
	}
	if it := s.items[id]; it != nil && !it.Removed {
		return cmdItem{s, it}
	}
	if o := s.orbs[id]; o != nil && !o.Removed {
		return cmdOrb{s, o}
	}
	if me := s.mh.ents[id]; me != nil && !me.m.Removed {
		return cmdMob{s, me.m}
	}
	return nil
}

func (s *Server) isPassenger(id int32) bool { _, ok := s.ride.veh[id]; return ok }

// ride* は command.Rider の実装。
func (e cmdEnv) Vehicle(en command.Entity) command.Entity {
	if v, ok := e.s.ride.veh[en.ID()]; ok {
		return e.s.rideEnt(v)
	}
	return nil
}

// SelfAndPassengers は Entity.getSelfAndPassengers(自分 → 乗客を深さ優先)。
func (e cmdEnv) SelfAndPassengers(en command.Entity) []command.Entity {
	out := []command.Entity{en}
	for _, id := range e.s.ride.pas[en.ID()] {
		if p := e.s.rideEnt(id); p != nil {
			out = append(out, e.SelfAndPassengers(p)...)
		}
	}
	return out
}

func (e cmdEnv) StartRiding(pass, veh command.Entity, force, sendEvent bool) bool {
	return e.s.startRiding(pass, veh, force, sendEvent)
}
func (e cmdEnv) StopRiding(pass command.Entity) { e.s.stopRiding(pass) }

// rideSerializable は EntityType.canSerialize(noSave でない)。
func rideSerializable(typ string) bool {
	switch typ {
	case "minecraft:player", "minecraft:fishing_bobber", "minecraft:lightning_bolt":
		return false
	}
	return true
}

func isLivingEnt(e command.Entity) bool {
	switch e.(type) {
	case cmdPlayer, cmdMob:
		return true
	}
	return false
}

// startRiding は Entity.startRiding(vehicle, force, sendEventAndTriggers)(ServerPlayer の上書きを含む)。
func (s *Server) startRiding(pass, veh command.Entity, force, sendEvent bool) bool {
	s.ride.init()
	pid, vid := pass.ID(), veh.ID()
	if cur, ok := s.ride.veh[pid]; ok && cur == vid {
		return false
	}
	// couldAcceptPassenger は常に true。シリアライズできない乗り物には乗れない。
	if !rideSerializable(veh.Type()) {
		return false
	}
	// 乗り物の親をたどって自分がいたら輪になる
	for cur := vid; ; {
		up, ok := s.ride.veh[cur]
		if !ok {
			break
		}
		if up == pid {
			return false
		}
		cur = up
	}
	if !force {
		// canRide: しゃがんでおらず、乗り物の boardingCooldown が 0。canAddPassenger: 乗客がいない。
		sneak := false
		if p := pass.AsPlayer(); p != nil {
			sneak = s.players[pid] != nil && s.players[pid].sneak
		}
		if sneak || s.ride.cd[vid] > 0 || len(s.ride.pas[vid]) != 0 {
			return false
		}
	}
	if s.isPassenger(pid) {
		s.stopRiding(pass)
	}
	s.ride.veh[pid] = vid
	// addPassenger: プレイヤーは、先頭の乗客がプレイヤーでなければ先頭へ
	list := s.ride.pas[vid]
	_, passIsPlayer := pass.(cmdPlayer)
	firstIsPlayer := false
	if len(list) > 0 {
		_, firstIsPlayer = s.rideEnt(list[0]).(cmdPlayer)
	}
	if passIsPlayer && !firstIsPlayer {
		list = append([]int32{pid}, list...)
	} else {
		list = append(append([]int32(nil), list...), pid)
	}
	s.ride.pas[vid] = list
	if cp, ok := pass.(cmdPlayer); ok {
		p := cp.p
		s.positionRider(veh, pass)
		p.teleportRel(24) // Relative.ROTATION の teleport
		p.send(s.passengersPacket(vid))
	}
	_ = sendEvent // ENTITY_MOUNT の game event と START_RIDING トリガーは進捗実装時に接続する
	return true
}

// stopRiding は LivingEntity.stopRiding(降りたあと dismountVehicle で降りる位置へ動かす)。
func (s *Server) stopRiding(pass command.Entity) {
	vid, ok := s.ride.veh[pass.ID()]
	if !ok {
		return
	}
	s.removeVehicle(pass)
	if isLivingEnt(pass) {
		s.dismountVehicle(pass, vid)
	}
}

// removeVehicle は Entity.removeVehicle(ServerPlayer は降りたあと本人に set_passengers を送る)。
func (s *Server) removeVehicle(pass command.Entity) {
	pid := pass.ID()
	vid, ok := s.ride.veh[pid]
	if !ok {
		return
	}
	delete(s.ride.veh, pid)
	// removePassenger
	var rest []int32
	for _, id := range s.ride.pas[vid] {
		if id != pid {
			rest = append(rest, id)
		}
	}
	if len(rest) == 0 {
		delete(s.ride.pas, vid)
	} else {
		s.ride.pas[vid] = rest
	}
	s.ride.cd[vid] = 60
	if cp, ok := pass.(cmdPlayer); ok {
		cp.p.send(s.passengersPacket(vid))
	}
}

func (s *Server) passengersPacket(vid int32) []byte {
	pk := proto.NewPacket(pSetPassengers)
	pk.VarInt(vid)
	list := s.ride.pas[vid]
	pk.VarInt(int32(len(list)))
	for _, id := range list {
		pk.VarInt(id)
	}
	return pk.Frame()
}

// ejectPassengers は Entity.ejectPassengers(後ろから降ろす)。
func (s *Server) ejectPassengers(vid int32) {
	list := s.ride.pas[vid]
	for i := len(list) - 1; i >= 0; i-- {
		if p := s.rideEnt(list[i]); p != nil {
			s.stopRiding(p)
		} else {
			delete(s.ride.veh, list[i])
		}
	}
	delete(s.ride.pas, vid)
}

// rideRemoved はエンティティが世界から消えたとき(setRemoved: 乗っていれば降り、乗客は降ろされる)。
func (s *Server) rideRemoved(id int32) {
	if s.ride.veh == nil {
		return
	}
	if e := s.rideEnt(id); e != nil {
		s.removeVehicle(e)
	} else {
		delete(s.ride.veh, id)
	}
	for _, pid := range append([]int32(nil), s.ride.pas[id]...) {
		if p := s.rideEnt(pid); p != nil {
			s.removeVehicle(p)
		} else {
			delete(s.ride.veh, pid)
		}
	}
	delete(s.ride.pas, id)
}

// --- 位置 ---

func vecYRot(v [3]float64, angle float32) [3]float64 {
	c, sn := float64(mthCos(float64(angle))), float64(mthSin(float64(angle)))
	return [3]float64{v[0]*c + v[2]*sn, v[1], v[2]*c - v[0]*sn}
}

// rideScale は EntityDimensions の拡大率(子どもは 0.5)。
func rideScale(e command.Entity) float64 {
	if m, ok := e.(cmdMob); ok && m.m.IsBaby() {
		return 0.5
	}
	return 1
}

// passengerAttachment は Entity.getPassengerAttachmentPoint(EntityAttachments.getClamped(PASSENGER, index, yRot))。
func passengerAttachment(veh command.Entity, index int) [3]float64 {
	pts := rideAttachments[veh.Type()].passenger
	_, h := veh.Size()
	if len(pts) == 0 {
		pts = [][3]float64{{0, h, 0}}
	}
	if index < 0 {
		index = 0
	}
	if index > len(pts)-1 {
		index = len(pts) - 1
	}
	p := pts[index]
	if sc := rideScale(veh); sc != 1 {
		f := float64(float32(sc))
		p = [3]float64{p[0] * f, p[1] * f, p[2] * f}
	}
	yaw, _ := veh.Rot()
	return vecYRot(p, float32(-yaw)*0.017453292)
}

// vehicleAttachment は Entity.getVehicleAttachmentPoint(passenger の VEHICLE 点を passenger の向きで回す)。
func vehicleAttachment(pass command.Entity) [3]float64 {
	var p [3]float64
	if v := rideAttachments[pass.Type()].vehicle; v != nil {
		p = *v
	}
	if sc := rideScale(pass); sc != 1 {
		f := float64(float32(sc))
		p = [3]float64{p[0] * f, p[1] * f, p[2] * f}
	}
	yaw, _ := pass.Rot()
	return vecYRot(p, float32(-yaw)*0.017453292)
}

// positionRider は Entity.positionRider(passenger)。
func (s *Server) positionRider(veh, pass command.Entity) {
	idx := -1
	for i, id := range s.ride.pas[veh.ID()] {
		if id == pass.ID() {
			idx = i
		}
	}
	if idx < 0 {
		return
	}
	vp := veh.Pos()
	a := passengerAttachment(veh, idx)
	b := vehicleAttachment(pass)
	x, y, z := (vp.X+a[0])-b[0], (vp.Y+a[1])-b[1], (vp.Z+a[2])-b[2]
	switch e := pass.(type) {
	case cmdPlayer:
		e.p.x, e.p.y, e.p.z = x, y, z
	case cmdMob:
		e.m.SetPos(x, y, z)
	default:
		yaw, pitch := pass.Rot()
		pass.TeleportTo(x, y, z, yaw, pitch)
	}
}

func fromYRot2D(yaw float32) int { return int(math.Floor(float64(yaw)/90.0+0.5)) & 3 }

// 2D 方向(0 南 1 西 2 北 3 東)の向き(x, z)
var dir2D = [4][2]int{{0, 1}, {-1, 0}, {0, -1}, {1, 0}}

// 時計回り(南 → 西 → 北 → 東)
func cw2D(d int) int { return (d + 1) & 3 }

// dismountVehicle は LivingEntity.dismountVehicle(乗り物の側の降りる位置へ動かす)。
func (s *Server) dismountVehicle(pass command.Entity, vid int32) {
	veh := s.rideEnt(vid)
	var pos [3]float64
	if veh == nil {
		p := pass.Pos()
		pos = [3]float64{p.X, p.Y, p.Z}
	} else {
		pos = s.dismountLocation(veh, pass)
	}
	switch e := pass.(type) {
	case cmdPlayer:
		e.TeleportTo(pos[0], pos[1], pos[2], e.p.yaw, e.p.pitch)
	case cmdMob:
		e.m.SetPos(pos[0], pos[1], pos[2])
	}
}

// dismountLocation は Animal.getDismountLocationForPassenger(向きの横と前後を、ポーズ順・オフセット順に調べる)。
// 見つからなければ Entity の既定(乗り物の真上: x, 箱の上端, z)。
func (s *Server) dismountLocation(veh, pass command.Entity) [3]float64 {
	vp := veh.Pos()
	w, h := veh.Size()
	deflt := [3]float64{vp.X, vp.Y + h, vp.Z}
	_ = w
	if _, isMob := veh.(cmdMob); !isMob {
		return deflt
	}
	yaw, _ := veh.Rot()
	d := fromYRot2D(yaw)
	c, o := cw2D(d), cw2D(cw2D(cw2D(d))) // 時計回り、その反対
	_ = o
	opp := cw2D(cw2D(d))
	ccw := cw2D(cw2D(cw2D(d)))
	st := func(k int) [2]int { return dir2D[k] }
	add := func(a, b int) [2]int { return [2]int{dir2D[a][0] + dir2D[b][0], dir2D[a][1] + dir2D[b][1]} }
	offs := [][2]int{st(c), st(ccw), add(opp, c), add(opp, ccw), add(d, c), add(d, ccw), st(opp), st(d)}
	type pose struct{ w, h float64 }
	poses := []pose{}
	if cp, ok := pass.(cmdPlayer); ok {
		_ = cp
		poses = []pose{{0.6000000238418579, 1.7999999523162842}, {0.6000000238418579, 1.5}, {0.6000000238418579, 0.6000000238418579}}
	} else {
		pw, ph := pass.Size()
		poses = []pose{{pw, ph}}
	}
	at := func(x, y, z int) uint16 { v, _ := (mobWorld{s}).State(x, y, z); return v }
	bx, by, bz := floorI(vp.X), floorI(vp.Y), floorI(vp.Z)
	for _, ps := range poses {
		for _, off := range offs {
			x, z := bx+off[0], bz+off[1]
			floor := dismountFloor(at, x, by, z)
			if math.IsInf(floor, 0) || !(floor < 1.0) {
				continue
			}
			ox, oy, oz := float64(x)+0.5, float64(by)+floor, float64(z)+0.5
			hw := ps.w / 2
			box := aabb{ox - hw, oy, oz - hw, ox + hw, oy + ps.h, oz + hw}
			if !boxHitsBlocks(at, box) {
				return [3]float64{ox, oy, oz}
			}
		}
	}
	return deflt
}

// dismountFloor は BlockGetter.getBlockFloorHeight(足元のブロックの形が空なら、その下の形の高さ − 1)。
func dismountFloor(at blockAt, x, y, z int) float64 {
	floor := nonClimbableShapeMaxY(at(x, y, z))
	if math.IsInf(floor, -1) {
		if below := nonClimbableShapeMaxY(at(x, y-1, z)); below >= 1.0 {
			floor = below - 1.0
		}
	}
	return floor
}

// tickRiding は乗っているものの毎 tick の処理(rideTick と ServerEntity の passengers 同期)。
func (s *Server) tickRiding() {
	if len(s.ride.veh) == 0 && len(s.ride.sent) == 0 {
		return
	}
	s.ride.init()
	for v, c := range s.ride.cd {
		if c > 0 {
			s.ride.cd[v] = c - 1
		}
	}
	// 消えた乗り物・乗客を片付ける(ServerLevel.tickNonPassenger: 乗り物がいなければ stopRiding)
	for pid, vid := range s.ride.veh {
		pe, ve := s.rideEnt(pid), s.rideEnt(vid)
		if pe == nil {
			delete(s.ride.veh, pid)
			s.ride.pas[vid] = removeID(s.ride.pas[vid], pid)
			continue
		}
		if ve == nil {
			s.removeVehicle(pe)
		}
	}
	for vid := range s.ride.pas {
		if s.rideEnt(vid) == nil {
			delete(s.ride.pas, vid)
		}
	}
	// プレイヤーのしゃがみで降りる(Player.rideTick: wantsToStopRiding → stopRiding)。それ以外は位置を合わせる
	for vid, list := range s.ride.pas {
		veh := s.rideEnt(vid)
		if veh == nil {
			continue
		}
		for _, pid := range append([]int32(nil), list...) {
			pe := s.rideEnt(pid)
			if pe == nil {
				continue
			}
			if cp, ok := pe.(cmdPlayer); ok && cp.p.sneak {
				s.stopRiding(pe)
				continue
			}
			s.positionRider(veh, pe)
		}
	}
	// ServerEntity.sendChanges: passengers が変わったら追跡しているプレイヤーへ
	ids := map[int32]bool{}
	for vid := range s.ride.pas {
		ids[vid] = true
	}
	for vid := range s.ride.sent {
		ids[vid] = true
	}
	for vid := range ids {
		cur, last := s.ride.pas[vid], s.ride.sent[vid]
		if equalIDs(cur, last) {
			continue
		}
		pk := s.passengersPacket(vid)
		if me := s.mh.ents[vid]; me != nil {
			s.sendToSeen(me, pk)
		} else {
			s.broadcast(pk)
		}
		for _, id := range last {
			if !containsID(cur, id) {
				if p := s.players[id]; p != nil && p.joined {
					p.teleport() // 降りたプレイヤーへ今の位置を送り直す
				}
			}
		}
		if len(cur) == 0 {
			delete(s.ride.sent, vid)
		} else {
			s.ride.sent[vid] = append([]int32(nil), cur...)
		}
	}
}

func removeID(l []int32, id int32) []int32 {
	var out []int32
	for _, v := range l {
		if v != id {
			out = append(out, v)
		}
	}
	return out
}
func containsID(l []int32, id int32) bool {
	for _, v := range l {
		if v == id {
			return true
		}
	}
	return false
}
func equalIDs(a, b []int32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// rootVehicle は Entity.getRootVehicle。
func (s *Server) rootVehicle(id int32) int32 {
	for {
		v, ok := s.ride.veh[id]
		if !ok {
			return id
		}
		id = v
	}
}

func (s *Server) hasExactlyOnePlayerPassenger(id int32) bool {
	n := 0
	var walk func(int32)
	walk = func(v int32) {
		for _, p := range s.ride.pas[v] {
			if s.players[p] != nil {
				n++
			}
			walk(p)
		}
	}
	walk(id)
	return n == 1
}

// rootVehicleNBT は Player.addAdditionalSaveData の RootVehicle(Attach: 乗っている乗り物の UUID、Entity: 一番下の乗り物)。
func (s *Server) rootVehicleNBT(p *Player) map[string]any {
	vid, ok := s.ride.veh[p.eid]
	if !ok {
		return nil
	}
	root := s.rootVehicle(p.eid)
	me := s.mh.ents[root]
	ve := s.mh.ents[vid]
	if root == p.eid || me == nil || ve == nil || !s.hasExactlyOnePlayerPassenger(root) {
		return nil
	}
	u := ve.m.UUID
	return map[string]any{"Attach": uuidInts(u), "Entity": s.mobToNBT(me.m)}
}

// leaveVehicle は退出時(PlayerList.remove): 乗り物に乗っているプレイヤーが 1 人だけなら、降りて乗り物ごと消す。
func (s *Server) leaveVehicle(p *Player) {
	if _, ok := s.ride.veh[p.eid]; !ok {
		return
	}
	root := s.rootVehicle(p.eid)
	if !s.hasExactlyOnePlayerPassenger(root) {
		s.removeVehicle(cmdPlayer{p})
		return
	}
	s.removeVehicle(cmdPlayer{p})
	var walk func(int32)
	walk = func(v int32) {
		if me := s.mh.ents[v]; me != nil {
			me.m.Removed = true
		}
		for _, c := range s.ride.pas[v] {
			walk(c)
		}
	}
	walk(root)
}

// restoreRootVehicle は参加時(PlayerList.placeNewPlayer): RootVehicle を作り直して乗せる。乗せられなければ消す。
func (s *Server) restoreRootVehicle(p *Player) {
	rv := p.rootVehicle
	p.rootVehicle = nil
	if rv == nil {
		return
	}
	t, _ := rv["Entity"].(map[string]any)
	id, _ := t["id"].(string)
	mt := mob.Types[id]
	if t == nil || mt == nil {
		return
	}
	s.ride.init()
	root := s.loadMobRecursive(t, mt)
	attach, _ := rv["Attach"].([]int32)
	var target *mobEntry
	if len(attach) == 4 {
		var u [16]byte
		for i, v := range attach {
			u[i*4], u[i*4+1], u[i*4+2], u[i*4+3] = byte(v>>24), byte(v>>16), byte(v>>8), byte(v)
		}
		for _, e := range s.mh.ents {
			if e.m.UUID == u && s.rootVehicle(e.m.ID) == root.ID {
				target = e
			}
		}
	}
	if target == nil || !s.startRiding(cmdPlayer{p}, cmdMob{s, target.m}, true, false) {
		var walk func(int32)
		walk = func(v int32) {
			if me := s.mh.ents[v]; me != nil {
				me.m.Removed = true
			}
			for _, c := range s.ride.pas[v] {
				walk(c)
			}
		}
		walk(root.ID)
	}
}

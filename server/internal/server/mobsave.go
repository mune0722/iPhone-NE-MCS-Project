package server

import (
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/anvil"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/mob"
)

// モブの保存・読み込み(world/.../entities/r.X.Z.mca)。バニラは EntityStorage がチャンク単位で持つ。

// loadFreshMobs は新しくメモリに入ったチャンクのモブを世界へ入れる。
// 保存から読んだチャンクは entities を読む。生成したばかりのチャンクは生成時スポーン(spawnForGeneration)。
func (s *Server) loadFreshMobs() {
	if s.mh.written == nil {
		s.mh.written = map[[2]int]bool{}
	}
	for _, f := range s.level.TakeFresh() {
		if f.Generated {
			s.spawnForGeneration(f.CX, f.CZ)
			continue
		}
		if s.cfg.WorldDir == "" {
			continue
		}
		list, err := anvil.ReadEntities(s.cfg.WorldDir, f.CX, f.CZ)
		if err != nil {
			s.Logs.Err("モブの読み込みに失敗 (%d,%d): %v", f.CX, f.CZ, err)
			continue
		}
		if len(list) > 0 {
			s.mh.written[[2]int{f.CX, f.CZ}] = true
		}
		for _, v := range list {
			t, _ := v.(map[string]any)
			if s.loadSavedEntity(t) { // 落下ブロック・着火した TNT
				continue
			}
			id, _ := t["id"].(string)
			mt := mob.Types[id]
			if mt == nil {
				continue // 未対応の種類は読み捨てる(要確認: バニラは Entity ごと保持する)
			}
			s.loadMobRecursive(t, mt)
		}
	}
}

// loadMobRecursive は EntityType.loadEntityRecursive(Passengers を作って startRiding(vehicle, true, false))。
func (s *Server) loadMobRecursive(t map[string]any, mt *mob.Type) *mob.Mob {
	m := s.addMob(mt, 0, 0, 0, 0, 0, false)
	m.FromNBT(t)
	e := s.mh.ents[m.ID]
	e.baseX, e.baseY, e.baseZ = m.X, m.Y, m.Z
	e.lastYRot, e.lastXRot = mob.PackDegrees(m.Yaw), mob.PackDegrees(m.Pitch)
	e.lastHeadRot = mob.PackDegrees(m.YHeadRot)
	e.wasOnGround = m.OnGround
	ps, _ := t["Passengers"].([]any)
	for _, v := range ps {
		pt, _ := v.(map[string]any)
		id, _ := pt["id"].(string)
		pmt := mob.Types[id]
		if pmt == nil {
			continue
		}
		pm := s.loadMobRecursive(pt, pmt)
		s.ride.init()
		s.startRiding(cmdMob{s, pm}, cmdMob{s, m}, true, false)
	}
	return m
}

// mobToNBT は Entity.saveWithoutId(乗っているモブは Passengers に入れる)。
func (s *Server) mobToNBT(m *mob.Mob) map[string]any {
	t := m.ToNBT()
	var ps []any
	for _, id := range s.ride.pas[m.ID] {
		if me := s.mh.ents[id]; me != nil && !me.m.Removed && !me.m.Dead {
			ps = append(ps, s.mobToNBT(me.m))
		}
	}
	if len(ps) > 0 {
		t["Passengers"] = ps
	}
	return t
}

// saveMobs はモブを entities へ書く。drop が nil なら全部、あればそのチャンクの分だけ(アンロード。書いたモブは世界から外す)。
func (s *Server) saveMobs(drop map[[2]int]bool) {
	if s.cfg.WorldDir == "" {
		if drop != nil {
			s.dropMobs(drop)
			s.dropSavedEntities(drop)
		}
		return
	}
	out := map[[2]int][]any{}
	s.savedEntities(out, drop)
	for _, e := range s.mh.ents {
		m := e.m
		if m.Removed || m.Dead {
			continue
		}
		if v, ok := s.ride.veh[m.ID]; ok && s.mh.ents[v] != nil { // 乗り物の Passengers に入る
			continue
		}
		k := [2]int{floorI(m.X) >> 4, floorI(m.Z) >> 4}
		if drop != nil && !drop[k] {
			continue
		}
		out[k] = append(out[k], s.mobToNBT(m))
	}
	// 前に書いたが今は空のチャンクは、空で上書きして消す
	for k := range s.mh.written {
		if _, ok := out[k]; !ok && (drop == nil || drop[k]) {
			out[k] = nil
			delete(s.mh.written, k)
		}
	}
	for k, l := range out {
		if len(l) > 0 {
			s.mh.written[k] = true
		}
	}
	if len(out) > 0 {
		if err := anvil.WriteEntities(s.cfg.WorldDir, out); err != nil {
			s.Logs.Err("モブの保存に失敗: %v", err)
			return
		}
	}
	if drop != nil {
		s.dropMobs(drop)
		s.dropSavedEntities(drop)
	}
}

// dropMobs は drop のチャンクにいるモブを世界から外す(見ている人には消えたと送る)。
func (s *Server) dropMobs(drop map[[2]int]bool) {
	for id, e := range s.mh.ents {
		if drop[[2]int{floorI(e.m.X) >> 4, floorI(e.m.Z) >> 4}] {
			s.removeMob(e)
			delete(s.mh.ents, id)
		}
	}
}

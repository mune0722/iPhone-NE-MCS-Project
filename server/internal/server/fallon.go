package server

import (
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/mob"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/placement"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
)

// Block.fallOn(Entity.checkFallDamage から)。計画の作成は placement.Ops.FallOn、実体への作用はここ。

// fallOnBlock は着地面 (x,y,z) の Block.fallOn を行う(耕地・ウミガメの卵のブロックの変化は反映して送る)。
func (s *Server) fallOnBlock(x, y, z int, e placement.FallEntity, dist float64) placement.FallPlan {
	st := s.peekBlock(x, y, z)
	plan := s.fl.FallOn(x, y, z, st, e, dist)
	if plan.Trampled {
		s.pushEntitiesUpFarmland(x, y, z) // FarmlandBlock.turnToBaseBlock の Block.pushEntitiesUp
	}
	s.flushFluid()
	return plan
}

// pushEntitiesUpFarmland は Block.pushEntitiesUp(耕地 → 土):土のほうの上 1/16(y+15/16〜y+1)に入っている実体を、
// 足が y+1 になるまで持ち上げる(Shapes.collide が返す差 + 1 の teleportRelative)。
func (s *Server) pushEntitiesUpFarmland(x, y, z int) {
	x0, x1 := float64(x), float64(x+1)
	z0, z1 := float64(z), float64(z+1)
	y0, y1 := float64(y)+15.0/16, float64(y+1)
	lift := func(minY float64) float64 { return 1 + max(-1, float64(y)-minY) } // 1 + collide(-1)
	hit := func(a, b, c, d, e, f float64) bool {
		return d > x0 && a < x1 && e > y0 && b < y1 && f > z0 && c < z1
	}
	for _, p := range s.players {
		if !p.joined || p.sv.dead {
			continue
		}
		h := 1.8
		if p.sneak {
			h = 1.5
		}
		if hit(p.x-0.3, p.y, p.z-0.3, p.x+0.3, p.y+h, p.z+0.3) {
			p.y += lift(p.y)
			p.teleport()
		}
	}
	for _, me := range s.mh.ents {
		m := me.m
		if m.Removed {
			continue
		}
		b := m.Box()
		if hit(b.MinX, b.MinY, b.MinZ, b.MaxX, b.MaxY, b.MaxZ) {
			m.SetPos(m.X, m.Y+lift(b.MinY), m.Z)
		}
	}
	for _, it := range s.items {
		if it.Removed {
			continue
		}
		b := it.Box()
		if hit(b.MinX, b.MinY, b.MinZ, b.MaxX, b.MaxY, b.MaxZ) {
			it.Y += lift(b.MinY)
			it.HasImpulse = true
		}
	}
}

func (s *Server) playerFallEntity(p *Player) placement.FallEntity {
	h := float32(1.8)
	if p.sneak {
		h = 1.5
	}
	return placement.FallEntity{Living: true, Player: true, SuppressBounce: p.sneak, BbW: 0.6, BbH: h,
		MobGriefing: s.rules.Bool("mob_griefing")}
}

// broadcastEntityEvent は Level.broadcastEntityEvent。
func (s *Server) broadcastEntityEvent(id int32, ev int8) {
	pk := proto.NewPacket(pEntityEvent)
	pk.I32(id)
	pk.I8(ev)
	s.broadcastJoined(pk.Frame())
}

// FallOn は mob.FallOnWorld。
func (w mobWorld) FallOn(m *mob.Mob, x, y, z int, dist float64) mob.FallPlan {
	e := placement.FallEntity{Living: true, BbW: m.Dims[0], BbH: m.Dims[1], MobGriefing: w.s.rules.Bool("mob_griefing")}
	p := w.s.fallOnBlock(x, y, z, e, dist)
	if p.PreSound != "" {
		w.s.playSound(p.PreSound, 6, m.X, m.Y, m.Z, p.PreVol, p.PrePitch)
	}
	if p.EntityEvent != 0 {
		w.s.broadcastEntityEvent(m.ID, p.EntityEvent)
	}
	return mob.FallPlan{Cause: p.Cause, Dist: p.Dist, Mult: p.Mult, DamageType: p.DamageType,
		PostSound: p.PostSound, PostVol: p.PostVol, PostPitch: p.PostPitch}
}

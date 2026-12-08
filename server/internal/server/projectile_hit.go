package server

import (
	"math"
	mrand "math/rand/v2"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/entity"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/mob"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
)

// enchLevel は stack.ench から指定のエンチャントのレベル(なければ 0)。
func enchLevel(ench, id string) int32 {
	for _, e := range parseEnch(ench) {
		if e.id == id {
			return e.level
		}
	}
	return 0
}

// linear は LevelBasedValue.Linear(base, perLevelAboveFirst) の level での値。
func linear(base, per float64, level int32) float64 { return base + per*float64(level-1) }

// reverseDeflect は ProjectileDeflection.REVERSE(速度を -v/2 倍に、向きを 170〜190 度回す)。
func reverseDeflect(a *entity.Arrow, vx, vy, vz float64) {
	f := 170 + mrand.Float32()*20
	a.VX, a.VY, a.VZ = a.VX*(-vx*0.5), a.VY*(-vy*0.5), a.VZ*(-vz*0.5)
	a.Yaw += f
	a.YawO += f
	a.NeedsSync = true
}

// damageHurt は Entity.hurtOrSimulate(source, amount)。当たった相手が受けたか。
func (s *Server) arrowHurt(a *entity.Arrow, t projTarget, typ string, amount float32) bool {
	src := s.arrowDmgSrc(a, t)
	if t.p != nil {
		return s.hurtSrc(t.p, typ, amount, src)
	}
	ds := mob.DamageSource{Type: typ, Attacker: a.Owner, Direct: a.ID, Projectile: true, PVX: a.VX, PVZ: a.VZ, HasPos: true, X: a.X, Y: a.Y, Z: a.Z}
	if a.OwnerPlayer {
		ds.AttackerType = "minecraft:player"
	}
	ds.Fire = a.Fire > 0
	return t.m.Hurt(ds, amount)
}

// arrowHitEntity は AbstractArrow.onHitEntity(三叉槍は ThrownTrident.onHitEntity)。
func (s *Server) arrowHitEntity(a *entity.Arrow, h entHit) {
	if a.Kind == entity.KindTrident {
		s.tridentHitEntity(a, h)
		return
	}
	t := h.t
	speed := float32(arrowVel(a).Length())
	baseDmg := a.BaseDamage
	typ := "minecraft:arrow"
	if a.WeaponItem != "" { // EnchantmentHelper.modifyDamage(power: 矢が直接の原因のとき + 1.0, 以降 +0.5)
		if lv := enchLevel(a.WeaponEnch, "minecraft:power"); lv > 0 {
			baseDmg = float64(float32(baseDmg) + float32(linear(1.0, 0.5, lv)))
		}
	}
	dmg := int64(math.Ceil(math.Min(math.Max(float64(speed)*baseDmg, 0), 2147483647)))
	if a.PierceLevel > 0 {
		if a.IgnoreIDs == nil {
			a.IgnoreIDs = map[int32]bool{}
		}
		if len(a.IgnoreIDs) < int(a.PierceLevel)+1 {
			a.IgnoreIDs[t.id] = true
		} else {
			a.Removed = true
			return
		}
	}
	if a.Crit {
		extra := int64(mrand.IntN(int(dmg/2 + 2)))
		dmg = min(dmg+extra, 2147483647)
	}
	prevFire := s.targetFireTicks(t)
	if a.Fire > 0 {
		s.igniteTarget(t, 100) // igniteForSeconds(5.0F)
	}
	if s.arrowHurt(a, t, typ, float32(dmg)) {
		s.arrowKnockback(a, t)
		s.arrowPostHurt(a, t)
		if t.p != nil && t.id != a.Owner && a.OwnerPlayer { // PLAY_ARROW_HIT_SOUND(撃った人に当たった音)
			if o := s.players[a.Owner]; o != nil && o.joined {
				ge := proto.NewPacket(proto.PGameState)
				ge.U8(6)
				ge.F32(0)
				o.send(ge.Frame())
			}
		}
		if (t.m != nil && !t.m.IsAlive()) || (t.p != nil && t.p.sv.dead) {
			a.KilledCount++
		}
		s.playSound(a.Sound, soundPlayers, a.X, a.Y, a.Z, 1, 1.2/(mrand.Float32()*0.2+0.9))
		if a.PierceLevel <= 0 {
			a.Removed = true
		}
		return
	}
	s.setTargetFire(t, prevFire)
	reverseDeflect(a, 0.2, 0.2, 0.2)
	if a.VX*a.VX+a.VY*a.VY+a.VZ*a.VZ < 1.0e-7 {
		if a.Pickup == entity.PickupAllowed {
			s.dropArrowItem(a)
		}
		a.Removed = true
	}
}

// arrowKnockback は AbstractArrow.doKnockback(パンチ: 矢の進む向きに f × 0.6 × (1 − ノックバック耐性) 押す)。
func (s *Server) arrowKnockback(a *entity.Arrow, t projTarget) {
	var f float64
	if lv := enchLevel(a.WeaponEnch, "minecraft:punch"); lv > 0 {
		f = float64(float32(linear(1.0, 1.0, lv)))
	}
	if !(f > 0) {
		return
	}
	var resist float64
	if t.p != nil {
		resist = t.p.attrValue("minecraft:knockback_resistance")
	}
	d := math.Max(0, 1-resist)
	v := vec{X: a.VX, Z: a.VZ}.Normalize().Scale(f * 0.6 * d)
	if v.LengthSqr() > 0 {
		if t.p != nil {
			s.playerPush(t.p, v.X, 0.1, v.Z)
		} else {
			t.m.VX += v.X
			t.m.VY += 0.1
			t.m.VZ += v.Z
			t.m.SyncVelocity = true
		}
	}
}

// arrowPostHurt は doPostHurtEffects(光る矢: 発光 200 tick)。
func (s *Server) arrowPostHurt(a *entity.Arrow, t projTarget) {
	if a.Kind == entity.KindArrow && t.p != nil { // Arrow.doPostHurtEffects(ポーションの効果を、持続を potion_duration_scale 倍して付ける)
		if pst := arrowPickupStack(a); potionContentsNonEmpty(pst) {
			scale := float32(1)
			if itemNames[pst.id] == "minecraft:tipped_arrow" {
				scale = 0.125 // tipped_arrow の既定の potion_duration_scale
			}
			if v, ok := pst.getComp("minecraft:potion_duration_scale"); ok {
				if f, ok := v.(float32); ok {
					scale = f
				}
			}
			for _, e := range potionContentEffects(pst, scale) {
				s.addEffect(t.p, e)
			}
		}
	}
	if a.Kind == entity.KindSpectralArrow && t.p != nil {
		s.addEffect(t.p, &effect{id: "minecraft:glowing", amp: 0, dur: int32(a.Duration), visible: true, showIcon: true})
	}
}

// arrowPickupStack は回収したときの山(getPickupItem)。
func arrowPickupStack(a *entity.Arrow) stack {
	return stack{id: item.ID(a.PickupItem), n: int32(a.PickupCount), dmg: a.PickupDmg, ench: a.PickupEnch, comp: a.PickupComp}
}

// potionContentsNonEmpty は potion_contents が PotionContents.EMPTY でないか。
func potionContentsNonEmpty(st stack) bool {
	v, ok := st.getComp("minecraft:potion_contents")
	if !ok {
		return false
	}
	switch x := v.(type) {
	case string:
		return x != ""
	case map[string]any:
		return len(x) > 0
	}
	return false
}

// dropArrowItem は spawnAtLocation(getPickupItem(), 0.1F)。
func (s *Server) dropArrowItem(a *entity.Arrow) {
	st := arrowPickupStack(a)
	s.spawnItemEntity(a.X, a.Y+0.1, a.Z, 0, 0, 0, st)
}

// playerPush は Entity.push(+ 動きを本人に送る)。サーバー側のプレイヤーの動きは 0 から。
func (s *Server) playerPush(p *Player, x, y, z float64) {
	s.sendPlayerMotion(p, x, y, z)
}

func (s *Server) sendPlayerMotion(p *Player, x, y, z float64) {
	pk := proto.NewPacket(pEntityMotion)
	pk.VarInt(p.eid)
	pk.LpVec3(x, y, z)
	s.broadcastJoined(pk.Frame())
}

// playerKnockback は LivingEntity.knockback(strength, x, z)。
func (s *Server) playerKnockback(p *Player, strength, x, z float64) {
	strength *= 1.0 - p.attrValue("minecraft:knockback_resistance")
	if strength <= 0 {
		return
	}
	for x*x+z*z < 9.999999747378752e-6 {
		x = (mrand.Float64() - mrand.Float64()) * 0.01
		z = (mrand.Float64() - mrand.Float64()) * 0.01
	}
	k := vec{X: x, Z: z}.Normalize().Scale(strength)
	vy := 0.0
	if p.onGround {
		vy = math.Min(0.4, strength)
	}
	s.sendPlayerMotion(p, -k.X, vy, -k.Z)
}

// --- 拾う ---

// tickArrowPickup は Player.touch → AbstractArrow.playerTouch(刺さっている矢か戻る三叉槍を、体の周り(1, 0.5, 1)で拾う)。
func (s *Server) tickArrowPickup() {
	for id, a := range s.arrows {
		if a.Removed || !(a.InGround || a.NoPhysics) || a.ShakeTime > 0 {
			continue
		}
		for _, p := range s.players {
			if !p.joined || p.sv.dead || p.gamemode == 3 {
				continue
			}
			if !projPlayerBox(p).Inflate(1, 0.5, 1).Intersects(arrowBox(a)) {
				continue
			}
			if a.Kind == entity.KindTrident && !(a.Owner == p.eid || a.Owner == 0) { // ThrownTrident.playerTouch
				continue
			}
			if s.arrowTryPickup(a, p) {
				tk := proto.NewPacket(pTakeItem)
				tk.VarInt(id)
				tk.VarInt(p.eid)
				tk.VarInt(1)
				s.broadcastJoined(tk.Frame())
				a.Removed = true
				break
			}
		}
	}
}

func (s *Server) arrowTryPickup(a *entity.Arrow, p *Player) bool {
	give := func() bool {
		st := arrowPickupStack(a)
		n := st.n
		p.addToInventory(&st)
		if st.n == n && p.gamemode == 1 { // Inventory.add: 入らなくても無限の素材なら消えるだけ
			return true
		}
		if st.n < n {
			p.sendInventory()
			return true
		}
		return false
	}
	ok := false
	switch a.Pickup {
	case entity.PickupAllowed:
		ok = give()
	case entity.PickupCreativeOnly:
		ok = p.gamemode == 1
	}
	if !ok && a.Kind == entity.KindTrident && a.NoPhysics && a.Owner == p.eid { // ThrownTrident.tryPickup
		ok = give()
	}
	return ok
}

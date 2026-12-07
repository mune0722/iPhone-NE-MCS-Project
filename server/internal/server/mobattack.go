package server

import (
	"math"
	mrand "math/rand/v2"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/mob"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

var (
	pAttack   = vanilla.Packet("play", "serverbound", "attack")
	pParticle = vanilla.Packet("play", "clientbound", "level_particles")
)

// attackState は Player の attackStrengthTicker・itemSwapTicker・lastItemInMainHand と、直前の tick の位置(getKnownMovement 用)。
type attackState struct {
	ticker     int
	swapTicker int
	last       stack
	hasLast    bool
	px, pz     float64 // 1 つ前の tick の位置
	mx, mz     float64 // 直前の tick の移動量
	havePos    bool
}

func (s *Server) atkState(p *Player) *attackState {
	if s.mh.atk == nil {
		s.mh.atk = map[int32]*attackState{}
	}
	a := s.mh.atk[p.eid]
	if a == nil {
		a = &attackState{}
		s.mh.atk[p.eid] = a
	}
	return a
}

// tickAttackState は Player.tick の attackStrengthTicker の進みと、持ち替えで戻す処理。
func (s *Server) tickAttackState(p *Player) {
	a := s.atkState(p)
	a.ticker++
	a.swapTicker++
	cur := p.inv[36+p.held]
	if !a.hasLast || a.last != cur {
		if !a.hasLast || a.last.id != cur.id { // ItemStack.isSameItem でなければ戻す
			a.ticker, a.swapTicker = 0, 0
		}
		a.last, a.hasLast = cur, true
	}
	if a.havePos {
		a.mx, a.mz = p.x-a.px, p.z-a.pz
	}
	a.px, a.pz, a.havePos = p.x, p.z, true
}

// attackAttr は攻撃力・攻撃速度の属性値(基本値、効果の修飾子、主手の武器の ADD_VALUE)。
func (p *Player) attackAttr(name string, itemAmount float64) float64 {
	m := p.sv.attrs[name]
	if m == nil {
		m = map[string]modifier{}
		if p.sv.attrs == nil {
			p.sv.attrs = map[string]map[string]modifier{}
		}
		p.sv.attrs[name] = m
	}
	const id = "minecraft:base_" + "mainhand_item"
	m[id] = modifier{amount: itemAmount}
	v := p.attrValue(name)
	delete(m, id)
	return v
}

func (s *Server) heldWeapon(p *Player) (stack, mob.Weapon, bool) {
	st := p.inv[36+p.held]
	if st.empty() {
		return st, mob.Weapon{}, false
	}
	w, ok := mob.WeaponOf(itemNames[st.id])
	return st, w, ok
}

// attackStrengthDelay は Player.getCurrentItemAttackStrengthDelay((float)(1 / attack_speed × 20))。
func (s *Server) attackStrengthDelay(p *Player) float32 {
	_, w, _ := s.heldWeapon(p)
	return float32(1.0 / p.attackAttr("minecraft:attack_speed", w.Speed) * 20.0)
}

// attackStrengthScale は Player.getAttackStrengthScale。
func (s *Server) attackStrengthScale(p *Player, adj float32) float32 {
	a := s.atkState(p)
	return mob.ClampF((float32(a.ticker)+adj)/s.attackStrengthDelay(p), 0, 1)
}

// handleAttack は ServerGamePacketListenerImpl.handleAttack。
func (s *Server) handleAttack(p *Player, id int32) {
	if !p.joined || p.gamemode == 3 || p.sv.dead {
		return
	}
	var tp *Player
	var box mob.AABB
	e := s.mh.ents[id]
	if e != nil && !e.m.Removed {
		box = e.m.Box()
	} else if t := s.players[id]; t != nil && t != p && t.joined && !t.sv.dead && t.gamemode != 3 { // 他のプレイヤー
		tp, e, box = t, nil, projPlayerBox(t)
		if !s.rules.Bool("pvp") { // ServerPlayer.canHarmPlayer
			return
		}
	} else {
		return
	}
	_, w, isW := s.heldWeapon(p)
	// isWithinAttackRange: 目から当たり判定までの距離が、触れる距離(クリエイティブは +2)と許容 3.0 の範囲内
	reach := 3.0
	if p.gamemode == 1 {
		reach = 5.0
	}
	eye := mob.Vec3{X: p.x, Y: p.y + p.eyeHeight(), Z: p.z}
	dist := math.Sqrt(boxDistSqr(box, eye))
	const buffer = 3.0
	if !(dist >= -buffer && dist <= float64(float32(reach))+buffer) {
		return
	}
	if isW && w.Piercing {
		return
	}
	if isW && w.MinCharge > 0 {
		a := s.atkState(p)
		if (float32(a.ticker)+5)/s.attackStrengthDelay(p) < w.MinCharge { // cannotAttackWithItem(stack, 5)
			return
		}
	}
	s.playerAttack(p, e, tp)
}

func boxDistSqr(b mob.AABB, v mob.Vec3) float64 {
	dx := math.Max(math.Max(b.MinX-v.X, 0), v.X-b.MaxX)
	dy := math.Max(math.Max(b.MinY-v.Y, 0), v.Y-b.MaxY)
	dz := math.Max(math.Max(b.MinZ-v.Z, 0), v.Z-b.MaxZ)
	return dx*dx + dy*dy + dz*dz
}

func (s *Server) playerSound(p *Player, name string) {
	s.playSound(name, 7, p.x, p.y, p.z, 1, 1) // Player.playServerSideSound(SoundSource.PLAYERS)
}

// playerAttack は Player.attack(Entity)(26.3 の構成)。
func (s *Server) playerAttack(p *Player, e *mobEntry, tp *Player) {
	var t *mob.Mob
	if e != nil {
		t = e.m
	}
	st, w, isW := s.heldWeapon(p)
	var itemDmg, itemSpd float64
	if isW {
		itemDmg, itemSpd = w.Damage, w.Speed
	}
	_ = itemSpd
	f := float32(p.attackAttr("minecraft:attack_damage", itemDmg))
	src := mob.DamageSource{Type: "minecraft:player_attack", Attacker: p.eid, AttackerType: "minecraft:player", Direct: p.eid,
		HasPos: true, X: p.x, Y: p.y, Z: p.z}
	if isW && w.DamageType != "" {
		src.Type = w.DamageType
	}
	f2 := s.attackStrengthScale(p, 0.5)
	var f3 float32 // getEnchantedDamage(…) - f(鋭さだけ。ほかの特攻はまだ対象の生き物がない)
	if lv := enchLevel(st.ench, "minecraft:sharpness"); lv > 0 {
		f3 = float32(linear(1.0, 0.5, lv)) * f2
	}
	f *= 0.2 + f2*f2*0.8
	s.atkState(p).ticker = 0 // onAttack → resetOnlyAttackStrengthTicker
	if !(f > 0 || f3 > 0) {
		s.playerSound(p, "minecraft:entity.player.attack.nodamage")
		return
	}
	strong := f2 > 0.9
	sprintKnock := false
	if p.sv.sprinting && strong {
		s.playerSound(p, "minecraft:entity.player.attack.knockback")
		sprintKnock = true
	}
	if isW && itemNameOf(st) == "minecraft:mace" { // MaceItem.getAttackDamageBonus
		f += maceBonus(p.sv.fallDistance)
	}
	crit := strong && s.canCriticalAttack(p)
	if crit {
		f *= 1.5
	}
	total := f + f3
	sweep := s.isSweepAttack(p, strong, crit, sprintKnock, isW && w.Sword)
	var before float32
	var hurt bool
	var pvx, pvy, pvz float64
	targetID := int32(0)
	if tp != nil {
		before, targetID = tp.sv.health, tp.eid
		ds := &dmgSrc{cause: p.eid, direct: p.eid, causeName: p.name, hasPos: true, x: p.x, y: p.y, z: p.z, melee: true}
		ds.disableSecs = attackerDisableSeconds(itemNameOf(st))
		hurt = s.hurtSrc(tp, src.Type, total, ds)
	} else {
		before, targetID = t.Health, t.ID
		pvx, pvy, pvz = t.VX, t.VY, t.VZ
		src.Fire = enchLevel(st.ench, "minecraft:fire_aspect") > 0 // モブにはまだ燃える状態がないので、倒したときに焼けたドロップにするだけ
		hurt = t.Hurt(src, total)
	}
	if !hurt {
		s.playerSound(p, "minecraft:entity.player.attack.nodamage")
		return
	}
	kb := float32(enchLevel(st.ench, "minecraft:knockback")) // getKnockback: attack_knockback 属性(0) + 反動のエンチャント
	if sprintKnock {
		kb += 1
	}
	kb *= 0.5
	if tp != nil {
		if kb > 0 {
			r := float64(p.yaw * 0.017453292)
			s.playerKnockback(tp, float64(kb), float64(mob.Sin(r)), -float64(mob.Cos(r)))
			p.sv.sprinting = false
		}
	} else {
		s.causeExtraKnockback(p, t, kb, mob.Vec3{X: pvx, Y: pvy, Z: pvz})
	}
	if lv := enchLevel(st.ench, "minecraft:fire_aspect"); lv > 0 && tp != nil { // post_attack: ignite linear(4, 4) 秒(直接の攻撃のとき)
		s.igniteTarget(projTarget{id: targetID, p: tp}, int32(linear(4, 4, lv)*20))
	}
	if sweep && t != nil {
		s.doSweepAttack(p, t, f, src, f2)
	}
	// attackVisualEffects
	if crit {
		s.playerSound(p, "minecraft:entity.player.attack.crit")
		s.animate(targetID, 4) // Player.crit
	}
	if !crit && !sweep && !sprintKnock {
		if strong {
			s.playerSound(p, "minecraft:entity.player.attack.strong")
		} else {
			s.playerSound(p, "minecraft:entity.player.attack.weak")
		}
	}
	// itemAttackInteraction: hurtEnemy → postHurtEnemy(weapon の itemDamagePerAttack)
	if !st.empty() && isW && w.IsWeapon {
		s.hurtAndBreak(p, 36+p.held, w.PerAttack)
		p.sendInventory()
	}
	// damageStatsAndHearts: ダメージの指標(2 より大きいとき)
	if tp != nil {
		if d := before - tp.sv.health; d > 2 {
			s.sendParticle("minecraft:damage_indicator", tp.x, tp.y+projPlayerHeight(tp)*0.5, tp.z, int32(float64(d)*0.5), 0.1, 0, 0.1, 0.2)
		}
	} else if d := before - t.Health; d > 2 {
		s.sendParticle("minecraft:damage_indicator", t.X, t.Y+float64(t.Dims[1])*0.5, t.Z, int32(float64(d)*0.5), 0.1, 0, 0.1, 0.2)
	}
	p.addExhaustion(0.1)
}

func itemNameOf(st stack) string { return itemNames[st.id] }

// maceBonus は MaceItem.getAttackDamageBonus(fallDistance > 1.5 の叩きつけ。エンチャントなし)。
func maceBonus(fall float64) float32 {
	if !(fall > 1.5) {
		return 0
	}
	var v float64
	switch {
	case fall <= 3:
		v = 4 * fall
	case fall <= 8:
		v = 12 + 2*(fall-3)
	default:
		v = 22 + fall - 8
	}
	return float32(v)
}

// canCriticalAttack は Player.canCriticalAttack(落下中で、はしご・水中・目が見えないなどではなく、走っていない)。
func (s *Server) canCriticalAttack(p *Player) bool {
	return p.sv.fallDistance > 0 && !p.onGround && !p.onClimbable(s) && !s.inFluid(p, false) &&
		!p.hasEffect("minecraft:blindness") && !p.sv.sprinting
}

// isSweepAttack は Player.isSweepAttack。
func (s *Server) isSweepAttack(p *Player, strong, crit, sprintKnock, sword bool) bool {
	if !strong || crit || sprintKnock || !p.onGround {
		return false
	}
	a := s.atkState(p)
	spd := float32(p.attrValue("minecraft:movement_speed"))
	if p.sv.sprinting {
		spd = float32(p.attrValue("minecraft:movement_speed") * 1.3)
	}
	lim := float64(spd) * 2.5
	return a.mx*a.mx+a.mz*a.mz < lim*lim && sword
}

// causeExtraKnockback は Player.causeExtraKnockback(攻撃者の向きに飛ばし、攻撃者の水平速度を 0.6 倍、走りをやめる)。
func (s *Server) causeExtraKnockback(p *Player, t *mob.Mob, strength float32, prev mob.Vec3) {
	if strength > 0 {
		r := float64(p.yaw * 0.017453292)
		t.Knockback(float64(strength), float64(mob.Sin(r)), -float64(mob.Cos(r)))
		p.sv.sprinting = false
	}
}

// doSweepAttack は Player.doSweepAttack(周りの生き物に 1 + 0 × 攻撃力 のダメージ × 強さ)。
func (s *Server) doSweepAttack(p *Player, target *mob.Mob, dmg float32, src mob.DamageSource, scale float32) {
	s.playerSound(p, "minecraft:entity.player.attack.sweep")
	ratio := float32(1) + 0*dmg // SWEEPING_DAMAGE_RATIO(エンチャントなしは 0)
	box := target.Box().Inflate(1, 0.25, 1)
	for _, o := range s.mh.ents {
		m := o.m
		if m == target || m.Removed || !box.Intersects(m.Box()) {
			continue
		}
		dx, dy, dz := p.x-m.X, p.y-m.Y, p.z-m.Z
		if dx*dx+dy*dy+dz*dz >= 9 {
			continue
		}
		if m.Hurt(src, ratio*scale) {
			r := float64(p.yaw * 0.017453292)
			m.Knockback(0.4000000059604645, float64(mob.Sin(r)), -float64(mob.Cos(r)))
		}
	}
	r := float64(p.yaw * 0.017453292)
	dx, dz := -float64(mob.Sin(r)), float64(mob.Cos(r))
	s.sendParticle("minecraft:sweep_attack", p.x+dx, p.y+float64(p.eyeHeightSweep()), p.z+dz, 0, dx, 0, dz, 0)
}

// eyeHeightSweep は getY(0.5)(体の高さの半分)。
func (p *Player) eyeHeightSweep() float64 {
	if p.sneak {
		return 1.5 * 0.5
	}
	return 1.8 * 0.5
}

func (p *Player) onClimbable(s *Server) bool { return false }

// animate は ClientboundAnimatePacket(4 = 会心の一撃)。
func (s *Server) animate(id int32, action uint8) {
	pk := proto.NewPacket(pAnimate)
	pk.VarInt(id)
	pk.U8(action)
	s.broadcastJoined(pk.Frame())
}

// sendParticle は ServerLevel.sendParticles(粒子の種類に追加の値がないもの)。32 ブロック以内の人に送る。
func (s *Server) sendParticle(name string, x, y, z float64, count int32, dx, dy, dz, speed float64) {
	id, ok := vanilla.Registries["minecraft:particle_type"][name]
	if !ok {
		return
	}
	pk := proto.NewPacket(pParticle)
	pk.VarInt(id)
	pk.Bool(false)
	pk.Bool(false)
	pk.F64(x)
	pk.F64(y)
	pk.F64(z)
	pk.F32(float32(dx))
	pk.F32(float32(dy))
	pk.F32(float32(dz))
	pk.F32(float32(speed))
	pk.F32(float32(speed))
	pk.F32(float32(speed))
	pk.VarInt(count)
	pk.VarInt(0) // RandomizationType.DEFAULT
	b := pk.Frame()
	for _, p := range s.players {
		if !p.joined {
			continue
		}
		ddx, ddy, ddz := p.x-x, p.y-y, p.z-z
		if ddx*ddx+ddy*ddy+ddz*ddz < 32*32 {
			p.send(b)
		}
	}
}

var _ = mrand.Int64

// mobAttackPlayer は Mob.doHurtTarget(プレイヤー相手): mob_attack のダメージ、攻撃の knockback(attack_knockback + 0.5 倍)、
// 武器が斧なら盾を無効化。近接で殴るモブがまだないので、呼び出し元は今のところテストだけ。
func (s *Server) mobAttackPlayer(m *mob.Mob, p *Player, damage float32, knockback float32, weapon string) bool {
	ds := &dmgSrc{cause: m.ID, direct: m.ID, causeTr: "entity.minecraft." + m.T.Name[len("minecraft:"):], hasPos: true, x: m.X, y: m.Y, z: m.Z, melee: true, livingCause: true}
	ds.disableSecs = attackerDisableSeconds(weapon)
	if !s.hurtSrc(p, "minecraft:mob_attack", damage, ds) {
		return false
	}
	if knockback > 0 {
		r := float64(m.Yaw * 0.017453292)
		s.playerKnockback(p, float64(knockback)*0.5, float64(mob.Sin(r)), -float64(mob.Cos(r)))
	}
	return true
}

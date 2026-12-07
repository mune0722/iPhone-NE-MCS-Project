package server

import (
	"math"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/entity"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/mob"
)

// 三叉槍(TridentItem・ThrownTrident)。
// 未対応: 激流の回転攻撃の当たり(autoSpinAttackTick のダメージ)、忠誠で戻るとき以外のエンドマン特例、
// 落雷(雷を呼ぶエンチャント。稲妻のエンティティがまだない)。

// 水生のエンティティ(#minecraft:aquatic = #sensitive_to_impaling)。
var aquaticMobs = map[string]bool{
	"minecraft:turtle": true, "minecraft:axolotl": true, "minecraft:guardian": true, "minecraft:elder_guardian": true,
	"minecraft:cod": true, "minecraft:pufferfish": true, "minecraft:salmon": true, "minecraft:tropical_fish": true,
	"minecraft:dolphin": true, "minecraft:squid": true, "minecraft:glow_squid": true, "minecraft:tadpole": true,
	"minecraft:nautilus": true, "minecraft:zombie_nautilus": true,
}

// nextDamageWillBreak は ItemStack.nextDamageWillBreak。
func nextDamageWillBreak(st stack) bool {
	max := item.MaxDamage(st.id)
	return max > 0 && st.dmg+1 >= max
}

// riptideStrength は EnchantmentHelper.getTridentSpinAttackStrength(add linear(1.5, 0.75))。
func riptideStrength(st stack) float32 {
	if lv := enchLevel(st.ench, "minecraft:riptide"); lv > 0 {
		return float32(linear(1.5, 0.75, lv))
	}
	return 0
}

func (s *Server) playerInWaterOrRain(p *Player) bool {
	x, y, z := mob.Floor(p.x), mob.Floor(p.y), mob.Floor(p.z)
	if k, h := (itemWorld{s.level}).Fluid(x, y, z); k == 1 && float64(y)+h >= p.y {
		return true
	}
	return s.isRainingAt(x, y, z)
}

// useTrident は TridentItem.use。
func (s *Server) useTrident(p *Player, slot int, st stack) {
	if nextDamageWillBreak(st) {
		return
	}
	if riptideStrength(st) > 0 && !s.playerInWaterOrRain(p) {
		return
	}
	p.sv.useSlot, p.sv.useLeft = slot, maxUseDuration
}

// tridentRelease は TridentItem.releaseUsing。
func (s *Server) tridentRelease(p *Player, slot, left int) {
	st := p.inv[slot]
	if maxUseDuration-left < 10 {
		return
	}
	spin := riptideStrength(st)
	if spin > 0 && (!s.playerInWaterOrRain(p) || p.vehicle()) {
		return
	}
	if nextDamageWillBreak(st) {
		return
	}
	sound := "minecraft:item.trident.throw"
	if lv := enchLevel(st.ench, "minecraft:riptide"); lv > 0 { // trident_sound(レベルごと)
		sound = "minecraft:item.trident.riptide_" + string(rune('0'+min(lv, 3)))
	}
	if !p.hasInfiniteMaterials() { // hurtWithoutBreaking(1)
		p.inv[slot].dmg++
	}
	if spin == 0 {
		thrown := stack{id: st.id, n: 1, dmg: p.inv[slot].dmg, ench: st.ench}
		if !p.hasInfiniteMaterials() { // consumeAndReturn(1)
			p.inv[slot].n--
			if p.inv[slot].n <= 0 {
				p.inv[slot] = stack{}
			}
		}
		a := &entity.Arrow{Kind: entity.KindTrident, BaseDamage: 2.0, Owner: p.eid, OwnerUUID: p.uuid, OwnerPlayer: true, OwnerName: p.name,
			PickupItem: itemNames[thrown.id], PickupEnch: thrown.ench, PickupDmg: thrown.dmg, PickupCount: 1, Pickup: entity.PickupAllowed}
		a.X, a.Y, a.Z = p.x, p.y+float64(float32(p.eyeHeight()))-0.10000000149011612, p.z
		if lv := enchLevel(thrown.ench, "minecraft:loyalty"); lv > 0 { // trident_return_acceleration: add linear(1, 1)
			a.Loyalty = int8(min(max(int(linear(1, 1, lv)), 0), 127))
		}
		a.Foil = thrown.ench != ""
		s.shootFromRotation(a, p, p.pitch, p.yaw, 0, 2.5, 1.0)
		s.spawnArrow(a)
		if p.hasInfiniteMaterials() {
			a.Pickup = entity.PickupCreativeOnly
		}
		s.playSound(sound, soundPlayers, a.X, a.Y, a.Z, 1, 1)
		p.sendInventory()
		return
	}
	// 激流: 視線の向きに spin の強さで押し、20 tick の回転攻撃を始める。押す・1.2 上げる動きはクライアントが
	// 同じ releaseUsing で自分で行うので、サーバーは動きを送らない(位置は次の移動パケットで来る)。
	h := -mob.Sin(float64(p.yaw*rad)) * mob.Cos(float64(p.pitch*rad))
	k := -mob.Sin(float64(p.pitch * rad))
	l := mob.Cos(float64(p.yaw*rad)) * mob.Cos(float64(p.pitch*rad))
	m := float32(math.Sqrt(float64(h*h + k*k + l*l)))
	h, k, l = h*(spin/m), k*(spin/m), l*(spin/m)
	_, _, _ = h, k, l
	p.sv.spinTicks = 20 // startAutoSpinAttack(20, 8.0F, stack)
	s.playSound(sound, soundPlayers, p.x, p.y, p.z, 1, 1)
	p.sendInventory()
}

func (p *Player) vehicle() bool { return false } // 乗り物はまだない

// tickTridentHead は ThrownTrident.tick(忠誠で持ち主へ戻る処理。そのあと AbstractArrow.tick)。
func (s *Server) tickTridentHead(a *entity.Arrow) {
	if a.InGroundTime > 4 {
		a.Dealt = true
	}
	owner := s.projectileOwner(a)
	if a.Loyalty > 0 && (a.Dealt || a.NoPhysics) && owner != nil {
		if !owner.acceptable { // isAcceptibleReturnOwner でなければ落として消える
			if a.Pickup == entity.PickupAllowed {
				s.dropArrowItem(a)
			}
			a.Removed = true
			return
		}
		eye := owner.eye
		pos := arrowVec(a)
		if !owner.isPlayer && pos.Sub(eye).Length() < owner.width+1.0 {
			a.Removed = true
			return
		}
		a.NoPhysics = true
		v := eye.Sub(pos)
		a.Y += v.Y * 0.015 * float64(a.Loyalty)
		d := 0.05 * float64(a.Loyalty)
		setVel(a, arrowVel(a).Scale(0.95).Add(v.Normalize().Scale(d)))
		if a.ReturnTicks == 0 {
			s.playSound("minecraft:item.trident.return", soundPlayers, a.X, a.Y, a.Z, 10, 1)
		}
		a.ReturnTicks++
	}
}

// projOwner は撃った者(持ち主)の状態。
type projOwner struct {
	acceptable bool // 生きていて、スペクテイターではない
	eye        vec
	width      float64
	isPlayer   bool
}

func (s *Server) projectileOwner(a *entity.Arrow) *projOwner {
	if a.Owner == 0 {
		return nil
	}
	if p := s.players[a.Owner]; p != nil && p.joined {
		return &projOwner{acceptable: !p.sv.dead && p.gamemode != 3, eye: vec{X: p.x, Y: p.y + float64(float32(p.eyeHeight())), Z: p.z}, width: 0.6, isPlayer: true}
	}
	if e := s.mh.ents[a.Owner]; e != nil {
		m := e.m
		return &projOwner{acceptable: m.IsAlive(), eye: vec{X: m.X, Y: m.Y + float64(m.Dims[2]), Z: m.Z}, width: float64(m.Dims[0])}
	}
	return nil
}

// tridentHitBlock は ThrownTrident.hitBlockEnchantmentEffects(雷を呼ぶ: 未対応)。
func (s *Server) tridentHitBlock(a *entity.Arrow, bh blockHit) {}

// tridentHitEntity は ThrownTrident.onHitEntity(基本 8、水生に撃ち込みで +2.5/レベル。当たったら跳ね返る)。
func (s *Server) tridentHitEntity(a *entity.Arrow, h entHit) {
	t := h.t
	dmg := float32(8.0)
	if lv := enchLevel(a.PickupEnch, "minecraft:impaling"); lv > 0 && t.m != nil && aquaticMobs[t.m.T.Name] {
		dmg += float32(linear(2.5, 2.5, lv))
	}
	a.Dealt = true
	if s.arrowHurt(a, t, "minecraft:trident", dmg) {
		if t.m != nil && t.m.T.Name == "minecraft:enderman" {
			return
		}
		s.arrowKnockback(a, t)
	}
	s.playSound("minecraft:item.trident.hit", soundPlayers, a.X, a.Y, a.Z, 1, 1)
	reverseDeflect(a, 0.02, 0.2, 0.02)
}

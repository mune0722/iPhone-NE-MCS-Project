package server

import (
	"math"
	mrand "math/rand/v2"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/mob"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

// 盾(minecraft:blocks_attacks)、アイテムのクールダウン(ItemCooldowns)、不死のトーテム(DeathProtection)。
// 盾の値は Items の lambda$static$298(BlocksAttacks(0.25f, 1.0f, [DamageReduction(90, any, 0, 1)], ItemDamageFunction(3, 1, 1), #bypasses_shield, ...))。

var pCooldown = vanilla.Packet("play", "clientbound", "cooldown")

// --- クールダウン ---

// addCooldown は ItemCooldowns.addCooldown(group, ticks)(グループはアイテム名)。
func (p *Player) addCooldown(s *Server, group string, ticks int) {
	if p.sv.cooldowns == nil {
		p.sv.cooldowns = map[string]int{}
	}
	p.sv.cooldowns[group] = p.sv.cdTick + ticks
	s.sendCooldown(p, group, ticks)
}

func (s *Server) sendCooldown(p *Player, group string, ticks int) {
	pk := proto.NewPacket(pCooldown)
	pk.String(group)
	pk.VarInt(int32(ticks))
	p.send(pk.Frame())
}

// onCooldown は ItemCooldowns.isOnCooldown。
func (p *Player) onCooldown(group string) bool {
	end, ok := p.sv.cooldowns[group]
	return ok && end > p.sv.cdTick
}

// tickCooldowns は ItemCooldowns.tick(終わったら期間 0 を送る)。
func (s *Server) tickCooldowns(p *Player) {
	p.sv.cdTick++
	for g, end := range p.sv.cooldowns {
		if end <= p.sv.cdTick {
			delete(p.sv.cooldowns, g)
			s.sendCooldown(p, g, 0)
		}
	}
}

// --- 盾 ---

const (
	shieldBlockDelayTicks = 5 // round(0.25 × 20)
)

func isShield(st stack) bool { return !st.empty() && itemNames[st.id] == "minecraft:shield" }

// itemBlockingWith は LivingEntity.getItemBlockingWith(使っている盾で、構えてから blockDelayTicks 経っている)。
func (p *Player) itemBlockingWith() (slot int, ok bool) {
	sv := &p.sv
	if sv.useSlot < 0 || !isShield(p.inv[sv.useSlot]) {
		return 0, false
	}
	if maxUseDuration-sv.useLeft < shieldBlockDelayTicks {
		return 0, false
	}
	return sv.useSlot, true
}

func (p *Player) isBlocking() bool { _, ok := p.itemBlockingWith(); return ok }

// applyItemBlocking は LivingEntity.applyItemBlocking(受け止めたダメージの量)。
func (s *Server) applyItemBlocking(p *Player, damageType string, amount float32, src *dmgSrc) float32 {
	if amount <= 0 {
		return 0
	}
	slot, ok := p.itemBlockingWith()
	if !ok {
		return 0
	}
	if mob.DamageIs("bypasses_shield", damageType) {
		return 0
	}
	if src != nil && src.pierce { // 貫通する矢は盾を無視する
		return 0
	}
	angle := math.Pi // 発生源の位置がなければ 3.1415927410125732(= π を float にしたもの)
	angle = 3.1415927410125732
	if src != nil && src.hasPos {
		v := viewVector(0, p.yaw)
		view := vec{X: float64(v[0]), Y: float64(v[1]), Z: float64(v[2])}
		to := vec{X: src.x - p.x, Y: 0, Z: src.z - p.z}.Normalize()
		angle = math.Acos(to.X*view.X + to.Y*view.Y + to.Z*view.Z)
	}
	// DamageReduction(90 度、種類は問わない、base 0、factor 1): 角度が 90 度(× 0.017453292)を超えたら 0
	var blocked float32
	if !(angle > float64(float32(0.017453292)*90)) {
		blocked = min(max(0+1*amount, 0), amount)
	}
	// hurtBlockingItem: ItemDamageFunction(threshold 3, base 1, factor 1)
	if blocked >= 3 {
		if dmg := int32(math.Floor(float64(1 + 1*blocked))); dmg > 0 {
			s.hurtAndBreak(p, slot, dmg)
			p.sendInventory()
		}
	}
	return blocked
}

// shieldBlockSound は BlocksAttacks.onBlocked(盾の音: 音量 1.0、高さ 0.8〜1.2)。
func (s *Server) shieldBlockSound(p *Player) {
	s.playSound("minecraft:item.shield.block", soundPlayers, p.x, p.y, p.z, 1.0, 0.8+mrand.Float32()*0.4)
}

// disableShield は BlocksAttacks.disable(seconds 秒 × disableCooldownScale(1.0)、クールダウンを付けて使用を止め、壊れる音)。
// 攻撃者が斧(weapon.disable_blocking_for_seconds)のときに Player.blockUsingItem から呼ぶ。
func (s *Server) disableShield(p *Player, seconds float32) {
	slot, ok := p.itemBlockingWith()
	if !ok || !(seconds > 0) {
		return
	}
	ticks := int(math.Floor(float64(seconds*1.0*20) + 0.5)) // Math.round
	if ticks > 0 {
		p.addCooldown(s, itemNames[p.inv[slot].id], ticks)
		p.stopUsing()
		s.playSound("minecraft:item.shield.break", soundPlayers, p.x, p.y, p.z, 0.8, 0.8+mrand.Float32()*0.4)
	}
}

// attackerDisableSeconds は LivingEntity.getSecondsToDisableBlocking(主手の武器の disable_blocking_for_seconds)。
func attackerDisableSeconds(weaponName string) float32 {
	if w, ok := mob.WeaponOf(weaponName); ok {
		return float32(w.DisableBlocking)
	}
	return 0
}

// --- 不死のトーテム ---

// checkTotemDeathProtection は LivingEntity.checkTotemDeathProtection(主手 → 利き手でない手の順に 1 つ使う)。
func (s *Server) checkTotemDeathProtection(p *Player, damageType string) bool {
	dt := damageTypes[damageType]
	if dt.bypass { // #bypasses_invulnerability
		return false
	}
	used := false
	for _, slot := range []int{36 + p.held, 45} {
		st := &p.inv[slot]
		if !st.empty() && item.Name(st.id) == "minecraft:totem_of_undying" {
			st.n--
			if st.n <= 0 {
				*st = stack{}
			}
			used = true
			break
		}
	}
	if !used {
		return false
	}
	p.sv.health = 1
	// DeathProtection.TOTEM_OF_UNDYING: 全効果を消し、再生 900 tick(レベル 2)・吸収 100 tick(レベル 2)・耐火 800 tick(レベル 1)
	s.clearEffects(p)
	for _, e := range []effect{{id: "minecraft:regeneration", amp: 1, dur: 900}, {id: "minecraft:absorption", amp: 1, dur: 100}, {id: "minecraft:fire_resistance", amp: 0, dur: 800}} {
		e := e
		e.visible, e.showIcon = true, true
		s.addEffect(p, &e)
	}
	ev := proto.NewPacket(pEntityEvent)
	ev.I32(p.eid)
	ev.I8(35) // トーテムの演出
	s.broadcastJoined(ev.Frame())
	p.sendInventory()
	return true
}

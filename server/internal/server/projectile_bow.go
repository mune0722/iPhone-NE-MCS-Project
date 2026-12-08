package server

import (
	"math"
	mrand "math/rand/v2"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/entity"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/mob"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
)

// 弓(BowItem)と飛び道具の発射(ProjectileWeaponItem)。弩・三叉槍は projectile_crossbow.go・projectile_trident.go。
// 未対応: 効果つきの矢(ポーションの部品がない)、花火ロケット(弩)。

const maxUseDuration = 72000 // BowItem・CrossbowItem・TridentItem の getUseDuration

// invIndexOrder は Inventory の番号(ホットバー 0-8 → メイン 9-35 → 防具(足→頭)→ 利き手でない手)をメニューの番号にしたもの。
var invIndexOrder = func() []int {
	var o []int
	for i := 0; i < 9; i++ {
		o = append(o, 36+i)
	}
	for i := 9; i < 36; i++ {
		o = append(o, i)
	}
	return append(o, 8, 7, 6, 5, 45)
}()

func (p *Player) hasInfiniteMaterials() bool { return p.gamemode == 1 }

// heldProjectile は ProjectileWeaponItem.getHeldProjectile(利き手でない手 → 主手)。
func (s *Server) heldProjectile(p *Player, pred func(stack) bool) int {
	for _, slot := range []int{45, 36 + p.held} {
		if st := p.inv[slot]; !st.empty() && pred(st) {
			return slot
		}
	}
	return -1
}

func isArrowStack(st stack) bool { return item.InTag("minecraft:arrows", st.id) }

func isArrowOrFirework(st stack) bool {
	return isArrowStack(st) || itemNames[st.id] == "minecraft:firework_rocket"
}

// getProjectile は Player.getProjectile(weapon)。見つけたスロット(-1 は無し、-2 は無限の素材の矢)と中身。
func (s *Server) getProjectile(p *Player, weapon stack) (int, stack) {
	var held, all func(stack) bool
	switch itemNames[weapon.id] {
	case "minecraft:bow":
		held, all = isArrowStack, isArrowStack
	case "minecraft:crossbow":
		held, all = isArrowOrFirework, isArrowStack
		all = isArrowOrFirework // CrossbowItem.getAllSupportedProjectiles は ARROW_OR_FIREWORK
	default:
		return -1, stack{}
	}
	if slot := s.heldProjectile(p, held); slot >= 0 {
		return slot, p.inv[slot]
	}
	for _, slot := range invIndexOrder {
		if st := p.inv[slot]; !st.empty() && all(st) {
			return slot, st
		}
	}
	if p.hasInfiniteMaterials() {
		return -2, stack{id: item.ID("minecraft:arrow"), n: 1}
	}
	return -1, stack{}
}

// ammoUse は EnchantmentHelper.processAmmoUse(無限: 矢(光る矢ではない)なら 0)。
func ammoUse(weapon, ammo stack, n int) int {
	if enchLevel(weapon.ench, "minecraft:infinity") > 0 && itemNames[ammo.id] == "minecraft:arrow" {
		return 0
	}
	return n
}

// projectileItem は draw で取り出した 1 発(無限の素材などで回収できないなら intangible)。
type projectileItem struct {
	st         stack
	intangible bool
}

// drawAmmo は ProjectileWeaponItem.draw(weapon, ammo, shooter)。マルチショットなら複数発。
func (s *Server) drawAmmo(p *Player, weapon stack, slot int, ammo stack) []projectileItem {
	if ammo.empty() {
		return nil
	}
	count := 1
	if lv := enchLevel(weapon.ench, "minecraft:multishot"); lv > 0 { // projectile_count: add linear(2, 2)
		count += int(linear(2, 2, lv))
	}
	var out []projectileItem
	for i := 0; i < count; i++ {
		extra := i > 0
		n := 0
		if !extra && !p.hasInfiniteMaterials() {
			n = ammoUse(weapon, ammo, 1)
		}
		if i == 0 && n > int(ammo.n) { // useAmmo: 足りなければ空
			continue
		}
		one := stack{id: ammo.id, n: 1, dmg: ammo.dmg, ench: ammo.ench}
		if n == 0 {
			out = append(out, projectileItem{one, true})
			continue
		}
		out = append(out, projectileItem{one, false})
		if slot >= 0 {
			p.inv[slot].n -= int32(n)
			if p.inv[slot].n <= 0 {
				p.inv[slot] = stack{}
			}
		}
	}
	return out
}

// newArrowFor は ArrowItem.createArrow(AbstractArrow(type, owner, level, ammo, weapon))。
func (s *Server) newArrowFor(p *Player, pi projectileItem, weapon stack, crit bool) *entity.Arrow {
	a := &entity.Arrow{Kind: entity.KindArrow, BaseDamage: 2.0, Owner: p.eid, OwnerUUID: p.uuid, OwnerPlayer: true, OwnerName: p.name}
	if itemNames[pi.st.id] == "minecraft:spectral_arrow" {
		a.Kind = entity.KindSpectralArrow
		a.Duration = 200 // SpectralArrow.DEFAULT_DURATION
	}
	a.PickupItem, a.PickupEnch, a.PickupDmg, a.PickupCount, a.PickupComp = itemNames[pi.st.id], pi.st.ench, pi.st.dmg, 1, pi.st.comp
	if pi.intangible {
		a.Pickup = entity.PickupCreativeOnly
	}
	a.X, a.Y, a.Z = p.x, p.y+float64(float32(p.eyeHeight()))-0.10000000149011612, p.z
	if a.Pickup == entity.PickupDisallowed { // setOwner(Player) → ALLOWED
		a.Pickup = entity.PickupAllowed
	}
	a.WeaponItem, a.WeaponEnch = itemNames[weapon.id], weapon.ench
	if lv := enchLevel(weapon.ench, "minecraft:piercing"); lv > 0 { // projectile_piercing: add linear(1, 1)
		a.PierceLevel = int8(linear(1, 1, lv))
	}
	a.Crit = crit
	return a
}

// shootFromRotation は Projectile.shootFromRotation(shooter, xRot, yRot, z, power, uncertainty)。
func (s *Server) shootFromRotation(a *entity.Arrow, p *Player, xRot, yRot, z, power, uncertainty float32) {
	f := -mob.Sin(float64(yRot*rad)) * mob.Cos(float64(xRot*rad))
	g := -mob.Sin(float64((xRot + z) * rad))
	h := mob.Cos(float64(yRot*rad)) * mob.Cos(float64(xRot*rad))
	s.projShoot(a, float64(f), float64(g), float64(h), power, uncertainty)
	k := p.knownMovement()
	vy := k[1]
	if p.onGround {
		vy = 0
	}
	a.VX, a.VY, a.VZ = a.VX+k[0], a.VY+vy, a.VZ+k[2]
}

func triWith(d float64) float64 { return d * (mrand.Float64() - mrand.Float64()) }

// projShoot は Projectile.shoot(x, y, z, power, uncertainty)。
func (s *Server) projShoot(a *entity.Arrow, x, y, z float64, power, uncertainty float32) {
	u := 0.0172275 * float64(uncertainty)
	v := vec{X: x, Y: y, Z: z}.Normalize()
	v = vec{X: v.X + triWith(u), Y: v.Y + triWith(u), Z: v.Z + triWith(u)}.Scale(float64(power))
	setVel(a, v)
	a.NeedsSync = true
	h := math.Sqrt(v.X*v.X + v.Z*v.Z)
	a.Yaw = float32(mob.Atan2(v.X, v.Z) * radDeg)
	a.Pitch = float32(mob.Atan2(v.Y, h) * radDeg)
	a.YawO, a.PitchO = a.Yaw, a.Pitch
}

// applyOnProjectileSpawned は EnchantmentHelper.onProjectileSpawned(炎: 100 秒燃える)。
func (s *Server) applyOnProjectileSpawned(a *entity.Arrow, weapon stack) {
	if enchLevel(weapon.ench, "minecraft:flame") > 0 {
		a.Fire = 2000 // igniteForSeconds(100.0F)
		a.NeedsSync = true
	}
}

// shootProjectiles は ProjectileWeaponItem.shoot(level, shooter, hand, weapon, projectiles, power, uncertainty, crit, target)。
func (s *Server) shootProjectiles(p *Player, weaponSlot int, projs []projectileItem, power, uncertainty float32, crit bool) {
	weapon := p.inv[weaponSlot]
	spread := float32(0)
	if lv := enchLevel(weapon.ench, "minecraft:multishot"); lv > 0 { // projectile_spread: add linear(10, 10)
		spread = float32(linear(10, 10, lv))
	}
	var step float32
	if len(projs) != 1 {
		step = 2 * spread / float32(len(projs)-1)
	}
	first := float32((len(projs)-1)%2) * step / 2
	sign := float32(1)
	for i, pi := range projs {
		if pi.st.empty() {
			continue
		}
		angle := first + sign*float32((i+1)/2)*step
		sign = -sign
		a := s.newArrowFor(p, pi, weapon, crit)
		s.shootFromRotation(a, p, p.pitch, p.yaw+angle, 0, power, uncertainty)
		s.spawnArrow(a)
		s.applyOnProjectileSpawned(a, weapon)
		s.hurtAndBreak(p, weaponSlot, 1) // getDurabilityUse(1)
		if p.inv[weaponSlot].empty() {
			break
		}
	}
}

// bowPower は BowItem.getPowerForTime(使った tick 数)。
func bowPower(ticks int) float32 {
	f := float32(ticks) / 20
	f = (f*f + f*2) / 3
	if f > 1 {
		f = 1
	}
	return f
}

// bowRelease は BowItem.releaseUsing(stack, level, player, remainingTime)。
func (s *Server) bowRelease(p *Player, slot int, remaining int) bool {
	weapon := p.inv[slot]
	aslot, ammo := s.getProjectile(p, weapon)
	if ammo.empty() {
		return false
	}
	f := bowPower(maxUseDuration - remaining)
	if float64(f) < 0.1 {
		return false
	}
	projs := s.drawAmmo(p, weapon, aslot, ammo)
	if len(projs) > 0 {
		s.shootProjectiles(p, slot, projs, f*3.0, 1.0, f == 1.0)
	}
	s.playSound("minecraft:entity.arrow.shoot", soundPlayers, p.x, p.y, p.z, 1, 1.0/(mrand.Float32()*0.4+1.2)+f*0.5)
	p.sendInventory()
	return true
}

// --- 使っている間の状態 ---

// knownMovement は Player.getKnownMovement(最後の移動パケットの差)。
func (p *Player) knownMovement() [3]float64 { return p.sv.known }

// syncUseFlags は LivingEntity の DATA_LIVING_ENTITY_FLAGS(1: 使用中、2: 利き手でない手、4: 回転攻撃)。
func (s *Server) syncUseFlags(p *Player) {
	var f int8
	if p.sv.useSlot >= 0 {
		f |= 1
		if p.sv.useSlot == 45 {
			f |= 2
		}
	}
	if p.sv.spinTicks > 0 {
		f |= 4
	}
	if f == p.sv.lastLiving {
		return
	}
	p.sv.lastLiving = f
	pk := proto.NewPacket(pEntityData)
	pk.VarInt(p.eid)
	pk.U8(8)
	pk.VarInt(0)
	pk.I8(f)
	pk.U8(0xff)
	s.broadcastJoined(pk.Frame())
}

// chargeItem は使い続けて離すと発動するアイテム(弓・弩・三叉槍)。
func chargeItem(name string) bool {
	return name == "minecraft:bow" || name == "minecraft:crossbow" || name == "minecraft:trident" || name == "minecraft:shield"
}

// useCharge は弓などの Item.use。使い始められたら true(handled)。
func (s *Server) useCharge(p *Player, slot int, st stack) (handled bool) {
	switch itemNames[st.id] {
	case "minecraft:bow":
		if _, ammo := s.getProjectile(p, st); !ammo.empty() || p.hasInfiniteMaterials() {
			p.sv.useSlot, p.sv.useLeft = slot, maxUseDuration
		}
		return true
	case "minecraft:crossbow":
		s.useCrossbow(p, slot, st)
		return true
	case "minecraft:trident":
		s.useTrident(p, slot, st)
		return true
	case "minecraft:shield": // Item.use: blocks_attacks があれば構える
		p.sv.useSlot, p.sv.useLeft = slot, maxUseDuration
		return true
	}
	return false
}

// releaseUse は LivingEntity.releaseUsingItem(離したとき)。
func (s *Server) releaseUse(p *Player) {
	sv := &p.sv
	if sv.useSlot < 0 {
		return
	}
	slot, left := sv.useSlot, sv.useLeft
	if sv.useSlot != 45 && sv.useSlot != 36+p.held {
		p.stopUsing()
		return
	}
	st := p.inv[slot]
	if st.empty() {
		p.stopUsing()
		return
	}
	switch itemNames[st.id] {
	case "minecraft:bow":
		s.bowRelease(p, slot, left)
	case "minecraft:crossbow":
		s.crossbowRelease(p, slot, left)
	case "minecraft:trident":
		s.tridentRelease(p, slot, left)
	}
	p.stopUsing()
}

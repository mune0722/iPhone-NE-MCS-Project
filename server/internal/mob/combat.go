package mob

import "math"

// DamageSource は DamageSource(ダメージの種類と、原因のエンティティ)。
type DamageSource struct {
	Type         string  // "minecraft:player_attack" など
	Attacker     int32   // 原因のエンティティ番号(0 なし)
	AttackerType string  // "minecraft:player" など
	Direct       int32   // 直接の原因(矢など。近接なら Attacker と同じ)
	HasPos       bool    // 発生源の位置(ノックバックの向きに使う)
	X, Y, Z      float64 // 発生源の位置
	Fire         bool    // 原因が火をつけた(ファイアアスペクト等)。ドロップを焼く
	Looting      int     // 攻撃者の主手の略奪レベル
	SmeltsLoot   bool    // 攻撃者の主手が smelts_loot(ファイアアスペクト)
	Projectile   bool    // 直接の原因が飛び道具(ノックバックの向きは飛び道具の速度)
	PVX, PVZ     float64 // 飛び道具の速度(水平)
}

func (d DamageSource) is(tag string) bool { return damageIs(tag, d.Type) }

// Sink はモブから世界・プレイヤーへの出力先(サーバーが実装する)。
type Sink interface {
	// DamageEvent は damage_event(ダメージを受けた演出)を送る。
	DamageEvent(m *Mob, src DamageSource)
	// EntityEvent は entity_event(3 は死亡、60 は消えるときの煙)。
	EntityEvent(m *Mob, ev int8)
	// Sound は音を鳴らす。
	Sound(m *Mob, name string, volume, pitch float32)
	// Died はドロップと経験値(LivingEntity.dropAllDeathLoot)。
	Died(m *Mob, src DamageSource)
}

// invulnerable は isInvulnerableTo(この 4 種は無敵ではない。無敵時間は別)。
func (m *Mob) invulnerableTo(src DamageSource) bool {
	if src.is("always_most_significant_fall") {
		return false
	}
	return false
}

// Hurt は Animal.hurtServer → LivingEntity.hurtServer。ダメージが入ったら true。
func (m *Mob) Hurt(src DamageSource, amount float32) bool {
	if m.invulnerableTo(src) {
		return false
	}
	m.resetLove() // Animal.hurtServer
	if m.IsDeadOrDying() {
		return false
	}
	m.NoActionTime = 0
	if amount < 0 {
		amount = 0
	}
	if math.IsNaN(float64(amount)) || math.IsInf(float64(amount), 0) {
		amount = math.MaxFloat32
	}
	hurt := true
	if float32(m.DamageCooldown) > 10 && !src.is("bypasses_cooldown") {
		if amount <= m.LastHurt {
			return false
		}
		m.actuallyHurt(src, amount-m.LastHurt)
		m.LastHurt = amount
		hurt = false
	} else {
		m.LastHurt = amount
		m.DamageCooldown = 20
		m.actuallyHurt(src, amount)
		m.HurtDuration = 10
		m.HurtTime = m.HurtDuration
	}
	if src.Attacker != 0 {
		m.LastHurtByMobID = src.Attacker
		m.LastHurtByMobTimestamp = m.TickCount
		if src.AttackerType == "minecraft:player" {
			m.LastHurtByPlayer = src.Attacker
			m.LastHurtByPlayerTime = 100
		}
	}
	if hurt {
		m.S.DamageEvent(m, src)
		if !src.is("no_impact") {
			m.SyncVelocity = true // markHurt(26.3 は syncVelocity だけ)
		}
		if !src.is("no_knockback") {
			m.dealDefaultKnockback(src)
		}
	}
	if m.IsDeadOrDying() {
		if hurt {
			m.playSound(m.deathSound(), 1, m.soundPitch())
		}
		m.Die(src)
	} else if hurt {
		m.playSound(m.hurtSound(), 1, m.soundPitch())
	}
	m.LastDamageSource = src.Type
	m.LastDamageStamp = m.W.GameTime()
	return true
}

// ItemArmor は防具のアイテムの armor と armor_toughness(サーバーが設定する)。
var ItemArmor func(item string) (armor, toughness float64)

func (m *Mob) actuallyHurt(src DamageSource, amount float32) {
	// 防具の軽減(CombatRules.getDamageAfterAbsorb。bypasses_armor は除く)。装備の防具値・魔法・吸収はまだない
	armor, tough := float64(m.T.Armor), 0.0
	if ItemArmor != nil { // 着けている防具の armor・armor_toughness(足・脚・胴・頭の欄)
		for sl := 2; sl <= 5; sl++ {
			if n := m.Equip[sl]; n != "" {
				a, t := ItemArmor(n)
				armor += a
				tough += t
			}
		}
	}
	if armor > 0 && !src.is("bypasses_armor") {
		f := float32(2.0 + tough/4.0)
		g := ClampF(float32(armor)-amount/f, float32(armor)*0.2, 20)
		amount *= 1.0 - g/25.0
	}
	if amount != 0 {
		m.Health -= amount
	}
	m.Health = ClampF(m.Health, 0, m.MaxHealthF()) // setHealth は Mth.clamp(health, 0, max_health)
}

// dealDefaultKnockback は LivingEntity.dealDefaultKnockback(0.4F、発生源の位置から押される)。
func (m *Mob) dealDefaultKnockback(src DamageSource) {
	var dx, dz float64
	if src.Projectile { // Projectile.calculateHorizontalHurtKnockbackDirection: 速度の逆向きが攻撃者の側
		dx, dz = -src.PVX, -src.PVZ
	} else if src.HasPos {
		dx, dz = src.X-m.X, src.Z-m.Z
	}
	m.Knockback(0.4, dx, dz)
}

// Knockback は LivingEntity.knockback(strength, dx, dz)。(dx,dz) は攻撃者の側に向かうベクトル。
func (m *Mob) Knockback(strength float64, dx, dz float64) {
	strength *= 1.0 - m.KnockbackResist // minecraft:knockback_resistance
	if strength <= 0 {
		return
	}
	m.NeedsSync = true // 26.3 の knockback は needsSync だけ
	for dx*dx+dz*dz < 9.999999747378752e-6 {
		dx = (m.R.NextDouble() - m.R.NextDouble()) * 0.01
		dz = (m.R.NextDouble() - m.R.NextDouble()) * 0.01
	}
	v := Vec3{dx, 0, dz}.Normalize().Scale(strength)
	m.VX = m.VX/2.0 - v.X
	if m.OnGround {
		m.VY = math.Min(0.4, m.VY/2.0+strength)
	}
	m.VZ = m.VZ/2.0 - v.Z
}

// Die は LivingEntity.die(死亡: ドロップと経験値、死亡アニメーションの開始)。
func (m *Mob) Die(src DamageSource) {
	if m.Removed || m.Dead {
		return
	}
	m.Dead = true
	m.S.Died(m, src)
	m.S.EntityEvent(m, 3)
}

// tickDeath は LivingEntity.tickDeath(20 tick たったら煙を出して消える)。
func (m *Mob) tickDeath() {
	m.DeathTime++
	if m.DeathTime >= 20 && !m.Removed {
		m.S.EntityEvent(m, 60)
		m.Removed = true
	}
}

// causeFall は LivingEntity.causeFallDamage(落下ダメージ。鶏は受けない)。
func (m *Mob) causeFall(dist float64, mult float32, damageType string) bool {
	if m.T == Chicken {
		return false
	}
	if damageType == "" {
		damageType = "minecraft:fall"
	}
	d := m.calculateFallDamage(dist, mult)
	if d > 0 {
		name := "minecraft:entity.generic.small_fall"
		if d > 4 {
			name = "minecraft:entity.generic.big_fall"
		}
		m.playSound(name, 1, 1)
		m.Hurt(DamageSource{Type: damageType}, float32(d))
		return true
	}
	return false
}

// calculateFallDamage は LivingEntity.calculateFallDamage(floor((fallDistance - safe_fall_distance) × 係数 × fall_damage_multiplier))。
func (m *Mob) calculateFallDamage(dist float64, mult float32) int {
	return Floor((dist + 1.0e-6 - 3.0) * float64(mult) * 1.0)
}

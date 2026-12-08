package mob

// 燃える状態(Entity.remainingFireTicks・共有フラグ 0x01)と、日光で燃える敵対モブ(Mob.burnUndead / isSunBurnTick)。26.3 の javap の通り。
// 要確認: 火のブロック・焚き火・溶岩以外の着火(FIRE_IGNITE の InsideBlockEffect)は未対応。水・雨で消える音は Entity.move の
// 周りの処理(周りに火がないとき)を、水・雨に触れているときだけで近似した。

// Environment は World が実装すると、天気・昼夜が分かる。
type Environment interface {
	// MonstersBurn は環境属性 gameplay/monsters_burn(day タイムラインの 23460〜12542 の間)。
	MonstersBurn() bool
	// CanSeeSky は Level.canSeeSky(WORLD_SURFACE の高さ <= y)。
	CanSeeSky(x, y, z int) bool
	// IsBrightOutside は Level.isBrightOutside(skyDarken < 4)。
	IsBrightOutside() bool
	// IsRainingAt は Level.isRainingAt。
	IsRainingAt(x, y, z int) bool
}

func (m *Mob) env() Environment {
	e, _ := m.W.(Environment)
	return e
}

// IsOnFire は Entity.isOnFire(サーバー側は remainingFireTicks > 0)。
func (m *Mob) IsOnFire() bool { return !m.T.FireImmune && m.RemainingFire > 0 }

// IgniteForTicks は Entity.igniteForTicks。
func (m *Mob) IgniteForTicks(n int) {
	if m.RemainingFire < n {
		m.RemainingFire = n
	}
}

// IgniteForSeconds は Entity.igniteForSeconds(Mth.floor(秒 × 20))。
func (m *Mob) IgniteForSeconds(f float32) { m.IgniteForTicks(Floor(float64(f * 20))) }

// ClearFire は Entity.clearFire。
func (m *Mob) ClearFire() {
	if m.RemainingFire > 0 {
		m.RemainingFire = 0
	}
}

// lightLevelDependentMagicValue は Entity.getLightLevelDependentMagicValue(目の位置の明るさの曲線)。
func (m *Mob) lightLevelDependentMagicValue() float32 {
	x, y, z := Floor(m.X), Floor(m.EyeY()), Floor(m.Z)
	if !loadedAt(m.W, x, y, z) {
		return 0
	}
	return m.pathfindingCostFromLightLevels(x, y, z) + 0.5
}

// isInRain は Entity.isInRain(足元か頭の上のブロックで雨が降っている)。
func (m *Mob) isInRain() bool {
	e := m.env()
	if e == nil {
		return false
	}
	return e.IsRainingAt(Floor(m.X), Floor(m.Y), Floor(m.Z)) || e.IsRainingAt(Floor(m.X), Floor(m.box.MaxY), Floor(m.Z))
}

// isInWaterOrRain は Entity.isInWaterOrRain。
func (m *Mob) isInWaterOrRain() bool { return m.IsInWater() || m.isInRain() }

// isSunBurnTick は Mob.isSunBurnTick。
func (m *Mob) isSunBurnTick() bool {
	e := m.env()
	if e == nil || !e.MonstersBurn() {
		return false
	}
	br := m.lightLevelDependentMagicValue()
	wet := m.isInWaterOrRain() // 粉雪はまだない
	if br > 0.5 && m.nextFloat()*30.0 < (br-0.4)*2.0 && !wet && e.CanSeeSky(Floor(m.X), Floor(m.EyeY()), Floor(m.Z)) {
		return true
	}
	return false
}

// burnUndead は Mob.burnUndead(日光で燃える。頭の装備があれば耐久が減る代わりに燃えない)。
func (m *Mob) burnUndead() {
	if !m.IsAlive() || !m.isSunBurnTick() {
		return
	}
	if m.Equip[5] != "" { // sunProtectionSlot = HEAD(耐久の減りは今は無視。装備に耐久値はまだない)
		if m.nextInt(2) == 0 { // hurtAndBreak(nextInt(2), ...) の乱数だけ
		}
		return
	}
	m.IgniteForSeconds(8.0)
}

// burnsInDaylight は entity_type タグ burn_in_daylight。
func (m *Mob) burnsInDaylight() bool { return m.T.BurnInDaylight }

// fireTick は Entity.baseTick の火の部分(水・雨に触れたら消える、燃えている間は 20 tick ごとに on_fire 1 ダメージ)。
func (m *Mob) fireTick() {
	if m.IsInLava() && !m.T.FireImmune { // 溶岩の InsideBlockEffect(15 秒燃え、4 ダメージ)
		m.IgniteForSeconds(15)
		if m.Hurt(DamageSource{Type: "minecraft:lava"}, 4) {
			m.playSound("minecraft:entity.generic.burn", 0.4, 2.0+m.nextFloat()*0.4)
		}
	}
	if m.RemainingFire > 0 {
		if m.T.FireImmune {
			m.ClearFire()
		} else {
			if m.RemainingFire%20 == 0 && !m.IsInLava() {
				m.Hurt(DamageSource{Type: "minecraft:on_fire"}, 1.0)
			}
			m.RemainingFire--
		}
	}
	if m.IsInLava() {
		m.FallDistance *= 0.5
	}
	if m.isInWaterOrRain() && m.IsOnFire() && !m.IsInLava() { // Entity.move: 火が消える
		m.playSound("minecraft:entity.generic.extinguish_fire", 0.7, 1.6+(m.nextFloat()-m.nextFloat())*0.4)
		m.ClearFire()
	}
}

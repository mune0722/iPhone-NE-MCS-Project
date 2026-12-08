package mob

import "math"

// 敵対モブ(ゾンビ・スケルトン・クリーパー・クモ)。寸法・属性・goal は 26.3 の javap で読んだ値。
var (
	Zombie = &Type{Name: "minecraft:zombie", ID: 154, Width: 0.6, Height: 1.95, EyeHeight: 1.74, BabyWidth: 0.3, BabyHeight: 0.975, BabyEye: 0.93,
		MaxHealth: 20, Speed: 0.23000000417232513, TrackRange: 8, Interval: 3, Cat: CatMonster, AttackDamage: 3, FollowRange: 35, Armor: 2, XP: 5, BurnInDaylight: true}
	Skeleton = &Type{Name: "minecraft:skeleton", ID: 118, Width: 0.6, Height: 1.99, EyeHeight: 1.74,
		MaxHealth: 20, Speed: 0.25, TrackRange: 8, Interval: 3, Cat: CatMonster, AttackDamage: 2, XP: 5, BurnInDaylight: true}
	Creeper = &Type{Name: "minecraft:creeper", ID: 32, Width: 0.6, Height: 1.7, EyeHeight: float32(1.7 * 0.85),
		MaxHealth: 20, Speed: 0.25, TrackRange: 8, Interval: 3, Cat: CatMonster, AttackDamage: 2, XP: 5}
	Spider = &Type{Name: "minecraft:spider", ID: 127, Width: 1.4, Height: 0.9, EyeHeight: 0.65,
		MaxHealth: 16, Speed: 0.30000001192092896, TrackRange: 8, Interval: 3, Cat: CatMonster, AttackDamage: 2, XP: 5}
)

func init() {
	for _, t := range []*Type{Zombie, Skeleton, Creeper, Spider} {
		Types[t.Name] = t
	}
}

// 同期するデータの番号(Entity・LivingEntity は共通)。
const (
	DataLivingFlags = 8  // byte(1: 使用中、2: 副手)
	DataZombieBaby  = 16 // bool(Zombie)
	DataZombieType  = 17 // int
	DataZombieConv  = 18 // bool
	DataSkelConv    = 16 // bool(Skeleton の凍結変換)
	DataSwellDir    = 16 // int(Creeper)
	DataPowered     = 17 // bool
	DataIgnited     = 18 // bool
	DataSpiderFlags = 16 // byte(1: 登っている)
)

// CreeperData はクリーパーの状態(Creeper.swell など)。
type CreeperData struct {
	OldSwell, Swell, MaxSwell int
	Radius                    int
	Dir                       int
	Powered, Ignited          bool
}

// SkeletonData はスケルトンの goal。
type SkeletonData struct {
	Bow   *RangedBowAttackGoal
	Melee *MeleeAttackGoal
}

// SpiderData は壁を登っているか。
type SpiderData struct{ Climbing bool }

// ZombieData は壊せるドアなどの情報。
type ZombieData struct {
	CanBreakDoors bool
	Attack        *MeleeAttackGoal
	Raise         int
}

// PlayerCombat は Sink が実装すると、敵対モブがプレイヤーに手を出せる。
type PlayerCombat interface {
	AttackPlayer(m *Mob, playerID int32, damage float32) bool
	ShootArrow(m *Mob, target PlayerInfo, power float32)
	Explode(m *Mob, radius float32)
	Swing(m *Mob)
	IgnitePlayer(m *Mob, playerID int32, ticks int)
}

func (m *Mob) combat() PlayerCombat {
	c, _ := m.S.(PlayerCombat)
	return c
}

// SwingArm は Mob.swing(主手。アニメ用のパケットを送る)。
func (m *Mob) SwingArm() {
	if c := m.combat(); c != nil {
		c.Swing(m)
	}
}

// AttackDamageValue は minecraft:attack_damage(基準 + 主手の武器の ADD_VALUE)。
func (m *Mob) AttackDamageValue() float64 {
	v := m.T.AttackDamage
	if w, ok := WeaponOf(m.Equip[0]); ok && m.Equip[0] != "" {
		v += w.Damage
	}
	return v
}

// doHurtTargetPlayer は Mob.doHurtTarget(プレイヤー相手)。
func (m *Mob) doHurtTargetPlayer(t PlayerInfo) bool {
	if m.T == Creeper {
		return true // Creeper.doHurtTarget は何もしないで true
	}
	c := m.combat()
	if c == nil {
		return false
	}
	if !c.AttackPlayer(m, t.ID, float32(m.AttackDamageValue())) {
		return false
	}
	if m.T == Zombie && m.Equip[0] == "" && m.IsOnFire() { // Zombie.doHurtTarget: 燃えているゾンビは相手も燃やす
		f := m.localDifficultyEffective()
		if m.nextFloat() < f*0.3 {
			c.IgnitePlayer(m, t.ID, int(2*int(f))*20)
		}
	}
	return true
}

// localDifficultyEffective は DifficultyInstance.getEffectiveDifficulty(サーバーが LocalDifficulty を実装すれば使う)。
func (m *Mob) localDifficultyEffective() float32 {
	if d, ok := m.W.(interface{ EffectiveDifficulty(x, z int) float32 }); ok {
		return d.EffectiveDifficulty(Floor(m.X), Floor(m.Z))
	}
	return float32(m.Difficulty)
}

// initHostile は敵対モブの goal・データ(Monster のコンストラクタ + registerGoals)。
func (m *Mob) initHostile() {
	g, tg := m.Goals, m.Targets
	m.Data.Define(DataLivingFlags, SerByte, int8(0))
	switch m.T {
	case Zombie:
		zd := &ZombieData{}
		m.Kind = zd
		m.Data.Define(DataZombieBaby, SerBool, false)
		m.Data.Define(DataZombieType, SerInt, int32(0))
		m.Data.Define(DataZombieConv, SerBool, false)
		g.Add(0, NewFloatGoal(m))
		g.Add(8, NewLookAtPlayerGoal(m, 8.0))
		g.Add(8, NewRandomLookAroundGoal(m))
		za := NewMeleeAttackGoal(m, 1.0, false)
		zd.Attack = za
		za.onStart = func() { zd.Raise = 0 }
		za.onStop = func() { m.SetAggressive(false) }
		za.onTick = func() { // ZombieAttackGoal.tick
			zd.Raise++
			m.SetAggressive(zd.Raise >= 5 && za.TicksUntilNextAttack() < za.AttackInterval()/2)
		}
		g.Add(3, za)
		g.Add(7, NewWaterAvoidingRandomStrollGoal(m, 1.0, 0.001))
		tg.Add(1, NewHurtByTargetGoal(m, true))
		tg.Add(2, NewNearestAttackablePlayerGoal(m, true))
	case Skeleton:
		sd := &SkeletonData{}
		m.Kind = sd
		m.Data.Define(DataSkelConv, SerBool, false)
		g.Add(2, NewRestrictSunGoal(m))
		g.Add(3, NewFleeSunGoal(m, 1.0))
		g.Add(5, NewWaterAvoidingRandomStrollGoal(m, 1.0, 0.001))
		g.Add(6, NewLookAtPlayerGoal(m, 8.0))
		g.Add(6, NewRandomLookAroundGoal(m))
		tg.Add(1, NewHurtByTargetGoal(m, false))
		tg.Add(2, NewNearestAttackablePlayerGoal(m, true))
		sd.Bow = NewRangedBowAttackGoal(m, 1.0, 20, 15.0)
		sd.Melee = NewMeleeAttackGoal(m, 1.2, false)
		sd.Melee.onStop = func() {}
		m.Equip[0] = "minecraft:bow" // populateDefaultEquipmentSlots
		m.EquipDirty[0] = true
		m.ReassessWeaponGoal()
	case Creeper:
		m.Kind = &CreeperData{Dir: -1, MaxSwell: 30, Radius: 3}
		m.Data.Define(DataSwellDir, SerInt, int32(-1))
		m.Data.Define(DataPowered, SerBool, false)
		m.Data.Define(DataIgnited, SerBool, false)
		g.Add(1, NewFloatGoal(m))
		g.Add(2, NewSwellGoal(m))
		g.Add(4, NewMeleeAttackGoal(m, 1.0, false))
		g.Add(5, NewWaterAvoidingRandomStrollGoal(m, 0.8, 0.001))
		g.Add(6, NewLookAtPlayerGoal(m, 8.0))
		g.Add(6, NewRandomLookAroundGoal(m))
		tg.Add(1, NewNearestAttackablePlayerGoal(m, true))
		tg.Add(2, NewHurtByTargetGoal(m, false))
	case Spider:
		m.Kind = &SpiderData{}
		m.Data.Define(DataSpiderFlags, SerByte, int8(0))
		g.Add(1, NewFloatGoal(m))
		g.Add(3, NewLeapAtTargetGoal(m, 0.4))
		sa := NewMeleeAttackGoal(m, 1.0, true)
		sa.extraCanUse = func() bool { return true }
		sa.extraContinue = func() bool { // SpiderAttackGoal.canContinueToUse: 明るいと 1% で諦める
			if m.lightLevelDependentMagicValue() >= 0.5 && m.nextInt(100) == 0 {
				m.SetTarget(0)
				return false
			}
			return true
		}
		sa.attackReachSqr = func(p PlayerInfo) float64 { return 4.0 + float64(p.Box.MaxX-p.Box.MinX) } // getAttackReachSqr
		g.Add(4, sa)
		g.Add(5, NewWaterAvoidingRandomStrollGoal(m, 0.8, 0.001))
		g.Add(6, NewLookAtPlayerGoal(m, 8.0))
		g.Add(6, NewRandomLookAroundGoal(m))
		tg.Add(1, NewHurtByTargetGoal(m, false))
		st := NewNearestAttackablePlayerGoal(m, true)
		st.extraCanUse = func() bool { return m.lightLevelDependentMagicValue() < 0.5 } // SpiderTargetGoal.canUse
		tg.Add(2, st)
	}
}

// ReassessWeaponGoal は AbstractSkeleton.reassessWeaponGoal(弓なら弓の goal、そうでなければ近接)。
func (m *Mob) ReassessWeaponGoal() {
	sd, ok := m.Kind.(*SkeletonData)
	if !ok {
		return
	}
	m.Goals.Remove(sd.Melee)
	m.Goals.Remove(sd.Bow)
	if m.Equip[0] == "minecraft:bow" {
		interval := 20
		if m.Difficulty != 3 {
			interval = 40
		}
		sd.Bow.attackIntervalMin = interval
		m.Goals.Add(4, sd.Bow)
	} else {
		m.Goals.Add(4, sd.Melee)
	}
}

// updateHostileData は同期データのうち種類ごとの分と、全モブ共通の「燃えている」フラグ。
func (m *Mob) updateHostileData() {
	var fl int8
	if m.IsOnFire() {
		fl |= 1
	}
	if m.Data.Vals[DataFlags].Ser == SerByte {
		m.Data.Set(DataFlags, SerByte, fl)
	}
	mf, _ := m.Data.Get(DataMobFlags).(int8)
	if m.Aggressive {
		mf |= 4
	} else {
		mf &^= 4
	}
	m.Data.Set(DataMobFlags, SerByte, mf)
	if m.T.Cat != CatMonster {
		return
	}
	var lf int8
	if m.UsingItem {
		lf |= 1
	}
	m.Data.Set(DataLivingFlags, SerByte, lf)
	switch k := m.Kind.(type) {
	case *ZombieData:
		m.Data.Set(DataZombieBaby, SerBool, m.ZombieBaby)
	case *CreeperData:
		m.Data.Set(DataSwellDir, SerInt, int32(k.Dir))
		m.Data.Set(DataPowered, SerBool, k.Powered)
		m.Data.Set(DataIgnited, SerBool, k.Ignited)
	case *SpiderData:
		var v int8
		if k.Climbing {
			v = 1
		}
		m.Data.Set(DataSpiderFlags, SerByte, v)
	}
}

// SetZombieBaby は Zombie.setBaby(寸法と速度の修飾子が変わる)。
func (m *Mob) SetZombieBaby(b bool) {
	m.ZombieBaby = b
	if b {
		m.SetDimensions(m.T.BabyWidth, m.T.BabyHeight, m.T.BabyEye)
	} else {
		m.SetDimensions(m.T.Width, m.T.Height, m.T.EyeHeight)
	}
}

// 以降は種類ごとの毎 tick の処理。

// hostileTick は Mob.tick のあとの、種類ごとの処理(クリーパーの膨らみ・クモの登り)。
func (m *Mob) hostileTickBefore() {
	if k, ok := m.Kind.(*CreeperData); ok && m.IsAlive() { // Creeper.tick(super.tick の前)
		k.OldSwell = k.Swell
		if k.Ignited {
			k.Dir = 1
		}
		if k.Dir > 0 && k.Swell == 0 {
			m.playSound("minecraft:entity.creeper.primed", 1.0, 0.5)
		}
		k.Swell += k.Dir
		if k.Swell < 0 {
			k.Swell = 0
		}
		if k.Swell >= k.MaxSwell {
			k.Swell = k.MaxSwell
			m.explodeCreeper()
		}
	}
}

func (m *Mob) explodeCreeper() {
	k := m.Kind.(*CreeperData)
	f := float32(1)
	if k.Powered {
		f = 2
	}
	if c := m.combat(); c != nil {
		c.Explode(m, float32(k.Radius)*f)
	}
	m.Dead = true
	m.Removed = true // discard
}

// spiderTick は Spider.tick(登っているか = 水平に当たっている)。
func (m *Mob) spiderTick() {
	if k, ok := m.Kind.(*SpiderData); ok {
		k.Climbing = m.HorizontalCollision
	}
}

var _ = math.Pi

// hostileSounds は敵対モブの音(ambient, death, eat, hurt, step。Sounds の並びは sounds_gen.go と同じ)。
var hostileSounds = map[string]Sounds{
	"minecraft:zombie":   {Ambient: "minecraft:entity.zombie.ambient", Death: "minecraft:entity.zombie.death", Hurt: "minecraft:entity.zombie.hurt", Step: "minecraft:entity.zombie.step"},
	"minecraft:skeleton": {Ambient: "minecraft:entity.skeleton.ambient", Death: "minecraft:entity.skeleton.death", Hurt: "minecraft:entity.skeleton.hurt", Step: "minecraft:entity.skeleton.step"},
	"minecraft:creeper":  {Death: "minecraft:entity.creeper.death", Hurt: "minecraft:entity.creeper.hurt"},
	"minecraft:spider":   {Ambient: "minecraft:entity.spider.ambient", Death: "minecraft:entity.spider.death", Hurt: "minecraft:entity.spider.hurt", Step: "minecraft:entity.spider.step"},
}

// updateNoActionTime は Monster.updateNoActionTime(明るいと 2 余計に進む)。
func (m *Mob) updateNoActionTime() {
	if m.T.Cat == CatMonster && m.lightLevelDependentMagicValue() > 0.5 {
		m.NoActionTime += 2
	}
}

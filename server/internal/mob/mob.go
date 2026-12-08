package mob

import (
	"math"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

// 種類ごとの定数(tools の MobDump / Attr で 26.3 のクラスから取った値)。
var (
	Pig     = &Type{Name: "minecraft:pig", ID: 101, Width: 0.9, Height: 0.9, EyeHeight: 0.765, BabyWidth: 0.45, BabyHeight: 0.45, BabyEye: 0.40625, MaxHealth: 10, Speed: 0.25, TrackRange: 10, Interval: 3, Cat: CatCreature}
	Cow     = &Type{Name: "minecraft:cow", ID: 30, Width: 0.9, Height: 1.4, EyeHeight: 1.3, BabyWidth: 0.45, BabyHeight: 0.7, BabyEye: 0.69, MaxHealth: 10, Speed: 0.2, TrackRange: 10, Interval: 3, Cat: CatCreature}
	Sheep   = &Type{Name: "minecraft:sheep", ID: 114, Width: 0.9, Height: 1.3, EyeHeight: 1.235, BabyWidth: 0.45, BabyHeight: 0.65, BabyEye: 0.65625, MaxHealth: 8, Speed: 0.23, TrackRange: 10, Interval: 3, Cat: CatCreature}
	Chicken = &Type{Name: "minecraft:chicken", ID: 26, Width: 0.4, Height: 0.7, EyeHeight: 0.644, BabyWidth: 0.3, BabyHeight: 0.4, BabyEye: 0.28125, MaxHealth: 4, Speed: 0.25, TrackRange: 10, Interval: 3, Cat: CatCreature}
)

// Types は名前から種類を引く。
var Types = map[string]*Type{Pig.Name: Pig, Cow.Name: Cow, Sheep.Name: Sheep, Chicken.Name: Chicken}

// SoundSink はモブが鳴らす音を受け取る(サーバーが実体を持つ)。
type Events interface {
	Sound(m *Mob, name string, volume, pitch float32)
}

// New は動物を 1 匹作る(位置は SetPos で決める)。seed は乱数の種。
func New(t *Type, w World, id int32, seed int64) *Mob {
	m := &Mob{T: t, ID: id, W: w, R: rng.NewLegacy(seed)}
	m.Health = float32(t.MaxHealth)
	m.AirSupply = 300
	m.FirstTick = true
	m.Dims = [3]float32{t.Width, t.Height, t.EyeHeight}
	m.Move = newMoveControl(m)
	m.Look = newLookControl(m)
	m.Jump = newJumpControl(m)
	m.Body = &BodyRotation{m: m}
	m.Sensing = &Sensing{m: m}
	m.Goals = newGoalSelector()
	m.Targets = newGoalSelector()
	m.Nav = newNavigation(m)
	m.Difficulty = 2
	m.NextStep = 1 // Entity のコンストラクタの nextStep() = (int)moveDist + 1
	for i := 0; i < 16; i++ {
		m.UUID[i] = byte(m.R.NextInt())
	}
	m.UUID[6] = m.UUID[6]&0x0f | 0x40
	m.UUID[8] = m.UUID[8]&0x3f | 0x80
	m.defineData()
	m.initKind()
	m.SetPos(0, 0, 0)
	return m
}

// AttrSpeed は minecraft:movement_speed の現在値(基準値に走りの修飾子を足したもの)。
func (m *Mob) AttrSpeed() float64 {
	v := m.T.Speed
	if m.ZombieBaby {
		v *= 1.5 // Zombie.SPEED_MODIFIER_BABY(0.5, ADD_MULTIPLIED_BASE)
	}
	if m.Sprinting {
		v *= 1.3 // SPEED_MODIFIER_SPRINTING(0.3, ADD_MULTIPLIED_TOTAL)
	}
	return v
}

// SetSpeed は Mob.setSpeed(speed と zza を同時に決める)。
func (m *Mob) SetSpeed(f float32) {
	m.Speed = f
	m.ZZA = f
}

// SetSprinting は LivingEntity.setSprinting。
func (m *Mob) SetSprinting(v bool) { m.Sprinting = v }

func (m *Mob) HeadRotSpeed() int { return 10 }
func (m *Mob) MaxHeadXRot() int  { return 40 }
func (m *Mob) MaxHeadYRot() int  { return 75 }

// SetYaw は Entity.setYRot(波を 0〜360 の外に出さない)。
func (m *Mob) SetYaw(y float32) { m.Yaw = y }

// SetYawPitch は Entity.setRot。
func (m *Mob) SetYawPitch(y, p float32) { m.Yaw, m.Pitch = y, p }

// MaxHealthF は max_health。
func (m *Mob) MaxHealthF() float32 { return float32(m.T.MaxHealth) }

// Distance は Entity.distanceToSqr(other)。
func (m *Mob) DistanceToSqr(x, y, z float64) float64 {
	dx, dy, dz := m.X-x, m.Y-y, m.Z-z
	return dx*dx + dy*dy + dz*dz
}

// Tick は Mob.tick(LivingEntity.tick → Entity.tick を含む)。サーバーの tick から毎回呼ぶ。
func (m *Mob) Tick() {
	if m.Removed {
		return
	}
	m.checkDespawn() // ServerLevel の entity ループは tick の前に checkDespawn を呼ぶ
	if m.Removed {
		return
	}
	m.hostileTickBefore() // Creeper.tick は super.tick の前に膨らむ
	if m.Removed {
		return
	}
	m.TickCount++
	// Entity.baseTick
	m.OldX, m.OldY, m.OldZ = m.X, m.Y, m.Z
	m.OldYaw, m.OldPitch = m.Yaw, m.Pitch
	m.updateInWater()
	m.updateEyeInFluid()
	m.fireTick()
	m.FirstTick = false
	// LivingEntity.baseTick
	m.baseTickLiving()
	m.ambientSoundTick()
	if !m.Removed {
		if m.UsingItem {
			m.TicksUsingItem++
		}
		m.updateNoActionTime() // Monster.aiStep
		m.AiStep(m.serverAiStep)
		if m.T.Cat == CatCreature {
			m.animalAiStep()
			m.chickenAiStep()
		}
		if m.T.BurnInDaylight { // Mob.aiStep の burnUndead
			m.burnUndead()
		}
		m.spiderTick()
	}
	m.Body.ClientTick()
	m.OldYaw = wrapBack(m.OldYaw, m.Yaw)
}

// wrapBack は yRotO の範囲合わせ(-180〜180 に収める。LivingEntity.tick の rangeChecks)。
func wrapBack(old, cur float32) float32 {
	for cur-old < -180 {
		old -= 360
	}
	for cur-old >= 180 {
		old += 360
	}
	return old
}

func (m *Mob) baseTickLiving() {
	if m.IsAlive() {
		if m.EyeInWater {
			m.AirSupply--
			if m.AirSupply == -20 {
				m.AirSupply = 0
				m.Hurt(DamageSource{Type: "minecraft:drown"}, 2)
			}
		} else if m.AirSupply < 300 {
			m.AirSupply = min(m.AirSupply+4, 300)
		}
	}
	if m.HurtTime > 0 {
		m.HurtTime--
	}
	if m.DamageCooldown > 0 {
		m.DamageCooldown--
	}
	if m.IsDeadOrDying() {
		m.tickDeath()
	}
	if m.LastHurtByPlayerTime > 0 {
		m.LastHurtByPlayerTime--
	} else {
		m.LastHurtByPlayer = 0
	}
	if m.Y < -64-64 && !m.Removed { // 世界の下(Entity.onBelowWorld: out_of_world 4 ダメージ)
		m.Hurt(DamageSource{Type: "minecraft:out_of_world"}, 4)
	}
}

// serverAiStep は Mob.serverAiStep。
func (m *Mob) serverAiStep() {
	m.NoActionTime++
	m.Sensing.Tick()
	if (m.TickCount+int(m.ID))%2 != 0 && m.TickCount > 1 {
		m.Targets.TickRunning(false)
		m.Goals.TickRunning(false)
	} else {
		m.Targets.Tick()
		m.Goals.Tick()
	}
	m.Nav.Tick()
	m.customServerAiStep()
	m.Move.Tick()
	m.Look.Tick()
	m.Jump.Tick()
}

// Rand は乱数。
func (m *Mob) nextFloat() float32 { return m.R.NextFloat() }

func (m *Mob) nextInt(n int) int { return int(m.R.NextIntN(int32(n))) }

// wasteTime はテスト用。
func (m *Mob) horizontalDistance(x, z float64) float64 { return math.Hypot(m.X-x, m.Z-z) }

// checkDespawn は Mob.checkDespawn(26.3 の javap の通り)。
func (m *Mob) checkDespawn() {
	if m.Difficulty == 0 && m.T.Cat == CatMonster { // 平和: 平和で許されない種類は消える
		m.Removed = true
		return
	}
	if m.Persistent {
		m.NoActionTime = 0
		return
	}
	best := -1.0
	for _, p := range m.players() { // Level.getNearestPlayer(entity, -1)(観戦者は除く)
		if p.Spectator {
			continue
		}
		if d := m.DistanceToSqr(p.X, p.Y, p.Z); best < 0 || d < best {
			best = d
		}
	}
	if best < 0 {
		return
	}
	d := best
	inst := m.T.Cat.DespawnDistance()
	if d > float64(inst*inst) && m.RemoveWhenFarAway(d) {
		m.Removed = true
	}
	no := m.T.Cat.NoDespawnDistance()
	if m.NoActionTime > 600 && m.nextInt(800) == 0 && d > float64(no*no) && m.RemoveWhenFarAway(d) {
		m.Removed = true
	} else if d < float64(no*no) {
		m.NoActionTime = 0
	}
}

package mob

// このファイルは Animal / AgeableMob の状態(年齢・恋・繁殖)。26.3 の javap で読んで合わせた。

// --- 世界に頼む操作(サーバーが実装すると使える。実装がなければ何も起きない) ---

// MobSource は World が実装すると周りのモブを探せる(Level.getEntitiesOfClass)。ID の小さい順。
type MobSource interface {
	MobsIn(b AABB) []*Mob
}

// ChildSpawner は World が実装すると子どもを世界に加えられる(ServerLevel.addFreshEntity)。
type ChildSpawner interface {
	AddChild(t *Type, x, y, z float64) *Mob
}

// RuleSource は World が実装するとゲームルールが読める。
type RuleSource interface {
	GameRule(name string) bool
}

// OrbSpawner は World が実装すると経験値オーブを出せる。
type OrbSpawner interface {
	SpawnXP(x, y, z float64, v int)
}

// ParticleSender は Sink が実装すると ServerLevel.sendParticles ができる。
type ParticleSender interface {
	SendParticle(name string, x, y, z float64, count int, dx, dy, dz, speed float64)
}

// BlockEditor は World が実装するとモブがブロックを変えられる(Level.setBlock / destroyBlock / levelEvent)。
type BlockEditor interface {
	SetBlockState(x, y, z int, state uint16)
	DestroyBlock(x, y, z int, drop bool)
	LevelEvent(ev int32, x, y, z int, data int32)
}

func (m *Mob) gameRule(name string, def bool) bool {
	if r, ok := m.W.(RuleSource); ok {
		return r.GameRule(name)
	}
	return def
}

func (m *Mob) mobsIn(b AABB) []*Mob {
	if s, ok := m.W.(MobSource); ok {
		return s.MobsIn(b)
	}
	return nil
}

func (m *Mob) sendParticle(name string, x, y, z float64, count int, dx, dy, dz, speed float64) {
	if p, ok := m.S.(ParticleSender); ok {
		p.SendParticle(name, x, y, z, count, dx, dy, dz, speed)
	}
}

// --- Entity.getRandomX / getRandomY / getRandomZ(乱数を引くので、粒子を出さなくても呼ぶ) ---

func (m *Mob) randomX(s float64) float64 {
	return m.X + float64(m.Dims[0])*(s*(2.0*m.R.NextDouble()-1.0))
}
func (m *Mob) randomY() float64 { return m.Y + float64(m.Dims[1])*m.R.NextDouble() }

// randomYScaled は Entity.getRandomY(scale)。
func (m *Mob) randomYScaled(s float64) float64 {
	return m.Y + float64(m.Dims[1])*((2.0*m.R.NextDouble()-1.0)*s)
}
func (m *Mob) randomZ(s float64) float64 {
	return m.Z + float64(m.Dims[0])*(s*(2.0*m.R.NextDouble()-1.0))
}

// --- AgeableMob ---

// CanAgeUp は AgeableMob.canAgeUp。
func (m *Mob) CanAgeUp() bool { return m.IsBaby() && !m.AgeLocked }

// SetAge は AgeableMob.setAge(境界をまたぐと ageBoundaryReached。ボートはまだないので何もしない)。
func (m *Mob) SetAge(a int) { m.Age = a }

// AgeUp は AgeableMob.ageUp(seconds*20 だけ年を取る。forced なら ForcedAge に積む)。
func (m *Mob) AgeUp(seconds int, forced bool) {
	cur := m.Age
	old := cur
	cur += seconds * 20
	if cur > 0 {
		cur = 0
	}
	d := cur - old
	m.SetAge(cur)
	if forced {
		m.ForcedAge += d
		if m.ForcedAgeTimer == 0 {
			m.ForcedAgeTimer = 40
		}
	}
	if m.Age == 0 {
		m.SetAge(m.ForcedAge)
	}
}

// ageableAiStep は AgeableMob.aiStep の後半(PathfinderMob.aiStep のあと)。
func (m *Mob) ageableAiStep() {
	if m.ForcedAgeTimer > 0 {
		if m.ForcedAgeTimer%4 == 0 {
			m.sendParticle("minecraft:happy_villager", m.randomX(1.0), m.randomY()+0.5, m.randomZ(1.0), 1, 0, 0, 0, 0)
		}
		m.ForcedAgeTimer--
	} else if m.IsAlive() {
		a := m.Age
		if m.CanAgeUp() {
			a++
			m.SetAge(a)
		} else if a > 0 {
			a--
			m.SetAge(a)
		}
	}
	m.AgeLockParticleTimer = m.makeAgeLockedParticle(m.AgeLockParticleTimer, m.AgeLocked)
}

// makeAgeLockedParticle は AgeableMob.makeAgeLockedParticle。
func (m *Mob) makeAgeLockedParticle(timer int, locked bool) int {
	if timer > 0 {
		if timer%2 == 0 {
			var f float32
			if locked {
				f = 0.2
			}
			x := m.randomX(1.0)
			y := m.randomYScaled(0.2) + float64(m.Dims[1]) + float64(f)
			z := m.randomZ(1.0)
			name := "minecraft:reset_mob_growth"
			if locked {
				name = "minecraft:pause_mob_growth"
			}
			m.sendParticle(name, x, y, z, 1, 0, 0, 0, 0)
		}
		timer--
	}
	return timer
}

// --- Animal ---

// IsInLove は Animal.isInLove。
func (m *Mob) IsInLove() bool { return m.LoveTime > 0 }

// CanFallInLove は Animal.canFallInLove。
func (m *Mob) CanFallInLove() bool { return m.LoveTime <= 0 }

// SetInLove は Animal.setInLove(player)。
func (m *Mob) SetInLove(player int32) {
	m.LoveTime = 600
	if player != 0 {
		m.LoveCause = player
	}
	if m.S != nil {
		m.S.EntityEvent(m, 18)
	}
}

// ResetLove は Animal.resetLove。
func (m *Mob) ResetLove() { m.LoveTime = 0 }

// CanMate は Animal.canMate(同じクラスで、両方が恋の状態)。
func (m *Mob) CanMate(o *Mob) bool {
	if o == m {
		return false
	}
	if o.T != m.T {
		return false
	}
	return m.IsInLove() && o.IsInLove()
}

// animalAiStep は Animal.aiStep(AgeableMob.aiStep のあと)。
func (m *Mob) animalAiStep() {
	m.ageableAiStep()
	if m.Age != 0 {
		m.LoveTime = 0
	}
	if m.LoveTime > 0 {
		m.LoveTime--
		if m.LoveTime%10 == 0 {
			// 粒子(heart)はクライアント側の addParticle なので、サーバーでは乱数を引くだけ
			m.R.NextGaussian()
			m.R.NextGaussian()
			m.R.NextGaussian()
			m.randomX(1.0)
			m.randomY()
			m.randomZ(1.0)
		}
	}
}

// IsPanicking は PathfinderMob.isPanicking(PanicGoal が動いているか。Brain は動物にはない)。
func (m *Mob) IsPanicking() bool {
	for _, w := range m.Goals.goals {
		if _, ok := w.g.(*PanicGoal); ok && w.running {
			return true
		}
	}
	return false
}

// SpawnChildFromBreeding は Animal.spawnChildFromBreeding(a = this、o = 相手)。
func (m *Mob) SpawnChildFromBreeding(o *Mob) {
	sp, ok := m.W.(ChildSpawner)
	if !ok {
		return
	}
	child := sp.AddChild(m.T, m.X, m.Y, m.Z)
	if child == nil {
		return
	}
	m.breedOffspring(child, o)
	child.SetAge(-24000) // setBaby(true)
	child.SetPos(m.X, m.Y, m.Z)
	child.SetYawPitch(0, 0)
	m.finalizeSpawnChildFromBreeding(o, child)
}

// breedOffspring は getBreedOffspring の種類ごとの味付け(羊の色の混色。乱数は ServerLevel.getRandom)。
func (m *Mob) breedOffspring(child, o *Mob) {
	// Pig/Cow/Chicken.getBreedOffspring: 変種は this.random.nextBoolean() で親のどちらか(true が this)
	if _, _, _, _, ok := m.variantData(); ok {
		if m.R.NextBoolean() {
			child.SetVariant(m.GetVariant())
		} else {
			child.SetVariant(o.GetVariant())
		}
	}
	// Sheep.getBreedOffspring: 親の色を DyeColor.getMixedColor で混ぜる(要確認: 乱数はレベルの乱数)
	if a, ok := m.Kind.(*SheepData); ok {
		if b, ok := o.Kind.(*SheepData); ok {
			if c, ok := child.Kind.(*SheepData); ok {
				c.Color = m.mixedColor(a.Color, b.Color)
			}
		}
	}
}

// LevelRandom は World が実装すると、レベルの乱数(ServerLevel.getRandom)が引ける。
type LevelRandom interface{ LevelNextBoolean() bool }

// dyeMix は 2 個の染料で作れる染料(レシピの成果物。順序によらない)。
var dyeMix = map[[2]string]string{
	{"blue", "green"}: "cyan", {"black", "white"}: "gray", {"blue", "white"}: "light_blue", {"gray", "white"}: "light_gray",
	{"green", "white"}: "lime", {"pink", "purple"}: "magenta", {"red", "yellow"}: "orange", {"red", "white"}: "pink", {"blue", "red"}: "purple",
}

// mixedColor は DyeColor.getMixedColor(レシピがあればその色、なければ乱数でどちらかの親の色)。
func (m *Mob) mixedColor(a, b string) string {
	k := [2]string{a, b}
	if a > b {
		k = [2]string{b, a}
	}
	if c, ok := dyeMix[k]; ok {
		return c
	}
	nb := m.R.NextBoolean
	if lr, ok := m.W.(LevelRandom); ok {
		nb = lr.LevelNextBoolean // ServerLevel.getRandom()
	}
	if nb() {
		return a // javap 確認済み: true が 1 つ目(this 側)
	}
	return b
}

// finalizeSpawnChildFromBreeding は Animal.finalizeSpawnChildFromBreeding。
// 実績・統計(愛を与えたプレイヤー)は未実装。
func (m *Mob) finalizeSpawnChildFromBreeding(o, child *Mob) {
	m.SetAge(6000)
	o.SetAge(6000)
	m.ResetLove()
	o.ResetLove()
	if m.S != nil {
		m.S.EntityEvent(child, 18)
	}
	if m.gameRule("mob_drops", true) {
		if sp, ok := m.W.(OrbSpawner); ok {
			sp.SpawnXP(m.X, m.Y, m.Z, m.nextInt(7)+1)
		}
	}
}

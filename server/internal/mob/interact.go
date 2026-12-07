package mob

// このファイルは Player.interactOn → Mob.mobInteract(餌・毛刈り・乳搾り)。26.3 の javap で読んで合わせた。

// Interactor は触っているプレイヤー(サーバーが実装する)。hand は 0 主手・1 副手。
type Interactor interface {
	ID() int32
	// Held はその手のアイテム名(空は "")。
	Held(hand int) string
	// UsePlayerItem は Animal.usePlayerItem(クリエイティブでなければ 1 個減らす)。
	UsePlayerItem(hand int)
	// ReplaceHeld は ItemUtils.createFilledResult(1 個を filled に替える。余ったら持ち物へ、入らなければ落とす)。
	ReplaceHeld(hand int, filled string)
	// DamageHeld は ItemStack.hurtAndBreak(n)。
	DamageHeld(hand int, n int)
}

// ItemSpawner は World が実装するとアイテム実体を出せる(Entity.spawnAtLocation)。
type ItemSpawner interface {
	SpawnItem(x, y, z float64, item string, count int)
}

// RandomSequencer は World が実装すると名前付きの乱数列(loot の random_sequence)が引ける。
type RandomSequencer interface {
	SequenceNextInt(name string, bound int) int
}

// isFood は Animal.isFood(種類ごとのタグ)。
func (m *Mob) isFood(item string) bool {
	switch m.T {
	case Pig:
		return itemIn("pig_food")(item)
	case Cow:
		return itemIn("cow_food")(item)
	case Sheep:
		return itemIn("sheep_food")(item)
	case Chicken:
		return itemIn("chicken_food")(item)
	}
	return false
}

// MobInteract は種類ごとの mobInteract(消費したら true)。
// 要確認: Animal の金のタンポポ(年齢固定)は未実装。ClientSide の CONSUME は出さない(サーバーだけ)。
func (m *Mob) MobInteract(p Interactor, hand int) bool {
	held := p.Held(hand)
	switch m.T {
	case Sheep:
		if held == "minecraft:shears" {
			if m.readyForShearing() {
				m.shear(p, hand)
				p.DamageHeld(hand, 1)
				return true
			}
			return false // CONSUME
		}
	case Cow:
		if held == "minecraft:bucket" && !m.IsBaby() {
			if m.S != nil {
				m.S.Sound(m, "minecraft:entity.cow.milk", 1, 1)
			}
			p.ReplaceHeld(hand, "minecraft:milk_bucket")
			return true
		}
	}
	if m.animalInteract(p, hand, held) {
		return true
	}
	return m.ageLockInteract(p, hand, held)
}

// ageLockInteract は AgeableMob.mobInteract の金のタンポポ(子どもの年齢固定の切り替え)。
func (m *Mob) ageLockInteract(p Interactor, hand int, held string) bool {
	if held != "minecraft:golden_dandelion" || !m.IsBaby() || m.AgeLockParticleTimer != 0 {
		return false
	}
	// CANNOT_BE_AGE_LOCKED(ゾンビウマ等)は対象の動物にいない
	m.AgeLocked = !m.AgeLocked
	m.SetAge(-24000)
	m.AgeLockParticleTimer = 40
	p.UsePlayerItem(hand)
	if m.AgeLocked {
		m.Persistent = true
	}
	if m.S != nil {
		snd := "minecraft:item.golden_dandelion.unuse"
		if m.AgeLocked {
			snd = "minecraft:item.golden_dandelion.use"
		}
		m.S.Sound(m, snd, 1, 1)
	}
	return true
}

// animalInteract は Animal.mobInteract。
func (m *Mob) animalInteract(p Interactor, hand int, held string) bool {
	if !m.isFood(held) {
		return false
	}
	age := m.Age
	if age == 0 && m.CanFallInLove() {
		p.UsePlayerItem(hand)
		m.SetInLove(p.ID())
		return true
	}
	if m.CanAgeUp() {
		p.UsePlayerItem(hand)
		m.AgeUp(speedUpSecondsWhenFeeding(-age), true)
		return true
	}
	return false
}

// speedUpSecondsWhenFeeding は AgeableMob.getSpeedUpSecondsWhenFeeding(age / 20 × 0.1)。
func speedUpSecondsWhenFeeding(age int) int { return int(float32(age/20) * 0.1) }

// --- 羊 ---

// readyForShearing は Sheep.readyForShearing(毛があり子どもでない)。
func (m *Mob) readyForShearing() bool {
	s, ok := m.Kind.(*SheepData)
	return ok && !s.Sheared && !m.IsBaby()
}

// shear は Sheep.shear(音、毛 1〜3 個を shearing/sheep/<色> の乱数列で決めて落とし、毛を刈られた状態に)。
// 要確認: 落ちた毛の動き(spawnAtLocation の y=1.0 とランダムな勢い)はサーバーの既定で近似。
func (m *Mob) shear(p Interactor, hand int) {
	s := m.Kind.(*SheepData)
	if m.S != nil {
		m.S.Sound(m, "minecraft:entity.sheep.shear", 1, 1)
	}
	n := 1
	if rs, ok := m.W.(RandomSequencer); ok {
		n = rs.SequenceNextInt("minecraft:shearing/sheep/"+s.Color, 3) + 1
	}
	if sp, ok := m.W.(ItemSpawner); ok {
		sp.SpawnItem(m.X, m.Y+1.0, m.Z, "minecraft:"+s.Color+"_wool", n)
	}
	s.Sheared = true
}

// --- 鶏 ---

// ChickenData は鶏の状態(卵までの tick と、変種)。
type ChickenData struct {
	EggTime int
	Variant string // temperate / warm / cold(要確認: 生まれた場所の群系による決定は未実装)
}

// chickenAiStep は Chicken.aiStep の Animal.aiStep のあと(ゆっくり落ちる・卵を産む)。
func (m *Mob) chickenAiStep() {
	c, ok := m.Kind.(*ChickenData)
	if !ok {
		return
	}
	if !m.OnGround && m.VY < 0 {
		m.VY *= 0.6
	}
	if m.IsAlive() && !m.IsBaby() {
		c.EggTime--
		if c.EggTime <= 0 {
			item := "minecraft:egg"
			switch c.Variant {
			case "warm":
				item = "minecraft:brown_egg"
			case "cold":
				item = "minecraft:blue_egg"
			}
			if sp, ok := m.W.(ItemSpawner); ok {
				sp.SpawnItem(m.X, m.Y+1.0, m.Z, item, 1)
			}
			if m.S != nil {
				a := m.nextFloat()
				b := m.nextFloat()
				m.S.Sound(m, "minecraft:entity.chicken.egg", 1, (a-b)*0.2+1.0)
			}
			c.EggTime = m.nextInt(6000) + 6000
		}
	}
}

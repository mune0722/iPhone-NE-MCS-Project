package mob

import "math"

// 豚・牛・鶏の変種と音の変種(26.3 の Pig / Cow / Chicken)。
// 同期データの番号(AgeableMob の 16・17 のあと、クラス内の定義順)と serializer 番号は javap で読んだ値。
// 変種は holderRegistry(レジストリ番号の VarInt)で送る。

// Sounds は 1 つの音のまとまり(空は無し)。
type Sounds struct{ Ambient, Death, Eat, Hurt, Step string }

// SoundSet は大人と子どもの音。
type SoundSet struct{ Adult, Baby Sounds }

// 同期データの番号と serializer 番号。
const (
	DataVariant      = 19 // 豚(18 は boost_time)。牛・鶏は 18
	DataSoundVariant = 20 // 豚。牛・鶏は 19

	SerPigVariant       = 28
	SerPigSoundVariant  = 29
	SerCowVariant       = 23
	SerCowSoundVariant  = 24
	SerChickenVariant   = 30
	SerChickenSoundVar  = 31
	dataPigBoostTime    = 18
	dataCowChickenVar   = 18
	dataCowChickenSound = 19
)

// variantNames は pig_variant・cow_variant・chicken_variant のレジストリ順(番号 = 添字)。
var variantNames = []string{"cold", "temperate", "warm"}

// soundVariantNames は種類ごとの音の変種のレジストリ順。
var soundVariantNames = map[string][]string{
	"pig":     {"big", "classic", "mini"},
	"cow":     {"classic", "moody"},
	"chicken": {"classic", "picky"},
}

func idxOf(l []string, s string) int32 {
	for i, v := range l {
		if v == s {
			return int32(i)
		}
	}
	return 0
}

func (m *Mob) speciesKey() string {
	switch m.T {
	case Pig:
		return "pig"
	case Cow:
		return "cow"
	case Chicken:
		return "chicken"
	}
	return ""
}

func (m *Mob) variantData() (id, sid int, vser, ssid int32, ok bool) {
	switch m.T {
	case Pig:
		return DataVariant, DataSoundVariant, SerPigVariant, SerPigSoundVariant, true
	case Cow:
		return dataCowChickenVar, dataCowChickenSound, SerCowVariant, SerCowSoundVariant, true
	case Chicken:
		return dataCowChickenVar, dataCowChickenSound, SerChickenVariant, SerChickenSoundVar, true
	}
	return
}

// GetVariant は変種の名前(cold / temperate / warm)。
func (m *Mob) GetVariant() string {
	if c, ok := m.Kind.(*ChickenData); ok {
		return c.Variant
	}
	return m.Variant
}

// SetVariant は変種を決める。
func (m *Mob) SetVariant(v string) {
	if c, ok := m.Kind.(*ChickenData); ok {
		c.Variant = v
		return
	}
	m.Variant = v
}

// SelectVariant は VariantUtils.selectVariantToSpawn(寒い群系は priority 1 の cold、暖かい群系は priority 1 の warm、他は temperate)。
func SelectVariant(cold, warm bool) string {
	switch {
	case cold:
		return "cold"
	case warm:
		return "warm"
	}
	return "temperate"
}

// PickSoundVariant は XxxSoundVariants.pickRandomSoundVariant(レジストリの中から一様に 1 つ)。
func PickSoundVariant(t *Type, nextInt func(n int) int) string {
	m := &Mob{T: t}
	l := soundVariantNames[m.speciesKey()]
	if len(l) == 0 {
		return ""
	}
	return l[nextInt(len(l))]
}

// sounds は今の音の変種と年齢に合った音(豚・牛・鶏)。
func (m *Mob) sounds() (Sounds, bool) {
	if hs, ok := hostileSounds[m.T.Name]; ok {
		return hs, true
	}
	key := m.speciesKey()
	if key == "" {
		return Sounds{}, false
	}
	sv := m.SoundVariant
	if sv == "" {
		sv = "classic" // 3 種とも既定は classic
	}
	set, ok := soundSets[key+"/"+sv]
	if !ok {
		return Sounds{}, false
	}
	if m.IsBaby() {
		return set.Baby, true
	}
	return set.Adult, true
}

// voicePitch は LivingEntity.getVoicePitch(子どもは 1.5、乱数 2 個を使う)。
func (m *Mob) voicePitch() float32 {
	a := m.nextFloat()
	b := m.nextFloat()
	if m.IsBaby() {
		return (a-b)*0.2 + 1.5
	}
	return (a-b)*0.2 + 1.0
}

// makeSound は Entity.makeSound(音量 1、ピッチは getVoicePitch)。
func (m *Mob) makeSound(name string) {
	if name == "" {
		return
	}
	m.playSound(name, 1, m.voicePitch())
}

// PosSound は Sink が実装すると、位置で鳴らす音(Entity.playSound → Level.playSound(null, x, y, z, ...) の ClientboundSoundPacket)を送れる。
type PosSound interface {
	SoundAt(m *Mob, name string, volume, pitch float32)
}

// playSound は Entity.playSound(自分の位置から鳴らす)。実装のない Sink は entity の音で代用する。
func (m *Mob) playSound(name string, volume, pitch float32) {
	if m.S == nil || name == "" {
		return
	}
	if ps, ok := m.S.(PosSound); ok {
		ps.SoundAt(m, name, volume, pitch)
		return
	}
	m.S.Sound(m, name, volume, pitch)
}

// stepSoundName は playStepSound の音(羊は固定、豚・牛・鶏は音の変種)。音量は 0.15、ピッチ 1。
func (m *Mob) stepSoundName() string {
	if m.T == Sheep {
		return "minecraft:entity.sheep.step"
	}
	s, _ := m.sounds()
	return s.Step
}

// applyMovementEmission は Entity.applyMovementEmissionAndPlaySound(歩いた距離から足音を鳴らす)。
// mv は衝突後の移動量、(x, y, z) は getOnPosLegacy のブロック。
// 要確認: 水中の泳ぐ音(waterSwimSound)・登れるブロック・振動イベントは未実装。
func (m *Mob) applyMovementEmission(mv Vec3, x, y, z int) {
	f := float32(mv.Length() * 0.6000000238418579)
	f1 := float32(math.Sqrt(mv.X*mv.X+mv.Z*mv.Z) * 0.6000000238418579)
	s := st(m.W, x, y, z)
	climbable := isClimbable(s.Block)
	if climbable {
		m.MoveDist += f
	} else {
		m.MoveDist += f1
	}
	m.FlyDist += f
	if m.MoveDist > m.NextStep && !s.Air {
		if m.OnGround || climbable {
			m.playSound(m.stepSoundName(), 0.15, 1)
			m.NextStep = float32(int(m.MoveDist)) + 1
		}
	}
}

func (m *Mob) ambientSoundName() string {
	if m.T == Sheep {
		return "minecraft:entity.sheep.ambient"
	}
	s, _ := m.sounds()
	return s.Ambient
}

// ambientSoundTick は Mob.baseTick の環境音(生きていれば 1000 分の ambientSoundTime の確率、間隔 80)。
func (m *Mob) ambientSoundTick() {
	if m.Removed || m.Health <= 0 {
		return
	}
	n := m.nextInt(1000)
	t := m.AmbientSoundTime
	m.AmbientSoundTime++
	if n < t {
		m.AmbientSoundTime = -80 // resetAmbientSoundTime(getAmbientSoundInterval = 80)
		m.makeSound(m.ambientSoundName())
	}
}

// PlayAmbientSound は Mob.playAmbientSound(スポーン卵などで出したときの鳴き声)。
func (m *Mob) PlayAmbientSound() { m.makeSound(m.ambientSoundName()) }

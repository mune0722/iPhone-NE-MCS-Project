package mob

import "strings"

// 同期するエンティティデータの番号(26.3 の各クラスの EntityDataAccessor)と serializer 番号。
const (
	DataFlags     = 0  // byte
	DataAir       = 1  // int
	DataHealth    = 9  // float
	DataMobFlags  = 15 // byte
	DataBaby      = 16 // bool(AgeableMob.DATA_BABY_ID)
	DataAgeLocked = 17 // bool(26.3 で追加)
	DataSheepWool = 18 // byte(Sheep.DATA_WOOL_ID: 下位 4bit が色、0x10 が毛を刈られた)

	SerByte  = 0
	SerInt   = 1
	SerFloat = 3
	SerBool  = 8
)

// defineData は SynchedEntityData の定義(Entity・LivingEntity・Mob・AgeableMob の分)。
func (m *Mob) defineData() {
	m.Data.Define(DataFlags, SerByte, int8(0))
	m.Data.Define(DataAir, SerInt, int32(300))
	m.Data.Define(DataHealth, SerFloat, float32(1))
	m.Data.Define(DataMobFlags, SerByte, int8(0))
	if m.T.Cat == CatCreature { // AgeableMob(ゾンビなどは自分の番号 16 以降を持つ)
		m.Data.Define(DataBaby, SerBool, false)
		m.Data.Define(DataAgeLocked, SerBool, false)
	}
}

// UpdateData は同期する値を今の状態に合わせる(追跡の送信の直前に呼ぶ。Entity.updateDataBeforeSync)。
func (m *Mob) UpdateData() {
	m.Data.Set(DataAir, SerInt, int32(m.AirSupply))
	m.Data.Set(DataHealth, SerFloat, m.Health)
	if m.T.Cat == CatCreature {
		m.Data.Set(DataBaby, SerBool, m.IsBaby())
		m.Data.Set(DataAgeLocked, SerBool, m.AgeLocked)
	}
	m.updateHostileData()
	if id, sid, vs, ss, ok := m.variantData(); ok {
		m.Data.Set(id, vs, idxOf(variantNames, m.GetVariant()))
		if m.SoundVariant != "" {
			m.Data.Set(sid, ss, idxOf(soundVariantNames[m.speciesKey()], m.SoundVariant))
		}
	}
	if sd, ok := m.Kind.(*SheepData); ok {
		v := int8(DyeID(sd.Color) & 15)
		if sd.Sheared {
			v |= 16
		}
		m.Data.Set(DataSheepWool, SerByte, v)
	}
}

// FinalizeSpawn は Mob.finalizeSpawn(AgeableMob 側は群れの 1 匹目なので子どもにならない)。
// lr は世界の乱数(ServerLevelAccessor.getRandom。モブ自身の乱数ではない)。
func (m *Mob) FinalizeSpawn(lr interface {
	NextDouble() float64
	NextFloat() float32
}) {
	m.FinalizeSpawnGroup(lr, nil)
}

// FinalizeSpawnGroup は AgeableMob.finalizeSpawn(群れの 2 匹目からは 5% で子ども)のあと Mob.finalizeSpawn。
// g は群れの情報(nil なら 1 匹目として作る)。
func (m *Mob) FinalizeSpawnGroup(lr interface {
	NextDouble() float64
	NextFloat() float32
}, g *AgeableGroup) {
	if g == nil {
		g = &AgeableGroup{}
	}
	if g.Size > 0 && lr.NextFloat() <= 0.05 {
		m.SetAge(-24000)
	}
	g.Size++
	m.FollowRangeBonus = 0.11485000000000001 * (lr.NextDouble() - lr.NextDouble()) // triangle(0, 0.11485)
	left := lr.NextFloat() < 0.05
	f, _ := m.Data.Get(DataMobFlags).(int8)
	if left {
		f |= 2
	} else {
		f &^= 2
	}
	m.Data.Set(DataMobFlags, SerByte, f)
}

// Weapon は武器としての部品(tools/gen_weapons.py が作る)。
type Weapon struct {
	Damage, Speed   float64 // mainhand の attack_damage・attack_speed(ADD_VALUE の合計)
	HasMods         bool
	IsWeapon        bool // minecraft:weapon を持つ
	PerAttack       int32
	DisableBlocking float64
	Sword           bool
	Piercing        bool
	MinCharge       float32
	DamageType      string
}

// WeaponOf はアイテム名(minecraft: 付き)の武器の部品。
func WeaponOf(item string) (Weapon, bool) {
	w, ok := weaponData[strings.TrimPrefix(item, "minecraft:")]
	return w, ok
}

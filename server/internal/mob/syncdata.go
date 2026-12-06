package mob

// 同期するエンティティデータの番号(26.3 の各クラスの EntityDataAccessor)と serializer 番号。
const (
	DataFlags     = 0  // byte
	DataAir       = 1  // int
	DataHealth    = 9  // float
	DataMobFlags  = 15 // byte
	DataBaby      = 16 // bool(AgeableMob.DATA_BABY_ID)
	DataAgeLocked = 17 // bool(26.3 で追加)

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
	m.Data.Define(DataBaby, SerBool, false)
	m.Data.Define(DataAgeLocked, SerBool, false)
}

// UpdateData は同期する値を今の状態に合わせる(追跡の送信の直前に呼ぶ。Entity.updateDataBeforeSync)。
func (m *Mob) UpdateData() {
	m.Data.Set(DataAir, SerInt, int32(m.AirSupply))
	m.Data.Set(DataHealth, SerFloat, m.Health)
	m.Data.Set(DataBaby, SerBool, m.IsBaby())
	m.Data.Set(DataAgeLocked, SerBool, m.AgeLocked)
}

// FinalizeSpawn は Mob.finalizeSpawn(AgeableMob 側は群れの 1 匹目なので子どもにならない)。
// lr は世界の乱数(ServerLevelAccessor.getRandom。モブ自身の乱数ではない)。
func (m *Mob) FinalizeSpawn(lr interface {
	NextDouble() float64
	NextFloat() float32
}) {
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

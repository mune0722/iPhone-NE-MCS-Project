package entity

// 飛び道具(AbstractArrow・Arrow・SpectralArrow・ThrownTrident)の状態。動きと当たりは server 側(世界・実体に頼むため)。

// 飛び道具の種類。
const (
	KindArrow = iota
	KindSpectralArrow
	KindTrident
	KindSnowball // ここから下は投げるもの(ThrowableItemProjectile)
	KindEgg
	KindPearl
)

// 回収の可否(AbstractArrow.Pickup の順番)。
const (
	PickupDisallowed = iota
	PickupAllowed
	PickupCreativeOnly
)

// ProjSize は矢・三叉槍の当たり判定の幅と高さ(0.5f)。
const ProjSize = 0.5

// Arrow は飛んでいる(または刺さっている)矢・三叉槍。
type Arrow struct {
	ID         int32
	UUID       [16]byte
	Kind       int
	X, Y, Z    float64
	VX, VY, VZ float64
	Yaw, Pitch float32
	YawO       float32
	PitchO     float32

	Owner       int32 // 撃った実体の番号(0 なし)
	OwnerUUID   [16]byte
	OwnerPlayer bool
	OwnerName   string

	InGround     bool
	ShakeTime    int
	Life         int
	InGroundTime int
	TickCount    int
	Crit         bool
	NoPhysics    bool
	PierceLevel  int8
	Pickup       int
	BaseDamage   float64
	IgnoreIDs    map[int32]bool // piercingIgnoreEntityIds
	KilledCount  int
	Fire         int32 // remainingFireTicks
	LeftOwner    bool
	LeftChecked  bool
	LastState    uint16
	Sound        string // soundEvent(刺さる音)
	NeedsSync    bool
	InWater      bool // Entity.wasInWater
	Removed      bool
	HasBeenShot  bool
	Duration     int // 光る矢(SpectralArrow)の発光の長さ

	// 撃った武器(firedFromWeapon)とその中身。回収する矢・三叉槍(pickupItemStack)。
	WeaponItem  string
	WeaponEnch  string
	PickupItem  string
	PickupEnch  string
	PickupDmg   int32
	PickupCount int

	// ThrownTrident
	Dealt       bool // dealtDamage
	ReturnTicks int  // clientSideReturnTridentTickCount
	Loyalty     int8
	Foil        bool

	// 送った同期データ(差分だけ送るため)
	SentFlags    int8
	SentPierce   int8
	SentInGround bool
	SentFire     bool
	SentLoyalty  int8
	SentFoil     bool
}

// Box は当たり判定の箱(0.5 角)。
func (a *Arrow) Box() AABB {
	h := ProjSize / 2
	return AABB{a.X - h, a.Y, a.Z - h, a.X + h, a.Y + ProjSize, a.Z + h}
}

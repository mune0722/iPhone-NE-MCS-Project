package mob

import (
	"math"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

// Type は動物の種類ごとの定数(EntityType と DefaultAttributes)。
type Type struct {
	Name       string  // "minecraft:pig"
	ID         int32   // minecraft:entity_type の番号
	Width      float32 // 当たり判定(大人)
	Height     float32
	EyeHeight  float32
	BabyWidth  float32 // 子どもの当たり判定
	BabyHeight float32
	BabyEye    float32
	MaxHealth  float64
	Speed      float64  // minecraft:movement_speed の基準値
	TrackRange int      // clientTrackingRange(チャンク)
	Interval   int      // updateInterval(tick)
	Cat        Category // MobCategory(動物は CatCreature。ゼロ値は CatMonster)
	// 敵対モブの属性(DefaultAttributes。0 はなし。FollowRange 0 は Mob の既定 16)
	AttackDamage   float64
	FollowRange    float64
	Armor          float64
	XP             int  // Mob.xpReward(Monster は 5)
	FireImmune     bool // EntityType.fireImmune
	BurnInDaylight bool // entity_type タグ burn_in_daylight
}

// Mob はエンティティ・LivingEntity・Mob・PathfinderMob・Animal を 1 つにまとめたもの。
// 種類固有の状態は Kind 以下のフィールド(Sheep など)に持つ。
type Mob struct {
	T  *Type
	ID int32
	W  World
	R  rng.Source

	UUID [16]byte

	// Entity
	X, Y, Z                  float64
	VX, VY, VZ               float64
	OldX, OldY, OldZ         float64
	Yaw, Pitch               float32 // yRot, xRot
	OldYaw, OldPitch         float32
	OnGround                 bool
	HorizontalCollision      bool
	VerticalCollision        bool
	VerticalCollisionBelow   bool
	MinorHorizontalCollision bool
	FallDistance             float64
	TickCount                int
	Removed                  bool
	NeedsSync                bool    // Entity.needsSync(位置を送り直す)
	SyncPosition             bool    // Entity.syncPosition
	FollowRangeBonus         float64 // RANDOM_SPAWN_BONUS(follow_range の ADD_MULTIPLIED_BASE)
	SyncVelocity             bool    // 速度を送り直す
	NoGravity                bool
	NoAI                     bool
	WasTouchingWater         bool
	FluidHeightWater         float64
	FluidHeightLava          float64
	EyeInWater               bool
	EyeInLava                bool
	FirstTick                bool
	Dims                     [3]float32 // 現在の width, height, eyeHeight
	box                      AABB
	Data                     EntityData

	// LivingEntity
	Health                 float32
	Dead                   bool
	DeathTime              int
	HurtTime               int
	HurtDuration           int
	DamageCooldown         int // 無敵時間(invulnerableTime 相当 damageCooldownTime)
	LastHurt               float32
	AirSupply              int
	NoJumpDelay            int
	Jumping                bool
	XXA, YYA, ZZA          float32
	Speed                  float32 // setSpeed(MoveControl が決める移動速度)
	YBodyRot               float32
	YBodyRotO              float32
	YHeadRot               float32
	YHeadRotO              float32
	Sprinting              bool
	LastHurtByPlayerTime   int
	LastHurtByPlayer       int32 // 最後に殴ったプレイヤーの実体番号(0 なし)
	LastHurtByMobID        int32
	LastDamageSource       string
	LastDamageStamp        int64
	S                      Sink
	Body                   *BodyRotation
	support                supportPos
	onGroundNoBlocks       bool
	stuck                  Vec3
	LastHurtByMobTimestamp int
	NoActionTime           int
	Persistent             bool // PersistenceRequired
	Difficulty             int  // Difficulty.getId(0 平和〜3 ハード。標的を追う歩数にだけ効く)
	AttackAnim             float32
	ZombieBaby             bool // Zombie.isBaby(DATA_BABY_ID)

	// Mob
	Goals            *GoalSelector
	Targets          *GoalSelector
	Nav              *Navigation
	Move             *MoveControl
	Look             *LookControl
	Jump             *JumpControl
	Sensing          *Sensing
	Target           *Mob
	Restrict         Restriction
	PathfindingMalus map[PathType]float32

	// Animal
	Age                  int // AgeableMob.age(負は子ども)
	ForcedAge            int
	ForcedAgeTimer       int
	AgeLocked            bool
	LoveTime             int
	AgeLockParticleTimer int
	LoveCause            int32 // 繁殖させたプレイヤーの実体番号
	PanicRunning         bool
	RemainingFire        int     // Entity.remainingFireTicks
	FollowRangeTotal     float64 // follow_range の ADD_MULTIPLIED_TOTAL の合計(ゾンビの ZOMBIE_RANDOM_SPAWN_BONUS)
	CanPickUpLoot        bool
	KnockbackResist      float64 // minecraft:knockback_resistance
	UsingItem            bool    // LivingEntity.isUsingItem(弓を引いている)
	TicksUsingItem       int
	TargetPlayer         int32     // Mob.getTarget(プレイヤー。0 なし)
	Aggressive           bool      // Mob.isAggressive(mob flags の 4)
	Equip                [6]string // 装備(EquipmentSlot の id 順: 主手・副手・足・脚・胸・頭)。空は ""
	EquipDirty           [6]bool   // 送り直す(ClientboundSetEquipmentPacket)
	Swing                int       // 腕を振るアニメ(送信待ち。0 なし、1 主手)
	Kind                 any       // *Sheep, *Chicken, *Pig, *Cow
	Variant              string    // 豚・牛の変種(鶏は ChickenData)
	SoundVariant         string    // 豚・牛・鶏の音の変種
	AmbientSoundTime     int
	MoveDist, FlyDist    float32
	NextStep             float32
}

// Restriction は Mob.restrictTo(行動範囲の制限)。
type Restriction struct {
	Center  [3]int
	Radius  float32
	Enabled bool
}

// EntityData は SynchedEntityData の中身(番号 → 値)。dirty が出た分だけ送る。
type EntityData struct {
	Vals  map[int]DataVal
	Dirty map[int]bool
}

// DataVal は 1 項目(serializer 番号と値)。
type DataVal struct {
	Ser int32
	V   any
	Def any // 定義時の既定値(既定値のままの項目は、追跡の開始時に送らない)
}

// Set は値を入れ、変わったら dirty にする。
func (d *EntityData) Set(id int, ser int32, v any) {
	if d.Vals == nil {
		d.Vals = map[int]DataVal{}
		d.Dirty = map[int]bool{}
	}
	if old, ok := d.Vals[id]; ok {
		if old.V == v {
			return
		}
		d.Vals[id] = DataVal{old.Ser, v, old.Def}
		d.Dirty[id] = true
		return
	}
	d.Vals[id] = DataVal{ser, v, nil}
	d.Dirty[id] = true
}

// Define は SynchedEntityData.define(既定値を決める。dirty にはしない)。
func (d *EntityData) Define(id int, ser int32, def any) {
	if d.Vals == nil {
		d.Vals = map[int]DataVal{}
		d.Dirty = map[int]bool{}
	}
	d.Vals[id] = DataVal{ser, def, def}
}

// NonDefault は既定値と違う項目の番号(番号順。getNonDefaultValues)。
func (d *EntityData) NonDefault() []int {
	var ids []int
	for i := 0; i < 64; i++ {
		if v, ok := d.Vals[i]; ok && v.V != v.Def {
			ids = append(ids, i)
		}
	}
	return ids
}

// IsDirty は SynchedEntityData.isDirty。
func (d *EntityData) IsDirty() bool { return len(d.Dirty) > 0 }

// Get は値(なければ nil)。
func (d *EntityData) Get(id int) any { return d.Vals[id].V }

// ClearDirty は dirty を空にして、送るべき項目(番号順)を返す。
func (d *EntityData) TakeDirty() []int {
	var ids []int
	for i := 0; i < 64; i++ {
		if d.Dirty[i] {
			ids = append(ids, i)
		}
	}
	d.Dirty = map[int]bool{}
	return ids
}

// Box は当たり判定の箱。
func (m *Mob) Box() AABB { return m.box }

// SetPos は Entity.setPos(座標と箱を決める)。
func (m *Mob) SetPos(x, y, z float64) {
	m.X, m.Y, m.Z = x, y, z
	h := float64(m.Dims[0] / 2)
	m.box = AABB{x - h, y, z - h, x + h, y + float64(m.Dims[1]), z + h}
}

// SetDimensions は大きさを変えて箱を作り直す(足元の位置は変えない)。
func (m *Mob) SetDimensions(w, h, eye float32) {
	m.Dims = [3]float32{w, h, eye}
	m.SetPos(m.X, m.Y, m.Z)
}

// IsBaby は AgeableMob.isBaby(age < 0)。
func (m *Mob) IsBaby() bool { return m.Age < 0 || m.ZombieBaby }

// EyeY は目の高さ(Entity.getEyeY)。
func (m *Mob) EyeY() float64 { return m.Y + float64(m.Dims[2]) }

// BlockPos は Entity.blockPosition。
func (m *Mob) BlockPos() (int, int, int) { return Floor(m.X), Floor(m.Y), Floor(m.Z) }

// OnPos は Entity.getOnPos(offset)(足元のブロック)。支えているブロックの特定(mainSupportingBlockPos)は
// 近似せず、バニラの getOnPos と同じく真下の座標から求める。
func (m *Mob) OnPos(offset float32) (int, int, int) {
	return Floor(m.X), Floor(m.Y - float64(offset)), Floor(m.Z)
}

// --- 液体 ---

// updateFluidHeightAndDoFluidPushing は Entity.updateFluidHeightAndDoFluidPushing(tag, scale)。
func (m *Mob) updateFluid(kind int, scale float64) bool {
	bb := m.box.Deflate(0.001, 0.001, 0.001)
	x0, x1 := Floor(bb.MinX), Ceil(bb.MaxX)
	y0, y1 := Floor(bb.MinY), Ceil(bb.MaxY)
	z0, z1 := Floor(bb.MinZ), Ceil(bb.MaxZ)
	maxH := 0.0
	touching := false
	acc := Vec3{}
	count := 0
	for x := x0; x < x1; x++ {
		for y := y0; y < y1; y++ {
			for z := z0; z < z1; z++ {
				k, h := fluidHeight(m.W, x, y, z)
				if k != kind {
					continue
				}
				top := float64(y) + float64(h)
				if top >= bb.MinY {
					touching = true
					maxH = math.Max(top-bb.MinY, maxH)
					flow := fluidFlow(m.W, x, y, z)
					if maxH < 0.4 {
						flow = flow.Scale(maxH)
					}
					acc = acc.Add(flow)
					count++
				}
			}
		}
	}
	if acc.Length() > 0 {
		if count > 0 {
			acc = acc.Scale(1.0 / float64(count))
		}
		acc = acc.Normalize()
		dm := Vec3{m.VX, m.VY, m.VZ}
		acc = acc.Scale(scale)
		if math.Abs(dm.X) < 0.003 && math.Abs(dm.Z) < 0.003 && acc.Length() < 0.0045000000000000005 {
			acc = acc.Normalize().Scale(0.0045000000000000005)
		}
		m.VX, m.VY, m.VZ = dm.X+acc.X, dm.Y+acc.Y, dm.Z+acc.Z
	}
	if kind == 1 {
		m.FluidHeightWater = maxH
	} else {
		m.FluidHeightLava = maxH
	}
	return touching
}

// fluidFlow は FlowingFluid.getFlow(流れの向き)。
func fluidFlow(w World, x, y, z int) Vec3 {
	s := st(w, x, y, z)
	if s.Fluid == nil {
		return Vec3{}
	}
	kind := fluidKind(s)
	own := ownHeight(s)
	affects := func(o *blockstate.State) bool { return o.Fluid == nil || fluidKind(o) == kind }
	dirs := [4][2]int{{0, -1}, {0, 1}, {-1, 0}, {1, 0}} // 北 南 西 東
	var fx, fz float64
	for _, d := range dirs {
		nx, nz := x+d[0], z+d[1]
		ns := st(w, nx, y, nz)
		if !affects(ns) {
			continue
		}
		nh := ownHeight(ns)
		var dist float32
		if nh == 0 {
			if !blocksMotion(ns) {
				bs := st(w, nx, y-1, nz)
				if affects(bs) {
					nh = ownHeight(bs)
					if nh > 0 {
						dist = own - (nh - 0.8888889)
					}
				}
			}
		} else if nh > 0 {
			dist = own - nh
		}
		if dist != 0 {
			fx += float64(d[0]) * float64(dist)
			fz += float64(d[1]) * float64(dist)
		}
	}
	flow := Vec3{fx, 0, fz}
	if s.Fluid.Falling {
		for _, d := range dirs {
			if solidFace(w, x+d[0], y, z+d[1], d, kind) || solidFace(w, x+d[0], y+1, z+d[1], d, kind) {
				flow = flow.Normalize().Add(Vec3{0, -6, 0})
				break
			}
		}
	}
	return flow.Normalize()
}

// solidFace は FlowingFluid.isSolidFace(その向き d の面が頑丈か。同じ液体と氷は false)。
func solidFace(w World, x, y, z int, d [2]int, kind int) bool {
	s := st(w, x, y, z)
	if fluidKind(s) == kind || s.Block == "minecraft:ice" || s.Block == "minecraft:frosted_ice" {
		return false
	}
	idx := map[[2]int]int{{0, -1}: 2, {0, 1}: 3, {-1, 0}: 4, {1, 0}: 5}[d] // Sturdy は 下,上,北,南,西,東 の順
	return len(s.Sturdy) > idx && s.Sturdy[idx] == '1'
}

// updateInWater は Entity.updateInWaterStateAndDoFluidPushing。
func (m *Mob) updateInWater() {
	if m.updateFluid(1, 0.014) {
		if !m.WasTouchingWater && !m.FirstTick {
			m.splash()
		}
		m.FallDistance = 0
		m.WasTouchingWater = true
	} else {
		m.WasTouchingWater = false
	}
}

func (m *Mob) splash() {}

// IsInWater は Entity.isInWater。
func (m *Mob) IsInWater() bool { return m.WasTouchingWater }

// IsInLava は Entity.isInLava(溶岩の高さがある)。
func (m *Mob) IsInLava() bool { return !m.FirstTick && m.FluidHeightLava > 0 }

// IsInLiquid は Entity.isInLiquid(水か溶岩)。
func (m *Mob) IsInLiquid() bool { return m.IsInWater() || m.IsInLava() }

// updateEyeInFluid は Entity.updateFluidOnEyes(目の位置の液体)。
func (m *Mob) updateEyeInFluid() {
	m.EyeInWater, m.EyeInLava = false, false
	ey := m.EyeY() - 0.1111111119389534
	x, y, z := Floor(m.X), Floor(ey), Floor(m.Z)
	k, h := fluidHeight(m.W, x, y, z)
	if k != 0 && float64(y)+float64(h) > ey {
		m.EyeInWater, m.EyeInLava = k == 1, k == 2
	}
}

// IsFree は Entity.isFree(dx,dy,dz)(箱をずらした先が空いているか)。
func (m *Mob) IsFree(dx, dy, dz float64) bool { return m.isFreeBox(m.box.Move(dx, dy, dz)) }

func (m *Mob) isFreeBox(bb AABB) bool {
	for _, s := range shapes(m.W, bb) {
		if bb.Intersects(s) {
			return false
		}
	}
	// 液体も(isFree は !containsAnyLiquid)
	for x := Floor(bb.MinX); x < Ceil(bb.MaxX); x++ {
		for y := Floor(bb.MinY); y < Ceil(bb.MaxY); y++ {
			for z := Floor(bb.MinZ); z < Ceil(bb.MaxZ); z++ {
				if st(m.W, x, y, z).Liquid {
					return false
				}
			}
		}
	}
	return true
}

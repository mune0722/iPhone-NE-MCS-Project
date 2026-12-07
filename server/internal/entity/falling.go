package entity

// 落下ブロック(FallingBlockEntity)の動き。バニラの tick と Entity.move(衝突)に合わせてある。着地・消える判定は呼び出し側。

// FallingSize は落下ブロックの幅と高さ(0.98f)。
const FallingSize = float64(float32(0.98))

// Falling は落下ブロックのエンティティ。
type Falling struct {
	ID         int32
	UUID       [16]byte
	X, Y, Z    float64
	VX, VY, VZ float64
	OnGround   bool
	Time       int
	State      uint16 // ブロックの状態
	Removed    bool
	DropItem   bool
	CancelDrop bool

	FallDistance float64 // Entity.fallDistance
	// FallingBlockEntity.setHurtsEntities(fallDamagePerDistance, fallDamageMax)(金床など)
	HurtEntities          bool
	FallDamagePerDistance float32
	FallDamageMax         int
}

// NewFalling は FallingBlockEntity(level, x, y, z, state):高さの余り((1 − 高さ) / 2)だけ上に置く。
func NewFalling(id int32, x, y, z float64, state uint16) *Falling {
	off := float64((float32(1) - float32(FallingSize)) / float32(2))
	return &Falling{ID: id, X: x, Y: y + off, Z: z, State: state, DropItem: true}
}

// Box は当たり判定の箱。
func (f *Falling) Box() AABB {
	h := FallingSize / 2
	return AABB{f.X - h, f.Y, f.Z - h, f.X + h, f.Y + FallingSize, f.Z + h}
}

// BlockPos は blockPosition()。
func (f *Falling) BlockPos() (int, int, int) { return floorI(f.X), floorI(f.Y), floorI(f.Z) }

// SetHurtsEntities は FallingBlockEntity.setHurtsEntities(perDistance, max)。
func (f *Falling) SetHurtsEntities(perDistance float32, max int) {
	f.HurtEntities, f.FallDamagePerDistance, f.FallDamageMax = true, perDistance, max
}

// Move は applyGravity(0.04)のあと Entity.move(MoverType.SELF)。Entity.checkFallDamage まで行い、
// 地面に着いたとき(落下距離が 0 より大きければ)その距離を返す(Block.fallOn に渡す。呼び出し側が causeFallDamage する)。inWater は isInWater。
func (f *Falling) Move(w World, inWater bool) (landed float64) {
	f.VY -= 0.04
	cx, cy, cz := collide(w, f.Box(), f.VX, f.VY, f.VZ)
	mx, my, mz := f.VX, f.VY, f.VZ
	d := cx*cx + cy*cy + cz*cz
	if d > 1.0e-7 || mx*mx+my*my+mz*mz-d < 1.0e-7 {
		f.X += cx
		f.Y += cy
		f.Z += cz
	}
	if mx != cx {
		f.VX = 0
	}
	if mz != cz {
		f.VZ = 0
	}
	f.OnGround = my < 0 && my != cy
	if my != cy {
		f.VY = 0
	}
	// Entity.checkFallDamage(collide した y の動き, onGround)
	if !inWater && cy < 0 {
		f.FallDistance -= float64(float32(cy))
	}
	if f.OnGround {
		if f.FallDistance > 0 {
			landed = f.FallDistance
		}
		f.FallDistance = 0
	}
	return landed
}

// Landed は着地のとき、速度を (0.7, −0.5, 0.7) 倍する。
func (f *Falling) Landed() {
	f.VX *= 0.7
	f.VY *= -0.5
	f.VZ *= 0.7
}

// Drag は tick の最後の getAirDrag(0.98)倍。
func (f *Falling) Drag() {
	d := float64(float32(0.98))
	f.VX *= d
	f.VY *= d
	f.VZ *= d
}

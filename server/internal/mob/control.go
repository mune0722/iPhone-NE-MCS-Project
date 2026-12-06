package mob

import (
	"math"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
)

// --- MoveControl ---

// MoveOp は MoveControl.Operation。
type MoveOp int

const (
	OpWait MoveOp = iota
	OpMoveTo
	OpStrafe
	OpJumping
)

// MoveControl は MoveControl(歩く動物用)。
type MoveControl struct {
	m                         *Mob
	WantedX, WantedY, WantedZ float64
	SpeedModifier             float64
	StrafeForwards            float32
	StrafeRight               float32
	Op                        MoveOp
}

func newMoveControl(m *Mob) *MoveControl { return &MoveControl{m: m} }

// HasWanted は MoveControl.hasWanted(MOVE_TO)。
func (c *MoveControl) HasWanted() bool { return c.Op == OpMoveTo }

// SetWantedPosition は MoveControl.setWantedPosition。
func (c *MoveControl) SetWantedPosition(x, y, z, speed float64) {
	c.WantedX, c.WantedY, c.WantedZ, c.SpeedModifier = x, y, z, speed
	if c.Op != OpJumping {
		c.Op = OpMoveTo
	}
}

// Strafe は MoveControl.strafe。
func (c *MoveControl) Strafe(fwd, right float32) {
	c.Op = OpStrafe
	c.StrafeForwards, c.StrafeRight = fwd, right
	c.SpeedModifier = 0.25
}

func (c *MoveControl) rotlerp(a, b, max float32) float32 {
	d := WrapDegrees(b - a)
	if d > max {
		d = max
	}
	if d < -max {
		d = -max
	}
	f := a + d
	if f < 0 {
		f += 360
	} else if f > 360 {
		f -= 360
	}
	return f
}

// Tick は MoveControl.tick。
func (c *MoveControl) Tick() {
	m := c.m
	switch c.Op {
	case OpStrafe:
		speed := float32(m.AttrSpeed())
		f2 := float32(c.SpeedModifier) * speed
		f3, f4 := c.StrafeForwards, c.StrafeRight
		f5 := float32(math.Sqrt(float64(f3*f3 + f4*f4)))
		if f5 < 1 {
			f5 = 1
		}
		f5 = f2 / f5
		f3 *= f5
		f4 *= f5
		sin := Sin(float64(m.Yaw * 0.017453292))
		cos := Cos(float64(m.Yaw * 0.017453292))
		f8 := f3*cos - f4*sin
		f9 := f4*cos + f3*sin
		if !c.isWalkable(f8, f9) {
			c.StrafeForwards = 1
			c.StrafeRight = 0
		}
		m.SetSpeed(f2)
		m.ZZA = c.StrafeForwards
		m.XXA = c.StrafeRight
		c.Op = OpWait
	case OpMoveTo:
		c.Op = OpWait
		dx := c.WantedX - m.X
		dz := c.WantedZ - m.Z
		dy := c.WantedY - m.Y
		d := dx*dx + dy*dy + dz*dz
		if d < 2.500000277905201e-7 {
			m.ZZA = 0
			return
		}
		yaw := float32(Atan2(dz, dx)*57.2957763671875) - 90.0
		m.Yaw = c.rotlerp(m.Yaw, yaw, 90)
		m.SetSpeed(float32(c.SpeedModifier * m.AttrSpeed()))
		bx, by, bz := m.BlockPos()
		s := st(m.W, bx, by, bz)
		if dy > float64(m.StepHeight()) && dx*dx+dz*dz < float64(max32(1, m.Dims[0])) ||
			len(s.Collision) > 0 && m.Y < collisionTop(s)+float64(by) && !isDoor(s.Block) && !isFence(s.Block) {
			m.Jump.Jump()
			c.Op = OpJumping
		}
	case OpJumping:
		m.SetSpeed(float32(c.SpeedModifier * m.AttrSpeed()))
		if m.OnGround || m.IsInLiquid() {
			c.Op = OpWait
		}
	default:
		m.ZZA = 0
	}
}

func max32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

// collisionTop は VoxelShape.max(Y)。
func collisionTop(s *blockstate.State) float64 {
	top := 0.0
	for i, b := range s.Collision {
		if i == 0 || b[4] > top {
			top = b[4]
		}
	}
	return top
}

func (c *MoveControl) isWalkable(dx, dz float32) bool {
	m := c.m
	if m.Nav == nil || m.Nav.Eval == nil {
		return true
	}
	return m.Nav.Eval.PathTypeAt(m, Floor(m.X+float64(dx)), Floor(m.Y), Floor(m.Z+float64(dz))) == PathWalkable
}

// --- JumpControl ---

// JumpControl は JumpControl。
type JumpControl struct {
	m    *Mob
	jump bool
}

func newJumpControl(m *Mob) *JumpControl { return &JumpControl{m: m} }
func (c *JumpControl) Jump()             { c.jump = true }
func (c *JumpControl) Tick() {
	c.m.Jumping = c.jump
	c.jump = false
}

// --- LookControl ---

// LookControl は LookControl。
type LookControl struct {
	m                          *Mob
	YMaxRotSpeed, XMaxRotAngle float32
	LookAtCooldown             int
	WantedX, WantedY, WantedZ  float64
}

func newLookControl(m *Mob) *LookControl { return &LookControl{m: m} }

// SetLookAt は LookControl.setLookAt(x,y,z)(既定の回転速度)。
func (c *LookControl) SetLookAt(x, y, z float64) {
	c.SetLookAtSpeed(x, y, z, float32(c.m.HeadRotSpeed()), float32(c.m.MaxHeadXRot()))
}

// SetLookAtSpeed は LookControl.setLookAt(x,y,z,yMax,xMax)。
func (c *LookControl) SetLookAtSpeed(x, y, z float64, ymax, xmax float32) {
	c.WantedX, c.WantedY, c.WantedZ = x, y, z
	c.YMaxRotSpeed, c.XMaxRotAngle = ymax, xmax
	c.LookAtCooldown = 2
}

// SetLookAtMob は LookControl.setLookAt(Entity)。
func (c *LookControl) SetLookAtMob(x, eyeOrMidY, z float64) { c.SetLookAt(x, eyeOrMidY, z) }

func (c *LookControl) yRotD() (float32, bool) {
	dx := c.WantedX - c.m.X
	dz := c.WantedZ - c.m.Z
	if math.Abs(dz) > 9.999999747378752e-6 || math.Abs(dx) > 9.999999747378752e-6 {
		return float32(Atan2(dz, dx)*57.2957763671875) - 90.0, true
	}
	return 0, false
}

func (c *LookControl) xRotD() (float32, bool) {
	dx := c.WantedX - c.m.X
	dy := c.WantedY - c.m.EyeY()
	dz := c.WantedZ - c.m.Z
	d := math.Sqrt(dx*dx + dz*dz)
	if math.Abs(dy) > 9.999999747378752e-6 || math.Abs(d) > 9.999999747378752e-6 {
		return float32(-(Atan2(dy, d) * 57.2957763671875)), true
	}
	return 0, false
}

// IsLookingAtTarget は LookControl.isLookingAtTarget。
func (c *LookControl) IsLookingAtTarget() bool { return c.LookAtCooldown > 0 }

// Tick は LookControl.tick。
func (c *LookControl) Tick() {
	m := c.m
	m.Pitch = 0
	if c.LookAtCooldown > 0 {
		c.LookAtCooldown--
		if y, ok := c.yRotD(); ok {
			m.YHeadRot = ApproachDegrees(m.YHeadRot, y, c.YMaxRotSpeed)
		}
		if x, ok := c.xRotD(); ok {
			m.Pitch = ApproachDegrees(m.Pitch, x, c.XMaxRotAngle)
		}
	} else {
		m.YHeadRot = ApproachDegrees(m.YHeadRot, m.YBodyRot, 10)
	}
	if !m.Nav.IsDone() {
		m.YHeadRot = RotateIfNecessary(m.YHeadRot, m.YBodyRot, float32(m.MaxHeadYRot()))
	}
}

// --- BodyRotationControl ---

// BodyRotation は BodyRotationControl。
type BodyRotation struct {
	m                  *Mob
	headStableTime     int
	lastStableYHeadRot float32
}

func (b *BodyRotation) isMoving() bool {
	dx, dz := b.m.X-b.m.OldX, b.m.Z-b.m.OldZ
	return dx*dx+dz*dz > 2.500000277905201e-7
}

// ClientTick は BodyRotationControl.clientTick。
func (b *BodyRotation) ClientTick() {
	m := b.m
	if b.isMoving() {
		m.YBodyRot = m.Yaw
		m.YHeadRot = RotateIfNecessary(m.YHeadRot, m.YBodyRot, float32(m.MaxHeadYRot()))
		b.lastStableYHeadRot = m.YHeadRot
		b.headStableTime = 0
		return
	}
	if float32(math.Abs(float64(m.YHeadRot-b.lastStableYHeadRot))) > 15 {
		b.headStableTime = 0
		b.lastStableYHeadRot = m.YHeadRot
		m.YBodyRot = RotateIfNecessary(m.YBodyRot, m.YHeadRot, float32(m.MaxHeadYRot()))
	} else {
		b.headStableTime++
		if b.headStableTime > 10 {
			f := ClampF(float32(b.headStableTime-10)/10, 0, 1)
			lim := float32(m.MaxHeadYRot()) * (1 - f)
			m.YBodyRot = RotateIfNecessary(m.YBodyRot, m.YHeadRot, lim)
		}
	}
}

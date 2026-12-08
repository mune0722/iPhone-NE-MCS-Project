package mob

import (
	"math"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
)

// computeModifiedFriction は LivingEntity.computeModifiedFriction(float)。
func computeModifiedFriction(f, mod float32) float32 {
	return ClampF(1-(1-f)*mod, 0, 1)
}

// effectiveGravity は LivingEntity.getEffectiveGravity(minecraft:gravity は 0.08)。
func (m *Mob) effectiveGravity() float64 { return 0.08 }

// flyingSpeed は LivingEntity.getFlyingSpeed(モブは 0.02)。
func (m *Mob) flyingSpeed() float32 { return 0.02 }

// frictionInfluencedSpeed は LivingEntity.getFrictionInfluencedSpeed。
func (m *Mob) frictionInfluencedSpeed(friction float32) float32 {
	if m.OnGround {
		if float64(friction) > 0.6 {
			return m.Speed * (0.21600002 / (friction * friction * friction))
		}
		return m.Speed
	}
	return m.flyingSpeed()
}

// inputVector は Entity.getInputVector(入力を向きに合わせて回す)。
func inputVector(in Vec3, speed, yaw float32) Vec3 {
	d := in.LengthSqr()
	if d < 1.0e-7 {
		return Vec3{}
	}
	v := in
	if d > 1 {
		v = in.Normalize()
	}
	v = v.Scale(float64(speed))
	f := float32(yaw) * 0.017453292
	sin := float64(Sin(float64(f)))
	cos := float64(Cos(float64(f)))
	return Vec3{v.X*cos - v.Z*sin, v.Y, v.Z*cos + v.X*sin}
}

// moveRelative は Entity.moveRelative。
func (m *Mob) moveRelative(speed float32, in Vec3) {
	v := inputVector(in, speed, m.Yaw)
	m.VX += v.X
	m.VY += v.Y
	m.VZ += v.Z
}

// OnClimbable は LivingEntity.onClimbable(はしごなど)。
func (m *Mob) OnClimbable() bool {
	if k, ok := m.Kind.(*SpiderData); ok { // Spider.onClimbable = isClimbing
		return k.Climbing
	}
	x, y, z := m.BlockPos()
	s := st(m.W, x, y, z)
	if isClimbable(s.Block) {
		return true
	}
	if isTrapdoor(s.Block) && s.Props["open"] == "true" {
		b := st(m.W, x, y-1, z)
		return b.Block == "minecraft:ladder" && b.Props["facing"] == s.Props["facing"]
	}
	return false
}

func (m *Mob) handleOnClimbable(v Vec3) Vec3 {
	if m.OnClimbable() {
		m.FallDistance = 0
		x := ClampD(v.X, -0.15000000596046448, 0.15000000596046448)
		z := ClampD(v.Z, -0.15000000596046448, 0.15000000596046448)
		y := math.Max(v.Y, -0.15000000596046448)
		return Vec3{x, y, z}
	}
	return v
}

func (m *Mob) handleRelativeFrictionAndCalculateMovement(in Vec3, friction float32) Vec3 {
	m.moveRelative(m.frictionInfluencedSpeed(friction), in)
	d := m.handleOnClimbable(Vec3{m.VX, m.VY, m.VZ})
	m.VX, m.VY, m.VZ = d.X, d.Y, d.Z
	m.MoveSelf(d)
	dm := Vec3{m.VX, m.VY, m.VZ}
	if (m.HorizontalCollision || m.Jumping) && m.OnClimbable() {
		dm.Y = 0.2
	}
	return dm
}

func (m *Mob) travelInAir(in Vec3) {
	var friction float32 = 1
	if m.OnGround {
		x, y, z := m.blockPosBelow()
		friction = computeModifiedFriction(friction32(st(m.W, x, y, z)), 1)
	}
	mv := m.handleRelativeFrictionAndCalculateMovement(in, friction)
	y := mv.Y
	y -= m.effectiveGravity()
	drag := float32(1)
	f9 := computeModifiedFriction(0.91, drag)
	f10 := friction * f9
	f11 := computeModifiedFriction(0.98, drag)
	m.VX, m.VY, m.VZ = mv.X*float64(f10), y*float64(f11), mv.Z*float64(f10)
}

func friction32(s *blockstate.State) float32 { return friction(s) }

// fluidJumpThreshold は LivingEntity.getFluidJumpThreshold。
func (m *Mob) fluidJumpThreshold() float64 {
	if float64(m.Dims[2]) < 0.4 {
		return 0
	}
	return 0.4
}

func (m *Mob) inShallowFluid(kind int) bool {
	h := m.FluidHeightWater
	if kind == 2 {
		h = m.FluidHeightLava
	}
	return h > 0 && h <= m.fluidJumpThreshold()
}

func (m *Mob) fluidAdjusted(gravity float64, falling bool, dm Vec3) Vec3 {
	if gravity != 0 && !m.Sprinting {
		var y float64
		if falling && math.Abs(dm.Y-0.005) >= 0.003 && math.Abs(dm.Y-gravity/16.0) < 0.003 {
			y = -0.003
		} else {
			y = dm.Y - gravity/16.0
		}
		return Vec3{dm.X, y, dm.Z}
	}
	return dm
}

func (m *Mob) jumpOutOfFluid(oldY float64) {
	if m.HorizontalCollision && m.IsFree(m.VX, m.VY+0.6000000238418579-m.Y+oldY, m.VZ) {
		m.VY = 0.30000001192092896
	}
}

func (m *Mob) travelInWater(in Vec3, gravity float64, falling bool, oldY float64) {
	slow := float32(0.8)
	if m.Sprinting {
		slow = 0.9
	}
	speed := float32(0.02)
	var eff float32 // minecraft:water_movement_efficiency(この 4 種は 0)
	if !m.OnGround {
		eff *= 0.5
	}
	if eff > 0 {
		slow += (0.54600006 - slow) * eff
		speed += (m.Speed - speed) * eff
	}
	m.moveRelative(speed, in)
	m.MoveSelf(Vec3{m.VX, m.VY, m.VZ})
	dm := Vec3{m.VX, m.VY, m.VZ}
	if m.HorizontalCollision && m.OnClimbable() {
		dm.Y = 0.2
	}
	dm = Vec3{dm.X * float64(slow), dm.Y * 0.800000011920929, dm.Z * float64(slow)}
	r := m.fluidAdjusted(gravity, falling, dm)
	m.VX, m.VY, m.VZ = r.X, r.Y, r.Z
	m.jumpOutOfFluid(oldY)
}

func (m *Mob) travelInLava(in Vec3, gravity float64, falling bool, oldY float64) {
	m.moveRelative(0.02, in)
	m.MoveSelf(Vec3{m.VX, m.VY, m.VZ})
	if m.inShallowFluid(2) {
		dm := Vec3{m.VX * 0.5, m.VY * 0.800000011920929, m.VZ * 0.5}
		r := m.fluidAdjusted(gravity, falling, dm)
		m.VX, m.VY, m.VZ = r.X, r.Y, r.Z
	} else {
		m.VX, m.VY, m.VZ = m.VX*0.5, m.VY*0.5, m.VZ*0.5
	}
	if gravity != 0 {
		m.VY += -gravity / 4.0
	}
	m.jumpOutOfFluid(oldY)
}

// Travel は LivingEntity.travel(入力は xxa, yya, zza)。
func (m *Mob) Travel(in Vec3) {
	x, y, z := m.BlockPos()
	if m.IsInLiquid() && !m.standsOnFluid(fluidKind(st(m.W, x, y, z))) {
		falling := m.VY <= 0
		oldY := m.Y
		g := m.effectiveGravity()
		if m.IsInWater() {
			m.travelInWater(in, g, falling, oldY)
		} else {
			m.travelInLava(in, g, falling, oldY)
		}
		return
	}
	m.travelInAir(in)
}

func (m *Mob) standsOnFluid(kind int) bool { return false }

// jumpPower は LivingEntity.getJumpPower(minecraft:jump_strength × ブロックの跳ねにくさ)。
func (m *Mob) jumpPower() float32 {
	return float32(0.41999998688697815)*1*m.blockJumpFactor() + 0
}

// JumpFromGround は LivingEntity.jumpFromGround。
func (m *Mob) JumpFromGround() {
	f := m.jumpPower()
	if f <= 1.0e-5 {
		return
	}
	m.VY = math.Max(float64(f), m.VY)
	if m.Sprinting {
		r := float32(m.Yaw) * 0.017453292
		m.VX += -float64(Sin(float64(r))) * 0.2
		m.VZ += float64(Cos(float64(r))) * 0.2
	}
	m.NeedsSync = true
}

func (m *Mob) jumpInLiquid() { m.VY += 0.03999999910593033 }

// AiStep は LivingEntity.aiStep(サーバー側)。serverAiStep は Mob 側で呼ぶ。
func (m *Mob) AiStep(serverAi func()) {
	if m.NoJumpDelay > 0 {
		m.NoJumpDelay--
	}
	dx, dy, dz := m.VX, m.VY, m.VZ
	if math.Abs(dx) < 0.003 {
		dx = 0
	}
	if math.Abs(dz) < 0.003 {
		dz = 0
	}
	if math.Abs(dy) < 0.003 {
		dy = 0
	}
	m.VX, m.VY, m.VZ = dx, dy, dz
	if m.isImmobile() {
		m.Jumping = false
		m.XXA, m.ZZA = 0, 0
	} else if !m.NoAI {
		serverAi()
	}
	if m.Jumping {
		fh := m.FluidHeightWater
		if m.IsInLava() {
			fh = m.FluidHeightLava
		}
		inWater := m.IsInWater() && fh > 0
		thr := m.fluidJumpThreshold()
		switch {
		case inWater && (!m.OnGround || fh > thr):
			m.jumpInLiquid()
		case m.IsInLava() && (!m.OnGround || !m.inShallowFluid(2)):
			m.jumpInLiquid()
		case (m.OnGround || inWater && fh <= thr) && m.NoJumpDelay == 0:
			m.JumpFromGround()
			m.NoJumpDelay = 10
		}
	} else {
		m.NoJumpDelay = 0
	}
	if !m.NoAI {
		m.Travel(Vec3{float64(m.XXA), float64(m.YYA), float64(m.ZZA)})
	}
}

func (m *Mob) isImmobile() bool { return m.IsDeadOrDying() }

// IsDeadOrDying は LivingEntity.isDeadOrDying(体力 0 以下)。
func (m *Mob) IsDeadOrDying() bool { return m.Health <= 0 }

// IsAlive は LivingEntity.isAlive。
func (m *Mob) IsAlive() bool { return !m.Removed && m.Health > 0 }

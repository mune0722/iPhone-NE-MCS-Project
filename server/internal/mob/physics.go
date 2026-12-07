package mob

import (
	"math"
	"sort"
)

// supportPos は Entity.mainSupportingBlockPos(足を支えているブロック)。
type supportPos struct {
	X, Y, Z int
	Ok      bool
}

// findSupportingBlock は BlockGetter.findSupportingBlock(箱に触れるブロックのうち、実体の位置に一番近いもの)。
func (m *Mob) findSupportingBlock(bb AABB) supportPos {
	var best supportPos
	bestD := math.MaxFloat64
	for x := Floor(bb.MinX - eps); x <= Floor(bb.MaxX+eps); x++ {
		for y := Floor(bb.MinY - eps); y <= Floor(bb.MaxY+eps); y++ {
			for z := Floor(bb.MinZ - eps); z <= Floor(bb.MaxZ+eps); z++ {
				hit := false
				for _, s := range collisionBoxes(m.W, x, y, z, nil) {
					if bb.Intersects(s) {
						hit = true
						break
					}
				}
				if !hit {
					continue
				}
				dx, dy, dz := float64(x)+0.5-m.X, float64(y)+0.5-m.Y, float64(z)+0.5-m.Z
				d := dx*dx + dy*dy + dz*dz
				// 同じ距離なら BlockPos.compareTo(y → z → x)が大きい方
				if d < bestD || (d == bestD && best.Ok && (best.Y < y || (best.Y == y && (best.Z < z || (best.Z == z && best.X < x))))) {
					best, bestD = supportPos{x, y, z, true}, d
				}
			}
		}
	}
	return best
}

// checkSupportingBlock は Entity.checkSupportingBlock(onGround, movement)。
func (m *Mob) checkSupportingBlock(onGround bool, movement *Vec3) {
	if !onGround {
		m.onGroundNoBlocks = false
		m.support = supportPos{}
		return
	}
	bb := m.box
	thin := AABB{bb.MinX, bb.MinY - 1.0e-6, bb.MinZ, bb.MaxX, bb.MinY, bb.MaxZ}
	p := m.findSupportingBlock(thin)
	if p.Ok || m.onGroundNoBlocks {
		m.support = p
	} else if movement != nil {
		p = m.findSupportingBlock(thin.Move(-movement.X, 0, -movement.Z))
		m.support = p
	}
	m.onGroundNoBlocks = !p.Ok
}

// SetOnGroundWithMovement は Entity.setOnGroundWithMovement(onGround, horizontalCollision, movement)。
func (m *Mob) setOnGroundWithMovement(onGround, hc bool, movement Vec3) {
	m.OnGround = onGround
	m.HorizontalCollision = hc
	m.checkSupportingBlock(onGround, &movement)
}

// onPos は Entity.getOnPos(offset)。
func (m *Mob) onPos(offset float32) (int, int, int) {
	if m.support.Ok {
		p := m.support
		if offset > 1.0e-5 {
			s := st(m.W, p.X, p.Y, p.Z)
			if float64(offset) <= 0.5 && isFence(s.Block) || isWall(s.Block) || isFenceGate(s.Block) {
				return p.X, p.Y, p.Z
			}
			return p.X, Floor(m.Y - float64(offset)), p.Z
		}
		return p.X, p.Y, p.Z
	}
	return Floor(m.X), Floor(m.Y - float64(offset)), Floor(m.Z)
}

// blockPosBelowThatAffectsMyMovement は getBlockPosBelowThatAffectsMyMovement(getOnPos(0.500001))。
func (m *Mob) blockPosBelow() (int, int, int) { return m.onPos(0.500001) }

// collide は Entity.collide(段差の乗り越えつき)。
func (m *Mob) collide(mv Vec3) Vec3 {
	bb := m.box
	var collided Vec3
	if mv.LengthSqr() == 0 {
		collided = mv
	} else {
		collided = collideWithShapes(mv, bb, shapes(m.W, bb.ExpandTowards(mv.X, mv.Y, mv.Z)))
	}
	xc := mv.X != collided.X
	yc := mv.Y != collided.Y
	zc := mv.Z != collided.Z
	below := yc && mv.Y < 0
	maxUp := m.StepHeight()
	if maxUp > 0 && (below || m.OnGround) && (xc || zc) {
		bb2 := bb
		if below {
			bb2 = bb.Move(0, collided.Y, 0)
		}
		bb3 := bb2.ExpandTowards(mv.X, float64(maxUp), mv.Z)
		if !below {
			bb3 = bb3.ExpandTowards(0, -9.999999747378752e-6, 0)
		}
		sh := shapes(m.W, bb3)
		for _, h := range stepHeights(bb2, sh, maxUp, float32(collided.Y)) {
			step := collideWithShapes(Vec3{mv.X, float64(h), mv.Z}, bb2, sh)
			if step.HorizontalSqr() > collided.HorizontalSqr() {
				d := bb.MinY - bb2.MinY
				return Vec3{step.X, step.Y - d, step.Z}
			}
		}
	}
	return collided
}

// stepHeights は Entity.collectCandidateStepUpHeights(重複なし・昇順)。
func stepHeights(bb AABB, sh []AABB, maxUp, dy float32) []float32 {
	var hs []float32
	add := func(h float32) {
		if h < 0 || h == dy || h > maxUp {
			return
		}
		for _, o := range hs {
			if o == h {
				return
			}
		}
		hs = append(hs, h)
	}
	for _, s := range sh {
		// VoxelShape.getCoords(Y) は箱の下端と上端(昇順)。maxUp を超えたらその形は打ち切り。
		for _, c := range [2]float64{s.MinY, s.MaxY} {
			h := float32(c - bb.MinY)
			if h < 0 || h == dy {
				continue
			}
			if h > maxUp {
				break
			}
			add(h)
		}
	}
	sort.Slice(hs, func(i, j int) bool { return hs[i] < hs[j] })
	return hs
}

// StepHeight は minecraft:step_height(既定 0.6、モブは 0.6)。
func (m *Mob) StepHeight() float32 { return 0.6 }

// MoveSelf は Entity.move(MoverType.SELF, movement)。
func (m *Mob) MoveSelf(mv Vec3) {
	if m.stuck.LengthSqr() > 1.0e-7 {
		mv = Vec3{mv.X * m.stuck.X, mv.Y * m.stuck.Y, mv.Z * m.stuck.Z}
		m.stuck = Vec3{}
		m.VX, m.VY, m.VZ = 0, 0, 0
	}
	col := m.collide(mv)
	d := col.LengthSqr()
	if d > 1.0e-7 || mv.LengthSqr()-d < 1.0e-7 {
		if m.FallDistance != 0 && d >= 1 && m.fallResetting(col) {
			m.FallDistance = 0
		}
		m.OldX, m.OldY, m.OldZ = m.X, m.Y, m.Z
		m.SetPos(m.X+col.X, m.Y+col.Y, m.Z+col.Z)
	}
	xdiff := !Equal(mv.X, col.X)
	zdiff := !Equal(mv.Z, col.Z)
	m.HorizontalCollision = xdiff || zdiff
	{ // isLocalInstanceAuthoritative はサーバーでは常に true
		m.VerticalCollision = mv.Y != col.Y
		m.VerticalCollisionBelow = m.VerticalCollision && mv.Y < 0
		m.setOnGroundWithMovement(m.VerticalCollisionBelow, m.HorizontalCollision, col)
	}
	m.MinorHorizontalCollision = m.HorizontalCollision && m.isHorizontalCollisionMinor(col)
	// getOnPosLegacy(0.2)・落下
	x, y, z := m.legacyOnPos()
	m.checkFallDamage(col.Y, m.OnGround, x, y, z)
	if m.Removed {
		return
	}
	if math.Abs(mv.Y) > 0 && m.VerticalCollision || m.HorizontalCollision {
		m.restitute(xdiff, zdiff, col)
	}
	m.applyMovementEmission(col, x, y, z)
	sf := float64(m.blockSpeedFactor())
	m.VX, m.VZ = m.VX*sf, m.VZ*sf
}

// isHorizontalCollisionMinor は Entity.isHorizontalCollisionMinor(モブでは常に false)。
func (m *Mob) isHorizontalCollisionMinor(col Vec3) bool { return false }

// legacyOnPos は Entity.getOnPosLegacy(getOnPos(0.2))。
func (m *Mob) legacyOnPos() (int, int, int) { return m.onPos(0.2) }

// blockBounciness は Entity.getBlockBounciness(Block.getBounceRestitution、生き物は 1 倍・他は 0.8 倍)。
func blockBounciness(block string) float64 {
	switch block {
	case "minecraft:slime_block":
		return 1
	}
	if len(block) > 4 && block[len(block)-4:] == "_bed" {
		return float64(float32(0.66))
	}
	return 0
}

// restitute は Entity.restituteMovementAfterCollisions(普通のブロックは 0 にするだけ、粘液ブロック・ベッドは跳ね返る)。
func (m *Mob) restitute(xc, zc bool, collided Vec3) {
	var bounce float64 // getEntityBounciness
	dm := Vec3{m.VX, m.VY, m.VZ}
	nd := dm
	if xc {
		nd.X = -dm.X * bounce
	}
	if zc {
		nd.Z = -dm.Z * bounce
	}
	bounced := false
	if m.VerticalCollision {
		x, y, z := m.legacyOnPos()
		block := st(m.W, x, y, z).Block
		if m.VerticalCollisionBelow {
			if -dm.Y > m.effectiveGravity() && !m.isShiftKeyDown() && block != "" {
				bounce = math.Max(bounce, blockBounciness(block))
			} else {
				bounce = 0
			}
		}
		var a, b float64
		if bounce > 0 {
			r := collided.Y / dm.Y
			a = r * m.effectiveGravity()
			b = 1 + r*(float64(float32(0.98))-1)
			bounced = true
		} else {
			a, b = 0, 1
		}
		nd.Y = (a - dm.Y) * b * bounce
		_ = bounced
	}
	m.VX, m.VY, m.VZ = nd.X, nd.Y, nd.Z
}

func (m *Mob) isShiftKeyDown() bool { return false }

// blockSpeedFactor は Entity.getBlockSpeedFactor(いまいるブロックと、真下のブロックの速度係数)。
func (m *Mob) blockSpeedFactor() float32 {
	x, y, z := m.BlockPos()
	s := st(m.W, x, y, z)
	f := speedFactor(s)
	if s.Block == "minecraft:water" || s.Block == "minecraft:bubble_column" {
		return f
	}
	if f == 1 {
		bx, by, bz := m.blockPosBelow()
		return speedFactor(st(m.W, bx, by, bz))
	}
	return f
}

// blockJumpFactor は LivingEntity.getBlockJumpFactor。
func (m *Mob) blockJumpFactor() float32 {
	x, y, z := m.BlockPos()
	f := jumpFactor(st(m.W, x, y, z))
	if float64(f) == 1 {
		bx, by, bz := m.blockPosBelow()
		return jumpFactor(st(m.W, bx, by, bz))
	}
	return f
}

// checkFallDamage は LivingEntity.checkFallDamage → Entity.checkFallDamage。
func (m *Mob) checkFallDamage(ya float64, onGround bool, x, y, z int) {
	if !m.IsInWater() {
		m.updateInWater()
	}
	if !m.IsInWater() && ya < 0 {
		m.FallDistance -= ya
	}
	if onGround {
		if m.FallDistance > 0 {
			m.fallOn(x, y, z)
		}
		m.FallDistance = 0
	}
}

// FallPlan は Block.fallOn が決めた Entity.causeFallDamage の引数(サーバーが耕地・ウミガメの卵などの副作用まで済ませる)。
type FallPlan struct {
	Cause      bool
	Dist       float64
	Mult       float32
	DamageType string // 空なら minecraft:fall
	PostSound  string // causeFallDamage が真を返したときの Entity.playSound
	PostVol    float32
	PostPitch  float32
}

// FallOnWorld は Block.fallOn を実装した World(任意)。
type FallOnWorld interface {
	FallOn(m *Mob, x, y, z int, dist float64) FallPlan
}

// fallOn は Entity.checkFallDamage の Block.fallOn → causeFallDamage。
func (m *Mob) fallOn(x, y, z int) {
	if fw, ok := m.W.(FallOnWorld); ok {
		p := fw.FallOn(m, x, y, z, m.FallDistance)
		if p.Cause && m.causeFall(p.Dist, p.Mult, p.DamageType) && p.PostSound != "" {
			m.playSound(p.PostSound, p.PostVol, p.PostPitch)
		}
		return
	}
	block := st(m.W, x, y, z).Block
	switch {
	case block == "minecraft:hay_block":
		m.causeFall(m.FallDistance, 0.2, "")
	case block == "minecraft:slime_block":
		m.causeFall(m.FallDistance, 0, "")
	case len(block) > 4 && block[len(block)-4:] == "_bed":
		m.causeFall(m.FallDistance*float64(float32(1)-0.5), 1, "") // Properties.fallDistanceReduction(0.5)
	default:
		m.causeFall(m.FallDistance, 1, "")
	}
}

// fallResetting は move の途中で水・はしご・蜘蛛の巣などを通ったか(ClipContext.Block.FALLDAMAGE_RESETTING)。
// 経路を 1 点ずつ調べ、落下ダメージをなくすブロック(水・クモの巣・はしご・ツタなど)に触れたら true。
func (m *Mob) fallResetting(col Vec3) bool {
	l := math.Min(col.Length(), 8)
	n := col.Normalize().Scale(l)
	steps := int(math.Ceil(l * 4))
	for i := 1; i <= steps; i++ {
		t := float64(i) / float64(steps)
		x, y, z := Floor(m.X+n.X*t), Floor(m.Y+n.Y*t), Floor(m.Z+n.Z*t)
		s := st(m.W, x, y, z)
		if fluidKind(s) == 1 || fallResetBlock(s.Block) {
			return true
		}
	}
	return false
}

func fallResetBlock(b string) bool {
	switch b {
	case "minecraft:cobweb", "minecraft:ladder", "minecraft:vine", "minecraft:scaffolding", "minecraft:sweet_berry_bush",
		"minecraft:powder_snow", "minecraft:twisting_vines", "minecraft:twisting_vines_plant", "minecraft:weeping_vines",
		"minecraft:weeping_vines_plant", "minecraft:cave_vines", "minecraft:cave_vines_plant", "minecraft:honey_block", "minecraft:slime_block":
		return true
	}
	return false
}

package mob

import (
	"math"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/chunk"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

// このファイルは ai.util の RandomPos・DefaultRandomPos・LandRandomPos・GoalUtils(26.3 の javap で読んで合わせた)。
// Math.sin / Math.cos は fdlibm 相当の rng.StrictSin / StrictCos で置き換えた(HotSpot の intrinsic と 1ulp 違う可能性は残る。要確認)。
// 要確認: walkTargetValue は Animal のもの(PathfinderMob 既定は 0)。非 Animal のモブには別途。

// Lighting は World が実装すると明るさが分かる(LevelReader.getMaxLocalRawBrightness)。
type Lighting interface {
	MaxLocalRawBrightness(x, y, z int) int
}

// Pos3 は BlockPos。
type Pos3 struct{ X, Y, Z int }

func containing(x, y, z float64) Pos3 { return Pos3{Floor(x), Floor(y), Floor(z)} }

// HasHome は PathfinderMob.hasHome(行動範囲の制限がある)。
func (m *Mob) HasHome() bool { return m.Restrict.Enabled }

func (m *Mob) homeRadius() int { return int(m.Restrict.Radius) }

// isWithinHome は Mob.isWithinHome(BlockPos)。
func (m *Mob) isWithinHome(p Pos3) bool {
	if !m.Restrict.Enabled {
		return true
	}
	dx := float64(m.Restrict.Center[0] - p.X)
	dy := float64(m.Restrict.Center[1] - p.Y)
	dz := float64(m.Restrict.Center[2] - p.Z)
	r := m.homeRadius()
	return dx*dx+dy*dy+dz*dz < float64(r*r)
}

// closerToCenterThan は BlockPos.closerToCenterThan(position, distance)。
func closerToCenterThan(c Pos3, x, y, z, dist float64) bool {
	dx := float64(c.X) + 0.5 - x
	dy := float64(c.Y) + 0.5 - y
	dz := float64(c.Z) + 0.5 - z
	return dx*dx+dy*dy+dz*dz < dist*dist
}

// mobRestricted は GoalUtils.mobRestricted。
func (m *Mob) mobRestricted(r float64) bool {
	if !m.Restrict.Enabled {
		return false
	}
	c := Pos3{m.Restrict.Center[0], m.Restrict.Center[1], m.Restrict.Center[2]}
	return closerToCenterThan(c, m.X, m.Y, m.Z, float64(m.homeRadius())+r+1.0)
}

// maxLocalRawBrightness は LevelReader.getMaxLocalRawBrightness(明るさが分からない世界では 15)。
func (m *Mob) maxLocalRawBrightness(x, y, z int) int {
	if l, ok := m.W.(Lighting); ok {
		return l.MaxLocalRawBrightness(x, y, z)
	}
	return 15
}

// pathfindingCostFromLightLevels は LevelReader.getPathfindingCostFromLightLevels(明るいほど大きい)。
func (m *Mob) pathfindingCostFromLightLevels(x, y, z int) float32 {
	f := float32(m.maxLocalRawBrightness(x, y, z)) / 15.0
	g := f / (4.0 - float32(3.0*f))
	// Mth.lerp(ambientLight 0, g, 1)
	v := g + float32(0*(1-g))
	return v - 0.5
}

// walkTargetValue は Animal.getWalkTargetValue(草の上は 10、そうでなければ明るさ)。
func (m *Mob) walkTargetValue(p Pos3) float32 {
	if st(m.W, p.X, p.Y-1, p.Z).Block == "minecraft:grass_block" {
		return 10
	}
	return m.pathfindingCostFromLightLevels(p.X, p.Y, p.Z)
}

func isOutsideBuildHeight(y int) bool { return y < chunk.MinY || y >= chunk.MinY+chunk.Height }

// isNotStable は GoalUtils.isNotStable(!isStableDestination)。
func (m *Mob) isNotStable(p Pos3) bool { return !m.Nav.IsStableDestination(p.X, p.Y, p.Z) }

// hasMalus は GoalUtils.hasMalus(その場所の PathType の通りにくさが 0 ではない)。
func (m *Mob) hasMalus(p Pos3) bool {
	return m.PathfindingMalusOf(getPathType(m.W, p.X, p.Y, p.Z)) != 0
}

// generateRandomDirection は RandomPos.generateRandomDirection。
func (m *Mob) generateRandomDirection(h, v int) Pos3 {
	x := m.nextInt(2*h+1) - h
	y := m.nextInt(2*v+1) - v
	z := m.nextInt(2*h+1) - h
	return Pos3{x, y, z}
}

// generateRandomDirectionWithinRadians は RandomPos.generateRandomDirectionWithinRadians。ok=false なら null。
func (m *Mob) generateRandomDirectionWithinRadians(minH, maxH float64, vRange, yRange int, x, z, maxAngle float64) (Pos3, bool) {
	d := Atan2(z, x) - 1.5707963705062866
	e := d + float64(float32(2.0*m.nextFloat())-1.0)*maxAngle
	t := math.Sqrt(m.R.NextDouble())
	f := (minH + t*(maxH-minH)) * float64(float32(1.4142135623730951))
	g := -f * rng.StrictSin(e)
	h := f * rng.StrictCos(e)
	if math.Abs(g) > maxH || math.Abs(h) > maxH {
		return Pos3{}, false
	}
	l := m.nextInt(2*vRange+1) - vRange + yRange
	return containing(g, float64(l), h), true
}

// generateRandomPosTowardDirection は RandomPos.generateRandomPosTowardDirection(mob, horizontalRange, random, direction)。
func (m *Mob) generateRandomPosTowardDirection(horizontalRange float64, dir Pos3) Pos3 {
	d, e := float64(dir.X), float64(dir.Z)
	if m.HasHome() && horizontalRange > 1.0 {
		hx, hz := float64(m.Restrict.Center[0]), float64(m.Restrict.Center[2])
		if m.X > hx {
			d -= m.R.NextDouble() * horizontalRange / 2.0
		} else {
			d += m.R.NextDouble() * horizontalRange / 2.0
		}
		if m.Z > hz {
			e -= m.R.NextDouble() * horizontalRange / 2.0
		} else {
			e += m.R.NextDouble() * horizontalRange / 2.0
		}
	}
	return containing(d+m.X, float64(dir.Y)+m.Y, e+m.Z)
}

// generateRandomPos は RandomPos.generateRandomPos(supplier, scorer)。10 回引いて一番高いもの(同点は先)。
func (m *Mob) generateRandomPos(supplier func() (Pos3, bool)) (Vec3, bool) {
	best := math.Inf(-1)
	var bp Pos3
	found := false
	for i := 0; i < 10; i++ {
		p, ok := supplier()
		if !ok {
			continue
		}
		v := float64(m.walkTargetValue(p))
		if v > best {
			best = v
			bp = p
			found = true
		}
	}
	if !found {
		return Vec3{}, false
	}
	return Vec3{float64(bp.X) + 0.5, float64(bp.Y), float64(bp.Z) + 0.5}, true
}

// defaultTowardDirection は DefaultRandomPos.generateRandomPosTowardDirection(制限・安定・通りにくさで弾く)。
func (m *Mob) defaultTowardDirection(h int, restricted bool, dir Pos3) (Pos3, bool) {
	p := m.generateRandomPosTowardDirection(float64(h), dir)
	if isOutsideBuildHeight(p.Y) || (restricted && !m.isWithinHome(p)) || m.isNotStable(p) || m.hasMalus(p) {
		return Pos3{}, false
	}
	return p, true
}

// DefaultRandomPosGet は DefaultRandomPos.getPos(mob, h, v)。
func (m *Mob) DefaultRandomPosGet(h, v int) (Vec3, bool) {
	restricted := m.mobRestricted(float64(h))
	return m.generateRandomPos(func() (Pos3, bool) {
		dir := m.generateRandomDirection(h, v)
		return m.defaultTowardDirection(h, restricted, dir)
	})
}

// DefaultRandomPosTowards は DefaultRandomPos.getPosTowards(mob, h, v, towards, maxAngle)。
func (m *Mob) DefaultRandomPosTowards(h, v int, towards Vec3, maxAngle float64) (Vec3, bool) {
	d := towards.Sub(Vec3{m.X, m.Y, m.Z})
	restricted := m.mobRestricted(float64(h))
	return m.generateRandomPos(func() (Pos3, bool) {
		dir, ok := m.generateRandomDirectionWithinRadians(0, float64(h), v, 0, d.X, d.Z, maxAngle)
		if !ok {
			return Pos3{}, false
		}
		return m.defaultTowardDirection(h, restricted, dir)
	})
}

// DefaultRandomPosAway は DefaultRandomPos.getPosAway(mob, h, v, avoid)。
func (m *Mob) DefaultRandomPosAway(h, v int, avoid Vec3) (Vec3, bool) {
	d := Vec3{m.X, m.Y, m.Z}.Sub(avoid)
	restricted := m.mobRestricted(float64(h))
	return m.generateRandomPos(func() (Pos3, bool) {
		dir, ok := m.generateRandomDirectionWithinRadians(0, float64(h), v, 0, d.X, d.Z, 1.5707963705062866)
		if !ok {
			return Pos3{}, false
		}
		return m.defaultTowardDirection(h, restricted, dir)
	})
}

// --- LandRandomPos ---

// landTowardDirection は LandRandomPos.generateRandomPosTowardDirection(制限・安定で弾く。通りにくさは見ない)。
func (m *Mob) landTowardDirection(h float64, restricted bool, dir Pos3) (Pos3, bool) {
	p := m.generateRandomPosTowardDirection(h, dir)
	if isOutsideBuildHeight(p.Y) || (restricted && !m.isWithinHome(p)) || m.isNotStable(p) {
		return Pos3{}, false
	}
	return p, true
}

func (m *Mob) isSolidAt(p Pos3) bool { return st(m.W, p.X, p.Y, p.Z).Solid }

// movePosUpOutOfSolid は LandRandomPos.movePosUpOutOfSolid。
func (m *Mob) movePosUpOutOfSolid(p Pos3) (Pos3, bool) {
	maxY := chunk.MinY + chunk.Height - 1
	if m.isSolidAt(p) {
		q := Pos3{p.X, p.Y + 1, p.Z}
		for q.Y <= maxY && m.isSolidAt(q) {
			q.Y++
		}
		p = q
	}
	if fluidKind(st(m.W, p.X, p.Y, p.Z)) == 1 || m.hasMalus(p) {
		return Pos3{}, false
	}
	return p, true
}

// LandRandomPosGet は LandRandomPos.getPos(mob, h, v)。
func (m *Mob) LandRandomPosGet(h, v int) (Vec3, bool) {
	restricted := m.mobRestricted(float64(h))
	return m.generateRandomPos(func() (Pos3, bool) {
		dir := m.generateRandomDirection(h, v)
		p, ok := m.landTowardDirection(float64(h), restricted, dir)
		if !ok {
			return Pos3{}, false
		}
		return m.movePosUpOutOfSolid(p)
	})
}

func (m *Mob) landInDirection(minH, maxH float64, v int, d Vec3, restricted bool) (Vec3, bool) {
	return m.generateRandomPos(func() (Pos3, bool) {
		dir, ok := m.generateRandomDirectionWithinRadians(minH, maxH, v, 0, d.X, d.Z, 1.5707963705062866)
		if !ok {
			return Pos3{}, false
		}
		p, ok := m.landTowardDirection(maxH, restricted, dir)
		if !ok {
			return Pos3{}, false
		}
		return m.movePosUpOutOfSolid(p)
	})
}

// LandRandomPosTowards は LandRandomPos.getPosTowards(mob, h, v, towards)。
func (m *Mob) LandRandomPosTowards(h, v int, towards Vec3) (Vec3, bool) {
	d := towards.Sub(Vec3{m.X, m.Y, m.Z})
	return m.landInDirection(0, float64(h), v, d, m.mobRestricted(float64(h)))
}

// LandRandomPosAway は LandRandomPos.getPosAway(mob, h, v, avoid)(minH = 0)。
func (m *Mob) LandRandomPosAway(h, v int, avoid Vec3) (Vec3, bool) {
	return m.landPosAway(0, float64(h), v, avoid)
}

func (m *Mob) landPosAway(minH, maxH float64, v int, avoid Vec3) (Vec3, bool) {
	d := Vec3{m.X, m.Y, m.Z}.Sub(avoid)
	if d.Length() == 0 {
		d = Vec3{m.R.NextDouble() - 0.5, 0, m.R.NextDouble() - 0.5}
	}
	return m.landInDirection(minH, maxH, v, d, m.mobRestricted(maxH))
}

package mob

import "math"

// このファイルは BlockGetter.clip(ClipContext) のうち「視線が通るか」(結果が MISS か)に要る部分。
// 26.3 の BlockGetter.traverseBlocks・VoxelShape.clip・AABB.clip を javap で読んで合わせた。
// 当たりの種類は衝突の形(ClipContext.Block.COLLIDER)、液体は見ない(Fluid.NONE)。

func mthLerp(d, a, b float64) float64 { return a + float64(d*(b-a)) }

func mthSign(d float64) int {
	if d == 0 {
		return 0
	}
	if d > 0 {
		return 1
	}
	return -1
}

func mthFrac(d float64) float64 { return d - math.Floor(d) }

// clipHits は World に対する Level.clip(from, to, COLLIDER, NONE) が MISS 以外か。
func clipHits(w World, from, to Vec3) bool {
	if from == to {
		return false
	}
	dx, dy, dz := mthLerp(-1.0e-7, to.X, from.X), mthLerp(-1.0e-7, to.Y, from.Y), mthLerp(-1.0e-7, to.Z, from.Z)
	gx, gy, gz := mthLerp(-1.0e-7, from.X, to.X), mthLerp(-1.0e-7, from.Y, to.Y), mthLerp(-1.0e-7, from.Z, to.Z)
	x, y, z := Floor(gx), Floor(gy), Floor(gz)
	if cellHit(w, x, y, z, from, to) {
		return true
	}
	ax, ay, az := dx-gx, dy-gy, dz-gz
	sx, sy, sz := mthSign(ax), mthSign(ay), mthSign(az)
	stepX, stepY, stepZ := math.MaxFloat64, math.MaxFloat64, math.MaxFloat64
	if sx != 0 {
		stepX = float64(sx) / ax
	}
	if sy != 0 {
		stepY = float64(sy) / ay
	}
	if sz != 0 {
		stepZ = float64(sz) / az
	}
	var fx, fy, fz float64
	if sx > 0 {
		fx = 1 - mthFrac(gx)
	} else {
		fx = mthFrac(gx)
	}
	if sy > 0 {
		fy = 1 - mthFrac(gy)
	} else {
		fy = mthFrac(gy)
	}
	if sz > 0 {
		fz = 1 - mthFrac(gz)
	} else {
		fz = mthFrac(gz)
	}
	m, n, o := stepX*fx, stepY*fy, stepZ*fz
	for m <= 1 || n <= 1 || o <= 1 {
		if m < n {
			if m < o {
				x += sx
				m += stepX
			} else {
				z += sz
				o += stepZ
			}
		} else if n < o {
			y += sy
			n += stepY
		} else {
			z += sz
			o += stepZ
		}
		if cellHit(w, x, y, z, from, to) {
			return true
		}
	}
	return false
}

// cellHit は 1 マスの衝突の形に対する VoxelShape.clip が当たりを返すか。
func cellHit(w World, x, y, z int, from, to Vec3) bool {
	s := st(w, x, y, z)
	if len(s.Collision) == 0 {
		return false
	}
	d := to.Sub(from)
	if d.LengthSqr() < 1.0e-7 {
		return false
	}
	p := from.Add(d.Scale(0.001))
	px, py, pz := p.X-float64(x), p.Y-float64(y), p.Z-float64(z)
	for _, b := range s.Collision {
		if px >= b[0] && px < b[3] && py >= b[1] && py < b[4] && pz >= b[2] && pz < b[5] {
			return true // isFullWide: 始点のすぐ先が形の中
		}
	}
	scale := 1.0
	hit := false
	for _, b := range s.Collision {
		bx := [6]float64{float64(x) + b[0], float64(y) + b[1], float64(z) + b[2], float64(x) + b[3], float64(y) + b[4], float64(z) + b[5]}
		if dir := clipBox(bx, from, d, &scale); dir {
			hit = true
		}
	}
	return hit
}

// clipBox は AABB.getDirection(箱の入る面だけを調べ、より近い当たりで scale を縮める)。
func clipBox(b [6]float64, from, d Vec3, scale *float64) bool {
	hit := false
	// x: 面は minX(d.x>0)か maxX(d.x<0)、他の軸は y と z
	if d.X > 1.0e-7 {
		hit = clipPoint(scale, hit, d.X, d.Y, d.Z, b[0], b[1], b[4], b[2], b[5], from.X, from.Y, from.Z)
	} else if d.X < -1.0e-7 {
		hit = clipPoint(scale, hit, d.X, d.Y, d.Z, b[3], b[1], b[4], b[2], b[5], from.X, from.Y, from.Z)
	}
	if d.Y > 1.0e-7 {
		hit = clipPoint(scale, hit, d.Y, d.Z, d.X, b[1], b[2], b[5], b[0], b[3], from.Y, from.Z, from.X)
	} else if d.Y < -1.0e-7 {
		hit = clipPoint(scale, hit, d.Y, d.Z, d.X, b[4], b[2], b[5], b[0], b[3], from.Y, from.Z, from.X)
	}
	if d.Z > 1.0e-7 {
		hit = clipPoint(scale, hit, d.Z, d.X, d.Y, b[2], b[0], b[3], b[1], b[4], from.Z, from.X, from.Y)
	} else if d.Z < -1.0e-7 {
		hit = clipPoint(scale, hit, d.Z, d.X, d.Y, b[5], b[0], b[3], b[1], b[4], from.Z, from.X, from.Y)
	}
	return hit
}

func clipPoint(scale *float64, prev bool, dSide, dA, dB, side, minA, maxA, minB, maxB, sSide, sA, sB float64) bool {
	d := (side - sSide) / dSide
	e := sA + float64(d*dA)
	f := sB + float64(d*dB)
	if 0 < d && d < *scale && minA-1.0e-7 < e && e < maxA+1.0e-7 && minB-1.0e-7 < f && f < maxB+1.0e-7 {
		*scale = d
		return true
	}
	return prev
}

// hasLineOfSight は LivingEntity.hasLineOfSight(entity)(目から相手の目まで、COLLIDER で遮られない)。
func (m *Mob) hasLineOfSight(tx, teyeY, tz float64) bool {
	from := Vec3{m.X, m.EyeY(), m.Z}
	to := Vec3{tx, teyeY, tz}
	if to.Sub(from).Length() > 128.0 {
		return false
	}
	return !clipHits(m.W, from, to)
}

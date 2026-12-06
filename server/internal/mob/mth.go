// Package mob は Mob / LivingEntity(動物など)の動き・AI・経路探索。
// バニラ 26.3 の Entity.move・LivingEntity.travel・Mob.serverAiStep・各 Goal・PathFinder に合わせてある。
// 数値は float(32bit)で計算する所は float32 のまま持つ(Mth.sin の表も同じ)。
package mob

import "math"

// sinTable は Mth.SIN(65536 個、(float)Math.sin(i / 10430.378350470453))。
var sinTable [65536]float32

func init() {
	for i := range sinTable {
		sinTable[i] = float32(math.Sin(float64(i) / 10430.378350470453))
	}
}

// Sin は Mth.sin(double)。
func Sin(v float64) float32 { return sinTable[int64(v*10430.378350470453)&65535] }

// Cos は Mth.cos(double)。
func Cos(v float64) float32 { return sinTable[int64(v*10430.378350470453+16384.0)&65535] }

// WrapDegrees は Mth.wrapDegrees(float)。
func WrapDegrees(v float32) float32 {
	f := float32(math.Mod(float64(v), 360))
	if f >= 180 {
		f -= 360
	}
	if f < -180 {
		f += 360
	}
	return f
}

// WrapDegreesD は Mth.wrapDegrees(double)。
func WrapDegreesD(v float64) float64 {
	d := math.Mod(v, 360)
	if d >= 180 {
		d -= 360
	}
	if d < -180 {
		d += 360
	}
	return d
}

// Floor は Mth.floor(double)(int にして切り捨て)。
func Floor(v float64) int { return int(math.Floor(v)) }

// Ceil は Mth.ceil(double)。
func Ceil(v float64) int { return int(math.Ceil(v)) }

// ClampF は Mth.clamp(float...)。
func ClampF(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// ClampD は Mth.clamp(double...)。
func ClampD(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// ClampI は Mth.clamp(int...)。
func ClampI(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// ApproachDegrees は Mth.approachDegrees(from, to, step)。
func ApproachDegrees(from, to, step float32) float32 {
	d := DegreesDifference(from, to)
	return from + ClampF(d, -step, step)
}

// DegreesDifference は Mth.degreesDifference(from, to)。
func DegreesDifference(from, to float32) float32 { return WrapDegrees(to - from) }

// DegreesDifferenceAbs は Mth.degreesDifferenceAbs。
func DegreesDifferenceAbs(a, b float32) float32 {
	return float32(math.Abs(float64(DegreesDifference(a, b))))
}

// RotLerp は Mth.rotLerp(float)。
func RotLerp(t, a, b float32) float32 { return a + t*WrapDegrees(b-a) }

// PackDegrees は Mth.packDegrees。
func PackDegrees(v float32) int8 { return int8(int32(math.Floor(float64(v * 256 / 360)))) }

// UnpackDegrees は Mth.unpackDegrees。
func UnpackDegrees(b int8) float32 { return float32(int32(b)*360) / 256 }

var (
	fracBias = math.Float64frombits(4805340802404319232)
	asinTab  [257]float64
	cosTab   [257]float64
)

func init() {
	for i := range asinTab {
		asinTab[i] = math.Asin(float64(i) / 256.0)
		cosTab[i] = math.Cos(asinTab[i])
	}
}

func fastInvSqrt(v float64) float64 {
	h := 0.5 * v
	l := int64(6910469410427058090) - int64(math.Float64bits(v))>>1
	d := math.Float64frombits(uint64(l))
	return d * (1.5 - h*d*d)
}

// Atan2 は Mth.atan2(表を使った近似。Math.atan2 とは末尾が違う)。
func Atan2(y, x float64) float64 {
	d0 := x*x + y*y
	if math.IsNaN(d0) {
		return math.NaN()
	}
	neg := y < 0
	if neg {
		y = -y
	}
	xneg := x < 0
	if xneg {
		x = -x
	}
	swap := y > x
	if swap {
		x, y = y, x
	}
	inv := fastInvSqrt(d0)
	x *= inv
	y *= inv
	d3 := fracBias + y
	i := int32(int64(math.Float64bits(d3)))
	d4, d5 := asinTab[i], cosTab[i]
	d6 := d3 - fracBias
	d7 := y*d5 - x*d6
	d8 := (6.0 + d7*d7) * d7 * 0.16666666666666666
	d9 := d4 + d8
	if swap {
		d9 = 1.5707963267948966 - d9
	}
	if xneg {
		d9 = 3.141592653589793 - d9
	}
	if neg {
		d9 = -d9
	}
	return d9
}

// RotateIfNecessary は Mth.rotateIfNecessary(base, target, maxDelta)。
func RotateIfNecessary(base, target, maxDelta float32) float32 {
	d := DegreesDifference(base, target)
	c := ClampF(d, -maxDelta, maxDelta)
	return target - c
}

// Equal は Mth.equal(double, double)(差が 1.0E-5 未満)。
func Equal(a, b float64) bool { return math.Abs(b-a) < 1.0e-5 }

// Vec3 は座標・速度。
type Vec3 struct{ X, Y, Z float64 }

func (a Vec3) Add(b Vec3) Vec3            { return Vec3{a.X + b.X, a.Y + b.Y, a.Z + b.Z} }
func (a Vec3) Sub(b Vec3) Vec3            { return Vec3{a.X - b.X, a.Y - b.Y, a.Z - b.Z} }
func (a Vec3) Scale(s float64) Vec3       { return Vec3{a.X * s, a.Y * s, a.Z * s} }
func (a Vec3) LengthSqr() float64         { return a.X*a.X + a.Y*a.Y + a.Z*a.Z }
func (a Vec3) Length() float64            { return math.Sqrt(a.LengthSqr()) }
func (a Vec3) HorizontalSqr() float64     { return a.X*a.X + a.Z*a.Z }
func (a Vec3) DistanceSqr(b Vec3) float64 { return a.Sub(b).LengthSqr() }

// Normalize は Vec3.normalize(長さ 1.0E-5 未満ならゼロ)。
func (a Vec3) Normalize() Vec3 {
	d := a.Length()
	if d < 1.0e-5 {
		return Vec3{}
	}
	return Vec3{a.X / d, a.Y / d, a.Z / d}
}

// AABB は当たり判定の箱。
type AABB struct{ MinX, MinY, MinZ, MaxX, MaxY, MaxZ float64 }

func (b AABB) Move(dx, dy, dz float64) AABB {
	return AABB{b.MinX + dx, b.MinY + dy, b.MinZ + dz, b.MaxX + dx, b.MaxY + dy, b.MaxZ + dz}
}

// ExpandTowards は AABB.expandTowards(x,y,z)(動く向きにだけ広げる)。
func (b AABB) ExpandTowards(x, y, z float64) AABB {
	r := b
	if x < 0 {
		r.MinX += x
	} else if x > 0 {
		r.MaxX += x
	}
	if y < 0 {
		r.MinY += y
	} else if y > 0 {
		r.MaxY += y
	}
	if z < 0 {
		r.MinZ += z
	} else if z > 0 {
		r.MaxZ += z
	}
	return r
}

func (b AABB) Inflate(x, y, z float64) AABB {
	return AABB{b.MinX - x, b.MinY - y, b.MinZ - z, b.MaxX + x, b.MaxY + y, b.MaxZ + z}
}

func (b AABB) Deflate(x, y, z float64) AABB { return b.Inflate(-x, -y, -z) }

// Intersects は重なるか(接しているだけは重ならない)。
func (b AABB) Intersects(o AABB) bool {
	return b.MinX < o.MaxX && b.MaxX > o.MinX && b.MinY < o.MaxY && b.MaxY > o.MinY && b.MinZ < o.MaxZ && b.MaxZ > o.MinZ
}

// Contains は点が箱の中か(AABB.contains: min 以上 max 未満)。
func (b AABB) Contains(x, y, z float64) bool {
	return x >= b.MinX && x < b.MaxX && y >= b.MinY && y < b.MaxY && z >= b.MinZ && z < b.MaxZ
}

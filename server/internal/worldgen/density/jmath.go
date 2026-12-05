package density

import "math"

// Java の float 演算の細かい挙動(NaN と -0 の扱い)を合わせるための小物。

func jminF(a, b float32) float32 {
	if a != a {
		return a
	}
	if a == 0 && b == 0 && math.Signbit(float64(a)) {
		return a
	}
	if a <= b {
		if a == b && math.Signbit(float64(b)) {
			return b
		}
		return a
	}
	return b
}

func jmaxF(a, b float32) float32 {
	if a != a {
		return a
	}
	if a == 0 && b == 0 && !math.Signbit(float64(a)) {
		return a
	}
	if a >= b {
		if a == b && !math.Signbit(float64(b)) {
			return b
		}
		return a
	}
	return b
}

// clampF は Mth.clamp(float,float,float)。
func clampF(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	return jminF(v, hi)
}

func clampI(v, lo, hi int32) int32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func lerpF(d, a, b float32) float32 { return a + float32(d*(b-a)) }

func floorF(f float32) int32 {
	i := int32(f)
	if f < float32(i) {
		return i - 1
	}
	return i
}

func floorMod(a, b int32) int32 {
	m := a % b
	if m != 0 && (m < 0) != (b < 0) {
		m += b
	}
	return m
}

func floorDiv(a, b int32) int32 {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

func signumF(f float32) float32 {
	if f > 0 {
		return 1
	}
	if f < 0 {
		return -1
	}
	return f
}

func cubeF(f float32) float32 { return float32(f*f) * f }

package rng

import (
	"math"
	"math/big"
)

// StrictLog は java.lang.StrictMath.log(fdlibm e_log.c)の移植。
// Go の math.Log は amd64 でアセンブリ実装になり末尾ビットが Java とずれるため自前で持つ。
func StrictLog(x float64) float64 {
	const (
		ln2Hi = 6.93147180369123816490e-01
		ln2Lo = 1.90821492927058770002e-10
		two54 = 1.80143985094819840000e+16
		lg1   = 6.666666666666735130e-01
		lg2   = 3.999999999940941908e-01
		lg3   = 2.857142874366239149e-01
		lg4   = 2.222219843214978396e-01
		lg5   = 1.818357216161805012e-01
		lg6   = 1.531383769920937332e-01
		lg7   = 1.479819860511658591e-01
	)
	bits := math.Float64bits(x)
	hx := int32(bits >> 32)
	lx := uint32(bits)
	k := int32(0)
	if hx < 0x00100000 {
		if (hx&0x7fffffff)|int32(lx) == 0 {
			return math.Inf(-1)
		}
		if hx < 0 {
			return math.NaN()
		}
		k -= 54
		x *= two54
		bits = math.Float64bits(x)
		hx = int32(bits >> 32)
	}
	if hx >= 0x7ff00000 {
		return x + x
	}
	k += (hx >> 20) - 1023
	hx &= 0x000fffff
	i := (hx + 0x95f64) & 0x100000
	x = math.Float64frombits(uint64(uint32(hx|(i^0x3ff00000)))<<32 | (math.Float64bits(x) & 0xffffffff))
	k += i >> 20
	f := x - 1.0
	if (0x000fffff & (2 + hx)) < 3 {
		if f == 0 {
			if k == 0 {
				return 0
			}
			dk := float64(k)
			return dk*ln2Hi + dk*ln2Lo
		}
		r := f * f * (0.5 - 0.33333333333333333*f)
		if k == 0 {
			return f - r
		}
		dk := float64(k)
		return dk*ln2Hi - ((r - dk*ln2Lo) - f)
	}
	s := f / (2.0 + f)
	dk := float64(k)
	z := s * s
	i = hx - 0x6147a
	w := z * z
	j := 0x6b851 - hx
	t1 := w * (lg2 + w*(lg4+w*lg6))
	t2 := z * (lg1 + w*(lg3+w*(lg5+w*lg7)))
	i |= j
	r := t2 + t1
	if i > 0 {
		hfsq := 0.5 * f * f
		if k == 0 {
			return f - (hfsq - s*(hfsq+r))
		}
		return dk*ln2Hi - ((hfsq - (s*(hfsq+r) + dk*ln2Lo)) - f)
	}
	if k == 0 {
		return f - s*(f-r)
	}
	return dk*ln2Hi - ((s*(f-r) - dk*ln2Lo) - f)
}

// ---- StrictMath.sin / cos(fdlibm k_sin.c, k_cos.c, e_rem_pio2.c の移植) ----
//
// Java の Math.sin/cos は x86 では Intel libm の intrinsic で、StrictMath(fdlibm)と最後の 1 ビットが約 3% ずれる。
// 地物(OreFeature)は Math.sin/cos を使うので、fdlibm の値(-XX:+UnlockDiagnosticVMOptions -XX:-UseLibmIntrinsic の JVM と一致)を採る。

const (
	pio2_1  = 1.57079632673412561417e+00
	pio2_1t = 6.07710050650619224932e-11
	pio2_2  = 6.07710050630396597660e-11
	pio2_2t = 2.02226624879595063154e-21
	pio2_3  = 2.02226624871116645580e-21
	pio2_3t = 8.47842766036889956997e-32
	invpio2 = 6.36619772367581382433e-01
)

var npio2HW [32]int32

func init() {
	pi, _, _ := big.ParseFloat("3.14159265358979323846264338327950288419716939937510582097494459", 10, 300, big.ToNearestEven)
	for n := 1; n <= 32; n++ {
		f := new(big.Float).SetPrec(300).Mul(pi, big.NewFloat(float64(n)).SetPrec(300))
		f.Quo(f, big.NewFloat(2).SetPrec(300))
		v, _ := f.Float64()
		npio2HW[n-1] = int32(math.Float64bits(v) >> 32)
	}
}

func hiWord(x float64) int32 { return int32(math.Float64bits(x) >> 32) }

func kernelSin(x, y float64, iy int) float64 {
	const (
		s1 = -1.66666666666666324348e-01
		s2 = 8.33333333332248946124e-03
		s3 = -1.98412698298579493134e-04
		s4 = 2.75573137070700676789e-06
		s5 = -2.50507602534068634195e-08
		s6 = 1.58969099521155010221e-10
	)
	ix := hiWord(x) & 0x7fffffff
	if ix < 0x3e400000 {
		if int32(x) == 0 {
			return x
		}
	}
	z := float64(x * x)
	v := float64(z * x)
	r := float64(s5 + float64(z*s6))
	r = float64(s4 + float64(z*r))
	r = float64(s3 + float64(z*r))
	r = float64(s2 + float64(z*r))
	if iy == 0 {
		return float64(x + float64(v*float64(s1+float64(z*r))))
	}
	return float64(x - float64(float64(float64(z*float64(float64(0.5*y)-float64(v*r)))-y)-float64(v*s1)))
}

func kernelCos(x, y float64) float64 {
	const (
		c1 = 4.16666666666666019037e-02
		c2 = -1.38888888888741095749e-03
		c3 = 2.48015872894767294178e-05
		c4 = -2.75573143513906633035e-07
		c5 = 2.08757232129817482790e-09
		c6 = -1.13596475577881948265e-11
	)
	ix := hiWord(x) & 0x7fffffff
	if ix < 0x3e400000 {
		if int32(x) == 0 {
			return 1
		}
	}
	z := float64(x * x)
	r := float64(c5 + float64(z*c6))
	r = float64(c4 + float64(z*r))
	r = float64(c3 + float64(z*r))
	r = float64(c2 + float64(z*r))
	r = float64(c1 + float64(z*r))
	r = float64(z * r)
	if ix < 0x3FD33333 {
		return 1 - float64(float64(0.5*z)-float64(float64(z*r)-float64(x*y)))
	}
	var qx float64
	if ix > 0x3fe90000 {
		qx = 0.28125
	} else {
		qx = math.Float64frombits(uint64(uint32(ix-0x00200000)) << 32)
	}
	hz := float64(0.5*z) - qx
	a := 1 - qx
	return a - float64(hz-float64(float64(z*r)-float64(x*y)))
}

// remPio2 は __ieee754_rem_pio2(|x| が 2^19*(pi/2) 以下の範囲だけ)。
func remPio2(x float64) (n int, y0, y1 float64) {
	hx := hiWord(x)
	ix := hx & 0x7fffffff
	if ix <= 0x3fe921fb {
		return 0, x, 0
	}
	if ix < 0x4002d97c {
		if hx > 0 {
			z := x - pio2_1
			if ix != 0x3ff921fb {
				y0 = z - pio2_1t
				y1 = (z - y0) - pio2_1t
			} else {
				z -= pio2_2
				y0 = z - pio2_2t
				y1 = (z - y0) - pio2_2t
			}
			return 1, y0, y1
		}
		z := x + pio2_1
		if ix != 0x3ff921fb {
			y0 = z + pio2_1t
			y1 = (z - y0) + pio2_1t
		} else {
			z += pio2_2
			y0 = z + pio2_2t
			y1 = (z - y0) + pio2_2t
		}
		return -1, y0, y1
	}
	if ix <= 0x413921fb {
		t := math.Abs(x)
		n = int(int32(float64(t*invpio2) + 0.5))
		fn := float64(n)
		r := t - float64(fn*pio2_1)
		w := float64(fn * pio2_1t)
		if n < 32 && ix != npio2HW[n-1] {
			y0 = r - w
		} else {
			j := ix >> 20
			y0 = r - w
			i := j - ((hiWord(y0) >> 20) & 0x7ff)
			if i > 16 {
				t = r
				w = float64(fn * pio2_2)
				r = t - w
				w = float64(fn*pio2_2t) - ((t - r) - w)
				y0 = r - w
				i = j - ((hiWord(y0) >> 20) & 0x7ff)
				if i > 49 {
					t = r
					w = float64(fn * pio2_3)
					r = t - w
					w = float64(fn*pio2_3t) - ((t - r) - w)
					y0 = r - w
				}
			}
		}
		y1 = (r - y0) - w
		if hx < 0 {
			return -n, -y0, -y1
		}
		return n, y0, y1
	}
	panic("rng: StrictSin/Cos は |x| < 2^19*(pi/2) だけ対応")
}

// StrictSin は java.lang.StrictMath.sin。
func StrictSin(x float64) float64 {
	ix := hiWord(x) & 0x7fffffff
	if ix <= 0x3fe921fb {
		return kernelSin(x, 0, 0)
	}
	if ix >= 0x7ff00000 {
		return math.NaN()
	}
	n, y0, y1 := remPio2(x)
	switch n & 3 {
	case 0:
		return kernelSin(y0, y1, 1)
	case 1:
		return kernelCos(y0, y1)
	case 2:
		return -kernelSin(y0, y1, 1)
	}
	return -kernelCos(y0, y1)
}

// StrictCos は java.lang.StrictMath.cos。
func StrictCos(x float64) float64 {
	ix := hiWord(x) & 0x7fffffff
	if ix <= 0x3fe921fb {
		return kernelCos(x, 0)
	}
	if ix >= 0x7ff00000 {
		return math.NaN()
	}
	n, y0, y1 := remPio2(x)
	switch n & 3 {
	case 0:
		return kernelCos(y0, y1)
	case 1:
		return -kernelSin(y0, y1, 1)
	case 2:
		return -kernelCos(y0, y1)
	}
	return kernelSin(y0, y1, 1)
}

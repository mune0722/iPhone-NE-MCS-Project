package carve

import "math"

// Mth.SIN の表: (float)Math.sin(i / 10430.378350470453)。
var sinTable = func() (t [65536]float32) {
	for i := range t {
		t[i] = float32(math.Sin(float64(i) / 10430.378350470453))
	}
	return
}()

// mthSin は Mth.sin(double)。
func mthSin(d float64) float32 { return sinTable[int(int64(float64(d*10430.378350470453))&65535)] }

// mthCos は Mth.cos(double)。積と 16384.0 の和は融合させない。
func mthCos(d float64) float32 {
	return sinTable[int(int64(float64(float64(d*10430.378350470453)+16384.0))&65535)]
}

// d2i は Java の (int)double(NaN は 0、範囲外は飽和)。
func d2i(d float64) int32 {
	switch {
	case d != d:
		return 0
	case d >= math.MaxInt32:
		return math.MaxInt32
	case d <= math.MinInt32:
		return math.MinInt32
	}
	return int32(d)
}

// mthFloor は Mth.floor(double)。
func mthFloor(d float64) int32 {
	i := d2i(d)
	if d < float64(i) {
		return i - 1
	}
	return i
}

const (
	piF       = float32(3.1415927)
	halfPiF   = float32(1.5707964)
	twoPiF    = float32(6.2831855)
	halfPiD   = 1.5707963705062866 // createRoom が Mth.sin に渡す定数(バイトコードの double 定数そのもの)
	tunnelLen = (4*2 - 1) * 16     // getRange() = 4 → SectionPos.sectionToBlockCoord(2 * 4 - 1)
)

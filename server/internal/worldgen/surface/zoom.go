package surface

import (
	"crypto/sha256"
	"encoding/binary"
	"math"
)

// BiomeManager のズーム(ブロック座標 → クォート座標の「ぼかし」付きバイオーム選択)。
// シード由来の乱数でクォートごとのずれを決める。

// ObfuscateSeed は BiomeManager.obfuscateSeed(sha256(seed の 8 バイト)の先頭 8 バイトを long に)。
func ObfuscateSeed(seed int64) int64 {
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], uint64(seed))
	h := sha256.Sum256(b[:])
	return int64(binary.LittleEndian.Uint64(h[:8]))
}

func lcgNext(seed, inc int64) int64 {
	return seed*(seed*6364136223846793005+1442695040888963407) + inc
}

func fiddle(rv int64) float64 {
	d := float64((rv>>24)&1023) / 1024.0
	return (d - 0.5) * 0.9
}

func sqr(v float64) float64 { return float64(v * v) }

func fiddledDistance(seed int64, x, y, z int32, dx, dy, dz float64) float64 {
	rv := seed
	rv = lcgNext(rv, int64(x))
	rv = lcgNext(rv, int64(y))
	rv = lcgNext(rv, int64(z))
	rv = lcgNext(rv, int64(x))
	rv = lcgNext(rv, int64(y))
	rv = lcgNext(rv, int64(z))
	fx := fiddle(rv)
	rv = lcgNext(rv, seed)
	fy := fiddle(rv)
	rv = lcgNext(rv, seed)
	fz := fiddle(rv)
	return sqr(dz+fz) + sqr(dy+fy) + sqr(dx+fx)
}

// zoomQuart は BiomeManager.getBiome(x,y,z) が最終的に引くクォート座標。
func zoomQuart(seed int64, x, y, z int32) (qx, qy, qz int32) {
	i, j, k := x-2, y-2, z-2
	x0, y0, z0 := i>>2, j>>2, k>>2
	fx := float64(i&3) / 4.0
	fy := float64(j&3) / 4.0
	fz := float64(k&3) / 4.0
	best := 0
	bestD := math.Inf(1)
	for n := 0; n < 8; n++ {
		lx := n&4 == 0
		ly := n&2 == 0
		lz := n&1 == 0
		cx, cy, cz := x0, y0, z0
		dx, dy, dz := fx, fy, fz
		if !lx {
			cx++
			dx = fx - 1.0
		}
		if !ly {
			cy++
			dy = fy - 1.0
		}
		if !lz {
			cz++
			dz = fz - 1.0
		}
		d := fiddledDistance(seed, cx, cy, cz, dx, dy, dz)
		if bestD > d {
			best, bestD = n, d
		}
	}
	qx, qy, qz = x0, y0, z0
	if best&4 != 0 {
		qx++
	}
	if best&2 != 0 {
		qy++
	}
	if best&1 != 0 {
		qz++
	}
	return
}

// ZoomQuart は BiomeManager.getBiome(x, y, z) が引くクォート座標(seed はそのまま、内部で obfuscateSeed をかける)。
func ZoomQuart(seed int64, x, y, z int32) (qx, qy, qz int32) {
	return zoomQuart(ObfuscateSeed(seed), x, y, z)
}

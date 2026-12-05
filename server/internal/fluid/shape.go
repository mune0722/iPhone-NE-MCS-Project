package fluid

import (
	"math"
	"sort"
	"sync"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
)

const eps = 1e-7

// axisOf は方向の軸(0=x,1=y,2=z)と向き(プラスか)。
func axisOf(d int) (axis int, positive bool) {
	switch d {
	case Down:
		return 1, false
	case Up:
		return 1, true
	case North:
		return 2, false
	case South:
		return 2, true
	case West:
		return 0, false
	}
	return 0, true
}

// faceRects は、ブロックの当たり判定のうち、ある面にぴったり接している箱を、その面に投影した長方形で返す。
// プラス側の面は max が 1、マイナス側の面は min が 0 の箱だけ。
func faceRects(boxes [][6]float64, axis int, positive bool) [][4]float64 {
	var r [][4]float64
	u, v := (axis+1)%3, (axis+2)%3
	for _, b := range boxes {
		if positive {
			if math.Abs(b[axis+3]-1) > eps {
				continue
			}
		} else if math.Abs(b[axis]) > eps {
			continue
		}
		r = append(r, [4]float64{b[u], b[v], b[u+3], b[v+3]})
	}
	return r
}

// covers は長方形の集まりが単位正方形をすき間なく覆うか。
func covers(rs [][4]float64) bool {
	if len(rs) == 0 {
		return false
	}
	var us, vs []float64
	us = append(us, 0, 1)
	vs = append(vs, 0, 1)
	for _, r := range rs {
		us = append(us, r[0], r[2])
		vs = append(vs, r[1], r[3])
	}
	sort.Float64s(us)
	sort.Float64s(vs)
	for i := 0; i+1 < len(us); i++ {
		if us[i+1]-us[i] < eps {
			continue
		}
		cu := (us[i] + us[i+1]) / 2
		for j := 0; j+1 < len(vs); j++ {
			if vs[j+1]-vs[j] < eps {
				continue
			}
			cv := (vs[j] + vs[j+1]) / 2
			ok := false
			for _, r := range rs {
				if cu > r[0] && cu < r[2] && cv > r[1] && cv < r[3] {
					ok = true
					break
				}
			}
			if !ok {
				return false
			}
		}
	}
	return true
}

type wallKey struct {
	from, to uint16
	dir      uint8
}

var (
	wallMu    sync.RWMutex
	wallCache = map[wallKey]bool{}
)

// canPassThroughWall は、from のブロックから dir の向きにある to のブロックへ、液体がブロックの形に邪魔されず通れるか。
// 隣が全面ふさがり、または自分が全面ふさがりなら通れない。どちらも当たり判定が空なら通れる。
// そうでなければ、2つの面を重ねてすき間があれば通れる(階段・ハーフブロック・柵など)。
func canPassThroughWall(dir int, from, to uint16) bool {
	ts, fs := &blockstate.States[to], &blockstate.States[from]
	if ts.FullCollision || fs.FullCollision {
		return false
	}
	if len(ts.Collision) == 0 && len(fs.Collision) == 0 {
		return true
	}
	k := wallKey{from, to, uint8(dir)}
	wallMu.RLock()
	v, ok := wallCache[k]
	wallMu.RUnlock()
	if ok {
		return v
	}
	axis, pos := axisOf(dir)
	// from の dir 側の面と、to の反対側の面を重ねる
	rs := faceRects(fs.Collision, axis, pos)
	rs = append(rs, faceRects(ts.Collision, axis, !pos)...)
	v = !covers(rs)
	wallMu.Lock()
	wallCache[k] = v
	wallMu.Unlock()
	return v
}

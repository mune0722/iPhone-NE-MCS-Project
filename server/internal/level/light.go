package level

import (
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/chunk"
)

// ComputeLight はチャンク1つ分の光を CPU で計算する(暫定)。
// バニラの値(発光・減衰・空の光を通すか)を使うが、チャンクの境目を越える伝播はまだしない。
// M1 で NE の区画バッチ方式に置き換える。
func ComputeLight(c *chunk.Column) {
	const H = chunk.Height
	n := 16 * 16 * H
	sky := make([]int8, n)
	blk := make([]int8, n)
	damp := make([]int8, n)
	st := make([]uint16, n) // 状態(形による遮りの判定用)
	idx := func(x, y, z int) int { return (y*16+z)*16 + x }
	for y := 0; y < H; y++ {
		for z := 0; z < 16; z++ {
			for x := 0; x < 16; x++ {
				s := &blockstate.States[c.Get(x, y+chunk.MinY, z)]
				i := idx(x, y, z)
				d := s.Damp
				if d < 1 {
					d = 1
				}
				st[i] = c.Get(x, y+chunk.MinY, z)
				damp[i] = int8(d)
				blk[i] = int8(s.Emit)
			}
		}
	}
	// 空の光: 上からまっすぐ(空の光を通すブロックでは減らない)
	for z := 0; z < 16; z++ {
		for x := 0; x < 16; x++ {
			lv := int8(15)
			var above uint16 // 1 つ上のセルの状態(いちばん上の上は空気)
			for y := H - 1; y >= 0; y-- {
				// 区画バッチ方式と同じ規則: 減らずに落ちるのは 15 のときだけ(本当の値以下になるように)
				v := c.Get(x, y+chunk.MinY, z)
				if blockstate.EdgeBlocked(v, above, 1) {
					lv = 0 // 上との間が形で塞がれている
				} else if lv < 15 || skyDownOf[v] == 0 {
					lv -= int8(attenOf[v])
					if lv < 0 {
						lv = 0
					}
				}
				above = v
				sky[idx(x, y, z)] = lv
			}
		}
	}
	spread(sky, damp, st, idx)
	spread(blk, damp, st, idx)
	for si, s := range c.Sections {
		if s == nil {
			continue
		}
		for ly := 0; ly < 16; ly++ {
			y := si*16 + ly
			for z := 0; z < 16; z++ {
				for x := 0; x < 16; x++ {
					i := idx(x, y, z)
					s.SetLight(x, ly, z, byte(sky[i]), byte(blk[i]))
				}
			}
		}
	}
}

// spread はバケツ式の幅優先で光を周りに広げる(チャンクの中だけ)。
func spread(lv, damp []int8, st []uint16, idx func(x, y, z int) int) {
	var buckets [16][]int32
	for i, v := range lv {
		if v > 1 {
			buckets[v] = append(buckets[v], int32(i))
		}
	}
	for level := int8(15); level >= 2; level-- {
		for k := 0; k < len(buckets[level]); k++ {
			i := int(buckets[level][k])
			if lv[i] != level {
				continue
			}
			x, z, y := i%16, (i/16)%16, i/256
			for _, d := range [6][3]int{{1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}, {0, 0, 1}, {0, 0, -1}} {
				nx, ny, nz := x+d[0], y+d[1], z+d[2]
				if nx < 0 || nx > 15 || nz < 0 || nz > 15 || ny < 0 || ny >= chunk.Height {
					continue
				}
				j := idx(nx, ny, nz)
				ax, lo, hi := 0, i, j // 形による遮り: 軸の負の側のセルが lo
				switch {
				case d[1] != 0:
					ax = 1
				case d[2] != 0:
					ax = 2
				}
				if d[ax] < 0 {
					lo, hi = j, i
				}
				if blockstate.EdgeBlocked(st[lo], st[hi], ax) {
					continue
				}
				v := level - damp[j]
				if v > lv[j] {
					lv[j] = v
					if v > 1 {
						buckets[v] = append(buckets[v], int32(j))
					}
				}
			}
		}
	}
}

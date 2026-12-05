// Package lightnet は区画バッチ方式の光の計算(npumc/light_batch.py と同じ計算)。
//
// 入力 8 面: emit, atten, skydown, blk_in, sky_in, occx, occy, occz / 出力 2 面: blk_out, sky_out
// occx/occy/occz は形による光の遮り(1 ならそのセルと +x / +y / +z のセルの間は光が通れない)。
// それぞれ [B][18][18][18]([バッチ][y][z][x])の uint8。
package lightnet

import "fmt"

const (
	Size  = 18
	Cells = Size * Size * Size
	Iters = 16

	NumIn  = 8
	NumOut = 2

	InEmit, InAtten, InSkyDown, InBlk, InSky = 0, 1, 2, 3, 4
	InOccX, InOccY, InOccZ                   = 5, 6, 7
	OutBlk, OutSky                           = 0, 1
)

// Engine は光のバッチを計算するもの(iOS では Core ML / Neural Engine)。
type Engine interface {
	Name() string
	Tick(in []byte) ([]byte, error)
}

func Idx(x, y, z int) int { return (y*Size+z)*Size + x }

// CPU は同じ計算を Go でするもの(NE との答え合わせと、NE が使えない環境用)。
type CPU struct{}

func (CPU) Name() string { return "光: CPU (Go)" }

func (CPU) Tick(in []byte) ([]byte, error) {
	if len(in)%(Cells*NumIn) != 0 {
		return nil, fmt.Errorf("入力の大きさが違う: %d", len(in))
	}
	b := len(in) / (Cells * NumIn)
	out := make([]byte, b*Cells*NumOut)
	pl := func(buf []byte, k, nplanes, i int) []byte {
		_ = nplanes
		return buf[(k*b+i)*Cells : (k*b+i+1)*Cells]
	}
	blk := make([]int16, Cells)
	nb := make([]int16, Cells)
	sky := make([]int16, Cells)
	ns := make([]int16, Cells)
	for i := 0; i < b; i++ {
		emit, atten, skd := pl(in, InEmit, NumIn, i), pl(in, InAtten, NumIn, i), pl(in, InSkyDown, NumIn, i)
		bin, sin := pl(in, InBlk, NumIn, i), pl(in, InSky, NumIn, i)
		occ := [3][]byte{pl(in, InOccX, NumIn, i), pl(in, InOccY, NumIn, i), pl(in, InOccZ, NumIn, i)}
		for c := 0; c < Cells; c++ {
			blk[c] = int16(max(emit[c], bin[c]))
			sky[c] = int16(sin[c])
		}
		for it := 0; it < Iters; it++ {
			step(blk, nb, atten, func(c int) int16 { return int16(max(emit[c], bin[c])) }, nil, nil, occ)
			step(sky, ns, atten, func(c int) int16 { return int16(sin[c]) }, skd, sky, occ)
			blk, nb = nb, blk
			sky, ns = ns, sky
		}
		ob, os := pl(out, OutBlk, NumOut, i), pl(out, OutSky, NumOut, i)
		for c := 0; c < Cells; c++ {
			ob[c] = byte(blk[c])
			os[c] = byte(sky[c])
		}
	}
	return out, nil
}

// step は1回分の更新: next = max(src, 通れる辺の向こうの6近傍の最大 - atten) (空の光は「上が15なら15」も)。
// 辺 (c, c+1軸) が塞がれているか: occ[軸][c] != 0。
func step(cur, next []int16, atten []byte, src func(int) int16, skydown []byte, skyCur []int16, occ [3][]byte) {
	for y := 0; y < Size; y++ {
		for z := 0; z < Size; z++ {
			for x := 0; x < Size; x++ {
				c := Idx(x, y, z)
				m := int16(0)
				if x > 0 && occ[0][c-1] == 0 {
					m = max(m, cur[c-1])
				}
				if x < Size-1 && occ[0][c] == 0 {
					m = max(m, cur[c+1])
				}
				if z > 0 && occ[2][c-Size] == 0 {
					m = max(m, cur[c-Size])
				}
				if z < Size-1 && occ[2][c] == 0 {
					m = max(m, cur[c+Size])
				}
				if y > 0 && occ[1][c-Size*Size] == 0 {
					m = max(m, cur[c-Size*Size])
				}
				if y < Size-1 && occ[1][c] == 0 {
					m = max(m, cur[c+Size*Size])
				}
				v := max(src(c), m-int16(atten[c]))
				if v < 0 {
					v = 0
				}
				if skydown != nil && skydown[c] != 0 && y < Size-1 && occ[1][c] == 0 && cur[c+Size*Size] == 15 {
					v = 15
				}
				next[c] = v
			}
		}
	}
}

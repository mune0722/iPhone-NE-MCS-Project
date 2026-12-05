package level

import (
	"sort"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/chunk"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/lightnet"
)

// SecKey は区画の位置(チャンク座標と、下から何番目の区画か 0〜23)。
type SecKey struct{ CX, SY, CZ int }

// stWall は光を通さない、光らない状態(読み込まれていない所の代わり)。
var stWall = mustID("minecraft:bedrock")

// 状態ごとの光の性質(バニラの値)
var (
	emitOf    []byte
	attenOf   []byte
	skyDownOf []byte
	shapeFree []bool // 形による光の遮りを持たない状態(どの面も空)
)

func init() {
	n := len(blockstate.States)
	emitOf, attenOf, skyDownOf = make([]byte, n), make([]byte, n), make([]byte, n)
	shapeFree = make([]bool, n)
	for i, s := range blockstate.States {
		emitOf[i] = byte(s.Emit)
		attenOf[i] = byte(max(1, s.Damp))
		shapeFree[i] = blockstate.ShapeFree(uint16(i))
		if s.SkyDown {
			skyDownOf[i] = 1
		}
	}
}

// LightStats は光の計算の統計。
type LightStats struct {
	Sections int // 今回計算した区画の数
	Pending  int // まだ計算待ちの区画の数
	Batches  int
}

func (l *Level) markDirty(k SecKey) {
	if k.SY < 0 || k.SY >= chunk.Sections {
		return
	}
	l.dirty[k] = true
}

// MarkChunkDirty はチャンクの全区画と、隣のチャンクの区画を計算し直す印を付ける(読み込み・生成のあと)。
func (l *Level) MarkChunkDirty(cx, cz int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.markChunkDirty(cx, cz)
}

// 空気しかない上空の区画は、上から下まで空の光 15 のままなので計算しない。
func (l *Level) markChunkDirty(cx, cz int) {
	for _, d := range [5][2]int{{0, 0}, {1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
		k := [2]int{cx + d[0], cz + d[1]}
		c := l.cols[k]
		if c == nil {
			continue
		}
		top := -1
		for sy := chunk.Sections - 1; sy >= 0; sy-- {
			if c.Sections[sy] != nil {
				top = sy
				break
			}
		}
		for sy := 0; sy <= min(top+1, chunk.Sections-1); sy++ {
			l.markDirty(SecKey{k[0], sy, k[1]})
		}
	}
}

// resetLight はブロックの変更で光が減るかもしれない範囲をリセットする。
// ブロックの光は周り ±1 区画を 0 に、空の光は周り 3×3 チャンクの、変更の 1 区画上から下を「真上からの光だけ」にする。
// どちらも本当の値以下なので、あとはバッチで計算し直せば正しい値に収束する(消えた光が残らない)。
func (l *Level) resetLight(x, y, z int) {
	cx, cz, sy := x>>4, z>>4, (y-chunk.MinY)>>4
	for dz := -1; dz <= 1; dz++ {
		for dx := -1; dx <= 1; dx++ {
			c := l.cols[[2]int{cx + dx, cz + dz}]
			if c == nil {
				continue
			}
			direct := directSky(c)
			for s := 0; s <= min(sy+1, chunk.Sections-1); s++ {
				sec := c.Sections[s]
				if sec != nil {
					for ly := 0; ly < 16; ly++ {
						for lz := 0; lz < 16; lz++ {
							for lx := 0; lx < 16; lx++ {
								_, b := sec.Light(lx, ly, lz)
								if s >= sy-1 {
									b = 0
								}
								sec.SetLight(lx, ly, lz, direct[(s*16+ly)*256+lz*16+lx], b)
							}
						}
					}
				}
				l.markDirty(SecKey{cx + dx, s, cz + dz})
			}
		}
	}
}

// directSky はチャンクの「真上からの空の光」(横に広がる分なし)。
func directSky(c *chunk.Column) []byte {
	out := make([]byte, chunk.Height*256)
	for lz := 0; lz < 16; lz++ {
		for lx := 0; lx < 16; lx++ {
			lv := 15
			var above uint16 // 1 つ上のセルの状態(いちばん上の上は空気)
			for y := chunk.Height - 1; y >= 0; y-- {
				v := c.Get(lx, y+chunk.MinY, lz)
				switch {
				case blockstate.EdgeBlocked(v, above, 1):
					lv = 0 // 上との間が形で塞がれている(下の分は 0 のままで、本当の値以下)
				case lv < 15 || skyDownOf[v] == 0: // 減らずに落ちるのは 15 のときだけ
					lv = max(0, lv-int(attenOf[v]))
				}
				above = v
				out[y*256+lz*16+lx] = byte(lv)
			}
		}
	}
	return out
}

// cell は区画 k の中の座標 (lx,ly,lz)(-1〜16 まではみ出してよい)の状態と光を返す。
func (l *Level) cell(k SecKey, lx, ly, lz int) (state uint16, sky, blk byte) {
	cx, sy, cz := k.CX, k.SY, k.CZ
	if lx < 0 {
		cx--
		lx += 16
	} else if lx > 15 {
		cx++
		lx -= 16
	}
	if lz < 0 {
		cz--
		lz += 16
	} else if lz > 15 {
		cz++
		lz -= 16
	}
	if ly < 0 {
		sy--
		ly += 16
	} else if ly > 15 {
		sy++
		ly -= 16
	}
	c := l.cols[[2]int{cx, cz}]
	if c == nil || sy < 0 {
		return stWall, 0, 0 // 読み込まれていない所とワールドの下は、光を通さない壁として扱う
	}
	if sy >= chunk.Sections {
		return 0, 15, 0 // ワールドの上は空
	}
	s := c.Sections[sy]
	if s == nil {
		return 0, 15, 0
	}
	sk, b := s.Light(lx, ly, lz)
	return s.Get(lx, ly, lz), sk, b
}

// LightStep は計算待ちの区画を最大 maxBatches × b 個、エンジンに流して光を更新する。
// 光が変わったチャンクの一覧を返す(light_update を送る用)。
func (l *Level) LightStep(eng lightnet.Engine, b, maxBatches int) ([][2]int, LightStats, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var st LightStats
	changed := map[[2]int]bool{}
	for batch := 0; batch < maxBatches && len(l.dirty) > 0; batch++ {
		keys := make([]SecKey, 0, len(l.dirty))
		for k := range l.dirty {
			if l.cols[[2]int{k.CX, k.CZ}] == nil {
				delete(l.dirty, k)
				continue
			}
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool { // 上の区画から(空の光が早く落ちる)
			a, c := keys[i], keys[j]
			if a.SY != c.SY {
				return a.SY > c.SY
			}
			if a.CX != c.CX {
				return a.CX < c.CX
			}
			return a.CZ < c.CZ
		})
		if len(keys) > b {
			keys = keys[:b]
		}
		if len(keys) == 0 {
			break
		}
		in := make([]byte, b*lightnet.Cells*lightnet.NumIn)
		for _, k := range keys {
			delete(l.dirty, k)
		}
		l.fillInput(in, b, keys)
		out, err := eng.Tick(in)
		if err != nil {
			return nil, st, err
		}
		st.Batches++
		l.applyOutput(out, b, keys, changed)
		st.Sections += len(keys)
	}
	st.Pending = len(l.dirty)
	out := make([][2]int, 0, len(changed))
	for k := range changed {
		out = append(out, k)
	}
	return out, st, nil
}

func (l *Level) fillInput(in []byte, b int, keys []SecKey) {
	plane := func(k, i int) []byte {
		return in[(k*b+i)*lightnet.Cells : (k*b+i+1)*lightnet.Cells]
	}
	{
		for i, k := range keys {
			emit, atten, skd := plane(lightnet.InEmit, i), plane(lightnet.InAtten, i), plane(lightnet.InSkyDown, i)
			bin, sin := plane(lightnet.InBlk, i), plane(lightnet.InSky, i)
			occ := [3][]byte{plane(lightnet.InOccX, i), plane(lightnet.InOccY, i), plane(lightnet.InOccZ, i)}
			var sts [lightnet.Cells]uint16
			for y := 0; y < lightnet.Size; y++ {
				for z := 0; z < lightnet.Size; z++ {
					for x := 0; x < lightnet.Size; x++ {
						c := lightnet.Idx(x, y, z)
						v, sk, bl := l.cell(k, x-1, y-1, z-1)
						sts[c] = v
						emit[c] = emitOf[v]
						atten[c] = attenOf[v]
						skd[c] = skyDownOf[v]
						bin[c], sin[c] = bl, sk // 中も今の値から出発する
					}
				}
			}
			// 形による遮り: セル c と、軸の +1 側のセルの間
			for y := 0; y < lightnet.Size; y++ {
				for z := 0; z < lightnet.Size; z++ {
					for x := 0; x < lightnet.Size; x++ {
						c := lightnet.Idx(x, y, z)
						for axis, n := range [3]int{x, y, z} {
							if n == lightnet.Size-1 {
								continue
							}
							nc := c + [3]int{1, lightnet.Size * lightnet.Size, lightnet.Size}[axis]
							sa, sb := sts[c], sts[nc]
							if shapeFree[sa] && shapeFree[sb] {
								continue
							}
							if blockstate.EdgeBlocked(sa, sb, axis) {
								occ[axis][c] = 1
							}
						}
					}
				}
			}
		}
		// 使わない枠は「全部空気・光なし」にしておく
		for i := len(keys); i < b; i++ {
			a := plane(lightnet.InAtten, i)
			for c := range a {
				a[c] = 1
			}
		}
	}
}

func (l *Level) applyOutput(out []byte, b int, keys []SecKey, changed map[[2]int]bool) {
	{
		for i, k := range keys {
			ob := out[(lightnet.OutBlk*b+i)*lightnet.Cells:]
			os := out[(lightnet.OutSky*b+i)*lightnet.Cells:]
			col := l.cols[[2]int{k.CX, k.CZ}]
			sec := col.Sections[k.SY]
			var faceChanged [6]bool // 下,上,北,南,西,東
			anyChange := false
			for ly := 0; ly < 16; ly++ {
				for lz := 0; lz < 16; lz++ {
					for lx := 0; lx < 16; lx++ {
						c := lightnet.Idx(lx+1, ly+1, lz+1)
						nsk, nbl := os[c], ob[c]
						osk, obl := byte(15), byte(0)
						if sec != nil {
							osk, obl = sec.Light(lx, ly, lz)
						}
						if nsk == osk && nbl == obl {
							continue
						}
						if sec == nil {
							sec = col.EnsureSection(k.SY)
						}
						sec.SetLight(lx, ly, lz, nsk, nbl)
						anyChange = true
						if ly == 0 {
							faceChanged[0] = true
						}
						if ly == 15 {
							faceChanged[1] = true
						}
						if lz == 0 {
							faceChanged[2] = true
						}
						if lz == 15 {
							faceChanged[3] = true
						}
						if lx == 0 {
							faceChanged[4] = true
						}
						if lx == 15 {
							faceChanged[5] = true
						}
					}
				}
			}
			if anyChange {
				col.Dirty = true
				changed[[2]int{k.CX, k.CZ}] = true
				l.markDirty(k) // まだ増えるかもしれないので、変化がなくなるまで繰り返す
			}
			nbs := [6]SecKey{{k.CX, k.SY - 1, k.CZ}, {k.CX, k.SY + 1, k.CZ}, {k.CX, k.SY, k.CZ - 1},
				{k.CX, k.SY, k.CZ + 1}, {k.CX - 1, k.SY, k.CZ}, {k.CX + 1, k.SY, k.CZ}}
			for f, nk := range nbs {
				if faceChanged[f] && l.cols[[2]int{nk.CX, nk.CZ}] != nil {
					l.markDirty(nk)
				}
			}
		}
	}
}

// PendingLight は計算待ちの区画の数。
func (l *Level) PendingLight() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.dirty)
}

// SampleLightInput は比較用に、読み込み済みの区画から b 個ぶんの入力を作る(状態は変えない)。
func (l *Level) SampleLightInput(b int) []byte {
	l.mu.Lock()
	defer l.mu.Unlock()
	var keys []SecKey
	for k, c := range l.cols {
		for sy := 0; sy < chunk.Sections && len(keys) < b; sy++ {
			if c.Sections[sy] != nil {
				keys = append(keys, SecKey{k[0], sy, k[1]})
			}
		}
		if len(keys) >= b {
			break
		}
	}
	if len(keys) == 0 {
		return nil
	}
	in := make([]byte, b*lightnet.Cells*lightnet.NumIn)
	l.fillInput(in, b, keys)
	return in
}

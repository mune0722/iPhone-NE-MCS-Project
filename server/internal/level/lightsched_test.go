package level

import (
	"math/rand"
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/chunk"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/lightnet"
)

// truth はロード済みの範囲全体を、普通の幅優先探索で一気に計算した光(答え)。
func truth(l *Level, x0, z0, w int) (sky, blk []int8) {
	H := chunk.Height
	n := w * w * H
	idx := func(x, y, z int) int { return (y*w+z)*w + x }
	sky, blk = make([]int8, n), make([]int8, n)
	att := make([]int8, n)
	sd := make([]bool, n)
	st := make([]uint16, n)
	for y := 0; y < H; y++ {
		for z := 0; z < w; z++ {
			for x := 0; x < w; x++ {
				v := l.Get(x0+x, y+chunk.MinY, z0+z)
				i := idx(x, y, z)
				st[i] = v
				att[i] = int8(attenOf[v])
				sd[i] = skyDownOf[v] == 1
				blk[i] = int8(emitOf[v])
			}
		}
	}
	// ワールドの上(15)から一段目へ
	for z := 0; z < w; z++ {
		for x := 0; x < w; x++ {
			i := idx(x, H-1, z)
			switch {
			case blockstate.EdgeBlocked(st[i], 0, 1): // 上の空気との間が形で塞がれている
			case sd[i]:
				sky[i] = 15
			default:
				sky[i] = max(0, 15-att[i])
			}
		}
	}
	run := func(lv []int8, isSky bool) {
		var bk [16][]int
		for i, v := range lv {
			if v > 0 {
				bk[v] = append(bk[v], i)
			}
		}
		for level := int8(15); level >= 1; level-- {
			for k := 0; k < len(bk[level]); k++ {
				i := bk[level][k]
				if lv[i] != level {
					continue
				}
				x, z, y := i%w, (i/w)%w, i/(w*w)
				for d, o := range [6][3]int{{0, -1, 0}, {0, 1, 0}, {1, 0, 0}, {-1, 0, 0}, {0, 0, 1}, {0, 0, -1}} {
					nx, ny, nz := x+o[0], y+o[1], z+o[2]
					if nx < 0 || nx >= w || nz < 0 || nz >= w || ny < 0 || ny >= H {
						continue
					}
					j := idx(nx, ny, nz)
					// 形による遮り(バニラの shapeOccludes): 軸の負の側のセルが lo
					ax := [6]int{1, 1, 0, 0, 2, 2}[d]
					lo, hi := i, j
					if o[ax] < 0 {
						lo, hi = j, i
					}
					if blockstate.EdgeBlocked(st[lo], st[hi], ax) {
						continue
					}
					v := level - att[j]
					if isSky && d == 0 && level == 15 && sd[j] {
						v = 15
					}
					if v > lv[j] {
						lv[j] = v
						bk[v] = append(bk[v], j)
					}
				}
			}
		}
	}
	run(sky, true)
	run(blk, false)
	return
}

func settle(t *testing.T, l *Level) int {
	batches := 0
	for i := 0; i < 5000 && l.PendingLight() > 0; i++ {
		_, st, err := l.LightStep(lightnet.CPU{}, 32, 1)
		if err != nil {
			t.Fatal(err)
		}
		batches += st.Batches
	}
	if l.PendingLight() > 0 {
		t.Fatal("収束しない")
	}
	return batches
}

func compare(t *testing.T, l *Level, label string) {
	const C = 4
	x0, z0, w := -C*16/2, -C*16/2, C*16
	sky, blk := truth(l, x0, z0, w)
	bad := 0
	for y := 0; y < chunk.Height; y++ {
		for z := 0; z < w; z++ {
			for x := 0; x < w; x++ {
				c := l.Peek((x0+x)>>4, (z0+z)>>4)
				sec := c.Sections[y>>4]
				gs, gb := byte(15), byte(0)
				if sec != nil {
					gs, gb = sec.Light((x0+x)&15, y&15, (z0+z)&15)
				}
				i := (y*w+z)*w + x
				if int8(gs) != sky[i] || int8(gb) != blk[i] {
					if bad < 3 {
						t.Errorf("%s: (%d,%d,%d) 空 %d/%d ブロック %d/%d(区画バッチ/答え)", label, x0+x, y+chunk.MinY, z0+z, gs, sky[i], gb, blk[i])
					}
					bad++
				}
			}
		}
	}
	if bad > 0 {
		t.Fatalf("%s: %d セル不一致", label, bad)
	}
}

func TestLightBatchMatchesGlobalBFS(t *testing.T) {
	l := New("", 7)
	const C = 4
	for cz := -C / 2; cz < C/2; cz++ {
		for cx := -C / 2; cx < C/2; cx++ {
			l.Column(cx, cz)
		}
	}
	id := func(n string, p map[string]string) uint16 { v, _ := blockstate.ID(n, p); return uint16(v) }
	torch, glow, stone, glass, leaves := id("minecraft:torch", nil), id("minecraft:glowstone", nil), id("minecraft:stone", nil), id("minecraft:glass", nil), id("minecraft:oak_leaves", nil)
	r := rand.New(rand.NewSource(1))
	// 屋根、松明、グロウストーン、ガラス、葉っぱをばらまく(チャンクの境目もまたぐ)
	for i := 0; i < 40; i++ {
		x, z := r.Intn(C*16-12)-C*8+6, r.Intn(C*16-12)-C*8+6 // 屋根が範囲の外にはみ出さないように
		h := l.Height(x, z)
		switch i % 5 {
		case 0:
			l.Set(x, h+1, z, torch)
		case 1:
			l.Set(x, h+r.Intn(5)+1, z, glow)
		case 2:
			for dx := -4; dx <= 4; dx++ {
				for dz := -4; dz <= 4; dz++ {
					l.Set(x+dx, h+6, z+dz, stone)
				}
			}
		case 3:
			l.Set(x, h+3, z, glass)
		case 4:
			l.Set(x, h+4, z, leaves)
		}
	}
	b := settle(t, l)
	t.Logf("初期の収束: バッチ %d 回", b)
	compare(t, l, "設置後")

	// 光を消す方向: 屋根を壊す・松明を壊す
	for i := 0; i < 30; i++ {
		x, z := r.Intn(C*16)-C*8, r.Intn(C*16)-C*8
		for y := chunk.MinY + chunk.Height - 1; y > -60; y-- {
			v := l.Get(x, y, z)
			if v == torch || v == glow || v == stone {
				l.Set(x, y, z, 0)
				break
			}
		}
	}
	if n := l.Count(); n != C*C {
		t.Fatalf("範囲の外のチャンクが読み込まれた: %d", n)
	}
	b = settle(t, l)
	t.Logf("破壊後の収束: バッチ %d 回", b)
	compare(t, l, "破壊後")
}

// 形による光の遮り(ハーフブロック・階段・トラップドアなど)を混ぜても、答えと完全に一致する。
func TestLightBatchShapes(t *testing.T) {
	l := New("", 11)
	const C = 4
	for cz := -C / 2; cz < C/2; cz++ {
		for cx := -C / 2; cx < C/2; cx++ {
			l.Column(cx, cz)
		}
	}
	var shaped []uint16
	for i := range blockstate.States {
		if !shapeFree[i] {
			shaped = append(shaped, uint16(i))
		}
	}
	id := func(n string, p map[string]string) uint16 { v, _ := blockstate.ID(n, p); return uint16(v) }
	torch, glow, stone := id("minecraft:torch", nil), id("minecraft:glowstone", nil), id("minecraft:stone", nil)
	r := rand.New(rand.NewSource(5))
	pick := func() uint16 { return shaped[r.Intn(len(shaped))] }
	scatter := func(n int) {
		for i := 0; i < n; i++ {
			x, z := r.Intn(C*16-12)-C*8+6, r.Intn(C*16-12)-C*8+6
			h := l.Height(x, z)
			switch i % 6 {
			case 0: // 形のあるブロックの塊
				for k := 0; k < 12; k++ {
					l.Set(x+r.Intn(3)-1, h+1+r.Intn(4), z+r.Intn(3)-1, pick())
				}
			case 1:
				l.Set(x, h+1+r.Intn(3), z, torch)
			case 2:
				l.Set(x, h+1+r.Intn(5), z, glow)
			case 3: // 形のあるブロックの屋根(空の光を止める)
				y := h + 2 + r.Intn(3)
				for dx := -3; dx <= 3; dx++ {
					for dz := -3; dz <= 3; dz++ {
						if r.Intn(8) != 0 {
							l.Set(x+dx, y, z+dz, pick())
						}
					}
				}
			case 4: // 石の箱の中に形のあるブロックと光源
				for dx := -2; dx <= 2; dx++ {
					for dy := 0; dy <= 4; dy++ {
						for dz := -2; dz <= 2; dz++ {
							if dx == -2 || dx == 2 || dz == -2 || dz == 2 || dy == 0 || dy == 4 {
								l.Set(x+dx, h+1+dy, z+dz, stone)
							} else if r.Intn(3) == 0 {
								l.Set(x+dx, h+1+dy, z+dz, pick())
							}
						}
					}
				}
				l.Set(x, h+3, z, torch)
			case 5:
				l.Set(x, h+1+r.Intn(3), z, pick())
			}
		}
	}
	scatter(120)
	settle(t, l)
	compare(t, l, "形あり設置後")
	for round := 0; round < 3; round++ {
		for i := 0; i < 150; i++ {
			x, z := r.Intn(C*16-4)-C*8+2, r.Intn(C*16-4)-C*8+2
			y := l.Height(x, z) + 1 + r.Intn(6)
			if r.Intn(2) == 0 {
				l.Set(x, y, z, 0)
			} else {
				l.Set(x, y, z, pick())
			}
		}
		settle(t, l)
		compare(t, l, "形あり変更後")
	}
}

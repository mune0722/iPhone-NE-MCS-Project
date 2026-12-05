package gen

import (
	"bufio"
	"compress/gzip"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/biome"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/carve"
)

type carveFixture struct {
	surfaceFixture
	mask       map[[2]int][][2]int32 // (x,z) → 区間(y0,y1)
	nMask      int
	maxMaskY   int
	water, lav int
}

// loadCarve は tools/worldgen-oracle の CarveOracle の出力(carve_rle.py で区間符号化 + gzip)を読む。
func loadCarve(t testing.TB, path string) []*carveFixture {
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var out []*carveFixture
	sc := bufio.NewScanner(gz)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	col := 0
	for sc.Scan() {
		line := sc.Text()
		var cur *carveFixture
		if len(out) > 0 {
			cur = out[len(out)-1]
		}
		switch {
		case strings.HasPrefix(line, "# "):
			c := &carveFixture{mask: map[[2]int][][2]int32{}}
			c.palette, c.pnames, c.post = map[int]int32{}, map[int]string{}, map[int32]bool{}
			fmt.Sscanf(line, "# %d %d", &c.cx, &c.cz)
			out = append(out, c)
			col = 0
		case strings.HasPrefix(line, "P "):
			p := strings.SplitN(line, " ", 3)
			n, _ := strconv.Atoi(p[1])
			id, ok := parseState(p[2])
			if !ok {
				t.Fatalf("未知のブロック状態 %s", p[2])
			}
			cur.palette[n], cur.pnames[n] = id, p[2]
		case strings.HasPrefix(line, "S "):
			var x, y, z int32
			fmt.Sscanf(line, "S %d %d %d", &x, &y, &z)
			cur.post[(y+64)*256+z*16+x] = true
		case strings.HasPrefix(line, "M "):
			fs := strings.Fields(line)
			x, _ := strconv.Atoi(fs[1])
			z, _ := strconv.Atoi(fs[2])
			var runs [][2]int32
			for _, r := range fs[3:] {
				kv := strings.SplitN(r, ":", 2)
				a, _ := strconv.Atoi(kv[0])
				b, _ := strconv.Atoi(kv[1])
				runs = append(runs, [2]int32{int32(a), int32(b)})
			}
			cur.mask[[2]int{x, z}] = runs
		case strings.HasPrefix(line, "I "):
			fmt.Sscanf(line, "I %d %d %d %d", &cur.nMask, &cur.maxMaskY, &cur.water, &cur.lav)
		default:
			var cells []int
			for _, tok := range strings.Fields(line) {
				kv := strings.SplitN(tok, ":", 2)
				v, _ := strconv.Atoi(kv[0])
				n, _ := strconv.Atoi(kv[1])
				for i := 0; i < n; i++ {
					cells = append(cells, v)
				}
			}
			cur.cols[col] = cells
			col++
		}
	}
	return out
}

// TestCarveOracle は carvers 段階(NoiseChunk → doFill → buildSurface → generateCarvers をバニラの ProtoChunk 上で)の
// 全ブロック状態・後処理の予約・CarvingMask と一致するか。
func TestCarveOracle(t *testing.T) {
	files, _ := filepath.Glob("testdata/carve_*.txt.gz")
	if len(files) == 0 {
		t.Fatal("fixture がない")
	}
	for _, f := range files {
		name := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(f), "carve_"), ".txt.gz")
		seed, err := strconv.ParseInt(strings.SplitN(name, "_", 2)[0], 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		t.Run(name, func(t *testing.T) {
			g := New(seed)
			chunks := loadCarve(t, f)
			if len(chunks) == 0 {
				t.Fatal("fixture が空")
			}
			total, carved := 0, 0
			var dur time.Duration
			for _, fx := range chunks {
				t0 := time.Now()
				got := g.Carve(fx.cx, fx.cz)
				dur += time.Since(t0)
				// CarvingMask
				if got.Mask.Count() != fx.nMask {
					t.Errorf("チャンク(%d,%d): 印の数 得 %d 期待 %d", fx.cx, fx.cz, got.Mask.Count(), fx.nMask)
				}
				nruns := 0
				got.Mask.Visit(func(x, z, y0, y1 int32) {
					nruns++
					runs := fx.mask[[2]int{int(x), int(z)}]
					ok := false
					for _, r := range runs {
						ok = ok || (r[0] == y0 && r[1] == y1)
					}
					if !ok {
						t.Errorf("チャンク(%d,%d): 印の区間 x=%d z=%d y=%d..%d が期待にない", fx.cx, fx.cz, x, z, y0, y1)
					}
				})
				want := 0
				for _, rs := range fx.mask {
					want += len(rs)
				}
				if nruns != want {
					t.Errorf("チャンク(%d,%d): 印の区間数 得 %d 期待 %d", fx.cx, fx.cz, nruns, want)
				}
				// ブロック
				bad := 0
				for c := 0; c < 256; c++ {
					for yi, ov := range fx.cols[c] {
						w := fx.palette[ov]
						have := int32(got.States[yi*256+c])
						total++
						if have != w {
							bad++
							if bad <= 5 {
								x, z := c&15, c>>4
								t.Errorf("チャンク(%d,%d) x=%d y=%d z=%d: 得 %s[%v] 期待 %s", fx.cx, fx.cz, x, yi-64, z,
									blockstate.States[have].Block, blockstate.States[have].Props, fx.pnames[ov])
							}
						}
					}
				}
				if bad > 0 {
					t.Errorf("チャンク(%d,%d): 不一致 %d ブロック", fx.cx, fx.cz, bad)
				}
				if fx.nMask > 0 {
					carved++
				}
				// 流体の更新予約(集合として比較)
				gp := map[int32]bool{}
				for _, i := range got.PostProcess {
					gp[i] = true
				}
				var miss []int
				for i := range fx.post {
					if !gp[i] {
						miss = append(miss, int(i))
					}
				}
				for i := range gp {
					if !fx.post[i] {
						miss = append(miss, -int(i)-1)
					}
				}
				sort.Ints(miss)
				if len(miss) > 0 {
					t.Errorf("チャンク(%d,%d): 後処理の食い違い %d 件(先頭) %v", fx.cx, fx.cz, len(miss), miss[:min(len(miss), 5)])
				}
			}
			t.Logf("seed %d: %d チャンク(うち彫りあり %d) %d ブロック 一致確認、1 チャンク平均 %v", seed, len(chunks), carved, total, dur/time.Duration(len(chunks)))
		})
	}
}

// TestCarversUniform はオーバーワールドのプリセットに現れる全バイオームで carvers が同じこと
// (Generator.Carve が対象チャンクのバイオームを引かず、固定の一覧を使ってよい根拠)。
func TestCarversUniform(t *testing.T) {
	names := biome.Overworld().Names()
	if len(names) < 50 {
		t.Fatalf("バイオーム数が少なすぎる %d", len(names))
	}
	ref := strings.Join(carve.BiomeCarvers("plains"), ",")
	for _, n := range names {
		if got := strings.Join(carve.BiomeCarvers(n), ","); got != ref {
			t.Errorf("%s の carvers %s が plains(%s)と違う", n, got, ref)
		}
	}
}

// BenchmarkCarve は noise 段階 + 地表 + 彫り(周囲 8 チャンクぶんの印づくりを含む)。
func BenchmarkCarve(b *testing.B) {
	g := New(12345)
	g.Carve(0, 0)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		g.Carve(int32(i%8), int32(i/8%8))
	}
}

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
)

type surfaceFixture struct {
	cx, cz  int32
	palette map[int]int32 // オラクルの番号 → blockstate の番号
	pnames  map[int]string
	cols    [256][]int // z*16+x、y=-64 から 319 へのオラクルの番号
	post    map[int32]bool
}

func parseState(s string) (int32, bool) {
	name, props := s, map[string]string(nil)
	if i := strings.IndexByte(s, '['); i >= 0 {
		name = s[:i]
		props = map[string]string{}
		for _, kv := range strings.Split(strings.TrimSuffix(s[i+1:], "]"), ",") {
			p := strings.SplitN(kv, "=", 2)
			props[p[0]] = p[1]
		}
	}
	return blockstate.ID(name, props)
}

// loadSurface は tools/worldgen-oracle の SurfaceOracle の出力(surface_rle.py で区間符号化 + gzip)を読む。
func loadSurface(t testing.TB, path string) []*surfaceFixture {
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var out []*surfaceFixture
	sc := bufio.NewScanner(gz)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	col := 0
	for sc.Scan() {
		line := sc.Text()
		var cur *surfaceFixture
		if len(out) > 0 {
			cur = out[len(out)-1]
		}
		switch {
		case strings.HasPrefix(line, "# "):
			c := &surfaceFixture{palette: map[int]int32{}, pnames: map[int]string{}, post: map[int32]bool{}}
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

// TestSurfaceOracle はバニラ(NoiseChunk → doFill → buildSurface を ProtoChunk 上で)の全ブロック状態・後処理の予約と一致するか。
func TestSurfaceOracle(t *testing.T) {
	files, _ := filepath.Glob("testdata/surface_*.txt.gz")
	if len(files) == 0 {
		t.Fatal("fixture がない")
	}
	for _, f := range files {
		name := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(f), "surface_"), ".txt.gz")
		seed, err := strconv.ParseInt(strings.SplitN(name, "_", 2)[0], 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		t.Run(name, func(t *testing.T) {
			g := New(seed)
			chunks := loadSurface(t, f)
			if len(chunks) == 0 {
				t.Fatal("fixture が空")
			}
			total := 0
			var dur time.Duration
			for _, fx := range chunks {
				t0 := time.Now()
				got := g.Surface(fx.cx, fx.cz)
				dur += time.Since(t0)
				bad := 0
				for c := 0; c < 256; c++ {
					for yi, ov := range fx.cols[c] {
						want := fx.palette[ov]
						have := int32(got.States[yi*256+c])
						total++
						if have != want {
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
				gp := map[int32]bool{}
				for _, i := range got.PostProcess {
					gp[i] = true
				}
				if len(gp) != len(fx.post) {
					t.Errorf("チャンク(%d,%d): 後処理の予約 得 %d 期待 %d", fx.cx, fx.cz, len(gp), len(fx.post))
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
					t.Errorf("チャンク(%d,%d): 後処理の食い違い(先頭) %v", fx.cx, fx.cz, miss[:min(len(miss), 5)])
				}
			}
			t.Logf("seed %d: %d チャンク %d ブロック 一致確認、1 チャンク平均 %v", seed, len(chunks), total, dur/time.Duration(len(chunks)))
		})
	}
}

// BenchmarkSurface は noise 段階 + 地表の段階(隣のチャンクのバイオームは保存値の使い回しなしの最悪ケースも含む)。
func BenchmarkSurface(b *testing.B) {
	g := New(12345)
	g.Surface(0, 0)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		g.Surface(int32(i%8), int32(i/8%8))
	}
}

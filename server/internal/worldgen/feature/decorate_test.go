package feature_test

import (
	"bufio"
	"compress/gzip"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/data"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/feature"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/gen"
)

type fixture struct {
	cx, cz  int32
	palette map[int]uint16
	pnames  map[int]string
	cols    [256][]int
	hm      map[string][]int32
}

// loadFeature は tools/worldgen-oracle の FeatureOracle の出力(feature_rle.py で区間符号化 + gzip)を読む。
func loadFeature(t testing.TB, path string) []*fixture {
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var out []*fixture
	sc := bufio.NewScanner(gz)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	col := 0
	for sc.Scan() {
		line := sc.Text()
		var cur *fixture
		if len(out) > 0 {
			cur = out[len(out)-1]
		}
		switch {
		case strings.HasPrefix(line, "# "):
			c := &fixture{palette: map[int]uint16{}, pnames: map[int]string{}, hm: map[string][]int32{}}
			fmt.Sscanf(line, "# %d %d", &c.cx, &c.cz)
			out = append(out, c)
			col = 0
		case strings.HasPrefix(line, "P "):
			p := strings.SplitN(line, " ", 3)
			n, _ := strconv.Atoi(p[1])
			id, ok := blockstate.Parse(p[2])
			if !ok {
				t.Fatalf("未知のブロック状態 %s", p[2])
			}
			cur.palette[n], cur.pnames[n] = uint16(id), p[2]
		case strings.HasPrefix(line, "H "):
			fs := strings.Fields(line)
			var h []int32
			for _, s := range fs[2:] {
				v, _ := strconv.Atoi(s)
				h = append(h, int32(v))
			}
			cur.hm[fs[1]] = h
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

// oreNames は configured feature の type が ore の placed_feature の名前(FeatureOracle に渡したのと同じ集合)。
func oreNames() map[string]bool {
	out := map[string]bool{}
	for _, k := range data.Keys() {
		if !strings.HasPrefix(k, "placed_feature/") {
			continue
		}
		raw, _ := data.Get(k)
		s := string(raw)
		i := strings.Index(s, `"feature":"minecraft:`)
		if i < 0 {
			continue
		}
		rest := s[i+len(`"feature":"minecraft:`):]
		fn := rest[:strings.IndexByte(rest, '"')]
		fr, ok := data.Get("feature/" + fn)
		if ok && strings.Contains(string(fr), `"type":"minecraft:ore"`) {
			out[strings.TrimPrefix(k, "placed_feature/")] = true
		}
	}
	return out
}

func TestFeatureOracle(t *testing.T) {
	files, _ := filepath.Glob("testdata/feature_*.txt.gz")
	if len(files) == 0 {
		t.Fatal("fixture がない")
	}
	for _, f := range files {
		name := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(f), "feature_"), ".txt.gz")
		seedStr, tag, _ := strings.Cut(name, "_")
		seed, err := strconv.ParseInt(seedStr, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		var enabled func(string) bool
		switch tag {
		case "ore":
			ores := oreNames()
			if len(ores) < 30 {
				t.Fatalf("ore の placed_feature が少ない: %d", len(ores))
			}
			enabled = func(n string) bool { return ores[n] }
		case "simple", "disk", "tree", "veg", "fall", "misc", "geode", "dungeon":
			// testdata/feature_simple.names(FeatureOracle に渡したのと同じ名前。ore 以外で実装済みの地物)
			b, err := os.ReadFile("testdata/feature_" + tag + ".names")
			if err != nil {
				t.Fatal(err)
			}
			set := map[string]bool{}
			for _, n := range strings.Fields(string(b)) {
				if _, err := feature.LoadPlaced(n); err != nil {
					t.Fatalf("%s が読めない: %v", n, err)
				}
				set[n] = true
			}
			enabled = func(n string) bool { return set[n] }
		default:
			t.Fatalf("未知の fixture 種別 %s", tag)
		}
		t.Run(name, func(t *testing.T) {
			g := gen.New(seed)
			fxs := loadFeature(t, f)
			if len(fxs) == 0 {
				t.Fatal("fixture が空")
			}
			total, totalChanged := 0, 0
			var dur time.Duration
			for _, fx := range fxs {
				w := feature.NewWorld(g.FeatureSource())
				before := append([]uint16(nil), w.Chunk(fx.cx, fx.cz).States...)
				t0 := time.Now()
				for dx := int32(-1); dx <= 1; dx++ {
					for dz := int32(-1); dz <= 1; dz++ {
						w.Decorate(fx.cx+dx, fx.cz+dz, feature.Options{Enabled: enabled})
					}
				}
				dur += time.Since(t0)
				got := w.Chunk(fx.cx, fx.cz)
				changed := 0
				for i := range before {
					if before[i] != got.States[i] {
						changed++
					}
				}
				totalChanged += changed
				bad := 0
				for c := 0; c < 256; c++ {
					for yi, ov := range fx.cols[c] {
						want := fx.palette[ov]
						have := got.States[yi*256+c]
						total++
						if have != want {
							bad++
							if bad <= 5 {
								t.Errorf("チャンク(%d,%d) x=%d y=%d z=%d: 得 %s[%v] 期待 %s", fx.cx, fx.cz, c&15, yi-64, c>>4,
									blockstate.States[have].Block, blockstate.States[have].Props, fx.pnames[ov])
							}
						}
					}
				}
				if bad > 0 {
					t.Errorf("チャンク(%d,%d): 不一致 %d ブロック", fx.cx, fx.cz, bad)
				}
				for ti := 0; ti < feature.NumHeightmaps; ti++ {
					ht := feature.HeightmapType(ti)
					want, ok := fx.hm[ht.String()]
					have, hok := got.Heightmap(ht)
					if ok != hok {
						t.Errorf("チャンク(%d,%d) 高さ地図 %v: 作られているか 得 %v 期待 %v", fx.cx, fx.cz, ht, hok, ok)
						continue
					}
					for i := range want {
						if have[i] != want[i] {
							t.Errorf("チャンク(%d,%d) 高さ地図 %v [%d]: 得 %d 期待 %d", fx.cx, fx.cz, ht, i, have[i], want[i])
							break
						}
					}
				}
			}
			if totalChanged < 100 {
				t.Errorf("地物で変わったブロックが合計 %d しかない。比較が空振りしていないか", totalChanged)
			}
			t.Logf("seed %d: 変化 %d ブロック, %d チャンク %d ブロック 一致確認(9 チャンク分の装飾 + 5×5 の地形含む 1 対象平均 %v)", seed, totalChanged, len(fxs), total, dur/time.Duration(len(fxs)))
		})
	}
}

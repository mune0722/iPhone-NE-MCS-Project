package structure

import (
	"bufio"
	"compress/gzip"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/feature"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/gen"
)

// 村を実際に置いて、落ちずに最後まで置けること・ブロックが増えることだけを確かめる(バニラとの照合は別)。
func TestPlaceVillageSmoke(t *testing.T) {
	if testing.Short() {
		t.Skip("時間がかかる")
	}
	const seed = 12345
	f, err := os.Open(fmt.Sprintf("testdata/start_village_%d.txt.gz", seed))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zr, _ := gzip.NewReader(f)
	sc := bufio.NewScanner(zr)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	g := gen.New(seed)
	for sc.Scan() {
		fs := strings.Fields(sc.Text())
		if fs[3] == "INVALID" {
			continue
		}
		var cx, cz int32
		fmt.Sscan(fs[1], &cx)
		fmt.Sscan(fs[2], &cz)
		st, _ := GetStructure(fs[0])
		start := st.Generate(genWorld{g}, seed, cx, cz)
		if start == nil {
			t.Fatal("開始がない")
		}
		w := feature.NewWorld(g.FeatureSource())
		bb := start.BBox()
		pcx, pcz := (bb.MinX+bb.MaxX)>>5, (bb.MinZ+bb.MaxZ)>>5
		reg := w.Region(pcx, pcz)
		rnd := feature.NewWGRandom(1)
		before := append([]uint16(nil), w.Chunk(pcx, pcz).States...)
		wb := BBox{pcx * 16, -63, pcz * 16, pcx*16 + 15, 319, pcz*16 + 15}
		start.PlaceInChunk(reg, rnd, wb, pcx, pcz)
		diff := 0
		for i, s := range w.Chunk(pcx, pcz).States {
			if s != before[i] {
				diff++
			}
		}
		t.Logf("%s (%d,%d) 中心チャンク (%d,%d): 変わったブロック %d", fs[0], cx, cz, pcx, pcz, diff)
		if diff == 0 {
			t.Fatal("何も置かれなかった")
		}
		return
	}
}

// 村の周りの補正(Beardifier)が働くこと(0 でない値が出ること)を確かめる。
func TestBeardifierSmoke(t *testing.T) {
	if testing.Short() {
		t.Skip("時間がかかる")
	}
	const seed = 12345
	g := gen.New(seed)
	m := NewManager(seed, genWorld{g}, g.SampleBiome)
	// 村が出ると分かっている (-88,-79) の周り
	b := m.Beardifier(-89, -80)
	if b == nil {
		t.Fatal("補正がない")
	}
	n := 0
	for x := int32(-89 * 16); x < -89*16+16; x++ {
		for z := int32(-80 * 16); z < -80*16+16; z++ {
			for y := int32(40); y < 100; y++ {
				if b.Sample(x, y, z) != 0 {
					n++
				}
			}
		}
	}
	t.Logf("0 でない点: %d", n)
	if n == 0 {
		t.Fatal("補正が全部 0")
	}
}

package structure

import (
	"bufio"
	"compress/gzip"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/gen"
)

// バニラの StructureOracle(tools/worldgen-oracle)が書いた、配置のあるチャンクと要塞の輪と照合する。
func TestPlacementAgainstVanilla(t *testing.T) {
	for _, seed := range []int64{12345, 777, 31337} {
		t.Run(strconv.FormatInt(seed, 10), func(t *testing.T) {
			f, err := os.Open(fmt.Sprintf("testdata/placement_%d.txt.gz", seed))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			zr, err := gzip.NewReader(f)
			if err != nil {
				t.Fatal(err)
			}
			want := map[string][]string{}
			rings := map[string][]string{}
			sc := bufio.NewScanner(zr)
			for sc.Scan() {
				w := strings.Fields(sc.Text())
				if w[0] == "ring" {
					rings[w[1]] = append(rings[w[1]], w[2]+","+w[3])
				} else {
					want[w[1]] = append(want[w[1]], w[2]+","+w[3])
				}
			}
			g := gen.New(seed)
			st := NewState(seed, g.SampleBiome)
			const R = 120
			for _, set := range Sets() {
				if _, ok := want[set.Name]; !ok && set.Name != "strongholds" {
					// ネザー・エンドの組はオーバーワールドのバイオーム源では出ない
					if set.Name == "nether_complexes" || set.Name == "nether_fossils" || set.Name == "end_cities" {
						continue
					}
				}
				if set.Placement.Concentric {
					var got []string
					for _, c := range st.Rings(set) {
						got = append(got, fmt.Sprintf("%d,%d", c[0], c[1]))
					}
					if strings.Join(got, " ") != strings.Join(rings[set.Name], " ") {
						t.Errorf("%s の輪: got %v want %v", set.Name, got[:min(5, len(got))], rings[set.Name][:min(5, len(rings[set.Name]))])
					}
					continue
				}
				var got []string
				for x := int32(-R); x <= R; x++ {
					for z := int32(-R); z <= R; z++ {
						if st.IsStructureChunk(set, x, z) {
							got = append(got, fmt.Sprintf("%d,%d", x, z))
						}
					}
				}
				w := want[set.Name]
				sort.Strings(got)
				ws := append([]string(nil), w...)
				sort.Strings(ws)
				if strings.Join(got, " ") != strings.Join(ws, " ") {
					t.Errorf("%s: 個数 got %d want %d", set.Name, len(got), len(ws))
				}
			}
		})
	}
}

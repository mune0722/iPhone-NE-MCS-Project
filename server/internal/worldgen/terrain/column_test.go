package terrain

import (
	"bufio"
	"compress/gzip"
	"fmt"
	"os"
	"testing"
)

// HeightOracle(NoiseBasedChunkGenerator.getBaseHeight)の出力と、BaseHeight を点ごとに照合する。
func TestBaseHeightAgainstVanilla(t *testing.T) {
	for _, seed := range []int64{12345, 777} {
		f, err := os.Open(fmt.Sprintf("testdata/height_%d.txt.gz", seed))
		if err != nil {
			t.Fatal(err)
		}
		zr, _ := gzip.NewReader(f)
		g := New(seed)
		sc := bufio.NewScanner(zr)
		n, bad := 0, 0
		for sc.Scan() {
			var x, z, ws, of int32
			fmt.Sscan(sc.Text(), &x, &z, &ws, &of)
			gw, go_ := g.BaseHeight(x, z, WorldSurfaceWG), g.BaseHeight(x, z, OceanFloorWG)
			n++
			if gw != ws || go_ != of {
				bad++
				if bad <= 8 {
					t.Errorf("seed %d (%d,%d): got %d/%d want %d/%d", seed, x, z, gw, go_, ws, of)
				}
			}
		}
		f.Close()
		t.Logf("seed %d: %d 点中 %d 不一致", seed, n, bad)
	}
}

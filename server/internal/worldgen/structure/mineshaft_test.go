package structure

import (
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/feature"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/gen"
)

// 廃坑が落ちずに作れて置けること(panic しないこと)だけを確かめる。バニラとの照合は別。
func TestMineshaftSmoke(t *testing.T) {
	if testing.Short() {
		t.Skip("時間がかかる")
	}
	const seed = 12345
	g := gen.New(seed)
	st, err := GetStructure("mineshaft")
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for cx := int32(-40); cx < 40 && found < 2; cx++ {
		for cz := int32(-40); cz < 40 && found < 2; cz++ {
			start := st.Generate(genWorld{g}, seed, cx, cz)
			if start == nil {
				continue
			}
			found++
			w := feature.NewWorld(g.FeatureSource())
			bb := start.BBox()
			t.Logf("(%d,%d) ピース %d 個 bb=%v", cx, cz, len(start.Pieces), bb)
			_ = start.NBT()
			changed := 0
			for pcx := bb.MinX >> 4; pcx <= bb.MaxX>>4; pcx++ {
				for pcz := bb.MinZ >> 4; pcz <= bb.MaxZ>>4; pcz++ {
					reg := w.Region(pcx, pcz)
					before := append([]uint16(nil), w.Chunk(pcx, pcz).States...)
					wb := BBox{pcx * 16, -63, pcz * 16, pcx*16 + 15, 319, pcz*16 + 15}
					rnd := feature.NewWGRandom(1)
					for _, p := range start.Pieces {
						if p.BB.Intersects(wb) {
							p.Impl.PostProcess(&pieceEnv{reg: reg, p: p, rnd: rnd, clip: wb}) // panic をそのまま見る
						}
					}
					for i, s := range w.Chunk(pcx, pcz).States {
						if s != before[i] {
							changed++
						}
					}
				}
			}
			t.Logf("  変わったブロック %d", changed)
			if changed == 0 {
				t.Fatal("何も置かれなかった")
			}
		}
	}
	if found == 0 {
		t.Fatal("廃坑が 1 つも作れなかった")
	}
}

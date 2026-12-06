package feature_test

import (
	"sort"
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/biome"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/feature"
)

// TestSupported は 171 件の地物のうち、読み込める(= 実装済みの種類・修飾子だけでできている)ものを数える。
func TestSupported(t *testing.T) {
	steps := feature.SortSteps(biome.OverworldPossible())
	ok, total := 0, 0
	reasons := map[string]int{}
	var okNames []string
	for _, fs := range steps {
		for _, f := range fs {
			total++
			if _, err := feature.LoadPlaced(f); err != nil {
				reasons[err.Error()]++
			} else {
				ok++
				okNames = append(okNames, f)
			}
		}
	}
	t.Logf("読み込める地物 %d / %d", ok, total)
	var rs []string
	for r, n := range reasons {
		rs = append(rs, r)
		_ = n
	}
	sort.Strings(rs)
	for _, r := range rs {
		t.Logf("  未対応 %3d 件: %s", reasons[r], r)
	}
	t.Logf("読み込めた: %v", okNames)
}

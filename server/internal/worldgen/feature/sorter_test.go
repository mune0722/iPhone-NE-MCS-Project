package feature

import (
	"bufio"
	"fmt"
	"os"
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/biome"
)

// testdata/feature_order.txt は tools/worldgen-oracle/FeatureOrderOracle.java の出力(バニラ 26.3)。
func TestSortStepsMatchesVanilla(t *testing.T) {
	steps := SortSteps(biome.OverworldPossible())
	var got []string
	for s, fs := range steps {
		for i, f := range fs {
			got = append(got, fmt.Sprintf("%d %d %s", s, i, f))
		}
	}
	f, err := os.Open("testdata/feature_order.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var want []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		want = append(want, sc.Text())
	}
	if len(got) != len(want) {
		t.Fatalf("数が違う: %d と %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%d 行目: %q と %q", i, got[i], want[i])
		}
	}
}

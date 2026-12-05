package biome

import (
	"bufio"
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/data"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/density"
)

func overworldClimate(seed int64) *Climate {
	c := density.NewCompiler(seed, false)
	raw, _ := data.Get("noise_settings/overworld")
	var ns struct {
		R map[string]json.RawMessage `json:"noise_router"`
	}
	json.Unmarshal(raw, &ns)
	return &Climate{
		Temperature: c.Compile(ns.R["temperature"]), Humidity: c.Compile(ns.R["vegetation"]),
		Continentalness: c.Compile(ns.R["continents"]), Erosion: c.Compile(ns.R["erosion"]),
		Depth: c.Compile(ns.R["depth"]), Weirdness: c.Compile(ns.R["ridges"]),
	}
}

// testdata/overworld_12345.txt は BiomeOracle sample 12345 の出力(バニラ 26.3)。
func TestOverworldBiomes(t *testing.T) {
	f, err := os.Open("testdata/overworld_12345.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	cl := overworldClimate(12345)
	l := Overworld()
	n, bad := 0, 0
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fs := strings.Fields(sc.Text())
		x, _ := strconv.Atoi(fs[0])
		y, _ := strconv.Atoi(fs[1])
		z, _ := strconv.Atoi(fs[2])
		got := l.Find(cl.Sample(int32(x), int32(y), int32(z)))
		n++
		if got != "minecraft:"+fs[3] {
			bad++
			if bad <= 10 {
				t.Errorf("(%d,%d,%d) got %s want %s", x, y, z, got, fs[3])
			}
		}
	}
	t.Logf("%d 点中 %d 不一致", n, bad)
}

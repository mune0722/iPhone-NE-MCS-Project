package density

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/data"
)

// testdata/volume_12345.txt.gz は VolumeOracle(チャンク単位の sampleVolume、実際の地形生成と同じ経路)の出力。
// 1 ブロックずつの Sample がそれと一致するかを確かめる。
func TestFinalDensityVolumeParity(t *testing.T) {
	f, err := os.Open("testdata/volume_12345.txt.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, _ := gzip.NewReader(f)
	raw, _ := data.Get("noise_settings/overworld")
	var ns struct {
		R map[string]json.RawMessage `json:"noise_router"`
	}
	json.Unmarshal(raw, &ns)
	s := NewCompiler(12345, false).Compile(ns.R["final_density"])
	n, bad := 0, 0
	sc := bufio.NewScanner(gz)
	for sc.Scan() {
		fs := strings.Fields(sc.Text())
		x, _ := strconv.Atoi(fs[0])
		y, _ := strconv.Atoi(fs[1])
		z, _ := strconv.Atoi(fs[2])
		want, _ := strconv.ParseInt(fs[3], 10, 32)
		got := s.Sample(int32(x), int32(y), int32(z))
		n++
		if int32(math.Float32bits(got)) != int32(want) {
			bad++
			if bad <= 10 {
				t.Errorf("(%d,%d,%d) got %v want %v", x, y, z, got, math.Float32frombits(uint32(want)))
			}
		}
	}
	t.Logf("%d 点中 %d 不一致", n, bad)
}

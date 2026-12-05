package density

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/data"
)

// testdata/overworld_12345.txt.gz は tools/worldgen-oracle/DensityOracle.java で
// バニラ 26.3 の RandomState.sampleBlockValueUncached から書き出した値(シード 12345)。
func TestOverworldParity(t *testing.T) {
	f, err := os.Open("testdata/overworld_12345.txt.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, _ := gzip.NewReader(f)
	c := NewCompiler(12345, false)
	c.PointMode = true // sampleBlockValueUncached は 1 点ずつの経路
	var router map[string]json.RawMessage
	raw, _ := data.Get("noise_settings/overworld")
	var ns struct {
		NoiseRouter map[string]json.RawMessage `json:"noise_router"`
	}
	json.Unmarshal(raw, &ns)
	router = ns.NoiseRouter
	samplers := map[string]Sampler{}
	type stat struct {
		n, bad int
		first  string
	}
	stats := map[string]*stat{}
	var order []string
	sc := bufio.NewScanner(gz)
	for sc.Scan() {
		fs := strings.Fields(sc.Text())
		if len(fs) != 5 {
			continue
		}
		name := fs[0]
		s, ok := samplers[name]
		if !ok {
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Errorf("%s: %v", name, r)
					}
				}()
				if strings.HasPrefix(name, "router.") {
					s = c.Compile(router[strings.TrimPrefix(name, "router.")])
				} else {
					s = c.Ref(name)
				}
			}()
			samplers[name] = s
			stats[name] = &stat{}
			order = append(order, name)
		}
		if s == nil {
			continue
		}
		x, _ := strconv.Atoi(fs[1])
		y, _ := strconv.Atoi(fs[2])
		z, _ := strconv.Atoi(fs[3])
		want, _ := strconv.ParseInt(fs[4], 10, 32)
		got := s.Sample(int32(x), int32(y), int32(z))
		st := stats[name]
		st.n++
		if int32(math.Float32bits(got)) != int32(want) {
			st.bad++
			if st.first == "" {
				st.first = fmt.Sprintf("(%d,%d,%d) got %v want %v", x, y, z, got, math.Float32frombits(uint32(want)))
			}
		}
	}
	total := 0
	for _, n := range order {
		total += stats[n].n
	}
	t.Logf("%d 関数・%d 点を比較", len(order), total)
	for _, n := range order {
		st := stats[n]
		if st.bad > 0 {
			t.Errorf("%-60s %3d/%d 不一致 例 %s", n, st.bad, st.n, st.first)
		}
	}
}

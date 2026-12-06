package structure

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/nbt"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/gen"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/terrain"
)

type genWorld struct{ g *gen.Generator }

func (w genWorld) BaseHeight(x, z int32, hm terrain.Heightmap) int32 { return w.g.BaseHeight(x, z, hm) }
func (w genWorld) NoiseBiome(qx, qy, qz int32) string                { return w.g.SampleBiome(qx, qy, qz) }

// StartOracle(バニラの Structure.generate → StructureStart.createTag)の NBT と、村の開始を照合する。
func TestVillageStartsAgainstVanilla(t *testing.T) {
	for _, seed := range []int64{12345, 777} {
		f, err := os.Open(fmt.Sprintf("testdata/start_village_%d.txt.gz", seed))
		if err != nil {
			t.Fatal(err)
		}
		zr, _ := gzip.NewReader(f)
		w := genWorld{gen.New(seed)}
		sc := bufio.NewScanner(zr)
		sc.Buffer(make([]byte, 1<<20), 1<<24)
		n, bad, valid := 0, 0, 0
		for sc.Scan() {
			fs := strings.Fields(sc.Text())
			// 時間がかかるので、有効な開始は 1 シードあたり最大 4 件(無効は全部)照合する
			if fs[3] != "INVALID" {
				if valid >= 4 {
					continue
				}
				valid++
			}
			var cx, cz int32
			fmt.Sscan(fs[1], &cx)
			fmt.Sscan(fs[2], &cz)
			st, err := GetStructure(fs[0])
			if err != nil {
				t.Fatal(err)
			}
			got := st.Generate(w, seed, cx, cz)
			n++
			if fs[3] == "INVALID" {
				if got != nil {
					bad++
					t.Errorf("seed %d %s (%d,%d): バニラは無効、こちらは有効", seed, fs[0], cx, cz)
				}
				continue
			}
			raw, _ := base64.StdEncoding.DecodeString(fs[3])
			want, err := nbt.Read(bytes.NewReader(raw))
			if err != nil {
				t.Fatal(err)
			}
			if got == nil {
				bad++
				t.Errorf("seed %d %s (%d,%d): バニラは有効、こちらは無効", seed, fs[0], cx, cz)
				continue
			}
			if !reflect.DeepEqual(got.NBT(), want) {
				bad++
				t.Errorf("seed %d %s (%d,%d): NBT が違う\n%s", seed, fs[0], cx, cz, diffNBT(got.NBT(), want))
			}
		}
		f.Close()
		t.Logf("seed %d: %d 件中 %d 不一致", seed, n, bad)
	}
}

// diffNBT は最初に違う場所を文字列にする。
func diffNBT(got, want any) string {
	switch g := got.(type) {
	case map[string]any:
		w, ok := want.(map[string]any)
		if !ok {
			return fmt.Sprintf("型 got %T want %T", got, want)
		}
		for k, v := range w {
			if gv, ok := g[k]; !ok {
				return "キーがない " + k
			} else if !reflect.DeepEqual(gv, v) {
				return k + ": " + diffNBT(gv, v)
			}
		}
		for k := range g {
			if _, ok := w[k]; !ok {
				return "余分なキー " + k
			}
		}
	case []any:
		w, ok := want.([]any)
		if !ok || len(g) != len(w) {
			return fmt.Sprintf("リストの長さ got %d want %v", len(g), want)
		}
		for i := range g {
			if !reflect.DeepEqual(g[i], w[i]) {
				return fmt.Sprintf("[%d] ", i) + diffNBT(g[i], w[i])
			}
		}
	}
	return fmt.Sprintf("got %v want %v", got, want)
}

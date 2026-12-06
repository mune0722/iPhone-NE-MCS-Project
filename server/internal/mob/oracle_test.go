package mob

import (
	"encoding/json"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
)

// onlyBlockWorld は (0,63,0) に石が 1 個あるだけの世界。
type onlyBlockWorld struct {
	stone, air uint16
}

func (w onlyBlockWorld) State(x, y, z int) (uint16, bool) {
	if x == 0 && y == 63 && z == 0 {
		return w.stone, true
	}
	return w.air, true
}
func (onlyBlockWorld) GameTime() int64 { return 0 }

type oracleTick struct {
	Pos    []float64 `json:"pos"`
	Motion []float64 `json:"motion"`
	Ground bool      `json:"ground"`
	Health float64   `json:"health"`
	Fall   float64   `json:"fall"`
}

type oracleScn struct {
	Name   string       `json:"name"`
	Summon string       `json:"summon"`
	Ticks  []oracleTick `json:"ticks"`
}

// 本物のバニラ 26.3 サーバーを 1 tick ずつ進めて取った Pos・Motion・Health と、1 tick ごとに完全に一致するか。
func TestOracleFall(t *testing.T) {
	raw, err := os.ReadFile("testdata/oracle_fall.json")
	if err != nil {
		t.Skip("oracle データがない")
	}
	var scns []oracleScn
	if err := json.Unmarshal(raw, &scns); err != nil {
		t.Fatal(err)
	}
	f := newFlat()
	w := onlyBlockWorld{f.stone, f.air}
	for _, sc := range scns {
		f := strings.Fields(sc.Summon)
		kind := f[1]
		x, _ := strconv.ParseFloat(f[2], 64)
		y, _ := strconv.ParseFloat(f[3], 64)
		z, _ := strconv.ParseFloat(f[4], 64)
		typ := Types[kind]
		m := New(typ, w, 1, 7)
		m.S = nullSink{}
		m.SetPos(x, y, z)
		if strings.Contains(sc.Summon, "Motion:[0.0,0.42,0.0]") {
			m.VY = 0.42
		}
		for i, want := range sc.Ticks {
			m.Tick()
			for k, got := range [3]float64{m.X, m.Y, m.Z} {
				if math.Abs(got-want.Pos[k]) > 1e-9 {
					t.Fatalf("%s tick %d: pos[%d]=%v want %v", sc.Name, i, k, got, want.Pos[k])
				}
			}
			for k, got := range [3]float64{m.VX, m.VY, m.VZ} {
				if math.Abs(got-want.Motion[k]) > 1e-9 {
					t.Fatalf("%s tick %d: motion[%d]=%v want %v", sc.Name, i, k, got, want.Motion[k])
				}
			}
			if m.OnGround != want.Ground || float64(m.Health) != want.Health {
				t.Fatalf("%s tick %d: ground=%v health=%v want %v %v", sc.Name, i, m.OnGround, m.Health, want.Ground, want.Health)
			}
			if math.Abs(m.FallDistance-want.Fall) > 1e-4 {
				t.Fatalf("%s tick %d: fall=%v want %v", sc.Name, i, m.FallDistance, want.Fall)
			}
		}
	}
}

package mob

import (
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

type grassWorld struct {
	*flatWorld
	grass uint16
}

func (w grassWorld) State(x, y, z int) (uint16, bool) {
	if y == 63 {
		return w.grass, true
	}
	return w.flatWorld.State(x, y, z)
}

func runGenSpawn(seed int64) (out [][3]float64, babies int) {
	g, _ := blockstate.ID("minecraft:grass_block", map[string]string{"snowy": "false"})
	w := grassWorld{newFlat(), uint16(g)}
	var id int32
	sp := &WorldGenSpawner{
		W:     w,
		Light: func(x, y, z int) int { return 15 },
		Create: func(t *Type, x, y, z float64, yaw float32) *Mob {
			id++
			m := New(t, w, id, 1)
			m.S = nullSink{}
			m.SetPos(x, y, z)
			return m
		},
		Add: func(m *Mob, grp *AgeableGroup) {
			m.FinalizeSpawnGroup(rng.NewLegacy(seed), grp)
			out = append(out, [3]float64{m.X, m.Y, m.Z})
			if m.IsBaby() {
				babies++
			}
		},
	}
	sp.SpawnForChunkGeneration(rng.NewLegacy(seed), 3, -2, BiomeSpawns["minecraft:plains"])
	return
}

// 平らな草地では、決まった乱数の通りにチャンクの中へ(地面の上に)群れで出る。同じ種なら同じ結果になる。
func TestChunkGenSpawn(t *testing.T) {
	total := 0
	for i := int64(1); i <= 40; i++ {
		seed := i * 0x2545F4914F6CDD1D // 小さい種は最初の乱数が偏る
		a, _ := runGenSpawn(seed)
		b, _ := runGenSpawn(seed)
		if len(a) != len(b) {
			t.Fatal("乱数が決まっていない", seed)
		}
		for i, p := range a {
			if p != b[i] {
				t.Fatal("位置が違う", seed, i)
			}
			if p[0] < 48 || p[0] >= 64 || p[2] < -32 || p[2] >= -16 || p[1] != 64 {
				t.Fatalf("チャンクの外か空中: %v", p)
			}
		}
		total += len(a)
	}
	if total == 0 {
		t.Fatal("40 回やって 1 匹も出ない")
	}
	t.Logf("40 個のチャンクで %d 匹", total)
}

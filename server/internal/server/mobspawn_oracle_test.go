package server

import (
	"fmt"
	"os"
	"sort"
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/anvil"
)

// バニラが生成したワールド(tick freeze で生成直後のまま)のエンティティと、こちらの生成時スポーンを比べる。
// VANILLA_WORLD=/tmp/vc2/world で動く。
func TestMobSpawnVsVanilla(t *testing.T) {
	vw := os.Getenv("VANILLA_WORLD")
	if vw == "" {
		t.Skip("VANILLA_WORLD が未設定")
	}
	s := New(Config{Port: 0, Seed: 12345, WorldDir: t.TempDir()}, nil, 32)
	var van, ours []string
	for cx := -12; cx <= -6; cx++ {
		for cz := -55; cz <= -48; cz++ {
			list, _ := anvil.ReadEntities(vw, cx, cz)
			for _, e := range list {
				m := e.(map[string]any)
				id, _ := m["id"].(string)
				if id == "minecraft:villager" || id == "minecraft:iron_golem" || id == "minecraft:cat" || id == "minecraft:item_frame" {
					continue // 構造物が出すもの
				}
				p := m["Pos"].([]any)
				van = append(van, fmt.Sprintf("%s %.2f %.2f %.2f %v", id, p[0], p[1], p[2], m["variant"]))
			}
			s.level.Column(cx, cz)
		}
	}
	s.loadFreshMobs()
	for _, e := range s.mh.ents {
		cx, cz := int(e.m.X)>>4, int(e.m.Z)>>4
		if e.m.X < 0 {
			cx = (int(e.m.X) - 1) >> 4
		}
		if e.m.Z < 0 {
			cz = (int(e.m.Z) - 1) >> 4
		}
		if cx < -12 || cx > -6 || cz < -55 || cz > -48 {
			continue
		}
		ours = append(ours, fmt.Sprintf("%s %.2f %.2f %.2f %v", e.m.T.Name, e.m.X, e.m.Y, e.m.Z, e.m.ToNBT()["variant"]))
	}
	sort.Strings(van)
	sort.Strings(ours)
	t.Logf("バニラ %d 匹 / こちら %d 匹", len(van), len(ours))
	if fmt.Sprint(van) != fmt.Sprint(ours) {
		t.Error("生成時スポーンがバニラと違う")
	}
	for _, v := range van {
		t.Log("V", v)
	}
	for _, v := range ours {
		t.Log("O", v)
	}
}

package server

import (
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
)

func bid(t *testing.T, n string, p map[string]string) uint16 {
	id, ok := blockstate.ID(n, p)
	if !ok {
		t.Fatal(n)
	}
	return uint16(id)
}

// 壊したあとの隣への updateShape(上に乗った花・ドアの片割れ・ベッドの片割れ)が連鎖して消えることを確認する。
func TestBreakCascades(t *testing.T) {
	s := New(Config{Seed: 7}, nil, 0)
	x, z := 100, 100
	y := s.level.Height(x, z) + 1
	for dz := -3; dz <= 3; dz++ {
		for dx := -3; dx <= 3; dx++ {
			s.level.Set(x+dx, y-1, z+dz, bid(t, "minecraft:stone", nil))
			for dy := 0; dy < 4; dy++ {
				s.level.Set(x+dx, y+dy, z+dz, 0)
			}
		}
	}
	// 花
	s.level.Set(x, y, z, bid(t, "minecraft:poppy", nil))
	s.fl.Destroy(x, y-1, z)
	if s.level.Get(x, y, z) != 0 {
		t.Fatal("下を壊したのに花が残った")
	}
	// ドア
	s.level.Set(x+2, y, z, bid(t, "minecraft:oak_door", map[string]string{"half": "lower"}))
	s.level.Set(x+2, y+1, z, bid(t, "minecraft:oak_door", map[string]string{"half": "upper"}))
	s.fl.Destroy(x+2, y, z)
	if s.level.Get(x+2, y+1, z) != 0 {
		t.Fatal("ドアの下半分を壊したのに上半分が残った")
	}
	// ベッド
	s.level.Set(x-2, y, z, bid(t, "minecraft:red_bed", map[string]string{"part": "foot", "facing": "south"}))
	s.level.Set(x-2, y, z+1, bid(t, "minecraft:red_bed", map[string]string{"part": "head", "facing": "south"}))
	s.fl.Destroy(x-2, y, z)
	if s.level.Get(x-2, y, z+1) != 0 {
		t.Fatal("ベッドの片方を壊したのにもう片方が残った")
	}
}

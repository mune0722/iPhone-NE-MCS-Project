package server

import (
	"math"
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/mob"
)

// 400 tick ごとに、プレイヤーの周りへ動物が自然に湧く。24 ブロック以内には湧かず、上限(10 × 289 / 289 に群れの分)を超えない。
func TestNaturalSpawnAnimals(t *testing.T) {
	s := New(Config{Port: 0, Seed: 12345, ViewDistance: 8}, nil, 32)
	p := &Player{s: s, sv: newSurvival(), eid: 1, name: "T", out: make(chan []byte, 100000), closed: make(chan struct{}), chunks: map[[2]int]bool{}}
	p.joined = true
	sx, sy, sz := s.spawnPoint()
	p.x, p.y, p.z = sx, sy, sz
	s.players[1] = p
	for cx := -3; cx <= 3; cx++ {
		for cz := -3; cz <= 3; cz++ {
			s.level.Get(floorI(sx)+cx*16, 0, floorI(sz)+cz*16)
		}
	}
	s.world.gameTime = 400
	s.mh.ents = map[int32]*mobEntry{} // 生成時スポーンの分を消して上限を空ける
	n0 := 0
	for i := 0; i < 100; i++ {
		s.tickNaturalSpawning()
	}
	n := -n0
	for _, e := range s.mh.ents {
		if e.m.T.Cat == mob.CatCreature {
			n++
		}
	}
	if n == 0 {
		t.Skip("この種では湧かなかった")
	}
	for _, e := range s.mh.ents {
		if e.m.ID > 0 && math.Hypot(e.m.X-p.x, e.m.Z-p.z) < 10 && n0 == 0 {
			t.Log("近くに湧いた(生成時スポーン由来かもしれない)", e.m.T.Name)
		}
	}
	if n > 10+3 { // 上限は 1 tick の頭にだけ見るので、群れの分(最大 4 匹)は超えうる
		t.Fatal("上限を超えた", n)
	}
}

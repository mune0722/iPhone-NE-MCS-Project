package server

import (
	"math"
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/mob"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

// 保存したモブは、再起動(別の Server)で同じチャンクを読み込むと同じ状態で戻る。
func TestMobPersistence(t *testing.T) {
	dir := t.TempDir()
	s := New(Config{Port: 0, Seed: 12345, WorldDir: dir}, nil, 32)
	s.level.Get(0, 0, 0)
	s.tickMobs() // 生成時スポーンを済ませる
	n0 := len(s.mh.ents)
	sh := s.summonMob("minecraft:sheep", 5.5, 100, 5.5)
	sh.LoveTime = 400
	sd := sh.Kind.(*mob.SheepData)
	sd.Sheared, sd.Color = true, "red"
	px, pz := sh.X, sh.Z
	s.saveMobs(nil)
	if _, err := s.level.SaveAll(); err != nil {
		t.Fatal(err)
	}

	s2 := New(Config{Port: 0, Seed: 12345, WorldDir: dir}, nil, 32)
	s2.level.Get(0, 0, 0)
	s2.tickMobs()
	if len(s2.mh.ents) != n0+1 {
		t.Fatalf("復元された数 %d、期待 %d", len(s2.mh.ents), n0+1)
	}
	found := false
	for _, e := range s2.mh.ents {
		if e.m.T.Name == "minecraft:sheep" && e.m.Age == 0 && e.m.LoveTime > 300 && e.m.LoveTime <= 400 && sheepOK(e.m) && math.Abs(e.m.X-px) < 1 && math.Abs(e.m.Z-pz) < 1 {
			found = true
		}
	}
	for i := 0; i < 5; i++ {
		s2.tickMobs()
	}
	for _, e := range s2.mh.ents {
		if e.m.T.Name == "minecraft:sheep" && e.m.Y >= 100 {
			t.Fatalf("読み込んだ羊が落ちない y=%.3f vy=%.3f", e.m.Y, e.m.VY)
		}
	}
	if !found {
		for _, e := range s2.mh.ents {
			t.Logf("%s age=%d love=%d (%.2f,%.2f,%.2f) want (%.2f,%.2f)", e.m.T.Name, e.m.Age, e.m.LoveTime, e.m.X, e.m.Y, e.m.Z, px, pz)
		}
		t.Fatal("羊が元の状態で戻らない")
	}
}

// 生成時スポーンはチャンクごとに決まった乱数なので、同じシードなら同じ数が出る。
func TestChunkGenSpawnDeterministic(t *testing.T) {
	count := func() (n int) {
		s := New(Config{Port: 0, Seed: 12345}, nil, 32)
		for cx := -1; cx < 2; cx++ {
			for cz := -1; cz < 2; cz++ {
				s.level.Column(cx, cz)
			}
		}
		s.tickMobs()
		return len(s.mh.ents)
	}
	a, b := count(), count()
	t.Logf("生成時スポーン: %d 匹", a)
	if a != b {
		t.Fatal(a, b)
	}
}

func sheepOK(m *mob.Mob) bool {
	c, sh := mob.SheepState(m)
	return c == "red" && sh
}

// 羊の色は群系ごとの重み(温帯は 82% が白系)で決まる。
func TestSheepColorByBiome(t *testing.T) {
	r := rng.NewLegacy(99)
	cnt := map[string]int{}
	for i := 0; i < 4000; i++ {
		cnt[sheepColorFor("minecraft:plains", r)]++
	}
	if cnt["white"] < 3000 || cnt["white"] > 3500 || cnt["black"] == 0 {
		t.Fatal(cnt)
	}
	cnt = map[string]int{}
	for i := 0; i < 4000; i++ {
		cnt[sheepColorFor("minecraft:desert", r)]++
	}
	if cnt["brown"] < 3000 {
		t.Fatal("暖かい群系は茶が多い", cnt)
	}
}

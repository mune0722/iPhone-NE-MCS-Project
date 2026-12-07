package server

import (
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/entity"
)

// 金床が高いところから落ちて生き物に当たると、距離に応じたダメージが入る(1 距離あたり 2、最大 40)。
func TestAnvilHurtsMob(t *testing.T) {
	s := New(Config{Port: 0, Seed: 1}, nil, 32)
	for x := -2; x <= 2; x++ {
		for z := -2; z <= 2; z++ {
			for y := 198; y <= 215; y++ {
				s.level.Set(x, y, z, 0)
			}
			s.level.Set(x, 199, z, uint16(stateIDOf("minecraft:stone")))
		}
	}
	m := s.summonMob("minecraft:cow", 0.5, 200, 0.5)
	m.Health = 100 // 倒れないように(最大体力を超えない範囲の確認は別)
	id, _ := blockstate.ID("minecraft:anvil", map[string]string{"facing": "north"})
	s.spawnFalling(0, 212, 0, uint16(id))
	var f *entity.Falling
	for _, v := range s.fallings {
		f = v
	}
	if !f.HurtEntities {
		t.Fatal("金床が生き物を傷つけない設定でない")
	}
	h := m.Health
	for i := 0; i < 60 && !f.Removed; i++ {
		s.tickFalling()
	}
	if !(m.Health < h) && !m.Dead {
		t.Fatal("ダメージなし", m.Health, h)
	}
}

// 落下ブロックと着火した TNT は保存され、再起動(別の Server)で同じチャンクを読み込むと同じ状態で戻る。
func TestFallingAndTntPersistence(t *testing.T) {
	dir := t.TempDir()
	s := New(Config{Port: 0, Seed: 12345, WorldDir: dir}, nil, 32)
	s.level.Get(0, 0, 0)
	s.tickMobs()
	id, _ := blockstate.ID("minecraft:anvil", map[string]string{"facing": "east"})
	s.spawnFalling(3, 250, 3, uint16(id))
	tn := s.spawnTnt(5.5, 250, 5.5, 33)
	tn.VX = 0.125
	s.saveMobs(nil)
	if _, err := s.level.SaveAll(); err != nil {
		t.Fatal(err)
	}

	s2 := New(Config{Port: 0, Seed: 12345, WorldDir: dir}, nil, 32)
	s2.level.Get(0, 0, 0)
	s2.tickMobs()
	if len(s2.fallings) != 1 || len(s2.tnts) != 1 {
		t.Fatal(len(s2.fallings), len(s2.tnts))
	}
	for _, f := range s2.fallings {
		if f.State != uint16(id) || !f.HurtEntities || f.FallDamageMax != 40 || f.FallDamagePerDistance != 2 {
			t.Fatalf("%+v", f)
		}
	}
	for _, e := range s2.tnts {
		if e.Fuse != 33 || e.VX != 0.125 || e.X != 5.5 {
			t.Fatalf("%+v", e)
		}
	}
}

package server

import (
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/entity"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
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

// Block.fallOn: 耕地は十分な距離(乱数 < 距離 - 0.5)で土になり、距離 1.5 未満では何も起きない。ウミガメの卵は 1/3 で減る。
func TestFallOnFarmlandAndTurtleEgg(t *testing.T) {
	s := New(Config{Port: 0, Seed: 1}, nil, 32)
	farm := uint16(stateIDOf("minecraft:farmland"))
	s.level.Set(0, 199, 0, farm)
	s.level.Set(5, 199, 0, farm)
	e := s.playerFallEntity(&Player{})
	small := e
	small.BbW, small.BbH = 0.3, 0.3 // 体積 0.027 ≤ 0.512
	s.fallOnBlock(5, 199, 0, small, 100)
	if s.level.Get(5, 199, 0) != farm {
		t.Fatal("小さい実体が耕地を壊した")
	}
	s.fallOnBlock(0, 199, 0, e, 0.4) // 乱数 < -0.1 は起きない
	if s.level.Get(0, 199, 0) != farm {
		t.Fatal("距離 0.4 で耕地が壊れた")
	}
	s.fallOnBlock(0, 199, 0, e, 100) // 乱数 < 99.5 は必ず当たる
	if s.level.Get(0, 199, 0) != uint16(stateIDOf("minecraft:dirt")) {
		t.Fatal("耕地が土にならない")
	}
	egg, _ := blockstate.ID("minecraft:turtle_egg", map[string]string{"eggs": "4", "hatch": "0"})
	s.level.Set(2, 199, 2, uint16(egg))
	for i := 0; i < 400 && s.level.Get(2, 199, 2) == uint16(egg); i++ {
		s.fallOnBlock(2, 199, 2, e, 0)
	}
	if s.level.Get(2, 199, 2) == uint16(egg) {
		t.Fatal("ウミガメの卵が減らない")
	}
	// 粘液ブロックは sneak でなければ倍率 0、sneak なら何もしない(causeFallDamage を呼ばない)。
	s.level.Set(3, 199, 3, uint16(stateIDOf("minecraft:slime_block")))
	if p := s.fallOnBlock(3, 199, 3, e, 10); !p.Cause || p.Mult != 0 {
		t.Fatal(p)
	}
	e.SuppressBounce = true
	if p := s.fallOnBlock(3, 199, 3, e, 10); p.Cause {
		t.Fatal(p)
	}
	s.level.Set(4, 199, 4, uint16(stateIDOf("minecraft:hay_block")))
	if p := s.fallOnBlock(4, 199, 4, e, 10); p.Mult != 0.2 || p.Dist != 10 {
		t.Fatal(p)
	}
	bed := uint16(stateIDOf("minecraft:red_bed"))
	s.level.Set(4, 199, 6, bed)
	if p := s.fallOnBlock(4, 199, 6, e, 10); p.Mult != 1 || p.Dist != 5 {
		t.Fatal(p)
	}
}

// 落ちているアイテムも保存され、再起動(別の Server)で同じ中身・位置・Age・PickupDelay で戻る。
func TestItemEntityPersistence(t *testing.T) {
	dir := t.TempDir()
	s := New(Config{Port: 0, Seed: 12345, WorldDir: dir}, nil, 32)
	s.level.Get(0, 0, 0)
	s.tickMobs()
	s.spawnItemEntity(3.5, 250, 3.5, 0.25, 0, -0.125, stack{id: item.ID("minecraft:diamond_sword"), n: 1, dmg: 7})
	var a *entity.Item
	for _, it := range s.items {
		a = it
	}
	a.Age = 123
	a.PickupDelay = 4
	s.saveMobs(nil)
	if _, err := s.level.SaveAll(); err != nil {
		t.Fatal(err)
	}
	s2 := New(Config{Port: 0, Seed: 12345, WorldDir: dir}, nil, 32)
	s2.level.Get(0, 0, 0)
	s2.tickMobs()
	if len(s2.items) != 1 {
		t.Fatal(len(s2.items))
	}
	for _, it := range s2.items {
		if it.Stack.Item != "minecraft:diamond_sword" || it.Stack.Count != 1 || it.Stack.Damage != 7 ||
			it.X != 3.5 || it.Y != 250 || it.VX != 0.25 || it.VZ != -0.125 || it.Age != 123 || it.PickupDelay != 4 || it.UUID != a.UUID {
			t.Fatalf("%+v", it)
		}
	}
}

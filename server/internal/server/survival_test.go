package server

import (
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
)

func TestFallDamageAndFood(t *testing.T) {
	s := New(Config{Port: 0, Seed: 1}, nil, 32)
	p := &Player{s: s, gamemode: 0, sv: newSurvival(), eid: 1, name: "T", out: make(chan []byte, 1000), closed: make(chan struct{})}
	p.x, p.z = 0.5, 0.5
	p.y = 400 // 空中(空気)で落下を数える
	for i := 0; i < 10; i++ {
		s.afterMove(p, 0, -1, 0, false, false)
	}
	if p.sv.fallDistance < 9.99 {
		t.Fatalf("落下距離 %v", p.sv.fallDistance)
	}
	s.afterMove(p, 0, 0, 0, false, true)
	if p.sv.health != 13 {
		t.Fatalf("10 ブロック落下で体力 %v(13 のはず)", p.sv.health)
	}
	// 無敵時間中の同じ量以下のダメージは効かない
	if s.hurt(p, "minecraft:fall", 2) {
		t.Fatal("無敵時間中に当たった")
	}
	// 空腹: 消耗 4 ごとに満腹度、なくなったら食料
	p.sv.saturation = 0
	p.addExhaustion(4.5)
	s.world.difficulty = 1
	s.tickSurvival(p)
	if p.sv.food != 19 {
		t.Fatalf("食料 %d", p.sv.food)
	}
	// 自然回復(食料 18 以上で 80 tick ごとに 1)
	h := p.sv.health
	for i := 0; i < 80; i++ {
		s.tickSurvival(p)
	}
	if p.sv.health != h+1 {
		t.Fatalf("回復 %v → %v", h, p.sv.health)
	}
}

func TestEat(t *testing.T) {
	s := New(Config{Port: 0, Seed: 1}, nil, 32)
	p := &Player{s: s, gamemode: 0, sv: newSurvival(), eid: 1, name: "T", out: make(chan []byte, 1000), closed: make(chan struct{})}
	p.inv[36] = stack{item.ID("minecraft:mushroom_stew"), 1}
	s.useItem(p, 0)
	if p.sv.useSlot != -1 {
		t.Fatal("満腹なのに食べ始めた")
	}
	p.sv.food, p.sv.saturation = 10, 0
	s.useItem(p, 0)
	for i := 0; i < 32; i++ {
		s.tickUsing(p)
	}
	if p.sv.food != 16 || p.sv.saturation != 7.2000003 {
		t.Fatal(p.sv.food, p.sv.saturation)
	}
	if p.inv[36].id != item.ID("minecraft:bowl") {
		t.Fatal("ボウルが残っていない")
	}
}

package server

import (
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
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
	p.inv[36] = stack{id: item.ID("minecraft:mushroom_stew"), n: 1}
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

func TestPlayerDataRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s := New(Config{Port: 0, Seed: 1, WorldDir: dir}, nil, 32)
	p := &Player{s: s, gamemode: 0, sv: newSurvival(), uuid: [16]byte{1, 2, 3}}
	p.x, p.y, p.z, p.yaw, p.held = 1.5, 70, -3.25, 90, 4
	p.sv.health, p.sv.food, p.sv.saturation = 7.5, 12, 1.25
	p.inv[36] = stack{id: item.ID("minecraft:apple"), n: 5}
	p.inv[20] = stack{id: item.ID("minecraft:stone"), n: 64}
	p.inv[5] = stack{id: item.ID("minecraft:iron_helmet"), n: 1}
	p.inv[45] = stack{id: item.ID("minecraft:shield"), n: 1}
	if err := s.savePlayer(p); err != nil {
		t.Fatal(err)
	}
	q := &Player{s: s, uuid: p.uuid}
	if !s.loadPlayer(q) {
		t.Fatal("読めない")
	}
	if q.x != p.x || q.z != p.z || q.yaw != 90 || q.held != 4 || q.sv.health != 7.5 || q.sv.food != 12 || q.sv.saturation != 1.25 || q.inv != p.inv {
		t.Fatalf("%+v", q)
	}
}

func TestDrownAndLava(t *testing.T) {
	s := New(Config{Port: 0, Seed: 1}, nil, 32)
	p := &Player{s: s, gamemode: 0, sv: newSurvival(), eid: 1, name: "T", out: make(chan []byte, 10000), closed: make(chan struct{})}
	water, _ := blockstate.ID("minecraft:water", map[string]string{"level": "0"})
	lava, _ := blockstate.ID("minecraft:lava", map[string]string{"level": "0"})
	for y := 300; y < 304; y++ {
		s.level.Set(0, y, 0, uint16(water))
	}
	p.x, p.y, p.z = 0.5, 300, 0.5
	// 息 300 → -20 で溺れ 2(320 tick 目)
	for i := 0; i < 319; i++ {
		s.tickEnvironment(p)
	}
	if p.sv.health != 20 || p.sv.air != -19 {
		t.Fatal(p.sv.health, p.sv.air)
	}
	s.tickEnvironment(p)
	if p.sv.health != 18 || p.sv.air != 0 {
		t.Fatal(p.sv.health, p.sv.air)
	}
	s.level.Set(10, 300, 10, uint16(lava))
	p.x, p.z = 10.5, 10.5
	p.sv = newSurvival()
	s.tickEnvironment(p)
	if p.sv.health != 16 || p.sv.fireTicks != 300 {
		t.Fatal(p.sv.health, p.sv.fireTicks)
	}
}

// 走りながら潜ると泳ぎになり(フラグ 4・Pose SWIMMING)、走るのをやめると戻る。エリトラは地面を離れると滑空でき、10 tick ごとに耐久が減る。
func TestSwimmingAndFallFlying(t *testing.T) {
	s := New(Config{Port: 0, Seed: 1}, nil, 32)
	p := &Player{s: s, gamemode: 0, sv: newSurvival(), eid: 1, name: "T", out: make(chan []byte, 10000), closed: make(chan struct{})}
	water, _ := blockstate.ID("minecraft:water", map[string]string{"level": "0"})
	for y := 300; y < 304; y++ {
		s.level.Set(0, y, 0, uint16(water))
	}
	p.x, p.y, p.z = 0.5, 300, 0.5
	p.sv.sprinting = true
	s.tickEnvironment(p)
	if !p.sv.swimming || poseOf(p) != 3 {
		t.Fatal("泳ぎにならない")
	}
	p.sv.sprinting = false
	s.tickEnvironment(p)
	if p.sv.swimming || poseOf(p) != 0 {
		t.Fatal("泳ぎが続く")
	}
	// エリトラ
	p.x, p.y, p.z = 20.5, 310, 20.5
	p.sv.air = 300
	p.inv[6] = stack{id: item.ID("minecraft:elytra"), n: 1}
	p.onGround = true
	if s.tryToStartFallFlying(p) {
		t.Fatal("地面で滑空できた")
	}
	p.onGround = false
	if !s.tryToStartFallFlying(p) || poseOf(p) != 1 {
		t.Fatal("滑空できない")
	}
	for i := 0; i < 20; i++ {
		s.updateFallFlying(p)
	}
	if p.inv[6].dmg != 1 { // 20 tick で 2 回目の 10 tick ごと(偶数回)に 1 回
		t.Fatal(p.inv[6].dmg)
	}
	p.inv[6] = stack{}
	s.updateFallFlying(p)
	if p.sv.fallFlying {
		t.Fatal("エリトラなしで滑空が続く")
	}
}

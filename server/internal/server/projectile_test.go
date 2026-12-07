package server

import (
	"math"
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/entity"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
)

func projTestServer() (*Server, *Player) {
	s := New(Config{Port: 0, Seed: 1}, nil, 32)
	for x := -2; x <= 13; x++ {
		for z := -3; z <= 3; z++ {
			for y := 198; y <= 204; y++ {
				s.level.Set(x, y, z, 0)
			}
			s.level.Set(x, 199, z, uint16(stateIDOf("minecraft:stone")))
		}
	}
	for z := -3; z <= 3; z++ { // 東の壁(x = 12)
		for y := 199; y <= 204; y++ {
			s.level.Set(12, y, z, uint16(stateIDOf("minecraft:stone")))
		}
	}
	p := &Player{s: s, gamemode: 0, sv: newSurvival(), eid: 1, name: "T", out: make(chan []byte, 10000), closed: make(chan struct{}), joined: true}
	p.x, p.y, p.z = 0.5, 200, 0.5
	p.onGround = true
	s.players[p.eid] = p
	return s, p
}

func TestBowShootsArrowAndPickup(t *testing.T) {
	s, p := projTestServer()
	p.yaw, p.pitch = -90, 0 // +x 向き
	p.inv[36] = stack{id: item.ID("minecraft:bow"), n: 1}
	p.inv[37] = stack{id: item.ID("minecraft:arrow"), n: 5}
	s.useItem(p, 0)
	if p.sv.useSlot != 36 {
		t.Fatal("弓を引き始められない")
	}
	for i := 0; i < 20; i++ {
		s.tickUsing(p)
	}
	s.digAction(p, 5, 0, 0, 0)
	if p.inv[37].n != 4 {
		t.Fatalf("矢が減っていない: %d", p.inv[37].n)
	}
	if p.inv[36].dmg != 1 {
		t.Fatalf("弓の耐久が減っていない: %d", p.inv[36].dmg)
	}
	if len(s.arrows) != 1 {
		t.Fatal("矢が出ていない")
	}
	var a *entity.Arrow
	for _, v := range s.arrows {
		a = v
	}
	if !a.Crit || a.Pickup != entity.PickupAllowed {
		t.Fatalf("満タンの矢は会心・回収可のはず: %+v", a)
	}
	// 速さは 3.0(± 散らばり)
	if v := math.Sqrt(a.VX*a.VX + a.VY*a.VY + a.VZ*a.VZ); v < 2.7 || v > 3.3 {
		t.Fatalf("速さ %v", v)
	}
	if a.VX < 2 {
		t.Fatalf("+x 向きに飛ばない: %v", a.VX)
	}
	// 地面に刺さるまで飛ぶ
	for i := 0; i < 200 && !a.InGround; i++ {
		s.tickArrows()
	}
	if !a.InGround {
		t.Fatalf("刺さらない: %+v", a)
	}
	if a.X < 11.9 || a.X > 12 {
		t.Fatalf("壁に刺さった位置 %v", a.X)
	}
	// 刺さった矢は近づくと拾える(揺れが収まってから)
	p.x, p.z = a.X, a.Z
	p.y = 200
	for i := 0; i < 10; i++ {
		s.tickArrows()
		s.tickArrowPickup()
	}
	if len(s.arrows) != 0 {
		t.Fatal("拾われていない")
	}
	if p.inv[37].n != 5 {
		t.Fatalf("回収で矢が戻らない: %d", p.inv[37].n)
	}
}

func TestBowInfinityAndPower(t *testing.T) {
	s, p := projTestServer()
	p.yaw = 90
	p.inv[36] = stack{id: item.ID("minecraft:bow"), n: 1, ench: "minecraft:infinity=1,minecraft:power=1"}
	p.inv[37] = stack{id: item.ID("minecraft:arrow"), n: 1}
	s.useItem(p, 0)
	for i := 0; i < 20; i++ {
		s.tickUsing(p)
	}
	s.releaseUse(p)
	if p.inv[37].n != 1 {
		t.Fatal("無限なのに矢が減った")
	}
	var a *entity.Arrow
	for _, v := range s.arrows {
		a = v
	}
	if a == nil || a.Pickup != entity.PickupCreativeOnly {
		t.Fatal("無限の矢は回収できないはず")
	}
}

func TestBowTooWeak(t *testing.T) {
	s, p := projTestServer()
	p.inv[36] = stack{id: item.ID("minecraft:bow"), n: 1}
	p.inv[37] = stack{id: item.ID("minecraft:arrow"), n: 3}
	s.useItem(p, 0)
	s.tickUsing(p)
	s.releaseUse(p)
	if len(s.arrows) != 0 || p.inv[37].n != 3 {
		t.Fatal("引きが弱すぎるのに撃った")
	}
}

func TestArrowHitsMob(t *testing.T) {
	s, p := projTestServer()
	p.yaw, p.pitch = -90, 8
	m := s.summonMob("minecraft:cow", 8.5, 200, 0.5)
	h := m.Health
	p.inv[36] = stack{id: item.ID("minecraft:bow"), n: 1, ench: "minecraft:punch=2"}
	p.inv[37] = stack{id: item.ID("minecraft:arrow"), n: 3}
	s.useItem(p, 0)
	for i := 0; i < 20; i++ {
		s.tickUsing(p)
	}
	s.releaseUse(p)
	for i := 0; i < 40 && len(s.arrows) > 0; i++ {
		s.tickArrows()
	}
	if m.Health >= h {
		t.Fatalf("牛が傷ついていない %v", m.Health)
	}
	if len(s.arrows) != 0 {
		t.Fatal("当たった矢が消えていない")
	}
}

func TestCrossbowLoadAndShoot(t *testing.T) {
	s, p := projTestServer()
	p.inv[36] = stack{id: item.ID("minecraft:crossbow"), n: 1, ench: "minecraft:multishot=1"}
	p.inv[37] = stack{id: item.ID("minecraft:arrow"), n: 4}
	s.useItem(p, 0)
	if p.sv.useSlot != 36 {
		t.Fatal("弩を引き始められない")
	}
	for i := 0; i < 26; i++ {
		s.tickUsing(p)
	}
	if p.inv[36].chg == "" {
		t.Fatal("装填されていない")
	}
	if p.inv[37].n != 3 {
		t.Fatalf("矢の消費 %d", p.inv[37].n)
	}
	s.releaseUse(p)
	s.useItem(p, 0)
	if len(s.arrows) != 3 {
		t.Fatalf("マルチショットで 3 本のはず: %d", len(s.arrows))
	}
	if p.inv[36].chg != "" {
		t.Fatal("撃ったのに装填が残る")
	}
}

func TestTridentThrowAndPickup(t *testing.T) {
	s, p := projTestServer()
	p.yaw = -90
	p.inv[36] = stack{id: item.ID("minecraft:trident"), n: 1, ench: "minecraft:loyalty=1"}
	s.useItem(p, 0)
	if p.sv.useSlot != 36 {
		t.Fatal("三叉槍を構えられない")
	}
	for i := 0; i < 12; i++ {
		s.tickUsing(p)
	}
	s.releaseUse(p)
	if len(s.arrows) != 1 || !p.inv[36].empty() {
		t.Fatal("投げられていない")
	}
	var a *entity.Arrow
	for _, v := range s.arrows {
		a = v
	}
	if a.Kind != entity.KindTrident || a.Loyalty != 1 || !a.Foil {
		t.Fatalf("%+v", a)
	}
	for i := 0; i < 100 && !a.InGround; i++ {
		s.tickArrows()
	}
	if !a.InGround {
		t.Fatal("刺さらない")
	}
	// 忠誠: 4 tick 以上刺さっていると戻ってくる
	p.x, p.z = 0.5, 0.5
	for i := 0; i < 200 && len(s.arrows) > 0; i++ {
		s.tickArrows()
		s.tickArrowPickup()
	}
	if len(s.arrows) != 0 {
		t.Fatal("戻ってこない")
	}
	if p.inv[36].id != item.ID("minecraft:trident") || p.inv[36].dmg != 1 || p.inv[36].ench != "minecraft:loyalty=1" {
		t.Fatalf("戻ってきた三叉槍 %+v", p.inv[36])
	}
}

package server

import "testing"

func TestEffects(t *testing.T) {
	s := New(Config{Port: 0, Seed: 1}, nil, 32)
	p := &Player{s: s, sv: newSurvival(), eid: 1, name: "T", out: make(chan []byte, 10000), closed: make(chan struct{})}
	p.joined = true
	s.players[1] = p
	// 金のリンゴ: 再生 II 100 tick(25 tick ごとに 1)+ 衝撃吸収 4
	p.sv.health = 10
	s.applyConsumeEffects(p, itemID("golden_apple"))
	if p.sv.absorption != 4 || !p.hasEffect("minecraft:regeneration") {
		t.Fatal(p.sv.absorption, p.sv.effects)
	}
	for i := 0; i < 100; i++ {
		s.tickEffects(p)
	}
	if p.sv.health != 14 || p.hasEffect("minecraft:regeneration") {
		t.Fatal("再生", p.sv.health)
	}
	// 衝撃吸収が先に減る
	s.hurt(p, "minecraft:magic", 3)
	if p.sv.absorption != 1 || p.sv.health != 14 {
		t.Fatal(p.sv.absorption, p.sv.health)
	}
	// 強い効果が来たら弱いものは隠れて、終わったら戻る
	s.addEffect(p, &effect{id: "minecraft:speed", amp: 0, dur: 200, visible: true, showIcon: true})
	s.addEffect(p, &effect{id: "minecraft:speed", amp: 2, dur: 20, visible: true, showIcon: true})
	if v := p.attrValue("minecraft:movement_speed"); v < 0.159 || v > 0.161 {
		t.Fatal("速さ III", v)
	}
	for i := 0; i < 20; i++ {
		s.tickEffects(p)
	}
	e := p.sv.effects["minecraft:speed"]
	if e == nil || e.amp != 0 || e.dur != 180 {
		t.Fatalf("隠れた効果に戻らない %+v", e)
	}
	// 牛乳で全部消える
	s.applyConsumeEffects(p, itemID("milk_bucket"))
	if len(p.sv.effects) != 0 || p.attrValue("minecraft:movement_speed") != 0.10000000149011612 {
		t.Fatal("牛乳")
	}
}

package server

import (
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/command"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
)

func testPlayer(s *Server) *Player {
	p := &Player{s: s, gamemode: 0, sv: newSurvival(), eid: 1, name: "T", out: make(chan []byte, 1000), closed: make(chan struct{})}
	p.x, p.z, p.y = 0.5, 0.5, 400
	return p
}

func TestGameRuleDamageAndRegen(t *testing.T) {
	s := New(Config{Port: 0, Seed: 1}, nil, 32)
	p := testPlayer(s)
	s.rules.Set("fall_damage", 0)
	if s.hurt(p, "minecraft:fall", 5) {
		t.Fatal("fall_damage=false なのに落下ダメージを受けた")
	}
	s.rules.Set("fall_damage", 1)
	if !s.hurt(p, "minecraft:fall", 5) {
		t.Fatal("落下ダメージが効かない")
	}
	s.rules.Set("natural_health_regeneration", 0)
	p.sv.invulnerable = 0
	h := p.sv.health
	s.world.difficulty = 1
	for i := 0; i < 200; i++ {
		s.tickSurvival(p)
	}
	if p.sv.health != h {
		t.Fatalf("natural_health_regeneration=false なのに回復した %v → %v", h, p.sv.health)
	}
}

func TestKeepInventory(t *testing.T) {
	s := New(Config{Port: 0, Seed: 1}, nil, 32)
	p := testPlayer(s)
	s.players[p.eid] = p
	p.joined = true
	p.inv[37] = stack{id: item.ID("minecraft:stone"), n: 3}
	p.sv.xpLevel = 5
	s.rules.Set("keep_inventory", 1)
	s.die(p, "minecraft:generic_kill", nil)
	if p.inv[37].n != 3 || len(s.items) != 0 {
		t.Fatal("keep_inventory なのに持ち物が落ちた")
	}
	s.respawn(p)
	if p.sv.xpLevel != 5 {
		t.Fatalf("経験値レベルが引き継がれない: %d", p.sv.xpLevel)
	}
	s.rules.Set("keep_inventory", 0)
	s.die(p, "minecraft:generic_kill", nil)
	if !p.inv[37].empty() {
		t.Fatal("持ち物が残っている")
	}
}

func TestCommandsRunOnServer(t *testing.T) {
	s := New(Config{Port: 0, Seed: 1}, nil, 32)
	s.Console("gamerule keep_inventory true")
	for len(s.events) > 0 {
		(<-s.events)()
	}
	if !s.rules.Bool("keep_inventory") {
		t.Fatal("コンソールの gamerule が効いていない")
	}
	var _ command.Env = cmdEnv{s}
}

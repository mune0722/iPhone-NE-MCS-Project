package server

import (
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
)

func hostileArena(t *testing.T) (*Server, *Player, int, int, int) {
	s := New(Config{Port: 0, Seed: 12345}, nil, 32)
	sx, sz := s.level.Spawn()
	y := 250
	stone, _ := blockstate.ID("minecraft:stone", nil)
	for dx := -12; dx <= 12; dx++ {
		for dz := -12; dz <= 12; dz++ {
			s.level.Set(sx+dx, y-1, sz+dz, uint16(stone))
		}
	}
	s.world.difficulty = 2
	p := &Player{s: s, sv: newSurvival(), eid: 999, name: "T", out: make(chan []byte, 100000), closed: make(chan struct{})}
	p.joined = true
	p.x, p.y, p.z = float64(sx)+0.5, float64(y), float64(sz)+0.5
	s.players[999] = p
	return s, p, sx, y, sz
}

// ゾンビはプレイヤーを狙って近づき、殴って体力を減らす。
func TestZombieAttacksPlayer(t *testing.T) {
	s, p, sx, y, sz := hostileArena(t)
	h0 := p.sv.health
	s.summonMob("minecraft:zombie", float64(sx)+8.5, float64(y), float64(sz)+0.5)
	for i := 0; i < 400; i++ {
		s.tick++
		s.tickMobs()
		for len(p.out) > 0 {
			<-p.out
		}
	}
	if p.sv.health >= h0 {
		t.Fatalf("体力が減らない %v", p.sv.health)
	}
}

// クリーパーは近づくと膨らんで爆発する(体力が減る)。
func TestCreeperExplodes(t *testing.T) {
	s, p, sx, y, sz := hostileArena(t)
	h0 := p.sv.health
	m := s.summonMob("minecraft:creeper", float64(sx)+6.5, float64(y), float64(sz)+0.5)
	for i := 0; i < 400 && m.Health > 0; i++ {
		s.tick++
		s.tickMobs()
		for len(p.out) > 0 {
			<-p.out
		}
		if _, ok := s.mh.ents[m.ID]; !ok {
			break
		}
	}
	if _, ok := s.mh.ents[m.ID]; ok {
		t.Fatal("爆発しない")
	}
	if p.sv.health >= h0 {
		t.Fatalf("体力が減らない %v", p.sv.health)
	}
}

// スケルトンは矢を撃つ。
func TestSkeletonShoots(t *testing.T) {
	s, p, sx, y, sz := hostileArena(t)
	h0 := p.sv.health
	s.summonMob("minecraft:skeleton", float64(sx)+9.5, float64(y), float64(sz)+0.5)
	for i := 0; i < 600; i++ {
		s.tick++
		s.tickMobs()
		s.tickArrows()
		for len(p.out) > 0 {
			<-p.out
		}
	}
	if p.sv.health >= h0 {
		t.Fatalf("矢が当たらない %v", p.sv.health)
	}
}

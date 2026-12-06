package server

import (
	"math"
	"testing"
)

func TestMobStrollSmoke(t *testing.T) {
	s := New(Config{Port: 0, Seed: 12345}, nil, 32)
	sx, sz := s.level.Spawn()
	y := s.level.Height(sx, sz)
	p := &Player{s: s, sv: newSurvival(), eid: 999, name: "T", out: make(chan []byte, 100000), closed: make(chan struct{})}
	p.joined = true
	p.x, p.y, p.z = float64(sx)+3.5, float64(y), float64(sz)+3.5
	s.players[999] = p
	m := s.summonMob("minecraft:sheep", float64(sx)+0.5, float64(y)+1, float64(sz)+0.5)
	x0, z0 := m.X, m.Z
	moved := 0.0
	for i := 0; i < 1200; i++ {
		s.tickMobs()
		for len(p.out) > 0 {
			<-p.out
		}
	}
	moved = math.Hypot(m.X-x0, m.Z-z0)
	t.Logf("1 分で %.2f ブロック動いた(y %.2f → %.2f)", moved, float64(y)+1, m.Y)
	if moved < 0.5 {
		t.Fatal("動かない")
	}
}

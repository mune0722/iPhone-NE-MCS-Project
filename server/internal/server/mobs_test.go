package server

import "testing"

// 動物を出すと見える人に add_entity が届き、落ちる間は move_entity が続く。消えるときは remove_entities。
func TestMobTracking(t *testing.T) {
	s := New(Config{Port: 0, Seed: 1, ViewDistance: 8}, nil, 32)
	p := &Player{s: s, sv: newSurvival(), eid: 1, name: "T", out: make(chan []byte, 10000), closed: make(chan struct{}), chunks: map[[2]int]bool{{0, 0}: true}}
	p.joined = true
	p.x, p.y, p.z = 0.5, 200, 0.5
	s.players[1] = p
	s.level.Get(0, 0, 0) // チャンクを読み込む
	m := s.summonMob("minecraft:pig", 0.5, 200, 0.5)
	if m == nil {
		t.Fatal("出ない")
	}
	for i := 0; i < 10; i++ {
		s.tickMobs()
	}
	var n int
	for len(p.out) > 0 {
		<-p.out
		n++
	}
	if n < 3 {
		t.Fatal("パケットが少ない", n)
	}
	if m.Y >= 200 || m.VY >= 0 {
		t.Fatal("落ちていない", m.Y, m.VY)
	}
	// 範囲の外に出たら消える
	p.x = 1000
	s.tickMobs()
	if len(p.out) == 0 || len(s.mh.ents[m.ID].seen) != 0 {
		t.Fatal("見えなくならない")
	}
}

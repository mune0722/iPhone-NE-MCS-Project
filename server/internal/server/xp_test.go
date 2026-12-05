package server

import "testing"

func TestExperience(t *testing.T) {
	s := New(Config{Port: 0, Seed: 1}, nil, 32)
	p := &Player{s: s, sv: newSurvival(), eid: 1, name: "T", out: make(chan []byte, 10000), closed: make(chan struct{})}
	p.joined = true
	s.players[1] = p
	// レベル 0→1 は 7、1→2 は 9: 10 点で レベル 1、進み 3/9
	s.giveExperiencePoints(p, 10)
	if p.sv.xpLevel != 1 || p.sv.xpTotal != 10 || p.sv.xpProgress != 0.33333337 { // float の丸めもバニラと同じ((10/7−1)×7/9)
		t.Fatal(p.sv.xpLevel, p.sv.xpTotal, p.sv.xpProgress)
	}
	// 30 レベル分(1395 点)
	q := &Player{s: s, sv: newSurvival(), out: make(chan []byte, 10000), closed: make(chan struct{})}
	s.giveExperiencePoints(q, 1395)
	if q.sv.xpLevel != 30 || q.sv.xpProgress > 1e-6 {
		t.Fatal(q.sv.xpLevel, q.sv.xpProgress)
	}
	// オーブ: 足元に出すと拾われる(2 tick ごとに 1 個)
	p.x, p.y, p.z = 0.5, 400, 0.5
	s.awardExperience(0.5, 400.5, 0.5, 20) // 17 + 3
	if len(s.orbs) != 2 {
		t.Fatal("オーブの数", len(s.orbs))
	}
	for i := 0; i < 10; i++ {
		s.tickOrbs()
		s.tickSurvival(p)
	}
	if len(s.orbs) != 0 || p.sv.xpTotal != 30 {
		t.Fatal(len(s.orbs), p.sv.xpTotal)
	}
}

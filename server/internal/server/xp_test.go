package server

import (
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
)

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

func TestToolWear(t *testing.T) {
	s := New(Config{Port: 0, Seed: 1}, nil, 32)
	p := &Player{s: s, sv: newSurvival(), eid: 1, name: "T", out: make(chan []byte, 10000), closed: make(chan struct{})}
	pick := itemID("wooden_pickaxe")
	p.inv[36] = stack{id: pick, n: 1}
	stone := s.level.Get(0, -64, 0) // 岩盤でも硬さ ≠ 0 なら減る
	for i := 0; i < 58; i++ {
		s.mineBlock(p, stone)
	}
	if p.inv[36].dmg != 58 {
		t.Fatal(p.inv[36].dmg)
	}
	s.mineBlock(p, stone) // 59 で壊れる
	if !p.inv[36].empty() {
		t.Fatal("壊れない", p.inv[36])
	}
	// 通信の形: 部品の差分に damage が入る
	pk := &proto.W{}
	writeStack(pk, stack{id: pick, n: 1, dmg: 5})
	r := proto.NewR(pk.Bytes())
	if got := readStack(r); got != (stack{id: pick, n: 1, dmg: 5}) {
		t.Fatal(got)
	}
}

func TestArmor(t *testing.T) {
	s := New(Config{Port: 0, Seed: 1}, nil, 32)
	p := &Player{s: s, sv: newSurvival(), eid: 1, name: "T", out: make(chan []byte, 10000), closed: make(chan struct{})}
	for slot, n := range map[int]string{5: "diamond_helmet", 6: "diamond_chestplate", 7: "diamond_leggings", 8: "diamond_boots"} {
		p.inv[slot] = stack{id: itemID(n), n: 1}
	}
	// 防具 20・強靭 8 で溶岩 4 → 4 × (1 − 19/25) = 0.96
	if got := s.damageAfterArmor(p, "minecraft:lava", 4); got != 4*(1-float32(19)/25) {
		t.Fatal(got)
	}
	if p.inv[6].dmg != 1 {
		t.Fatal("防具が傷まない", p.inv[6].dmg)
	}
	if got := s.damageAfterArmor(p, "minecraft:fall", 4); got != 4 {
		t.Fatal("落下は防具を貫通する", got)
	}
}

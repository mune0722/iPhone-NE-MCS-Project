package server

import "testing"

func TestBlastProtection(t *testing.T) {
	s := New(Config{Port: 0, Seed: 1}, nil, 32)
	p := &Player{s: s, sv: newSurvival(), eid: 1, name: "T", out: make(chan []byte, 10000), closed: make(chan struct{})}
	for slot, n := range map[int]string{5: "iron_helmet", 6: "iron_chestplate", 7: "iron_leggings", 8: "iron_boots"} {
		p.inv[slot] = stack{id: itemID(n), n: 1, ench: "minecraft:blast_protection=4"}
	}
	// 2 + 2×3 = 8 を 4 枚で 32(20 で切るのは getDamageAfterMagicAbsorb 側)
	if got := p.damageProtection("minecraft:explosion"); got != 32 {
		t.Fatal(got)
	}
	if got := p.damageProtection("minecraft:fall"); got != 0 {
		t.Fatal(got)
	}
	if got := p.attrValue("minecraft:explosion_knockback_resistance"); got != 1 { // 0.15 + 0.15×3 = 0.6 を 4 枚 → 属性の上限 1
		t.Fatal(got)
	}
	p.inv[5], p.inv[6] = stack{}, stack{}
	if got := p.attrValue("minecraft:explosion_knockback_resistance"); got != 1 { // 0.6 × 2 = 1.2 → 上限 1
		t.Fatal(got)
	}
	p.inv[7] = stack{}
	if got := p.attrValue("minecraft:explosion_knockback_resistance"); got != 0.6000000000000001 && got != 0.6 {
		t.Fatal(got)
	}
}

func TestExplosionHurtsMob(t *testing.T) {
	s := New(Config{Port: 0, Seed: 1}, nil, 32)
	m := s.summonMob("minecraft:pig", 0.5, 200, 2.5)
	h := m.Health
	vx := m.VX
	s.explode(0.5, 200.5, 0.5, 4, nil)
	if !(m.Health < h) && !m.Dead {
		t.Fatal("ダメージなし", m.Health)
	}
	if m.VX == vx && m.VZ == 0 {
		t.Fatal("ノックバックなし")
	}
}

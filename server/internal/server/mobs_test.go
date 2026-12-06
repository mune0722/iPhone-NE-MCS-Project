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

// ダイヤの剣で満タンの強さで殴ると 7 ダメージ(攻撃力 1 + 6)、耐久は 1 減り、ノックバックで動く。弱いと 0.2 + s²×0.8 に減る。
func TestPlayerAttack(t *testing.T) {
	s := New(Config{Port: 0, Seed: 1, ViewDistance: 8}, nil, 32)
	p := &Player{s: s, sv: newSurvival(), eid: 1, name: "T", out: make(chan []byte, 10000), closed: make(chan struct{}), chunks: map[[2]int]bool{{0, 0}: true}}
	p.joined = true
	p.x, p.y, p.z = 0.5, 200, 0.5
	s.players[1] = p
	s.level.Get(0, 0, 0)
	p.inv[36] = stack{id: itemID("diamond_sword"), n: 1}
	m := s.summonMob("minecraft:pig", 0.5, 200, 2.5)
	for i := 0; i < 20; i++ {
		s.tickAttackState(p)
	}
	s.handleAttack(p, m.ID)
	if m.Health != 3 || p.inv[36].dmg != 1 {
		t.Fatal(m.Health, p.inv[36].dmg)
	}
	if m.VX == 0 && m.VZ == 0 {
		t.Fatal("ノックバックなし")
	}
	// すぐ殴り直すと強さは 0.5/12.5 → ダメージは 7×(0.2+0.04²×0.8)=1.4 より小さい(無敵時間中は最大値との差だけ)
	s.handleAttack(p, m.ID)
	if m.Health != 3 {
		t.Fatal("無敵時間中に増えた", m.Health)
	}
}

// 豚をプレイヤーが殺すと、豚肉(1〜3)と経験値オーブが出る。子どもは何も落とさない。
func TestMobDrops(t *testing.T) {
	s := New(Config{Port: 0, Seed: 1, ViewDistance: 8}, nil, 32)
	p := &Player{s: s, sv: newSurvival(), eid: 1, name: "T", out: make(chan []byte, 10000), closed: make(chan struct{}), chunks: map[[2]int]bool{{0, 0}: true}}
	p.joined = true
	p.x, p.y, p.z = 0.5, 200, 0.5
	s.players[1] = p
	s.level.Get(0, 0, 0)
	p.inv[36] = stack{id: itemID("diamond_sword"), n: 1}
	m := s.summonMob("minecraft:pig", 0.5, 200, 2.5)
	m.Age = 0
	for i := 0; i < 20; i++ {
		s.tickAttackState(p)
	}
	s.handleAttack(p, m.ID)
	m.DamageCooldown = 0
	s.handleAttack(p, m.ID) // 強さが戻っていないので 1.4 ほど。体力 3 を削りきるまで繰り返す
	for i := 0; i < 40 && !m.Dead; i++ {
		s.tickAttackState(p)
		m.DamageCooldown = 0
		s.handleAttack(p, m.ID)
	}
	if !m.Dead || len(s.items) == 0 {
		t.Fatal("死なない・落とさない", m.Dead, len(s.items))
	}
	var pork bool
	for _, it := range s.items {
		if it.Stack.Item == "minecraft:porkchop" && it.Stack.Count >= 1 && it.Stack.Count <= 3 {
			pork = true
		}
	}
	if !pork || len(s.orbs) == 0 {
		t.Fatal("豚肉・経験値なし", pork, len(s.orbs))
	}
}

// 後から入った人にも、見える範囲のモブがすぐ見える(sendMobs)。
func TestMobLateJoin(t *testing.T) {
	s := New(Config{Port: 0, Seed: 1, ViewDistance: 8}, nil, 32)
	s.level.Get(0, 0, 0)
	m := s.summonMob("minecraft:pig", 0.5, 200, 0.5)
	p := &Player{s: s, sv: newSurvival(), eid: 7, name: "L", out: make(chan []byte, 10000), closed: make(chan struct{}), chunks: map[[2]int]bool{{0, 0}: true}}
	p.x, p.y, p.z = 0.5, 200, 0.5
	s.players[7] = p
	s.sendMobs(p)
	if !s.mh.ents[m.ID].seen[7] || len(p.out) == 0 {
		t.Fatal("見えない")
	}
	n := len(p.out)
	s.sendMobs(p)
	if len(p.out) != n {
		t.Fatal("二重に送った")
	}
}

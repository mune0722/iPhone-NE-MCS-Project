package server

import (
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
)

func hopperTestServer(t *testing.T) (*Server, *Player) {
	s := New(Config{Port: 0, Seed: 1}, nil, 32)
	p := &Player{s: s, sv: newSurvival(), eid: 1, name: "T", out: make(chan []byte, 10000), closed: make(chan struct{})}
	s.players[1] = p
	p.joined = true
	return s, p
}

func setBlock(t *testing.T, s *Server, name string, props map[string]string, x, y, z int) {
	st, ok := blockstate.ID(name, props)
	if !ok {
		t.Fatal(name)
	}
	s.level.Set(x, y, z, uint16(st))
	s.ensureBlockEntity(x, y, z)
}

func tickBE(s *Server, n int) {
	for i := 0; i < n; i++ {
		s.tick++
		s.world.gameTime++
		s.tickFurnaces()
		s.tickBlockEntities()
	}
}

// チェスト → ホッパー → チェスト。8 tick ごとに 1 個ずつ動く。
func TestHopperChain(t *testing.T) {
	s, _ := hopperTestServer(t)
	setBlock(t, s, "minecraft:chest", map[string]string{"facing": "north", "type": "single", "waterlogged": "false"}, 0, 300, 0)
	setBlock(t, s, "minecraft:hopper", map[string]string{"facing": "down", "enabled": "true"}, 0, 299, 0)
	setBlock(t, s, "minecraft:chest", map[string]string{"facing": "north", "type": "single", "waterlogged": "false"}, 0, 298, 0)
	top := s.openContainer(0, 300, 0, 27)
	top.items[0] = stack{id: item.ID("minecraft:stone"), n: 20}
	cnt := func(y int) int32 { return s.openContainer(0, y, 0, 27).items[0].n }
	tickBE(s, 1) // 1 個目: 吸い込んで、同じ tick の後ろで押し出さない(cooldown 8)
	h := s.hopperAt(0, 299, 0)
	if h.c.items[0].n != 1 || cnt(300) != 19 {
		t.Fatalf("吸い込んでいない: %v %v", h.c.items, cnt(300))
	}
	tickBE(s, 8) // cooldown 8 → 次の tick で動く: 押し出し + 吸い込み
	if cnt(298) != 1 {
		t.Fatalf("押し出されていない: %v", cnt(298))
	}
	tickBE(s, 8*30)
	if cnt(298)+cnt(300)+h.c.items[0].n != 20 || cnt(300) != 0 {
		t.Fatalf("数が合わない: %d %d %d", cnt(298), cnt(300), h.c.items[0].n)
	}
	// 赤石で止まる(enabled=false)
	setBlock(t, s, "minecraft:hopper", map[string]string{"facing": "down", "enabled": "false"}, 0, 299, 0)
	h.c.items[0] = stack{id: item.ID("minecraft:dirt"), n: 3}
	h.cooldown = 0
	tickBE(s, 20)
	if h.c.items[0].n != 3 {
		t.Fatal("ロックされているのに動いた")
	}
}

// ホッパーからかまどへ: 上から入れると材料、横からは燃料。
func TestHopperToFurnace(t *testing.T) {
	s, _ := hopperTestServer(t)
	setBlock(t, s, "minecraft:furnace", map[string]string{"facing": "north", "lit": "false"}, 0, 300, 0)
	setBlock(t, s, "minecraft:hopper", map[string]string{"facing": "down", "enabled": "true"}, 0, 301, 0)
	setBlock(t, s, "minecraft:hopper", map[string]string{"facing": "south", "enabled": "true"}, 5, 300, 0)
	_ = s
	h := s.hopperAt(0, 301, 0)
	h.c.items[0] = stack{id: item.ID("minecraft:raw_iron"), n: 2}
	h.c.items[1] = stack{id: item.ID("minecraft:coal"), n: 1}
	tickBE(s, 30)
	f := s.furnaceAt(0, 300, 0)
	if f.items()[0].n+f.items()[2].n < 1 || f.items()[1].id == item.ID("minecraft:coal") {
		t.Fatalf("かまどに入っていない: %v", f.items())
	}
	if h.c.items[1].n != 1 { // 上からは燃料の枠に入らない(材料の枠だけ)
		t.Fatalf("石炭が上から入った: %v", h.c.items)
	}
}

// ドロッパー → ホッパー。
func TestDropperToHopper(t *testing.T) {
	s, _ := hopperTestServer(t)
	setBlock(t, s, "minecraft:dropper", map[string]string{"facing": "down", "triggered": "false"}, 0, 300, 0)
	setBlock(t, s, "minecraft:hopper", map[string]string{"facing": "north", "enabled": "true"}, 0, 299, 0)
	c := s.openContainer(0, 300, 0, 9)
	c.items[0] = stack{id: item.ID("minecraft:stone"), n: 5}
	s.dispenseFrom(0, 300, 0)
	h := s.hopperAt(0, 299, 0)
	if h.c.items[0].n != 1 || h.cooldown != 8 {
		t.Fatalf("ホッパーに入っていない: %v cd %d", h.c.items, h.cooldown)
	}
}

// 落ちているアイテムを吸い込む。
func TestHopperSuckEntity(t *testing.T) {
	s, _ := hopperTestServer(t)
	setBlock(t, s, "minecraft:hopper", map[string]string{"facing": "down", "enabled": "true"}, 0, 300, 0)
	s.spawnItemEntity(0.5, 301.0, 0.5, 0, 0, 0, stack{id: item.ID("minecraft:dirt"), n: 4})
	tickBE(s, 1)
	h := s.hopperAt(0, 300, 0)
	if h.c.items[0].n != 4 || len(s.items) != 0 {
		t.Fatalf("吸い込まれていない: %v %d", h.c.items, len(s.items))
	}
}

func TestBrewingStand(t *testing.T) {
	s, p := hopperTestServer(t)
	setBlock(t, s, "minecraft:brewing_stand", map[string]string{"has_bottle_0": "false", "has_bottle_1": "false", "has_bottle_2": "false"}, 0, 300, 0)
	s.openBrewStand(p, 0, 300, 0)
	if p.nslots() != 41 {
		t.Fatalf("スロット数 %d", p.nslots())
	}
	water := stack{id: item.ID("minecraft:potion"), n: 1}
	water.setComp("minecraft:potion_contents", map[string]any{"potion": "minecraft:water"})
	p.inv[36] = water
	p.inv[37] = stack{id: item.ID("minecraft:nether_wart"), n: 2}
	p.inv[38] = stack{id: item.ID("minecraft:blaze_powder"), n: 1}
	p.handleClick(p.cur().id, 32, 0, clickQuickMove) // 水 → 瓶の枠
	p.handleClick(p.cur().id, 33, 0, clickQuickMove) // イボ → 材料
	p.handleClick(p.cur().id, 34, 0, clickQuickMove) // ブレイズパウダー → 燃料
	b := s.brewStandAt(0, 300, 0)
	if b.items()[0].empty() || b.items()[3].n != 2 || b.items()[4].n != 1 {
		t.Fatalf("入っていない: %v", b.items())
	}
	tickBE(s, 1)
	if b.brewTime != 400 || b.fuel != 19 || b.items()[4].n != 0 {
		t.Fatalf("始まっていない: %d %d", b.brewTime, b.fuel)
	}
	tickBE(s, 400)
	if potionOf(b.items()[0]) != "minecraft:awkward" || b.items()[3].n != 1 {
		t.Fatalf("できていない: %v", b.items())
	}
	if st := &blockstate.States[s.level.Get(0, 300, 0)]; st.Props["has_bottle_0"] != "true" || st.Props["has_bottle_1"] != "false" {
		t.Fatal("has_bottle")
	}
	if d := s.beData(0, 300, 0); d == nil || d["BrewTime"] != int32(0) || d["Fuel"] != int32(19) {
		t.Fatalf("保存: %v", d)
	}
	// 瓶の枠は 1 つまで
	p.carried = stack{id: item.ID("minecraft:glass_bottle"), n: 3}
	p.handleClick(p.cur().id, 1, 0, clickPickup)
	if b.items()[1].n != 1 || p.carried.n != 2 {
		t.Fatalf("上限: %v %v", b.items()[1], p.carried)
	}
}

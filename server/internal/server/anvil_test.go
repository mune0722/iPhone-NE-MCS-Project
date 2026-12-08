package server

import (
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
)

func TestAnvilMenu(t *testing.T) {
	s, p := projTestServer()
	p.sv.xpLevel = 30
	sword := stack{id: item.ID("minecraft:diamond_sword"), n: 1, ench: "minecraft:sharpness=3"}
	book := stack{id: item.ID("minecraft:enchanted_book"), n: 1}
	book.setComp("minecraft:stored_enchantments", map[string]any{"minecraft:sharpness": int32(3)})
	p.inv[9], p.inv[10] = sword, book
	s.openAnvil(p, 0, 199, 0)
	m := p.cur()
	p.handleClick(m.id, 3, 0, clickQuickMove) // 剣 → 入力
	p.handleClick(m.id, 4, 0, clickQuickMove) // 本 → 追加
	if m.x.slots[0].id != sword.id || m.x.slots[1].id != book.id {
		t.Fatalf("入力が入らない: %v %v", m.x.slots[0], m.x.slots[1])
	}
	r := m.x.slots[2]
	if r.empty() || r.ench != "minecraft:sharpness=4" || m.x.data[0] != 4 || r.compInt("minecraft:repair_cost", 0) != 1 {
		t.Fatalf("結果が違う: %v cost=%d rc=%d", r, m.x.data[0], r.compInt("minecraft:repair_cost", 0))
	}
	s.renameItem(p, "Hello")
	if r := m.x.slots[2]; m.x.data[0] != 5 || r.hoverName() != "Hello" {
		t.Fatalf("名前変更: cost=%d name=%q", m.x.data[0], r.hoverName())
	}
	p.handleClick(m.id, 2, 0, clickPickup)
	if p.carried.empty() || p.sv.xpLevel != 25 || !m.x.slots[0].empty() || !m.x.slots[1].empty() {
		t.Fatalf("取り出し: %v xp=%d", p.carried, p.sv.xpLevel)
	}
	// 名前だけの変更は追加スロットを残す
}

func TestAnvilRepairAndTooExpensive(t *testing.T) {
	s, p := projTestServer()
	p.sv.xpLevel = 50
	sw := stack{id: item.ID("minecraft:diamond_sword"), n: 1, dmg: 1000}
	s.openAnvil(p, 0, 199, 0)
	m := p.cur()
	m.x.slots[0] = sw
	m.x.slots[1] = stack{id: item.ID("minecraft:diamond"), n: 3}
	m.x.slotsChanged(p)
	r := m.x.slots[2]
	if r.empty() || r.dmg >= 1000 || m.x.data[0] != 3 {
		t.Fatalf("修理: %v cost=%d", r, m.x.data[0])
	}
	// 高すぎる(40 以上)と結果なし
	m.x.slots[0].setComp("minecraft:repair_cost", int32(63))
	m.x.slotsChanged(p)
	if !m.x.slots[2].empty() {
		t.Fatal("高すぎるのに結果が出る")
	}
	p.gamemode = 1
	m.x.slotsChanged(p)
	if m.x.slots[2].empty() {
		t.Fatal("クリエイティブなら出る")
	}
}

func TestGrindstoneMenu(t *testing.T) {
	s, p := projTestServer()
	sw := stack{id: item.ID("minecraft:diamond_sword"), n: 1, ench: "minecraft:binding_curse=1,minecraft:sharpness=3"}
	sw.setComp("minecraft:repair_cost", int32(7))
	s.openGrindstone(p, 0, 199, 0)
	m := p.cur()
	m.x.slots[0] = sw
	m.x.slotsChanged(p)
	r := m.x.slots[2]
	if r.empty() || r.ench != "minecraft:binding_curse=1" || r.compInt("minecraft:repair_cost", 0) != 1 {
		t.Fatalf("砥石の結果: %v", r)
	}
	m.x.slots[0] = stack{id: item.ID("minecraft:diamond_sword"), n: 1, ench: "minecraft:sharpness=3"}
	m.x.slotsChanged(p)
	if r := m.x.slots[2]; r.empty() || r.ench != "" || r.hasComp("minecraft:repair_cost") {
		t.Fatalf("砥石の結果: %v", r)
	}
	p.handleClick(m.id, 2, 0, clickPickup)
	if p.carried.empty() || !m.x.slots[0].empty() {
		t.Fatal("砥石から取れない")
	}
}

func TestEnchantingTable(t *testing.T) {
	s, p := projTestServer()
	p.sv.xpLevel = 30
	s.openEnchantingTable(p, 0, 199, 0)
	m := p.cur()
	m.x.slots[0] = stack{id: item.ID("minecraft:diamond_sword"), n: 1}
	m.x.slots[1] = stack{id: item.ID("minecraft:lapis_lazuli"), n: 3}
	m.x.slotsChanged(p)
	if m.x.data[0] <= 0 || m.x.data[4] < 0 || m.x.data[7] <= 0 {
		t.Fatalf("エンチャント台の候補が出ない: %v", m.x.data)
	}
	s.containerButton(p, m.id, 0)
	if m.x.slots[0].ench == "" || m.x.slots[1].n != 2 || p.sv.xpLevel != 29 {
		t.Fatalf("エンチャントされない: %v lapis=%v xp=%d", m.x.slots[0], m.x.slots[1], p.sv.xpLevel)
	}
}

func TestSmithingTable(t *testing.T) {
	s, p := projTestServer()
	s.openSmithingTable(p, 0, 199, 0)
	m := p.cur()
	sw := stack{id: item.ID("minecraft:diamond_sword"), n: 1, dmg: 5, ench: "minecraft:sharpness=2"}
	m.x.slots[0] = stack{id: item.ID("minecraft:netherite_upgrade_smithing_template"), n: 1}
	m.x.slots[1] = sw
	m.x.slots[2] = stack{id: item.ID("minecraft:netherite_ingot"), n: 1}
	m.x.slotsChanged(p)
	r := m.x.slots[3]
	if r.id != item.ID("minecraft:netherite_sword") || r.ench != sw.ench || r.dmg != 5 {
		t.Fatalf("鍛冶台の結果: %v", r)
	}
	p.handleClick(m.id, 3, 0, clickPickup)
	if p.carried.id != r.id || !m.x.slots[1].empty() {
		t.Fatalf("取り出し: %v", p.carried)
	}
	// 飾り
	m.x.slots[0] = stack{id: item.ID("minecraft:bolt_armor_trim_smithing_template"), n: 1}
	m.x.slots[1] = stack{id: item.ID("minecraft:iron_helmet"), n: 1}
	m.x.slots[2] = stack{id: item.ID("minecraft:iron_ingot"), n: 1}
	m.x.slotsChanged(p)
	if tr, ok := m.x.slots[3].getComp("minecraft:trim"); !ok {
		t.Fatalf("飾りが付かない: %v", m.x.slots[3])
	} else if mm := tr.(map[string]any); mm["material"] != "minecraft:iron" || mm["pattern"] != "minecraft:bolt" {
		t.Fatalf("飾り: %v", mm)
	}
}

func TestDrinkPotion(t *testing.T) {
	s, p := projTestServer()
	st := stack{id: item.ID("minecraft:potion"), n: 1}
	st.setComp("minecraft:potion_contents", map[string]any{"potion": "minecraft:swiftness"})
	p.inv[36] = st
	p.held = 0
	p.sv.useSlot, p.sv.useLeft = 36, 1
	s.tickUsing(p)
	e := p.sv.effects["minecraft:speed"]
	if e == nil || e.dur != 3600 || p.inv[36].id != item.ID("minecraft:glass_bottle") {
		t.Fatalf("ポーションを飲めない: %v %v", e, p.inv[36])
	}
}

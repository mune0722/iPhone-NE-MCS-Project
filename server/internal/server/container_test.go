package server

import (
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
)

func TestChest(t *testing.T) {
	s := New(Config{Port: 0, Seed: 1}, nil, 32)
	p := &Player{s: s, sv: newSurvival(), eid: 1, name: "T", out: make(chan []byte, 10000), closed: make(chan struct{})}
	q := &Player{s: s, sv: newSurvival(), eid: 2, name: "U", out: make(chan []byte, 10000), closed: make(chan struct{})}
	s.players[1], s.players[2] = p, q
	p.joined, q.joined = true, true
	left, _ := blockstate.ID("minecraft:chest", map[string]string{"facing": "north", "type": "left", "waterlogged": "false"})
	right, _ := blockstate.ID("minecraft:chest", map[string]string{"facing": "north", "type": "right", "waterlogged": "false"})
	// 北向き: LEFT の相手は東(時計回り)
	s.level.Set(0, 300, 0, uint16(left))
	s.level.Set(1, 300, 0, uint16(right))
	p.inv[36] = stack{id: item.ID("minecraft:stone"), n: 64}
	s.openChest(p, 0, 300, 0)
	if p.nslots() != 54+36 {
		t.Fatalf("2 つ続きになっていない: %d", p.nslots())
	}
	s.openChest(q, 1, 300, 0)
	// ホットバーの先頭(54+27)をシフトクリック → チェストの先頭(右側 = 上半分)へ
	p.handleClick(p.cur().id, 54+27, 0, clickQuickMove)
	if c := s.containers[[3]int{1, 300, 0}]; c == nil || c.items[0].n != 64 {
		t.Fatal("右側(上半分)に入っていない")
	}
	if q.slotRef(0).n != 64 {
		t.Fatal("もう一人の画面と共有されていない")
	}
	p.closeMenu(false)
	q.closeMenu(false)
	if len(s.containers) != 0 {
		t.Fatal("閉じても残っている")
	}
	d := s.beData(1, 300, 0)
	if d == nil || d["id"] != "minecraft:chest" || len(d["Items"].([]any)) != 1 {
		t.Fatalf("保存されていない: %v", d)
	}
	n := len(s.items)
	s.removeBlockEntity(1, 300, 0, true)
	total := 0
	for _, it := range s.items {
		total += it.Stack.Count
	}
	if len(s.items) <= n || total != 64 || s.beData(1, 300, 0) != nil {
		t.Fatal("壊したときに中身が出ない", total)
	}
}

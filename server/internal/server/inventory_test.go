package server

import "testing"

func TestGiveFillsExistingStackThenEmptySlots(t *testing.T) {
	p := newPlayer(nil, nil, nil, "t", [16]byte{})
	stone := itemID("stone")
	// 既定の持ち物にある石(ホットバー 36 番、1 個)に足してから空きへ
	if got := p.giveItems(stone, 64, 70); got != 70 {
		t.Fatalf("入った数 = %d", got)
	}
	if p.inv[36].n != 64 || p.inv[36].id != stone {
		t.Fatalf("既存のスタックが先に埋まらない: %+v", p.inv[36])
	}
	if p.inv[37].id != itemID("oak_planks") || p.inv[37].n != 1 {
		t.Fatalf("ほかのホットバーを壊した: %+v", p.inv[37])
	}
}

func TestGiveReportsOverflowAsNotPlaced(t *testing.T) {
	p := newPlayer(nil, nil, nil, "t", [16]byte{})
	// 空きが足りないとき、入った分だけを返す(残りは捨てる)
	placed := p.giveItems(itemID("stone"), 64, 64*100)
	if placed >= 64*100 || placed <= 0 {
		t.Fatalf("入った数 = %d", placed)
	}
}

func TestClearRespectsLimitAndTest(t *testing.T) {
	p := newPlayer(nil, nil, nil, "t", [16]byte{})
	glass := itemID("dirt")
	p.giveItems(glass, 64, 5)
	if n := p.clearItems(glass, -1, true); n != 5 {
		t.Fatalf("数えるだけ = %d", n)
	}
	if n := p.clearItems(glass, 2, false); n != 2 {
		t.Fatalf("上限 2 で取る = %d", n)
	}
	if n := p.clearItems(glass, -1, false); n != 3 {
		t.Fatalf("残りを取る = %d", n)
	}
	if n := p.clearItems(glass, -1, false); n != 0 {
		t.Fatalf("空になったあと = %d", n)
	}
}

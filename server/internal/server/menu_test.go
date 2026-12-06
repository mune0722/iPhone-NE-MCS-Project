package server

import (
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
)

func newMenuPlayer() *Player {
	p := &Player{}
	for i := range p.inv {
		p.inv[i] = stack{}
	}
	return p
}

func TestInventoryCrafting(t *testing.T) {
	p := newMenuPlayer()
	log, planks, stick := item.ID("minecraft:oak_log"), item.ID("minecraft:oak_planks"), item.ID("minecraft:stick")
	p.inv[36] = stack{id: log, n: 3}
	// ホットバーの原木を持ち上げ、クラフト枠の左上に 1 つ(右クリック)置く
	p.doClick(36, 0, clickPickup)
	if p.carried != (stack{id: log, n: 3}) {
		t.Fatalf("持ち上げ: %v", p.carried)
	}
	p.doClick(1, 1, clickPickup)
	p.updateResult()
	if p.inv[1] != (stack{id: log, n: 1}) || p.carried.n != 2 || p.inv[0] != (stack{id: planks, n: 4}) {
		t.Fatalf("置く: grid=%v carried=%v result=%v", p.inv[1], p.carried, p.inv[0])
	}
	// 残りを戻して、シフトクリックで結果を取り出す(原木 1 つ分=板材 4)
	p.doClick(36, 0, clickPickup)
	p.doClick(0, 0, clickQuickMove)
	p.updateResult()
	if p.inv[1].n != 0 || p.inv[0].n != 0 {
		t.Fatalf("材料が減っていない: grid=%v result=%v", p.inv[1], p.inv[0])
	}
	var got int32
	for i := 9; i < 45; i++ {
		if p.inv[i].id == planks {
			got += p.inv[i].n
		}
	}
	if got != 4 {
		t.Fatalf("板材 %d", got)
	}
	// 板材を 2 つドラッグで縦に配って棒
	for i := 9; i < 45; i++ {
		if p.inv[i].id == planks {
			p.doClick(i, 0, clickPickup)
			break
		}
	}
	p.doClick(-999, 0, clickQuickCraft) // 開始(左ドラッグ)
	p.doClick(1, 1, clickQuickCraft)
	p.doClick(3, 1, clickQuickCraft)
	p.doClick(-999, 2, clickQuickCraft)
	p.updateResult()
	if p.inv[1] != (stack{id: planks, n: 2}) || p.inv[3] != (stack{id: planks, n: 2}) || p.carried.n != 0 || p.inv[0] != (stack{id: stick, n: 4}) {
		t.Fatalf("ドラッグ: %v %v carried=%v result=%v", p.inv[1], p.inv[3], p.carried, p.inv[0])
	}
	// 結果を通常クリックで取る
	p.doClick(0, 0, clickPickup)
	p.updateResult()
	if p.carried != (stack{id: stick, n: 4}) || p.inv[1] != (stack{id: planks, n: 1}) || p.inv[0] != (stack{id: stick, n: 4}) {
		t.Fatalf("取る: carried=%v grid=%v result=%v", p.carried, p.inv[1], p.inv[0])
	}
	// もう一度取ると同じ物なので重なる
	p.doClick(0, 0, clickPickup)
	p.updateResult()
	if p.carried != (stack{id: stick, n: 8}) || p.inv[0].n != 0 {
		t.Fatalf("重ねて取る: carried=%v result=%v", p.carried, p.inv[0])
	}
}

func TestArmorSlotAndSwap(t *testing.T) {
	p := newMenuPlayer()
	helm := item.ID("minecraft:iron_helmet")
	p.inv[9] = stack{id: helm, n: 1}
	p.doClick(9, 0, clickQuickMove)
	if p.inv[5] != (stack{id: helm, n: 1}) || !p.inv[9].empty() {
		t.Fatalf("防具へ: %v %v", p.inv[5], p.inv[9])
	}
	dirt := item.ID("minecraft:dirt")
	p.inv[20] = stack{id: dirt, n: 10}
	p.doClick(20, 2, clickSwap) // 数字キー 3 → ホットバー 38
	if p.inv[38] != (stack{id: dirt, n: 10}) || !p.inv[20].empty() {
		t.Fatalf("入れ替え: %v %v", p.inv[38], p.inv[20])
	}
	p.doClick(38, 0, clickPickup)
	p.doClick(5, 0, clickPickup) // 防具スロットに土は置けない
	if p.inv[5].id != helm || p.carried.id != dirt {
		t.Fatalf("防具に土: %v %v", p.inv[5], p.carried)
	}
}

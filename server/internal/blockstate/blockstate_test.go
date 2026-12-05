package blockstate

import "testing"

func TestLoad(t *testing.T) {
	if Err() != nil {
		t.Fatal(Err())
	}
	if len(States) != 35723 {
		t.Fatalf("状態の数 %d", len(States))
	}
	if len(Blocks) != 1286 {
		t.Fatalf("ブロックの数 %d", len(Blocks))
	}
	air, _ := ID("minecraft:air", nil)
	stone, _ := ID("minecraft:stone", nil)
	if air != 0 || stone != 1 || States[stone].Damp != 15 {
		t.Fatalf("air=%d stone=%d", air, stone)
	}
	torch, ok := ID("minecraft:torch", nil)
	if !ok || States[torch].Emit != 14 {
		t.Fatalf("松明 %v %d", ok, States[torch].Emit)
	}
	lamp, _ := ID("minecraft:redstone_lamp", map[string]string{"lit": "true"})
	if States[lamp].Emit != 15 {
		t.Fatalf("点灯ランプ %d", States[lamp].Emit)
	}
	w, _ := ID("minecraft:water", map[string]string{"level": "0"})
	if States[w].Fluid == nil || !States[w].Fluid.Source {
		t.Fatal("水源")
	}
	unlit, ok := With(lamp, "lit", "false")
	if !ok || States[unlit].Emit != 0 {
		t.Fatal("With")
	}
}

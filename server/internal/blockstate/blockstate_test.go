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

func TestEdgeBlocked(t *testing.T) {
	id := func(n string, p map[string]string) uint16 {
		v, ok := ID(n, p)
		if !ok {
			t.Fatal(n)
		}
		return uint16(v)
	}
	air := id("minecraft:air", nil)
	bot := id("minecraft:oak_slab", map[string]string{"type": "bottom", "waterlogged": "false"})
	top := id("minecraft:oak_slab", map[string]string{"type": "top", "waterlogged": "false"})
	dbl := id("minecraft:oak_slab", map[string]string{"type": "double", "waterlogged": "false"})
	cases := []struct {
		lo, hi uint16
		axis   int
		want   bool
		name   string
	}{
		{bot, air, 1, false, "下ハーフの上(上面は一部=空扱い)は通れる"},
		{air, bot, 1, true, "下ハーフの下(下面は全面)は塞がる"},
		{air, top, 1, false, "上ハーフの下は通れる"},
		{top, air, 1, true, "上ハーフの上は塞がる"},
		{bot, top, 1, false, "下ハーフの上に上ハーフ: 上面も下面も空なので通れる"},
		{top, bot, 1, true, "上ハーフの上に下ハーフ: 全面どうし"},
		{bot, bot, 0, false, "下ハーフ同士の横は通れる(横の面は一部)"},
		{bot, top, 0, true, "下ハーフと上ハーフの横は、合わせて全面になるので塞がる"},
		{dbl, air, 0, false, "ダブルは形の遮りなし(減衰 15 で止まる)"},
	}
	for _, c := range cases {
		if got := EdgeBlocked(c.lo, c.hi, c.axis); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

// 保存(NBT)ではプロパティが全部既定なら省略される。既定の状態はバニラの defaultBlockState。
func TestDefaultState(t *testing.T) {
	id, ok := ID("minecraft:oak_slab", nil)
	if !ok || States[id].Props["type"] != "bottom" || States[id].Props["waterlogged"] != "false" {
		t.Fatalf("ハーフブロックの既定 %v", States[id].Props)
	}
	id, _ = ID("minecraft:oak_stairs", nil)
	if States[id].Props["half"] != "bottom" || States[id].Props["facing"] != "north" {
		t.Fatalf("階段の既定 %v", States[id].Props)
	}
}

package loot

import (
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
)

// 全ブロック状態 × いくつかの道具で、未対応の関数・条件なしに評価できる。
func TestAllStatesEvaluate(t *testing.T) {
	seq := NewSequences(1)
	tools := []*Tool{
		{}, {Item: "minecraft:diamond_pickaxe", Enchants: map[string]int{"minecraft:fortune": 3}},
		{Item: "minecraft:netherite_pickaxe", Enchants: map[string]int{"minecraft:silk_touch": 1}},
		{Item: "minecraft:shears"}, {Item: "minecraft:diamond_axe"},
	}
	n := 0
	for _, s := range blockstate.States {
		if !HasTable(s.Block) {
			continue
		}
		for _, tl := range tools {
			ctx := &Context{Rand: seq.Get(SequenceName(s.Block)), Block: s.Block, Props: s.Props, Tool: tl, HasEntity: true,
				BlockAt: func(dx, dy, dz int) (string, map[string]string) { return "minecraft:air", nil }}
			if _, err := Drops(ctx); err != nil {
				t.Fatalf("%s %v: %v", s.Block, s.Props, err)
			}
			n++
		}
	}
	t.Logf("%d 回評価", n)
}

func drop(seq *Sequences, block string, props map[string]string, tool *Tool) []Stack {
	d, err := Drops(&Context{Rand: seq.Get(SequenceName(block)), Block: block, Props: props, Tool: tool, HasEntity: true})
	if err != nil {
		panic(err)
	}
	return d
}

func TestBasicDrops(t *testing.T) {
	seq := NewSequences(5)
	pick := &Tool{Item: "minecraft:iron_pickaxe"}
	if d := drop(seq, "minecraft:stone", nil, pick); len(d) != 1 || d[0].Item != "minecraft:cobblestone" || d[0].Count != 1 {
		t.Fatal(d)
	}
	silk := &Tool{Item: "minecraft:iron_pickaxe", Enchants: map[string]int{"minecraft:silk_touch": 1}}
	if d := drop(seq, "minecraft:stone", nil, silk); len(d) != 1 || d[0].Item != "minecraft:stone" {
		t.Fatal(d)
	}
	// 弓: 鉱石は幸運 3 で最大 4 個
	fort := &Tool{Item: "minecraft:iron_pickaxe", Enchants: map[string]int{"minecraft:fortune": 3}}
	mx := 0
	for i := 0; i < 500; i++ {
		d := drop(seq, "minecraft:diamond_ore", nil, fort)
		mx = max(mx, d[0].Count)
	}
	if mx != 4 {
		t.Fatalf("幸運3のダイヤの最大 %d", mx)
	}
}

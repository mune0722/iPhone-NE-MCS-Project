package item

import "testing"

func TestTools(t *testing.T) {
	cases := []struct {
		item, block string
		want        bool
	}{
		{"minecraft:iron_pickaxe", "minecraft:diamond_ore", true},
		{"minecraft:stone_pickaxe", "minecraft:diamond_ore", false},
		{"minecraft:wooden_pickaxe", "minecraft:stone", true},
		{"minecraft:diamond_pickaxe", "minecraft:obsidian", true},
		{"minecraft:iron_pickaxe", "minecraft:obsidian", false},
		{"minecraft:stick", "minecraft:stone", false},
		{"minecraft:wooden_axe", "minecraft:stone", false},
	}
	for _, c := range cases {
		if got := IsCorrectToolForDrops(c.item, c.block); got != c.want {
			t.Errorf("%s / %s = %v", c.item, c.block, got)
		}
	}
}

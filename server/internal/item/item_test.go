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

func TestCraft(t *testing.T) {
	log, planks, stick := ID("minecraft:oak_log"), ID("minecraft:oak_planks"), ID("minecraft:stick")
	if r, ok := Craft([]int32{0, log, 0, 0}, 2, 2); !ok || r.Result != planks || r.Count != 4 {
		t.Fatalf("板材: %v %v", r, ok)
	}
	if r, ok := Craft([]int32{planks, 0, planks, 0}, 2, 2); !ok || r.Result != stick || r.Count != 4 {
		t.Fatalf("棒: %v %v", r, ok)
	}
	if r, ok := Craft([]int32{planks, planks, planks, planks}, 2, 2); !ok || Name(r.Result) != "minecraft:crafting_table" {
		t.Fatalf("作業台: %v %v", r, ok)
	}
	c := ID("minecraft:cobblestone")
	g := []int32{c, c, c, 0, stick, 0, 0, stick, 0}
	if r, ok := Craft(g, 3, 3); !ok || Name(r.Result) != "minecraft:stone_pickaxe" {
		t.Fatalf("石のツルハシ: %v %v", r, ok)
	}
	if MaxStack(ID("minecraft:ender_pearl")) != 16 || EquipSlot(ID("minecraft:iron_helmet")) != "head" {
		t.Fatal("性質")
	}
}

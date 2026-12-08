package server

import "testing"

func TestRecipeDisplayTable(t *testing.T) {
	tb := recipes()
	d := tb.byID["minecraft:iron_pickaxe"]
	if d == nil || d.did < 0 || d.W != 3 || d.H != 3 {
		t.Fatalf("iron_pickaxe: %+v", d)
	}
	if o := tb.byID["minecraft:crafting_special_bookcloning"]; o != nil && o.did >= 0 {
		t.Fatal("special recipe must have no display")
	}
	if len(tb.list) < 1000 {
		t.Fatal(len(tb.list))
	}
}

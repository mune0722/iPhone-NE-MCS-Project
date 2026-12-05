package item

import "testing"

func TestFood(t *testing.T) {
	n, s, a, ok := Food(ID("minecraft:golden_apple"))
	if !ok || n != 4 || s != 9.6 || !a {
		t.Fatal(n, s, a, ok)
	}
	if UseTicks(ID("minecraft:dried_kelp")) != 16 || UseTicks(ID("minecraft:apple")) != 32 {
		t.Fatal(UseTicks(ID("minecraft:dried_kelp")), UseTicks(ID("minecraft:apple")))
	}
	if _, _, _, ok := Food(ID("minecraft:stone")); ok {
		t.Fatal("stone")
	}
	if UseRemainder(ID("minecraft:mushroom_stew")) != ID("minecraft:bowl") {
		t.Fatal("stew")
	}
}

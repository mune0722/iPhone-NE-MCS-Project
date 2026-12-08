package server

import (
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/nbt"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
)

func TestStackWireRoundTrip(t *testing.T) {
	c := map[string]any{
		"minecraft:custom_name":         "Hello",
		"minecraft:lore":                nbt.Mixed([]any{"a", map[string]any{"text": "b", "color": "red"}}),
		"minecraft:repair_cost":         int32(7),
		"minecraft:unbreakable":         map[string]any{},
		"minecraft:dyed_color":          int32(0xff00aa),
		"minecraft:map_id":              int32(3),
		"minecraft:custom_data":         map[string]any{"x": int32(1)},
		"minecraft:potion_contents":     map[string]any{"potion": "minecraft:swiftness", "custom_color": int32(5), "custom_effects": []any{map[string]any{"id": "minecraft:speed", "amplifier": int8(1), "duration": int32(100), "ambient": int8(0), "show_particles": int8(1), "show_icon": int8(1)}}},
		"minecraft:stored_enchantments": map[string]any{"minecraft:sharpness": int32(3)},
		"minecraft:tooltip_display":     map[string]any{"hide_tooltip": int8(1)},
	}
	st := stack{id: itemID("diamond_sword"), n: 1, dmg: 5, comp: encodeComp(c)}
	pk := proto.NewPacket(0)
	pk.Reset()
	writeStack(pk, st)
	got := readStack(proto.NewR(pk.Bytes()))
	if got.id != st.id || got.dmg != 5 || !sameItem(got, st) {
		t.Fatalf("round trip mismatch:\n%v\n%v", decodeComp(got.comp), decodeComp(st.comp))
	}
}

package loot

import "testing"

func TestAllOtherTables(t *testing.T) {
	seq := NewSequences(1)
	bad := 0
	for name := range otherTables {
		_, err := TableDrops(name, seq.Get(name), &Context{Tool: &Tool{}, HasEntity: false, BlockAt: func(dx, dy, dz int) (string, map[string]string) { return "minecraft:air", nil }})
		if err != nil {
			bad++
			t.Logf("%s: %v", name, err)
		}
	}
	if bad > 0 {
		t.Errorf("評価できない %d / %d", bad, len(otherTables))
	}
}

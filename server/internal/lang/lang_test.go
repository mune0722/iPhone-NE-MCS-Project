package lang

import "testing"

func TestFormat(t *testing.T) {
	if got := Format("death.attack.drown", "", []string{"Steve"}); got != "Steve drowned" {
		t.Fatal(got)
	}
	if got := Format("commands.time.set.absolute", "", []string{"minecraft:overworld", "1000"}); got != "Set minecraft:overworld to 1000 tick(s)" {
		t.Fatal(got)
	}
	if got := Format("no.such.key", "", nil); got != "no.such.key" {
		t.Fatal(got)
	}
	// 旧名(.new)の値が新しい名前に移る
	if got := Format("commands.setworldspawn.success", "", []string{"1", "2", "3", "0.0", "0.0", "minecraft:overworld"}); got != "Set the world spawn point to 1, 2, 3 [0.0, 0.0] in minecraft:overworld" {
		t.Fatal(got)
	}
}

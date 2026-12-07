package anvil

import "testing"

// entities フォルダへの書き込みと読み込みが往復し、同じ region の別チャンクを壊さないこと。
func TestEntitiesRoundTrip(t *testing.T) {
	dir := t.TempDir()
	a := []any{map[string]any{"id": "minecraft:pig"}}
	if err := WriteEntities(dir, map[[2]int][]any{{1, 2}: a}); err != nil {
		t.Fatal(err)
	}
	if err := WriteEntities(dir, map[[2]int][]any{{3, 4}: {map[string]any{"id": "minecraft:cow"}}}); err != nil {
		t.Fatal(err)
	}
	got, err := ReadEntities(dir, 1, 2)
	if err != nil || len(got) != 1 {
		t.Fatalf("got %v %v", got, err)
	}
	if got, _ := ReadEntities(dir, 3, 4); len(got) != 1 {
		t.Fatalf("second chunk lost: %v", got)
	}
	if got, _ := ReadEntities(dir, 9, 9); got != nil {
		t.Fatalf("expected nil, got %v", got)
	}
}

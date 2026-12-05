package anvil

import (
	"os"
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
)

// VANILLA_WORLD にバニラのワールドを指定すると、全チャンクを読み込めるか確かめる。
func TestReadVanillaWorld(t *testing.T) {
	dir := os.Getenv("VANILLA_WORLD")
	if dir == "" {
		t.Skip()
	}
	cs, err := ListChunks(dir)
	if err != nil || len(cs) == 0 {
		t.Fatal("チャンクが見つからない", err)
	}
	full, blocks := 0, map[string]int{}
	for _, p := range cs {
		root, err := ReadChunkNBT(dir, p[0], p[1])
		if err != nil {
			t.Fatal(p, err)
		}
		if st, _ := root["Status"].(string); st != "minecraft:full" {
			continue
		}
		c, err := ToColumn(p[0], p[1], root)
		if err != nil {
			t.Fatal(p, err)
		}
		full++
		for y := -64; y < 320; y++ {
			blocks[blockstate.States[c.Get(8, y, 8)].Block]++
		}
	}
	t.Logf("チャンク %d 個(完成 %d 個)、ブロックの種類(列の中央) %d", len(cs), full, len(blocks))
	if full == 0 || blocks["minecraft:bedrock"] == 0 || blocks["minecraft:stone"] == 0 {
		t.Fatalf("中身がおかしい: %v", blocks)
	}
}

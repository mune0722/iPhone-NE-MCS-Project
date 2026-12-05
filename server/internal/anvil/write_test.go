package anvil

import (
	"os"
	"testing"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/chunk"
)

// 書いたものを読み戻して一致するか
func TestWriteReadBack(t *testing.T) {
	dir := t.TempDir()
	c := chunk.New(-3, 40)
	stairs, _ := blockstate.ID("minecraft:oak_stairs", map[string]string{"facing": "east", "half": "top"})
	for y := -64; y < 0; y++ {
		for x := 0; x < 16; x++ {
			c.Set(x, y, 5, uint16((x*977+y*131)%len(blockstate.States)+len(blockstate.States))%uint16(len(blockstate.States)))
		}
	}
	c.Set(1, 100, 2, uint16(stairs))
	if err := WriteChunks(dir, []*chunk.Column{c}, "minecraft:plains"); err != nil {
		t.Fatal(err)
	}
	root, err := ReadChunkNBT(dir, -3, 40)
	if err != nil || root == nil {
		t.Fatal("読み戻せない", err)
	}
	got, err := ToColumn(-3, 40, root)
	if err != nil {
		t.Fatal(err)
	}
	for y := -64; y < 320; y++ {
		for z := 0; z < 16; z++ {
			for x := 0; x < 16; x++ {
				if got.Get(x, y, z) != c.Get(x, y, z) {
					t.Fatalf("(%d,%d,%d) が違う %d != %d", x, y, z, got.Get(x, y, z), c.Get(x, y, z))
				}
			}
		}
	}
	// もう1つ足しても前のが残る
	c2 := chunk.New(-4, 40)
	c2.Set(0, 0, 0, uint16(stairs))
	if err := WriteChunks(dir, []*chunk.Column{c2}, "minecraft:plains"); err != nil {
		t.Fatal(err)
	}
	if r, _ := ReadChunkNBT(dir, -3, 40); r == nil {
		t.Fatal("前のチャンクが消えた")
	}
	_ = os.Remove
}

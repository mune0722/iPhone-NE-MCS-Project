package main

import (
	"fmt"
	"os"
	"strconv"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/anvil"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/level"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/gen"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/structure"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/terrain"
)

type sw struct{ g *gen.Generator }

func (w sw) BaseHeight(x, z int32, hm terrain.Heightmap) int32 { return w.g.BaseHeight(x, z, hm) }
func (w sw) NoiseBiome(qx, qy, qz int32) string                { return w.g.SampleBiome(qx, qy, qz) }

func main() {
	a := make([]int, 4)
	for i := range a {
		a[i], _ = strconv.Atoi(os.Args[1+i])
	}
	cx, cz := a[2], a[3]
	printRefs(cx, cz)
	l := level.New("", 12345)
	st, _ := structure.GetStructure("mineshaft")
	s := st.Generate(sw{gen.New(12345)}, 12345, int32(a[0]), int32(a[1]))
	root, _ := anvil.ReadChunkNBT("/tmp/vc3/world", cx, cz)
	vc, _ := anvil.ToColumn(cx, cz, root)
	gc := l.Column(cx, cz)
	kind := func(id uint16) string {
		b := blockstate.States[id].Block
		switch b {
		case "minecraft:cave_air", "minecraft:oak_planks", "minecraft:cobweb", "minecraft:rail", "minecraft:oak_fence", "minecraft:wall_torch", "minecraft:oak_log":
			return b
		}
		return "other"
	}
	wb := structure.BBox{MinX: int32(cx * 16), MinY: -63, MinZ: int32(cz * 16), MaxX: int32(cx*16 + 15), MaxY: 319, MaxZ: int32(cz*16 + 15)}
	for i, p := range s.Pieces {
		if !p.BB.Intersects(wb) {
			continue
		}
		id, _ := p.Impl.Tag()
		n, tot := 0, 0
		for y := p.BB.MinY; y <= p.BB.MaxY; y++ {
			for x := max(p.BB.MinX, wb.MinX); x <= min(p.BB.MaxX, wb.MaxX); x++ {
				for z := max(p.BB.MinZ, wb.MinZ); z <= min(p.BB.MaxZ, wb.MaxZ); z++ {
					tot++
					if kind(vc.Get(int(x&15), int(y), int(z&15))) != kind(gc.Get(int(x&15), int(y), int(z&15))) {
						n++
					}
				}
			}
		}
		fmt.Println(i, id, p.BB.Ints(), "diff", n, "/", tot)
	}
}

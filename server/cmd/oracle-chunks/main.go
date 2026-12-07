// oracle-chunks はバニラが生成して保存したチャンクと、こちらの生成(地物・構造物まで)をブロック単位で比べる。
//
//	go run ./cmd/oracle-chunks -world /tmp/vc-run/world/dimensions/minecraft/overworld -seed 12345 -x0 19 -z0 3 -x1 24 -z1 8
package main

import (
	"flag"
	"fmt"
	"sort"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/anvil"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/chunk"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/level"
)

func main() {
	world := flag.String("world", "", "バニラのディメンションのフォルダ(region を含む)")
	seed := flag.Int64("seed", 12345, "シード")
	x0 := flag.Int("x0", 0, "")
	z0 := flag.Int("z0", 0, "")
	x1 := flag.Int("x1", 0, "")
	z1 := flag.Int("z1", 0, "")
	show := flag.Int("show", 30, "表示する組み合わせの数")
	dumpV := flag.String("dumpv", "", "座標を表示するバニラ側のブロック名(完全一致。-dumpg と併用)")
	dumpG := flag.String("dumpg", "", "座標を表示するこちら側のブロック名(完全一致)")
	dumpN := flag.Int("dumpn", 40, "座標を表示する最大数")
	flag.Parse()
	l := level.New("", *seed)
	type pair struct{ v, g string }
	diff := map[pair]int{}
	total, bad := 0, 0
	for cx := *x0; cx <= *x1; cx++ {
		for cz := *z0; cz <= *z1; cz++ {
			root, err := anvil.ReadChunkNBT(*world, cx, cz)
			if err != nil || root == nil {
				fmt.Println("読めない", cx, cz, err)
				continue
			}
			vc, err := anvil.ToColumn(cx, cz, root)
			if err != nil {
				fmt.Println(err)
				continue
			}
			gc := l.Column(cx, cz)
			n := 0
			for y := chunk.MinY; y < chunk.MinY+chunk.Sections*16; y++ {
				for x := 0; x < 16; x++ {
					for z := 0; z < 16; z++ {
						total++
						a, b := vc.Get(x, y, z), gc.Get(x, y, z)
						if a != b {
							n++
							diff[pair{name(a), name(b)}]++
							if *dumpV != "" && *dumpN > 0 && name(a) == *dumpV && name(b) == *dumpG {
								*dumpN--
								fmt.Printf("  at %d %d %d\n", cx*16+x, y, cz*16+z)
							}
						}
					}
				}
			}
			bad += n
			fmt.Printf("chunk %d,%d: 不一致 %d\n", cx, cz, n)
		}
	}
	type kv struct {
		p pair
		n int
	}
	var list []kv
	for p, n := range diff {
		list = append(list, kv{p, n})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].n > list[j].n })
	fmt.Printf("== 全 %d ブロック中 不一致 %d (%.4f%%)\n", total, bad, 100*float64(bad)/float64(total))
	for i, e := range list {
		if i >= *show {
			break
		}
		fmt.Printf("%6d  バニラ %-50s こちら %s\n", e.n, e.p.v, e.p.g)
	}
}

func name(id uint16) string {
	st := &blockstate.States[id]
	if len(st.Props) == 0 {
		return st.Block
	}
	keys := make([]string, 0, len(st.Props))
	for k := range st.Props {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	s := st.Block + "["
	for i, k := range keys {
		if i > 0 {
			s += ","
		}
		s += k + "=" + st.Props[k]
	}
	return s + "]"
}

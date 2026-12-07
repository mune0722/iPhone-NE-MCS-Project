package main

import (
	"fmt"
	"os"
	"strconv"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/anvil"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/chunk"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/level"
)

func main() {
	a := make([]int, 6)
	for i := range a {
		a[i], _ = strconv.Atoi(os.Args[1+i])
	}
	l := level.New("", 12345)
	vc := map[[2]int]*chunk.Column{}
	gc := map[[2]int]*chunk.Column{}
	get := func(m map[[2]int]*chunk.Column, v bool, x, z int) *chunk.Column {
		k := [2]int{x >> 4, z >> 4}
		if c, ok := m[k]; ok {
			return c
		}
		var c *chunk.Column
		if v {
			root, _ := anvil.ReadChunkNBT("/tmp/vc3/world", k[0], k[1])
			c, _ = anvil.ToColumn(k[0], k[1], root)
		} else {
			c = l.Column(k[0], k[1])
		}
		m[k] = c
		return c
	}
	short := func(id uint16) string {
		st := &blockstate.States[id]
		switch st.Block {
		case "minecraft:cave_air":
			return " . "
		case "minecraft:air":
			return " _ "
		case "minecraft:cobweb":
			return " W "
		case "minecraft:rail":
			return " = "
		case "minecraft:oak_planks", "minecraft:dark_oak_planks":
			return " P "
		case "minecraft:oak_fence", "minecraft:dark_oak_fence":
			return " F "
		case "minecraft:wall_torch":
			return " T "
		case "minecraft:oak_log", "minecraft:dark_oak_log":
			return " L "
		}
		return " # "
	}
	for y := a[1]; y <= a[4]; y++ {
		fmt.Println("y", y, " (左: バニラ 右: こちら) x=", a[0], "..", a[3])
		for z := a[2]; z <= a[5]; z++ {
			s1, s2 := "", ""
			for x := a[0]; x <= a[3]; x++ {
				v := get(vc, true, x, z)
				g := get(gc, false, x, z)
				s1 += short(v.Get(x&15, y, z&15))
				s2 += short(g.Get(x&15, y, z&15))
			}
			fmt.Println(s1, "   ", s2)
		}
	}
}

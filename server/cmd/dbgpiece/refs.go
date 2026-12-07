package main

import (
	"fmt"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/anvil"
)

func printRefs(cx, cz int) {
	root, _ := anvil.ReadChunkNBT("/tmp/vc3/world", cx, cz)
	sm, _ := root["structures"].(map[string]any)
	refs, _ := sm["References"].(map[string]any)
	for k, v := range refs {
		if l, ok := v.([]int64); ok {
			fmt.Print(k, ": ")
			for _, q := range l {
				fmt.Printf("(%d,%d) ", int32(q), int32(q>>32))
			}
			fmt.Println()
		}
	}
}

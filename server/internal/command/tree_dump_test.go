package command

import (
	"fmt"
	"os"
	"testing"
)

func TestDumpTree(t *testing.T) {
	if os.Getenv("DUMP") == "" {
		t.Skip()
	}
	var f func(n *Node, d int)
	f = func(n *Node, d int) {
		for _, c := range n.Children {
			r := ""
			if c.Redirect != nil {
				r = " -> " + c.Redirect.Path
			}
			k := c.Name
			if c.Kind == 2 {
				k = fmt.Sprintf("<%s:%d f=%d %v %v %s>", c.Name, c.Parser, c.Flags, c.Min, c.Max, c.Registry)
			}
			e := ""
			if c.Executable {
				e = " *"
			}
			fmt.Printf("%*s%s L%d%s%s\n", d*2, "", k, c.Level, e, r)
			if c.Redirect == nil {
				f(c, d+1)
			}
		}
	}
	f(fullTree.Root, 0)
}

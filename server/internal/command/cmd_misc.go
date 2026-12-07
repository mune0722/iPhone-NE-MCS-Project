package command

import (
	"math/rand/v2"
	"strings"
)

// /random /reload /function /help。

var randomSequences = map[string]*rand.Rand{}

func randomFor(id string) *rand.Rand {
	r := randomSequences[id]
	if r == nil {
		r = rand.New(rand.NewPCG(uint64(len(id)), uint64(javaStringHash(id))))
		randomSequences[id] = r
	}
	return r
}

func randomSample(c *Ctx, announce bool) (int, error) {
	r := c.Arg("range").(*floatRange)
	lo, hi := int64(-2147483648), int64(2147483647)
	if r.hasMin {
		lo = int64(r.min)
	}
	if r.hasMax {
		hi = int64(r.max)
	}
	d := hi - lo
	if d == 0 {
		return 0, fail("commands.random.error.range_too_small")
	}
	if d >= 2147483647 {
		return 0, fail("commands.random.error.range_too_large")
	}
	var v int64
	if c.Has("sequence") {
		v = lo + randomFor(c.Str("sequence")).Int64N(d+1)
	} else {
		v = lo + rand.Int64N(d+1)
	}
	if announce {
		c.Src.Env.Broadcast(translate("commands.random.roll", c.Src.DisplayName(), int32(v), int32(lo), int32(hi)))
	} else {
		c.Src.SendSuccess(translate("commands.random.sample.success", int32(v)), false)
	}
	return int(v), nil
}

func init() {
	register("random value <range>", func(c *Ctx) (int, error) { return randomSample(c, false) })
	register("random value <range> <sequence>", func(c *Ctx) (int, error) { return randomSample(c, false) })
	register("random roll <range>", func(c *Ctx) (int, error) { return randomSample(c, true) })
	register("random roll <range> <sequence>", func(c *Ctx) (int, error) { return randomSample(c, true) })
	resetSeq := func(c *Ctx) (int, error) {
		id := c.Str("sequence")
		delete(randomSequences, id)
		c.Src.SendSuccess(translate("commands.random.reset.success", id), true)
		return 1, nil
	}
	register("random reset <sequence>", resetSeq)
	register("random reset <sequence> <seed>", resetSeq)
	register("random reset <sequence> <seed> <includeWorldSeed>", resetSeq)
	register("random reset <sequence> <seed> <includeWorldSeed> <includeSequenceId>", resetSeq)
	resetAll := func(c *Ctx) (int, error) {
		n := len(randomSequences)
		randomSequences = map[string]*rand.Rand{}
		c.Src.SendSuccess(translate("commands.random.reset.all.success", n), true)
		return n, nil
	}
	register("random reset *", resetAll)
	register("random reset * <seed>", resetAll)
	register("random reset * <seed> <includeWorldSeed>", resetAll)
	register("random reset * <seed> <includeWorldSeed> <includeSequenceId>", resetAll)

	// reload(データパックを持たないので、読み直すのはホワイトリストだけ)
	register("reload", func(c *Ctx) (int, error) {
		c.Src.SendSuccess(translate("commands.reload.success"), true)
		c.Src.Env.Admin().Whitelist().Reload()
		return 0, nil
	})

	// function(関数はデータパックにしかないので、見つかるものはない)
	unknownFn := func(c *Ctx) (int, error) {
		id := c.Str("name")
		if strings.HasPrefix(id, "#") {
			// タグは常に存在し空。空のコレクションは commands.function.scheduled.no_functions(FunctionCommand)。
			return 0, fail("commands.function.scheduled.no_functions", normFn(id[1:]))
		}
		return 0, fail("arguments.function.unknown", normFn(id))
	}
	register("function <name>", unknownFn)
	register("function <name> <arguments>", unknownFn)
	register("function <name> with entity <source> <path>", unknownFn)
	register("function <name> with block <source> <path>", unknownFn)
	register("function <name> with storage <source> <path>", unknownFn)
	register("execute if function <name>", unknownFn)
	register("execute unless function <name>", unknownFn)
	registerMod("execute if function <name>", func(c *Ctx) ([]*Source, error) {
		_, err := unknownFn(c)
		return nil, err
	})
	registerMod("execute unless function <name>", func(c *Ctx) ([]*Source, error) {
		if _, err := unknownFn(c); err != nil {
			return nil, err
		}
		return []*Source{c.Src}, nil
	})

	// help
	register("help", func(c *Ctx) (int, error) {
		m := smartUsage(fullTree.Root, c.Src.Perm)
		for _, u := range m {
			c.Src.SendSuccess(text("/"+u), false)
		}
		return len(m), nil
	})
	register("help <command>", func(c *Ctx) (int, error) {
		in := c.Str("command")
		pc, err := parse(c.Src, in)
		_ = err
		var node *Node
		if pc != nil {
			last := pc
			for last.child != nil {
				last = last.child
			}
			if n := len(last.nodes); n > 0 {
				node = last.nodes[n-1].node
			}
		} else {
			// 解析は失敗でも、先頭の語が分かればそこから案内する
			node = firstWordNode(c.Src, in)
		}
		if node == nil {
			return 0, fail("commands.help.failed")
		}
		m := smartUsage(node, c.Src.Perm)
		if len(m) == 0 {
			return 0, fail("commands.help.failed")
		}
		prefix := "/" + in
		for _, u := range m {
			c.Src.SendSuccess(text(prefix+" "+u), false)
		}
		return len(m), nil
	})
}

func firstWordNode(src *Source, in string) *Node {
	word := in
	if i := strings.IndexByte(in, ' '); i >= 0 {
		word = in[:i]
	}
	for _, ch := range fullTree.Root.Children {
		if ch.Kind == 1 && ch.Name == word && ch.Level <= src.Perm {
			return ch
		}
	}
	return nil
}

func usageText(n *Node) string {
	if n.Kind == 1 {
		return n.Name
	}
	return "<" + n.Name + ">"
}

// smartUsage は CommandDispatcher.getSmartUsage(子ごとの使い方の一覧)。
func smartUsage(node *Node, perm int) []string {
	var out []string
	optional := node.Executable
	for _, ch := range node.Children {
		if u, ok := smartUsageOf(ch, perm, optional, false); ok {
			out = append(out, u)
		}
	}
	return out
}

func smartUsageOf(n *Node, perm int, optional, deep bool) (string, bool) {
	if n.Level > perm {
		return "", false
	}
	self := usageText(n)
	if optional {
		self = "[" + self + "]"
	}
	childOptional := n.Executable
	open, closeS := "(", ")"
	if childOptional {
		open, closeS = "[", "]"
	}
	if n.Redirect != nil {
		if n.Redirect == fullTree.Root {
			return self + " ...", true
		}
		return self + " -> " + usageText(n.Redirect), true
	}
	var kids []*Node
	for _, c := range n.Children {
		if c.Level <= perm {
			kids = append(kids, c)
		}
	}
	if len(kids) == 1 {
		if u, ok := smartUsageOf(kids[0], perm, childOptional, childOptional); ok {
			return self + " " + u, true
		}
	} else if len(kids) > 1 {
		var uses []string
		seen := map[string]bool{}
		for _, c := range kids {
			if u, ok := smartUsageOf(c, perm, childOptional, true); ok && !seen[u] {
				seen[u] = true
				uses = append(uses, u)
			}
		}
		if len(uses) == 1 {
			u := uses[0]
			if childOptional {
				u = "[" + u + "]"
			}
			return self + " " + u, true
		}
		if len(uses) > 1 {
			var names []string
			for _, c := range kids {
				names = append(names, usageText(c))
			}
			return self + " " + open + strings.Join(names, "|") + closeS, true
		}
	}
	return self, true
}

package command

import (
	"math"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
)

// /execute。as at positioned rotated facing align anchored in store if unless run。
// 木の redirect(execute に戻る節)ごとに、元の実行元から次の実行元を作る修飾関数を登録する。

func forkMod(m Modifier) Modifier {
	return func(c *Ctx) ([]*Source, error) {
		ss, err := m(c)
		for _, s := range ss {
			s.forked = true
		}
		return ss, err
	}
}

func (s *Source) with(f func(n *Source)) []*Source {
	n := s.clone()
	f(n)
	return []*Source{n}
}

func lookSrc(n *Source, to Vec3) {
	n.Yaw, n.Pitch = lookAngles(n.AnchorPos(), to)
}

func init() {
	// --- as / at ---
	registerMod("execute as <targets>", forkMod(func(c *Ctx) ([]*Source, error) {
		es, err := c.OptEntities("targets")
		if err != nil {
			return nil, err
		}
		var out []*Source
		for _, e := range es {
			e := e
			out = append(out, c.Src.with(func(n *Source) { n.Entity = e })...)
		}
		return out, nil
	}))
	atEntity := func(n *Source, e Entity) {
		n.Pos = e.Pos()
		n.Yaw, n.Pitch = e.Rot()
	}
	registerMod("execute at <targets>", forkMod(func(c *Ctx) ([]*Source, error) {
		es, err := c.OptEntities("targets")
		if err != nil {
			return nil, err
		}
		var out []*Source
		for _, e := range es {
			e := e
			out = append(out, c.Src.with(func(n *Source) { atEntity(n, e) })...)
		}
		return out, nil
	}))
	registerMod("execute positioned <pos>", func(c *Ctx) ([]*Source, error) {
		p := c.Vec3("pos")
		return c.Src.with(func(n *Source) { n.Pos = p }), nil
	})
	// positioned over <heightmap>: 実行元の x,z の高さ地図の高さに y を置く(ERROR_NOT_LOADED は読み込まれていないとき)
	registerMod("execute positioned over <heightmap>", func(c *Ctx) ([]*Source, error) {
		p := c.Src.Pos
		w := c.Src.Env.World()
		x, z := int(math.Floor(p.X)), int(math.Floor(p.Z))
		if !w.Loaded(x, z) {
			return nil, fail("argument.pos.unloaded")
		}
		h, ok := w.(HeightSampler)
		if !ok {
			return nil, fail("argument.pos.unloaded")
		}
		y := float64(h.Height(c.Arg("heightmap").(string), x, z))
		return c.Src.with(func(n *Source) { n.Pos = Vec3{X: p.X, Y: y, Z: p.Z} }), nil
	})
	registerMod("execute positioned as <targets>", forkMod(func(c *Ctx) ([]*Source, error) {
		es, err := c.OptEntities("targets")
		if err != nil {
			return nil, err
		}
		var out []*Source
		for _, e := range es {
			e := e
			out = append(out, c.Src.with(func(n *Source) { n.Pos = e.Pos() })...)
		}
		return out, nil
	}))
	registerMod("execute rotated <rot>", func(c *Ctx) ([]*Source, error) {
		yaw, pitch := c.Coords("rot").Rotation(c.Src)
		return c.Src.with(func(n *Source) { n.Yaw, n.Pitch = yaw, pitch }), nil
	})
	registerMod("execute rotated as <targets>", forkMod(func(c *Ctx) ([]*Source, error) {
		es, err := c.OptEntities("targets")
		if err != nil {
			return nil, err
		}
		var out []*Source
		for _, e := range es {
			e := e
			out = append(out, c.Src.with(func(n *Source) { n.Yaw, n.Pitch = e.Rot() })...)
		}
		return out, nil
	}))
	registerMod("execute facing <pos>", func(c *Ctx) ([]*Source, error) {
		p := c.Vec3("pos")
		return c.Src.with(func(n *Source) { lookSrc(n, p) }), nil
	})
	registerMod("execute facing entity <targets> <anchor>", forkMod(func(c *Ctx) ([]*Source, error) {
		es, err := c.OptEntities("targets")
		if err != nil {
			return nil, err
		}
		anchor := c.Arg("anchor").(int)
		var out []*Source
		for _, e := range es {
			e := e
			out = append(out, c.Src.with(func(n *Source) {
				p := e.Pos()
				if anchor == 1 {
					p.Y += e.EyeHeight()
				}
				lookSrc(n, p)
			})...)
		}
		return out, nil
	}))
	registerMod("execute align <axes>", func(c *Ctx) ([]*Source, error) {
		axes := c.Str("axes")
		return c.Src.with(func(n *Source) {
			for _, a := range axes {
				switch a {
				case 'x':
					n.Pos.X = math.Floor(n.Pos.X)
				case 'y':
					n.Pos.Y = math.Floor(n.Pos.Y)
				case 'z':
					n.Pos.Z = math.Floor(n.Pos.Z)
				}
			}
		}), nil
	})
	registerMod("execute anchored <anchor>", func(c *Ctx) ([]*Source, error) {
		a := c.Arg("anchor").(int)
		return c.Src.with(func(n *Source) { n.Anchor = a }), nil
	})
	registerMod("execute in <dimension>", func(c *Ctx) ([]*Source, error) {
		d := c.Str("dimension")
		return c.Src.with(func(n *Source) { n.Dim = d }), nil
	})
	// 関係のあるエンティティ(モブがまだないので、そこから先へ進む実行元は出ない)
	for _, rel := range []string{"owner", "leasher", "target", "attacker", "vehicle", "controller", "origin", "passengers"} {
		registerMod("execute on "+rel, forkMod(func(c *Ctx) ([]*Source, error) { return nil, nil }))
	}

	// --- store ---
	storeScore := func(result bool) Modifier {
		return func(c *Ctx) ([]*Source, error) {
			hs, err := c.holders("targets", true)
			if err != nil {
				return nil, err
			}
			o, err := c.objective("objective")
			if err != nil {
				return nil, err
			}
			sb := c.Src.Env.Scoreboard()
			for _, h := range hs { // バニラはここでスコアを作る(0 のまま残ることがある)
				if _, ok := sb.Get(h, o.Name); !ok {
					sb.Set(h, o.Name, 0)
				}
			}
			return c.Src.with(func(n *Source) {
				old := n.Callback
				n.Callback = func(ok bool, res int) {
					v := res
					if !result {
						v = 0
						if ok {
							v = 1
						}
					}
					for _, h := range hs {
						sb.Set(h, o.Name, int32(v))
					}
					if old != nil {
						old(ok, res)
					}
				}
			}), nil
		}
	}
	registerMod("execute store result score <targets> <objective>", storeScore(true))
	registerMod("execute store success score <targets> <objective>", storeScore(false))

	// store (result|success) (entity|block|storage) <target> <path> (int|float|short|long|double|byte) <scale>
	// 木では 6 種の型と <scale> が 1 つの節に畳まれているので、種類は通ったリテラルから読む。
	registerMod("execute store success storage <target> <path> byte <scale>", func(c *Ctx) ([]*Source, error) {
		var lits []string
		for _, p := range c.nodes {
			if p.node.Kind == 1 {
				lits = append(lits, p.node.Name)
			}
		}
		// execute store <result|success> <kind> <type>
		if len(lits) < 5 {
			return nil, fail("command.unknown.command")
		}
		result := lits[2] == "result"
		k, typ := lits[3], lits[4]
		a, err := dataAccess(c, k, "target")
		if err != nil {
			return nil, err
		}
		p := nbtPathArg(c, "path")
		scale := c.Double("scale")
		return c.Src.with(func(n *Source) {
			old := n.Callback
			n.Callback = func(ok bool, res int) {
				v := res
				if !result {
					v = 0
					if ok {
						v = 1
					}
				}
				// 失敗(CommandSyntaxException)は握りつぶされる
				root := toNode(a.get())
				d := float64(v) * scale
				var t any
				switch typ {
				case "byte":
					t = int8(javaD2I(d))
				case "short":
					t = int16(javaD2I(d))
				case "int":
					t = int32(javaD2I(d))
				case "long":
					t = javaD2L(d)
				case "float":
					t = float32(d)
				default:
					t = d
				}
				if _, err := p.Set(root, &nbtNode{val: t}); err == nil {
					_ = a.set(root.value().(map[string]any))
				}
				if old != nil {
					old(ok, res)
				}
			}
		}), nil
	})

	// --- if / unless ---
	for _, neg := range []bool{false, true} {
		neg := neg
		pre := "execute if "
		if neg {
			pre = "execute unless "
		}
		type cond struct {
			path  string
			count func(c *Ctx) (int, error) // 数えるもの(entity / blocks)
			test  func(c *Ctx) (bool, error)
		}
		conds := []cond{
			{path: "block <pos> <block>", test: condBlock},
			{path: "loaded <pos>", test: condLoaded},
			{path: "biome <pos> <biome>", test: condBiome},
			{path: "dimension <dimension>", test: func(c *Ctx) (bool, error) { return c.Src.Dim == c.Str("dimension"), nil }},
			{path: "score <target> <targetObjective> = <source> <sourceObjective>", test: condScore("=")},
			{path: "score <target> <targetObjective> < <source> <sourceObjective>", test: condScore("<")},
			{path: "score <target> <targetObjective> <= <source> <sourceObjective>", test: condScore("<=")},
			{path: "score <target> <targetObjective> > <source> <sourceObjective>", test: condScore(">")},
			{path: "score <target> <targetObjective> >= <source> <sourceObjective>", test: condScore(">=")},
			{path: "score <target> <targetObjective> matches <range>", test: condScoreRange},
			{path: "predicate <predicate>", test: func(c *Ctx) (bool, error) {
				return c.Src.Env.TestPredicate(plainText(c.Arg("predicate")), c.Src.Entity), nil
			}},
			{path: "entity <entities>", count: func(c *Ctx) (int, error) {
				es, err := c.OptEntities("entities")
				return len(es), err
			}},
			{path: "data block <source> <path>", count: condData("block")},
			{path: "data entity <source> <path>", count: condData("entity")},
			{path: "data storage <source> <path>", count: condData("storage")},
			{path: "stopwatch <id> <range>", test: condStopwatch},
			{path: "items entity <source> <slots> <item_predicate>", count: condItems("entity", true)},
			{path: "items block <source> <slots> <item_predicate>", count: condItems("block", true)},
			{path: "slots entity <source> <slots>", count: condItems("entity", false)},
			{path: "slots block <source> <slots>", count: condItems("block", false)},
			{path: "blocks <start> <end> <destination> all", count: condBlocks(false)},
			{path: "blocks <start> <end> <destination> masked", count: condBlocks(true)},
		}
		for _, cd := range conds {
			cd := cd
			path := pre + cd.path
			if cd.count != nil {
				registerMod(path, func(c *Ctx) ([]*Source, error) {
					n, err := cd.count(c)
					if err != nil {
						return nil, err
					}
					if (n > 0) == !neg {
						return []*Source{c.Src}, nil
					}
					return nil, nil
				})
				register(path, func(c *Ctx) (int, error) {
					n, err := cd.count(c)
					if err != nil {
						return 0, err
					}
					if !neg {
						if n > 0 {
							c.Src.SendSuccess(translate("commands.execute.conditional.pass_count", n), false)
							return n, nil
						}
						return 0, fail("commands.execute.conditional.fail")
					}
					if n == 0 {
						c.Src.SendSuccess(translate("commands.execute.conditional.pass"), false)
						return 1, nil
					}
					return 0, fail("commands.execute.conditional.fail_count", n)
				})
				continue
			}
			registerMod(path, func(c *Ctx) ([]*Source, error) {
				ok, err := cd.test(c)
				if err != nil {
					return nil, err
				}
				if ok == !neg {
					return []*Source{c.Src}, nil
				}
				return nil, nil
			})
			register(path, func(c *Ctx) (int, error) {
				ok, err := cd.test(c)
				if err != nil {
					return 0, err
				}
				if ok == !neg {
					c.Src.SendSuccess(translate("commands.execute.conditional.pass"), false)
					return 1, nil
				}
				return 0, fail("commands.execute.conditional.fail")
			})
		}
	}
}

func condLoaded(c *Ctx) (bool, error) {
	p := c.BlockPos("pos")
	return c.Src.Env.World().Loaded(p[0], p[2]), nil
}

func blockMatches(b *BlockArg, state int32) bool {
	if b.Tag != "" {
		return tagContains("minecraft:block", b.Tag, blockstate.States[state].Block)
	}
	st := &blockstate.States[state]
	if st.Block != b.Name {
		return false
	}
	for k, v := range b.Props {
		if st.Props[k] != v {
			return false
		}
	}
	return true
}

func condBlock(c *Ctx) (bool, error) {
	p := c.BlockPos("pos")
	w := c.Src.Env.World()
	if !w.Loaded(p[0], p[2]) {
		return false, fail("argument.pos.unloaded")
	}
	st, ok := w.BlockState(p[0], p[1], p[2])
	if !ok {
		return false, nil
	}
	return blockMatches(c.Arg("block").(*BlockArg), st), nil
}

func condScoreVals(c *Ctx) (a, b int32, ok bool, err error) {
	ts, err := c.holders("target", false)
	if err != nil {
		return
	}
	if len(ts) != 1 {
		err = fail("argument.entity.toomany")
		return
	}
	to, err := c.objective("targetObjective")
	if err != nil {
		return
	}
	ss, err := c.holders("source", false)
	if err != nil {
		return
	}
	if len(ss) != 1 {
		err = fail("argument.entity.toomany")
		return
	}
	so, err := c.objective("sourceObjective")
	if err != nil {
		return
	}
	sb := c.Src.Env.Scoreboard()
	a, ok1 := sb.Get(ts[0], to.Name)
	b, ok2 := sb.Get(ss[0], so.Name)
	return a, b, ok1 && ok2, nil
}

func condScore(op string) func(c *Ctx) (bool, error) {
	return func(c *Ctx) (bool, error) {
		a, b, ok, err := condScoreVals(c)
		if err != nil || !ok {
			return false, err
		}
		switch op {
		case "=":
			return a == b, nil
		case "<":
			return a < b, nil
		case "<=":
			return a <= b, nil
		case ">":
			return a > b, nil
		}
		return a >= b, nil
	}
}

func condScoreRange(c *Ctx) (bool, error) {
	ts, err := c.holders("target", false)
	if err != nil {
		return false, err
	}
	if len(ts) != 1 {
		return false, fail("argument.entity.toomany")
	}
	o, err := c.objective("targetObjective")
	if err != nil {
		return false, err
	}
	v, ok := c.Src.Env.Scoreboard().Get(ts[0], o.Name)
	if !ok {
		return false, nil
	}
	r := c.Arg("range").(*floatRange)
	return r.matches(float64(v)), nil
}

func condBlocks(masked bool) func(c *Ctx) (int, error) {
	return func(c *Ctx) (int, error) {
		a, b, d := c.BlockPos("start"), c.BlockPos("end"), c.BlockPos("destination")
		lo := [3]int{min(a[0], b[0]), min(a[1], b[1]), min(a[2], b[2])}
		hi := [3]int{max(a[0], b[0]), max(a[1], b[1]), max(a[2], b[2])}
		size := (hi[0] - lo[0] + 1) * (hi[1] - lo[1] + 1) * (hi[2] - lo[2] + 1)
		limit := int(c.Src.Env.Rules().Int("max_block_modifications"))
		if size > limit {
			return 0, fail("commands.execute.blocks.toobig", limit, size)
		}
		w := c.Src.Env.World()
		off := [3]int{d[0] - lo[0], d[1] - lo[1], d[2] - lo[2]}
		n := 0
		for x := lo[0]; x <= hi[0]; x++ {
			for y := lo[1]; y <= hi[1]; y++ {
				for z := lo[2]; z <= hi[2]; z++ {
					s1, ok1 := w.BlockState(x, y, z)
					s2, ok2 := w.BlockState(x+off[0], y+off[1], z+off[2])
					if !ok1 || !ok2 {
						return 0, fail("argument.pos.unloaded")
					}
					if masked && blockstate.States[s1].Air {
						continue
					}
					if s1 != s2 {
						return 0, nil
					}
					n++
				}
			}
		}
		return n, nil
	}
}

// HeightSampler は高さ地図の高さ(Heightmap.Types の名前: world_surface など。最上の該当ブロックの y+1、なければ世界の底)。
type HeightSampler interface {
	Height(kind string, x, z int) int
}

// BiomeSampler は BiomeManager.getBiome(ブロック座標のバイオーム)。
type BiomeSampler interface {
	BiomeAt(x, y, z int) string
}

// condBiome は execute if biome(位置は読み込み済みのブロック座標、バイオームは id かタグ)。
func condBiome(c *Ctx) (bool, error) {
	p := c.BlockPos("pos")
	w := c.Src.Env.World()
	if !w.Loaded(p[0], p[2]) {
		return false, fail("argument.pos.unloaded")
	}
	if !w.InWorld(p[0], p[1], p[2]) {
		return false, fail("argument.pos.outofworld")
	}
	bs, ok := w.(BiomeSampler)
	if !ok {
		return false, nil
	}
	b := bs.BiomeAt(p[0], p[1], p[2])
	arg := c.Arg("biome").(*ResourceArg)
	if !arg.Tag {
		return b == arg.ID, nil
	}
	for _, m := range biomeTagMembers(arg.ID) {
		if m == b {
			return true, nil
		}
	}
	return false, nil
}

// condData は execute if data(NbtPath.countMatching、見つからなければ 0)。
func condData(kind string) func(c *Ctx) (int, error) {
	return func(c *Ctx) (int, error) {
		a, err := dataAccess(c, kind, "source")
		if err != nil {
			return 0, err
		}
		tags, err := nbtPathArg(c, "path").Get(toNode(a.get()))
		if err != nil {
			return 0, nil
		}
		return len(tags), nil
	}
}

// condStopwatch は checkStopwatch(ストップウォッチの経過秒が範囲に入るか)。
func condStopwatch(c *Ctx) (bool, error) {
	id := c.Str("id")
	stopwatchMu.Lock()
	start, ok := stopwatches[id]
	stopwatchMu.Unlock()
	if !ok {
		return false, fail("commands.stopwatch.does_not_exist", id)
	}
	return c.Arg("range").(*floatRange).matches(float64(nowMillis()-start) / 1000.0), nil
}

// condItems は countItems(条件に合うスタックの数の合計)/ countSlots(スロットの数)。
// アイテム述語のコンポーネント条件は未対応(アイテムかタグだけ見る)。
func condItems(kind string, items bool) func(c *Ctx) (int, error) {
	return func(c *Ctx) (int, error) {
		acc, err := c.itemAccessor(kind, "source")
		if err != nil {
			return 0, err
		}
		groups, err := acc.slotsFor(c.Arg("slots").(*SlotSrc), c.Src.Env, false)
		if err != nil {
			return 0, err
		}
		n := 0
		pred, _ := c.Arg("item_predicate").(*ItemArg)
		for _, g := range groups {
			for _, sl := range g {
				if !items {
					n++
					continue
				}
				st := sl.Get()
				if stEmpty(st) {
					if pred != nil && pred.Any {
						continue
					}
					continue
				}
				if pred.matches(itemIDOf(st)) {
					cnt, _ := st["count"].(int32)
					n += int(cnt)
				}
			}
		}
		return n, nil
	}
}

package command

import (
	"reflect"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/loot"
)

// /loot(LootCommand を javap で確認して移植)。
// 出力先 give・insert・spawn・replace entity|block と、元 loot・kill・mine・fish の組み合わせ。
// 元のテーブルの評価は LootProvider(サーバー側)。

// LootProvider はルートテーブルの評価と、アイテム実体の生成。アイテムは NBT の形({id, count, components})。
type LootProvider interface {
	// BlockLoot は LootContextParamSets.BLOCK でそのブロックのテーブルを引く。table が空ならテーブルなし。
	BlockLoot(x, y, z int, tool map[string]any, self Entity) (table, block string, items []map[string]any, err error)
	// EntityLoot は LootContextParamSets.ENTITY(魔法ダメージで倒した扱い。src は攻撃者になる)。table が空ならテーブルなし。
	EntityLoot(e Entity, src Entity) (table string, items []map[string]any, err error)
	// TableLoot は chest・fishing のパラメータセットで評価する。
	TableLoot(table, kind string, pos Vec3, tool map[string]any, self Entity) ([]map[string]any, error)
	// DropItem はアイテム実体を出す(ItemEntity + setDefaultPickUpDelay + addFreshEntity)。
	DropItem(pos Vec3, st map[string]any)
	// GiveItem は Inventory.add(全部入ったら true)。
	GiveItem(p Player, st map[string]any) bool
}

func lootProvider(c *Ctx) (LootProvider, error) {
	if lp, ok := c.Src.Env.World().(LootProvider); ok {
		return lp, nil
	}
	c.Src.Env.Unimplemented("loot")
	return nil, &SyntaxError{Key: "command.failed", Cursor: -1}
}

type lootResult struct {
	items []map[string]any
	table string // 結果の文面に出すテーブル(kill・mine のとき)
}

func (c *Ctx) handItem(slot string) (map[string]any, error) {
	e, err := c.SelfEntity()
	if err != nil {
		return nil, err
	}
	h, ok := e.(SlotHost)
	if !ok {
		return nil, fail("commands.drop.no_held_items", e.DisplayName())
	}
	n := 98
	if slot == "offhand" {
		n = 99
	}
	acc := h.SlotAt(n)
	if acc == nil {
		return nil, fail("commands.drop.no_held_items", e.DisplayName())
	}
	return acc.Get(), nil
}

// lootTableID は loot_table 引数(ID。インラインは未対応)。
func (c *Ctx) lootTableID() (string, error) {
	v := c.Arg("loot_table")
	if s, ok := v.(string); ok {
		return s, nil
	}
	c.Src.Env.Unimplemented("loot inline table")
	return "", &SyntaxError{Key: "command.failed", Cursor: -1}
}

func (c *Ctx) lootBlockPos(name string) ([3]int, error) {
	p := c.BlockPos(name)
	w := c.Src.Env.World()
	if !w.Loaded(p[0], p[2]) {
		return p, fail("argument.pos.unloaded")
	}
	if !w.InWorld(p[0], p[1], p[2]) {
		return p, fail("argument.pos.outofworld")
	}
	return p, nil
}

func blockNameMsg(id string) Msg {
	return Msg{"translate": "block.minecraft." + id[len("minecraft:"):]}
}

func init() {
	type srcFn func(c *Ctx, tool func() (map[string]any, error)) (*lootResult, error)
	toolOpts := []struct {
		suffix string
		get    func(c *Ctx) (map[string]any, error)
	}{
		{"", func(c *Ctx) (map[string]any, error) { return nil, nil }},
		{" <tool>", func(c *Ctx) (map[string]any, error) { return itemStackFromArg(c.Arg("tool").(*ItemArg), 1) }},
		{" mainhand", func(c *Ctx) (map[string]any, error) { return c.handItem("mainhand") }},
		{" offhand", func(c *Ctx) (map[string]any, error) { return c.handItem("offhand") }},
	}
	type source struct {
		path string
		run  func(c *Ctx, tool map[string]any) (*lootResult, error)
		tool bool
	}
	var sources []source
	sources = append(sources,
		source{"loot <loot_table>", func(c *Ctx, _ map[string]any) (*lootResult, error) {
			id, err := c.lootTableID()
			if err != nil {
				return nil, err
			}
			lp, err := lootProvider(c)
			if err != nil {
				return nil, err
			}
			items, err := lp.TableLoot(id, "chest", c.Src.Pos, nil, c.Src.Entity)
			return &lootResult{items: items}, err
		}, false},
		source{"kill <target>", func(c *Ctx, _ map[string]any) (*lootResult, error) {
			e, err := c.Entity("target")
			if err != nil {
				return nil, err
			}
			lp, err := lootProvider(c)
			if err != nil {
				return nil, err
			}
			table, items, err := lp.EntityLoot(e, c.Src.Entity)
			if err != nil {
				return nil, err
			}
			if table == "" {
				return nil, fail("commands.drop.no_loot_table.entity", e.DisplayName())
			}
			return &lootResult{items: items, table: table}, nil
		}, false})
	for _, t := range toolOpts {
		t := t
		sources = append(sources,
			source{"mine <pos>" + t.suffix, func(c *Ctx, _ map[string]any) (*lootResult, error) {
				p, err := c.lootBlockPos("pos")
				if err != nil {
					return nil, err
				}
				tool, err := t.get(c)
				if err != nil {
					return nil, err
				}
				lp, err := lootProvider(c)
				if err != nil {
					return nil, err
				}
				table, block, items, err := lp.BlockLoot(p[0], p[1], p[2], tool, c.Src.Entity)
				if err != nil {
					return nil, err
				}
				if table == "" {
					return nil, fail("commands.drop.no_loot_table.block", blockNameMsg(block))
				}
				return &lootResult{items: items, table: table}, nil
			}, true},
			source{"fish <loot_table> <pos>" + t.suffix, func(c *Ctx, _ map[string]any) (*lootResult, error) {
				id, err := c.lootTableID()
				if err != nil {
					return nil, err
				}
				p, err := c.lootBlockPos("pos")
				if err != nil {
					return nil, err
				}
				tool, err := t.get(c)
				if err != nil {
					return nil, err
				}
				lp, err := lootProvider(c)
				if err != nil {
					return nil, err
				}
				items, err := lp.TableLoot(id, "fishing", Vec3{float64(p[0]) + 0.5, float64(p[1]) + 0.5, float64(p[2]) + 0.5}, tool, c.Src.Entity)
				return &lootResult{items: items}, err
			}, true})
	}

	// 出力先。dest は (ctx, items, tracker) を実行する。
	type dest struct {
		path string
		run  func(c *Ctx, items []map[string]any, tr *respTracker) error
	}
	entityReplace := func(c *Ctx, slot, count int, items []map[string]any, tr *respTracker) error {
		es, err := c.Entities("entities")
		if err != nil {
			return err
		}
		for _, e := range es {
			h, _ := e.(SlotHost)
			for i := 0; i < count; i++ {
				it := emptyStack()
				if i < len(items) {
					it = items[i]
				}
				if h == nil {
					continue
				}
				if acc := h.SlotAt(slot + i); acc != nil && acc.Set(nilIfEmpty(it)) {
					tr.track(it, 1)
				}
			}
		}
		return nil
	}
	blockReplace := func(c *Ctx, slot, count int, items []map[string]any, tr *respTracker) error {
		p, err := c.lootBlockPos("targetPos")
		if err != nil {
			return err
		}
		cs, _ := c.Src.Env.World().(ContainerSlots)
		if cs == nil {
			return fail("commands.item.target.not_a_container", int32(p[0]), int32(p[1]), int32(p[2]))
		}
		_, isCont := cs.ContainerSlotAt(p[0], p[1], p[2], 0)
		if !isCont {
			return fail("commands.item.target.not_a_container", int32(p[0]), int32(p[1]), int32(p[2]))
		}
		if first, _ := cs.ContainerSlotAt(p[0], p[1], p[2], slot); first == nil || slot < 0 {
			return fail("commands.item.target.no_such_slot", int32(slot))
		}
		for i := 0; i < count; i++ {
			it := emptyStack()
			if i < len(items) {
				it = items[i]
			}
			if acc, _ := cs.ContainerSlotAt(p[0], p[1], p[2], slot+i); acc != nil && canPlace(c, p, slot+i) {
				acc.Set(nilIfEmpty(it))
				tr.track(it, 1)
			}
		}
		return nil
	}
	dests := []dest{
		{"loot give <players>", func(c *Ctx, items []map[string]any, tr *respTracker) error {
			ps, err := c.Players("players")
			if err != nil {
				return err
			}
			lp, err := lootProvider(c)
			if err != nil {
				return err
			}
			for _, it := range items {
				for _, p := range ps {
					if lp.GiveItem(p, stCopy(it)) {
						tr.track(it, 1)
					}
				}
			}
			return nil
		}},
		{"loot insert <targetPos>", func(c *Ctx, items []map[string]any, tr *respTracker) error {
			p, err := c.lootBlockPos("targetPos")
			if err != nil {
				return err
			}
			cs, _ := c.Src.Env.World().(ContainerSlots)
			isCont := false
			if cs != nil {
				_, isCont = cs.ContainerSlotAt(p[0], p[1], p[2], 0)
			}
			if !isCont {
				return fail("commands.item.target.not_a_container", int32(p[0]), int32(p[1]), int32(p[2]))
			}
			for _, it := range items {
				if distributeToContainer(c, cs, p, stCopy(it)) {
					tr.track(it, 1)
				}
			}
			return nil
		}},
		{"loot spawn <targetPos>", func(c *Ctx, items []map[string]any, tr *respTracker) error {
			pos := c.Vec3("targetPos")
			lp, err := lootProvider(c)
			if err != nil {
				return err
			}
			for _, it := range items {
				lp.DropItem(pos, stCopy(it))
				tr.track(it, 1)
			}
			return nil
		}},
	}
	for _, d := range dests {
		d := d
		for _, s := range sources {
			s := s
			register(d.path+" "+s.path, func(c *Ctx) (int, error) { return runLoot(c, s.run, d.run) })
		}
	}
	for _, kind := range []string{"entity <entities>", "block <targetPos>"} {
		kind := kind
		for _, withCount := range []bool{false, true} {
			withCount := withCount
			base := "loot replace " + kind + " <slot>"
			if withCount {
				base += " <count>"
			}
			run := func(c *Ctx, items []map[string]any, tr *respTracker) error {
				slot := c.Arg("slot").(int)
				count := 1
				if withCount {
					count = c.Int("count")
				}
				if kind[0] == 'e' {
					return entityReplace(c, slot, count, items, tr)
				}
				return blockReplace(c, slot, count, items, tr)
			}
			for _, s := range sources {
				s := s
				register(base+" "+s.path, func(c *Ctx) (int, error) { return runLoot(c, s.run, run) })
			}
		}
	}
}

func emptyStack() map[string]any { return map[string]any{"id": "minecraft:air", "count": int32(0)} }

func canPlace(c *Ctx, p [3]int, slot int) bool { return !isFurnaceResult(c, p, slot) }

func isFurnaceResult(c *Ctx, p [3]int, slot int) bool {
	if slot != 2 {
		return false
	}
	if bt, ok := c.Src.Env.World().(interface{ BlockEntityKind(x, y, z int) string }); ok {
		switch bt.BlockEntityKind(p[0], p[1], p[2]) {
		case "minecraft:furnace", "minecraft:smoker", "minecraft:blast_furnace":
			return true
		}
	}
	return false
}

func distributeToContainer(c *Ctx, cs ContainerSlots, p [3]int, st map[string]any) bool {
	changed := false
	for i := 0; !stEmpty(st); i++ {
		acc, _ := cs.ContainerSlotAt(p[0], p[1], p[2], i)
		if acc == nil {
			break
		}
		cur := acc.Get()
		if !canPlace(c, p, i) {
			continue
		}
		if stEmpty(cur) {
			acc.Set(st)
			st["count"] = int32(0)
			changed = true
			break
		}
		cn, _ := st["count"].(int32)
		if cn <= int32(maxStack(itemIDOf(st))) && sameStack(st, cur) {
			curN, _ := cur["count"].(int32)
			space := int32(maxStack(itemIDOf(cur))) - curN
			mv := min(cn, space)
			st["count"] = cn - mv
			cur["count"] = curN + mv
			acc.Set(cur)
			changed = true
		}
	}
	return changed
}

func sameStack(a, b map[string]any) bool {
	if a["id"] != b["id"] {
		return false
	}
	ac, _ := a["components"].(map[string]any)
	bc, _ := b["components"].(map[string]any)
	return nbtEqualMaps(ac, bc)
}

func nbtEqualMaps(a, b map[string]any) bool {
	return reflect.DeepEqual(a, b)
}

// runLoot は LootCommand: まず元を評価し(エラーはここで出る)、出力先に渡し、結果を送る。
func runLoot(c *Ctx, src func(*Ctx, map[string]any) (*lootResult, error), dst func(*Ctx, []map[string]any, *respTracker) error) (int, error) {
	res, err := src(c, nil)
	if err != nil {
		return 0, err
	}
	tr := &respTracker{}
	if err := dst(c, res.items, tr); err != nil {
		return 0, err
	}
	var m Msg
	if res.table != "" {
		tbl := text(res.table)
		if tr.nonZeroCount == 1 {
			it := tr.onlyNonZero.(map[string]any)
			n, _ := it["count"].(int32)
			m = translate("commands.drop.success.single_with_table", n, stackDisplay(it), tbl)
		} else {
			m = translate("commands.drop.success.multiple_with_table", int32(tr.nonZeroCount), tbl)
		}
	} else if tr.nonZeroCount == 1 {
		it := tr.onlyNonZero.(map[string]any)
		n, _ := it["count"].(int32)
		m = translate("commands.drop.success.single", n, stackDisplay(it))
	} else {
		m = translate("commands.drop.success.multiple", int32(tr.nonZeroCount))
	}
	c.Src.SendSuccess(m, false)
	return tr.total, nil
}

var _ = loot.HasAnyTable

func nilIfEmpty(m map[string]any) map[string]any {
	if stEmpty(m) {
		return nil
	}
	return stCopy(m)
}

// Failed は「command.failed」のエラー(サーバー側が内部エラーを返すとき用)。
func Failed() error { return &SyntaxError{Key: "command.failed", Cursor: -1} }

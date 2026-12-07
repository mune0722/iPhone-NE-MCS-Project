package command

import (
	"strconv"
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

// /item(ItemCommands / ItemAccessor / EntityItemAccessor / BlockItemAccessor / CommandResponseTracker /
// SlotRanges / SlotSourceArgument / SlotCollection / ItemProvider を javap で確認して移植)。
// スロットの番号はバニラの SlotRanges のとおり(weapon.mainhand=98、armor.head=103、enderchest.N=200+N など)。
// アイテムは NBT の形({id, count, components}。空は nil)で受け渡す。

// SlotAccess は SlotAccess(取得と設定。設定できなければ false)。
type SlotAccess struct {
	Get func() map[string]any
	Set func(map[string]any) bool
}

// SlotHost はスロットを持つエンティティ(SlotProvider)。無いスロットは nil。
type SlotHost interface {
	SlotAt(n int) *SlotAccess
}

// ContainerSlots はブロックのコンテナ(world.Container)のスロット。コンテナでなければ isContainer=false。
// コンテナでスロットが範囲外なら (nil, true)。
type ContainerSlots interface {
	ContainerSlotAt(x, y, z, n int) (acc *SlotAccess, isContainer bool)
}

// SlotSrc は SlotSourceArgument.Result(名前つきのスロット範囲。インラインの定義は未対応)。
type SlotSrc struct {
	Name  string
	Slots []int
}

var slotRanges = map[string][]int{}

func init() {
	add := func(name string, slots ...int) { slotRanges[name] = slots }
	rng := func(prefix string, base, n int) {
		var all []int
		for i := 0; i < n; i++ {
			add(prefix+strconv.Itoa(i), base+i)
			all = append(all, base+i)
		}
		add(prefix+"*", all...)
	}
	add("contents", 0)
	rng("container.", 0, 54)
	rng("hotbar.", 0, 9)
	rng("inventory.", 9, 27)
	rng("enderchest.", 200, 27)
	rng("mob.inventory.", 300, 8)
	rng("horse.", 500, 15)
	add("weapon", 98)
	add("weapon.mainhand", 98)
	add("weapon.offhand", 99)
	add("weapon.*", 98, 99)
	add("armor.head", 103)
	add("armor.chest", 102)
	add("armor.legs", 101)
	add("armor.feet", 100)
	add("armor.body", 105)
	add("armor.*", 103, 102, 101, 100, 105)
	add("saddle", 106)
	add("horse.chest", 499)
	add("player.cursor", 499)
	rng("player.crafting.", 500, 4)
}

// parseSlotSource は SlotSourceArgument.parse(名前なら SlotRanges.tryRead、そうでなければ ResourceOrIdArgument)。
// 組み込みの slot_source は無いので、id はすべて argument.resource_or_id.no_such_element。
func parseSlotSource(r *Reader) (any, *SyntaxError) {
	start := r.Pos
	for r.CanRead() && r.Peek() != ' ' {
		r.Skip()
	}
	if sl, ok := slotRanges[r.In[start:r.Pos]]; ok {
		return &SlotSrc{Name: r.In[start:r.Pos], Slots: sl}, nil
	}
	r.Pos = start
	if r.CanRead() && (r.Peek() == '{' || r.Peek() == '[') {
		// インラインの slot_source は未対応(スロットなし扱い)
		if _, err := parseSNBTValue(r); err != nil {
			return nil, err
		}
		return &SlotSrc{}, nil
	}
	id, err := readResourceLocation(r)
	if err != nil {
		return nil, err
	}
	return nil, r.Err("argument.resource_or_id.no_such_element", id, "minecraft:slot_source")
}

// --- スタック(NBT の形) ---

func stEmpty(m map[string]any) bool {
	if m == nil {
		return true
	}
	id, _ := m["id"].(string)
	n, _ := m["count"].(int32)
	return id == "" || id == "minecraft:air" || n <= 0
}

func stCopy(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	return deepCopyMap(m)
}

// stackName は ItemStack.toString(「数 アイテム名」)。
func stackToString(m map[string]any) string {
	n, _ := m["count"].(int32)
	id, _ := m["id"].(string)
	return strconv.Itoa(int(n)) + " " + id
}

// stackDisplay は ItemStack.getDisplayName(角かっこ・ホバーで show_item)。
func stackDisplay(m map[string]any) Msg {
	id, _ := m["id"].(string)
	name := strings.TrimPrefix(id, "minecraft:")
	key := "item.minecraft." + name
	if _, ok := vanillaBlock(id); ok {
		key = "block.minecraft." + name
	}
	hover := Msg{"action": "show_item", "id": id}
	if n, _ := m["count"].(int32); n != 1 && n > 0 {
		hover["count"] = n
	}
	var inner any = Msg{"translate": key}
	if c, ok := m["components"].(map[string]any); ok && len(c) > 0 {
		hover["components"] = deepCopyMap(c)
		if cn, ok := c["minecraft:custom_name"]; ok {
			inner = Msg{"text": "", "italic": int8(1), "extra": []any{cn}}
			_ = inner
		}
	}
	return Msg{"translate": "chat.square_brackets", "color": "white", "hover_event": hover,
		"with": []any{Msg{"text": "", "extra": []any{inner}}}}
}

func vanillaBlock(id string) (int32, bool) { return vanillaRegistry("minecraft:block", id) }

func vanillaRegistry(reg, id string) (int32, bool) {
	n, ok := vanilla.Registries[reg][id]
	return n, ok
}

// --- ItemProvider(ArrayItemProvider / Cycled / FallbackItemProvider) ---

type itemProvider struct {
	items    []map[string]any
	pos      int
	cycle    bool
	fallback map[string]any // nil でなければ orElseProvide(EMPTY)
	hasFB    bool
	usingFB  bool
}

func (p *itemProvider) restart() { p.pos = 0; p.usingFB = false }
func (p *itemProvider) hasNext() bool {
	if p.hasFB {
		return true
	}
	if p.cycle {
		return len(p.items) > 0
	}
	return p.pos < len(p.items)
}
func (p *itemProvider) next() map[string]any {
	if p.hasFB {
		if !p.usingFB {
			if p.pos < len(p.items) {
				v := p.items[p.pos]
				p.pos++
				return stCopy(v)
			}
			p.usingFB = true
		}
		return stCopy(p.fallback)
	}
	if p.cycle {
		v := p.items[p.pos%len(p.items)]
		p.pos++
		return stCopy(v)
	}
	v := p.items[p.pos]
	p.pos++
	return stCopy(v)
}

// --- アクセサ(EntityItemAccessor / BlockItemAccessor) ---

type itemAccessor struct {
	entities []Entity
	block    bool
	pos      [3]int
}

type respTracker struct {
	total        int
	elementCount int
	nonZeroCount int
	onlyNonZero  any
}

func (t *respTracker) track(e any, v int) {
	t.total += v
	t.elementCount++
	if v != 0 {
		t.nonZeroCount++
		if t.nonZeroCount == 1 {
			t.onlyNonZero = e
		} else {
			t.onlyNonZero = nil
		}
	}
}

// slotsOf はスロットの集まり(SlotCollection)。
func (a *itemAccessor) slotsFor(src *SlotSrc, env Env, isTarget bool) ([][]*SlotAccess, error) {
	var out [][]*SlotAccess
	if a.block {
		cs, _ := env.World().(ContainerSlots)
		var list []*SlotAccess
		isCont := false
		if cs != nil {
			for _, n := range src.Slots {
				acc, ok := cs.ContainerSlotAt(a.pos[0], a.pos[1], a.pos[2], n)
				if !ok {
					break
				}
				isCont = true
				if acc != nil {
					list = append(list, acc)
				}
			}
			if len(src.Slots) == 0 {
				_, isCont = cs.ContainerSlotAt(a.pos[0], a.pos[1], a.pos[2], 0)
			}
		}
		if !isCont {
			key := "commands.item.source.not_a_container"
			if isTarget {
				key = "commands.item.target.not_a_container"
			}
			return nil, fail(key, int32(a.pos[0]), int32(a.pos[1]), int32(a.pos[2]))
		}
		return [][]*SlotAccess{list}, nil
	}
	for _, e := range a.entities {
		var list []*SlotAccess
		if h, ok := e.(SlotHost); ok {
			for _, n := range src.Slots {
				if acc := h.SlotAt(n); acc != nil {
					list = append(list, acc)
				}
			}
		}
		out = append(out, list)
	}
	return out, nil
}

func (c *Ctx) itemAccessor(kind, arg string) (*itemAccessor, error) {
	if kind == "entity" {
		es, err := c.Entities(arg)
		if err != nil {
			return nil, err
		}
		return &itemAccessor{entities: es}, nil
	}
	p := c.BlockPos(arg)
	w := c.Src.Env.World()
	if !w.Loaded(p[0], p[2]) {
		return nil, fail("argument.pos.unloaded")
	}
	if !w.InWorld(p[0], p[1], p[2]) {
		return nil, fail("argument.pos.outofworld")
	}
	return &itemAccessor{block: true, pos: p}, nil
}

// targets は対象ごとの (要素, スロット)。
func (a *itemAccessor) elements() []any {
	if a.block {
		return []any{a.pos}
	}
	out := make([]any, len(a.entities))
	for i, e := range a.entities {
		out[i] = e
	}
	return out
}

func noSlotErr(res *SlotSrc, target bool) error {
	base := "commands.item.source."
	if target {
		base = "commands.item.target."
	}
	if res.Name != "" {
		return fail(base+"no_such_slot", res.Name)
	}
	return fail(base + "no_such_slot.unnamed")
}

// setItems は ItemCommands.setItems。selector は常に「どのスロットでも」(追跡つき)。
func (c *Ctx) setItems(acc *itemAccessor, res *SlotSrc, prov *itemProvider, known map[string]any) (int, error) {
	groups, err := acc.slotsFor(res, c.Src.Env, true)
	if err != nil {
		return 0, err
	}
	selected := 0
	tr := &respTracker{}
	elems := acc.elements()
	for i, grp := range groups {
		prov.restart()
		n := 0
		for _, sl := range grp {
			if !prov.hasNext() {
				break
			}
			selected++
			if sl.Set(prov.next()) {
				n++
			}
		}
		tr.track(elems[i], n)
	}
	if selected == 0 {
		return 0, noSlotErr(res, true)
	}
	return acc.replaceSuccess(c.Src, tr, known)
}

func (a *itemAccessor) replaceSuccess(src *Source, tr *respTracker, known map[string]any) (int, error) {
	if tr.nonZeroCount == 0 {
		if known != nil {
			return 0, fail("commands.item.target.failed.known_item", stackToString(known))
		}
		return 0, fail("commands.item.target.failed")
	}
	total := int32(tr.total)
	if a.block {
		if tr.nonZeroCount == 1 {
			p := tr.onlyNonZero.([3]int)
			if known != nil {
				src.SendSuccess(translate("commands.item.block.replace.success.known_item", total, int32(p[0]), int32(p[1]), int32(p[2]), stackDisplay(known)), true)
			} else {
				src.SendSuccess(translate("commands.item.block.replace.success", total, int32(p[0]), int32(p[1]), int32(p[2])), true)
			}
		} else {
			src.SendSuccess(Msg{"text": ""}, true)
		}
		return tr.total, nil
	}
	if tr.nonZeroCount == 1 {
		e := tr.onlyNonZero.(Entity)
		if known != nil {
			src.SendSuccess(translate("commands.item.entity.replace.success.single.known_item", total, e.DisplayName(), stackDisplay(known)), true)
		} else {
			src.SendSuccess(translate("commands.item.entity.replace.success.single", total, e.DisplayName()), true)
		}
	} else if known != nil {
		src.SendSuccess(translate("commands.item.entity.replace.success.multiple.known_item", int32(tr.nonZeroCount), stackDisplay(known)), true)
	} else {
		src.SendSuccess(translate("commands.item.entity.replace.success.multiple", int32(tr.nonZeroCount)), true)
	}
	return tr.total, nil
}

func (a *itemAccessor) modifySuccess(src *Source, tr *respTracker) (int, error) {
	if tr.nonZeroCount == 0 {
		return 0, fail("commands.item.target.failed")
	}
	total := int32(tr.total)
	if a.block {
		if tr.nonZeroCount == 1 {
			p := tr.onlyNonZero.([3]int)
			src.SendSuccess(translate("commands.item.block.modify.success", total, int32(p[0]), int32(p[1]), int32(p[2])), true)
		} else {
			src.SendSuccess(Msg{"text": ""}, true)
		}
		return tr.total, nil
	}
	if tr.nonZeroCount == 1 {
		src.SendSuccess(translate("commands.item.entity.modify.success.single", total, tr.onlyNonZero.(Entity).DisplayName()), true)
	} else {
		src.SendSuccess(translate("commands.item.entity.modify.success.multiple", int32(tr.nonZeroCount)), true)
	}
	return tr.total, nil
}

// getItems は ItemCommands.getItems(元のスロットの中身の複製。空きも含む)。
func (c *Ctx) getItems(acc *itemAccessor, res *SlotSrc, mod any) ([]map[string]any, error) {
	groups, err := acc.slotsFor(res, c.Src.Env, false)
	if err != nil {
		return nil, err
	}
	var out []map[string]any
	for _, g := range groups {
		for _, sl := range g {
			out = append(out, stCopy(sl.Get()))
		}
	}
	if mod != nil {
		for i := range out {
			m, err := c.applyModifier(mod, out[i])
			if err != nil {
				return nil, err
			}
			out[i] = m
		}
	}
	if len(out) == 0 {
		return nil, noSlotErr(res, false)
	}
	return out, nil
}

func (c *Ctx) modifyItems(acc *itemAccessor, res *SlotSrc, mod any) (int, error) {
	groups, err := acc.slotsFor(res, c.Src.Env, true)
	if err != nil {
		return 0, err
	}
	selected := 0
	tr := &respTracker{}
	elems := acc.elements()
	for i, grp := range groups {
		updated := 0
		for _, sl := range grp {
			cur := sl.Get()
			if stEmpty(cur) {
				continue
			}
			selected++
			nm, err := c.applyModifier(mod, stCopy(cur))
			if err != nil {
				return 0, err
			}
			if sl.Set(nm) {
				updated++
			}
		}
		tr.track(elems[i], updated)
	}
	if selected == 0 {
		return 0, noSlotErr(res, true)
	}
	return acc.modifySuccess(c.Src, tr)
}

// applyModifier はアイテム修飾子(LootItemFunction)をかける。組み込みの修飾子は無いので、id は存在しない。
// インラインの関数は set_count(定数)だけ対応。
func (c *Ctx) applyModifier(mod any, st map[string]any) (map[string]any, error) {
	switch m := mod.(type) {
	case string:
		return nil, fail("argument.resource_or_id.no_such_element", m, "minecraft:item_modifier")
	case map[string]any:
		fn, _ := m["function"].(string)
		if fn == "set_count" {
			fn = "minecraft:set_count"
		}
		if fn == "minecraft:set_count" {
			if v, ok := numVal(m["count"]); ok {
				if stEmpty(st) {
					return st, nil
				}
				cur, _ := st["count"].(int32)
				add, _ := m["add"].(int8)
				if add != 0 {
					v += float64(cur)
				}
				mx := float64(MaxStack(itemIDOf(st)))
				n := int32(v)
				if float64(n) > mx {
					n = int32(mx)
				}
				st["count"] = n
				return st, nil
			}
		}
	}
	c.Src.Env.Unimplemented("item modifier")
	return nil, &SyntaxError{Key: "command.failed", Cursor: -1}
}

func numVal(v any) (float64, bool) {
	switch x := v.(type) {
	case int32:
		return float64(x), true
	case int8:
		return float64(x), true
	case int16:
		return float64(x), true
	case int64:
		return float64(x), true
	case float32:
		return float64(x), true
	case float64:
		return x, true
	}
	return 0, false
}

func itemIDOf(st map[string]any) int32 {
	id, _ := st["id"].(string)
	n, _ := vanillaRegistry("minecraft:item", id)
	return n
}

// itemStackFromArg は ItemInput.createItemStack(count)。
func itemStackFromArg(it *ItemArg, count int) (map[string]any, error) {
	mx := int(maxStack(it.ID))
	if count > mx {
		return nil, fail("arguments.item.overstacked", it.Name, int32(mx))
	}
	st := map[string]any{"id": it.Name, "count": int32(count)}
	comps := map[string]any{}
	for k, v := range it.Components {
		if v != nil {
			comps[k] = v
		}
	}
	if len(comps) > 0 {
		st["components"] = comps
	}
	return st, nil
}

func init() {
	for _, mode := range []string{"replace", "fill", "override"} {
		mode := mode
		mk := func(c *Ctx, tk string) (*itemAccessor, *SlotSrc, error) {
			acc, err := c.itemAccessor(tk, "target")
			if err != nil {
				return nil, nil, err
			}
			return acc, c.Arg("slots").(*SlotSrc), nil
		}
		provider := func(items []map[string]any) *itemProvider {
			switch mode {
			case "fill":
				return &itemProvider{items: items, cycle: true}
			case "override":
				return &itemProvider{items: items, hasFB: true}
			}
			return &itemProvider{items: items}
		}
		for _, tk := range []string{"entity", "block"} {
			tk := tk
			with := func(c *Ctx, count int) (int, error) {
				acc, res, err := mk(c, tk)
				if err != nil {
					return 0, err
				}
				st, err := itemStackFromArg(c.Arg("item").(*ItemArg), count)
				if err != nil {
					return 0, err
				}
				return c.setItems(acc, res, provider([]map[string]any{st}), st)
			}
			base := "item " + mode + " " + tk + " <target> <slots> "
			register(base+"with <item>", func(c *Ctx) (int, error) { return with(c, 1) })
			register(base+"with <item> <count>", func(c *Ctx) (int, error) { return with(c, c.Int("count")) })
			for _, sk := range []string{"entity", "block"} {
				sk := sk
				from := func(c *Ctx, mod any) (int, error) {
					acc, res, err := mk(c, tk)
					if err != nil {
						return 0, err
					}
					src, err := c.itemAccessor(sk, "source")
					if err != nil {
						return 0, err
					}
					items, err := c.getItems(src, c.Arg("sourceSlots").(*SlotSrc), mod)
					if err != nil {
						return 0, err
					}
					return c.setItems(acc, res, provider(items), nil)
				}
				fb := base + "from " + sk + " <source> <sourceSlots>"
				register(fb, func(c *Ctx) (int, error) { return from(c, nil) })
				register(fb+" <modifier>", func(c *Ctx) (int, error) { return from(c, c.Arg("modifier")) })
			}
		}
	}
	for _, tk := range []string{"entity", "block"} {
		tk := tk
		register("item modify "+tk+" <target> <slots> <modifier>", func(c *Ctx) (int, error) {
			acc, err := c.itemAccessor(tk, "target")
			if err != nil {
				return 0, err
			}
			return c.modifyItems(acc, c.Arg("slots").(*SlotSrc), c.Arg("modifier"))
		})
	}
}

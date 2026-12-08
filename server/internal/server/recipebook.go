package server

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"sort"
	"strings"
	"sync"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

// レシピブック(ServerRecipeBook)。表示データ(RecipeDisplayEntry)は jar のレシピから
// tools/gen_recipe_displays.py で生成した recipes.json.gz を使う。
// 対応: 作業台の有形・無形、かまど系、石切り台。特殊・鍛冶・変換などは表示なし(ID は存在)。

//go:embed recipes.json.gz
var recipesGZ []byte

var (
	pRecipeBookAdd      = vanilla.Packet("play", "clientbound", "recipe_book_add")
	pRecipeBookRemove   = vanilla.Packet("play", "clientbound", "recipe_book_remove")
	pRecipeBookSettings = vanilla.Packet("play", "clientbound", "recipe_book_settings")
)

type recipeDef struct {
	ID  string     `json:"id"`
	T   string     `json:"t"`
	G   string     `json:"g"`
	N   bool       `json:"n"`
	R   []any      `json:"r"`
	W   int        `json:"w"`
	H   int        `json:"h"`
	I   [][]string `json:"i"`
	C   int32      `json:"c"`
	CK  int32      `json:"ck"`
	XP  float32    `json:"xp"`
	did int32      // 表示 ID(表示なしは -1)
	grp int32      // グループ ID(なしは -1)
}

type recipeTable struct {
	list []*recipeDef
	byID map[string]*recipeDef
}

var (
	recipeOnce sync.Once
	recipeTbl  *recipeTable
)

func recipes() *recipeTable {
	recipeOnce.Do(func() {
		zr, err := gzip.NewReader(bytes.NewReader(recipesGZ))
		t := &recipeTable{byID: map[string]*recipeDef{}}
		recipeTbl = t
		if err != nil {
			return
		}
		var l []*recipeDef
		if json.NewDecoder(zr).Decode(&l) != nil {
			return
		}
		groups := map[string]int32{}
		var next int32
		for _, d := range l {
			d.did, d.grp = -1, -1
			if d.T != "other" {
				d.did = next
				next++
				if d.G != "" {
					g, ok := groups[d.G]
					if !ok {
						g = int32(len(groups))
						groups[d.G] = g
					}
					d.grp = g
				}
			}
			t.list = append(t.list, d)
			t.byID[d.ID] = d
		}
	})
	return recipeTbl
}

// RecipeIDs は全レシピ ID(昇順)。
func (c cmdPlayer) RecipeIDs() []string {
	var out []string
	for _, d := range recipes().list {
		out = append(out, d.ID)
	}
	sort.Strings(out)
	return out
}

func (c cmdPlayer) RecipeExists(id string) bool { return recipes().byID[id] != nil }

func (c cmdPlayer) GiveRecipes(ids []string) int { return c.p.s.awardRecipes(c.p, ids) }

func (c cmdPlayer) TakeRecipes(ids []string) int { return c.p.s.takeRecipes(c.p, ids) }

// recipeBook はプレイヤーごとの既知レシピ。
type recipeBook struct {
	known     map[string]bool
	highlight map[string]bool
	settings  [8]bool // crafting, furnace, blast, smoker の (open, filtering)
}

func (b *recipeBook) init() {
	if b.known == nil {
		b.known = map[string]bool{}
		b.highlight = map[string]bool{}
	}
}

var settingKeys = [8]string{"isGuiOpen", "isFilteringCraftable", "isFurnaceGuiOpen", "isFurnaceFilteringCraftable",
	"isBlastingFurnaceGuiOpen", "isBlastingFurnaceFilteringCraftable", "isSmokerGuiOpen", "isSmokerFilteringCraftable"}

func (b *recipeBook) nbt() map[string]any {
	ids := func(m map[string]bool) []any {
		var s []string
		for k := range m {
			s = append(s, k)
		}
		sort.Strings(s)
		out := []any{}
		for _, k := range s {
			out = append(out, k)
		}
		return out
	}
	m := map[string]any{"recipes": ids(b.known), "toBeDisplayed": ids(b.highlight)}
	for i, k := range settingKeys {
		m[k] = boolByte(b.settings[i])
	}
	return m
}

func (b *recipeBook) load(m map[string]any) {
	b.init()
	t := recipes()
	for _, v := range asList(m["recipes"]) {
		if s, ok := v.(string); ok && t.byID[s] != nil {
			b.known[s] = true
		}
	}
	for _, v := range asList(m["toBeDisplayed"]) {
		if s, ok := v.(string); ok && b.known[s] {
			b.highlight[s] = true
		}
	}
	for i, k := range settingKeys {
		if v, ok := m[k].(int8); ok {
			b.settings[i] = v != 0
		}
	}
}

func asList(v any) []any {
	l, _ := v.([]any)
	return l
}

func writeItemID(pk *proto.W, id string) { pk.VarInt(item.ID(id)) }

// 材料の SlotDisplay(Ingredient.display): 1 つなら item/tag、複数なら composite。
func writeSlotIngredient(pk *proto.W, opts []string) {
	if len(opts) == 1 {
		writeSlotOne(pk, opts[0])
		return
	}
	pk.VarInt(10)
	pk.VarInt(int32(len(opts)))
	for _, o := range opts {
		writeSlotOne(pk, o)
	}
}

func writeSlotOne(pk *proto.W, o string) {
	if strings.HasPrefix(o, "#") {
		pk.VarInt(6)
		pk.String(o[1:])
		return
	}
	pk.VarInt(4)
	writeItemID(pk, o)
}

func writeSlotItem(pk *proto.W, id string) {
	pk.VarInt(4)
	writeItemID(pk, id)
}

func writeSlotResult(pk *proto.W, r []any) {
	pk.VarInt(5) // item_stack
	cnt := int32(1)
	if f, ok := r[1].(float64); ok {
		cnt = int32(f)
	}
	pk.VarInt(cnt)
	writeItemID(pk, r[0].(string))
	pk.VarInt(0)
	pk.VarInt(0)
}

func writeSlotOrEmpty(pk *proto.W, opts []string) {
	if opts == nil {
		pk.VarInt(0)
		return
	}
	writeSlotIngredient(pk, opts)
}

func (d *recipeDef) writeEntry(pk *proto.W, flags int8) {
	pk.VarInt(d.did)
	switch d.T {
	case "crafting_shapeless":
		pk.VarInt(0)
		pk.VarInt(int32(len(d.I)))
		for _, g := range d.I {
			writeSlotIngredient(pk, g)
		}
		writeSlotResult(pk, d.R)
		writeSlotItem(pk, "minecraft:crafting_table")
	case "crafting_shaped":
		pk.VarInt(1)
		pk.VarInt(int32(d.W))
		pk.VarInt(int32(d.H))
		pk.VarInt(int32(len(d.I)))
		for _, g := range d.I {
			writeSlotOrEmpty(pk, g)
		}
		writeSlotResult(pk, d.R)
		writeSlotItem(pk, "minecraft:crafting_table")
	case "smelting", "blasting", "smoking", "campfire_cooking":
		pk.VarInt(2)
		writeSlotIngredient(pk, d.I[0])
		pk.VarInt(1) // any_fuel
		writeSlotResult(pk, d.R)
		st := map[string]string{"smelting": "furnace", "blasting": "blast_furnace", "smoking": "smoker", "campfire_cooking": "campfire"}[d.T]
		writeSlotItem(pk, "minecraft:"+st)
		pk.VarInt(d.CK)
		pk.F32(d.XP)
	case "stonecutting":
		pk.VarInt(3)
		writeSlotIngredient(pk, d.I[0])
		writeSlotResult(pk, d.R)
		writeSlotItem(pk, "minecraft:stonecutter")
	}
	pk.VarInt(d.grp + 1) // OptionalInt
	pk.VarInt(d.C)
	// craftingRequirements: Optional<List<Ingredient>>
	pk.Bool(true)
	var reqs [][]string
	for _, g := range d.I {
		if g != nil {
			reqs = append(reqs, g)
		}
	}
	pk.VarInt(int32(len(reqs)))
	for _, g := range reqs {
		if len(g) == 1 && strings.HasPrefix(g[0], "#") {
			pk.VarInt(0)
			pk.String(g[0][1:])
			continue
		}
		var items []string
		for _, o := range g {
			if !strings.HasPrefix(o, "#") {
				items = append(items, o)
			}
		}
		pk.VarInt(int32(len(items)) + 1)
		for _, o := range items {
			writeItemID(pk, o)
		}
	}
	pk.I8(flags)
}

func entryFlags(d *recipeDef, notify, highlight bool) int8 {
	var f int8
	if notify && d.N {
		f |= 1
	}
	if highlight {
		f |= 2
	}
	return f
}

// sendInitialRecipeBook は ServerRecipeBook.sendInitialRecipeBook(設定、既知レシピの置き換え)。
func (s *Server) sendInitialRecipeBook(p *Player) {
	p.recipes.init()
	pk := proto.NewPacket(pRecipeBookSettings)
	for _, b := range p.recipes.settings {
		pk.Bool(b)
	}
	p.send(pk.Frame())
	var ids []string
	for id := range p.recipes.known {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var ds []*recipeDef
	for _, id := range ids {
		if d := recipes().byID[id]; d.did >= 0 {
			ds = append(ds, d)
		}
	}
	add := proto.NewPacket(pRecipeBookAdd)
	add.VarInt(int32(len(ds)))
	for _, d := range ds {
		d.writeEntry(add, entryFlags(d, false, p.recipes.highlight[d.ID]))
	}
	add.Bool(true)
	p.send(add.Frame())
}

// awardRecipes は ServerPlayer.awardRecipesByKey: 新しく覚えた分の表示エントリ数を返す。
func (s *Server) awardRecipes(p *Player, ids []string) int {
	p.recipes.init()
	t := recipes()
	var ds []*recipeDef
	var fresh []string
	n := 0
	for _, id := range ids {
		d := t.byID[id]
		if d == nil || p.recipes.known[id] {
			continue
		}
		p.recipes.known[id] = true
		fresh = append(fresh, id)
		if d.did >= 0 {
			p.recipes.highlight[id] = true
			ds = append(ds, d)
			n++
		}
	}
	if len(ds) > 0 {
		add := proto.NewPacket(pRecipeBookAdd)
		add.VarInt(int32(len(ds)))
		for _, d := range ds {
			d.writeEntry(add, entryFlags(d, true, true))
		}
		add.Bool(false)
		p.send(add.Frame())
	}
	for _, id := range fresh {
		s.triggerRecipeUnlocked(p, id)
	}
	return n
}

// takeRecipes は ServerPlayer.resetRecipes 相当(忘れさせる)。
func (s *Server) takeRecipes(p *Player, ids []string) int {
	p.recipes.init()
	t := recipes()
	var ds []*recipeDef
	for _, id := range ids {
		d := t.byID[id]
		if d == nil || !p.recipes.known[id] {
			continue
		}
		delete(p.recipes.known, id)
		delete(p.recipes.highlight, id)
		if d.did >= 0 {
			ds = append(ds, d)
		}
	}
	if len(ds) > 0 {
		rm := proto.NewPacket(pRecipeBookRemove)
		rm.VarInt(int32(len(ds)))
		for _, d := range ds {
			rm.VarInt(d.did)
		}
		p.send(rm.Frame())
	}
	return len(ds)
}

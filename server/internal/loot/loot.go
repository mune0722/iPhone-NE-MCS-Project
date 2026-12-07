// Package loot はバニラ 26.3 のルートテーブル(ブロックを壊したときのドロップ)の評価器。
// テーブルは tools/gen_loot.py でバニラのデータ生成器の出力から作った data.json.gz に埋め込んである。
// 乱数の使い方(呼ぶ順番と回数)もバニラと同じにしてあるので、同じ乱数列なら同じドロップになる。
package loot

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	rng "github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

//go:embed data.json.gz
var raw []byte

type data struct {
	Blocks     map[string]map[string]any `json:"blocks"`
	Predicates map[string]any            `json:"predicates"`
	ItemTags   map[string][]string       `json:"item_tags"`
	BlockTags  map[string][]string       `json:"block_tags"`
}

var d data

func init() {
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		panic(err)
	}
	if err := json.NewDecoder(zr).Decode(&d); err != nil {
		panic(err)
	}
}

// Stack はドロップした1スタック。Props はブロックの状態を持ち越す関数(copy_state)の結果。
type Stack struct {
	Item  string
	Count int
	Props map[string]string
	// Comp は関数が付けたデータコンポーネント("minecraft:enchantments" など、NBT の形)。
	Comp map[string]any
}

// Tool は壊すのに使った道具。
type Tool struct {
	Item     string
	Enchants map[string]int // 例 "minecraft:fortune": 3
}

func (t *Tool) level(ench string) int {
	if t == nil {
		return 0
	}
	return t.Enchants[ench]
}

// Context は1回のドロップ計算に必要なもの(バニラの LootParams と LootContext)。
type Context struct {
	Rand      rng.Source
	Block     string            // 壊したブロックの名前(minecraft:stone)
	Props     map[string]string // その状態のプロパティ
	Tool      *Tool             // nil なら道具のパラメータなし(素手は空の Tool を渡す)
	HasEntity bool              // 壊した主体(プレイヤー)がいるか(this_entity)
	Explosion *float32          // 爆発の半径(爆発で壊れたとき)
	// Entity は生き物が倒れたときのルートテーブル用(nil ならブロック用)
	Entity *EntityCtx
	// BlockAt は壊したブロックからの相対位置のブロック(location_check 用)
	BlockAt func(dx, dy, dz int) (block string, props map[string]string)
}

// HasTable はそのブロックにルートテーブルがあるか。
func HasTable(block string) bool {
	_, ok := d.Blocks["minecraft:blocks/"+strings.TrimPrefix(block, "minecraft:")]
	return ok
}

// SequenceName はそのブロックのルートテーブルの乱数列の名前。
func SequenceName(block string) string {
	return "minecraft:blocks/" + strings.TrimPrefix(block, "minecraft:")
}

// Drops は block を壊したときのドロップ(バニラの Block.getDrops)。ルートテーブルがなければ空。
func Drops(ctx *Context) ([]Stack, error) {
	t, ok := d.Blocks[SequenceName(ctx.Block)]
	if !ok {
		return nil, nil
	}
	e := &eval{ctx: ctx}
	return e.table(t), e.err
}

// table は 1 つのテーブルを評価する(プールごとに条件・修飾子・ロール)。
func (e *eval) table(t map[string]any) []Stack {
	var out []Stack
	pools, _ := t["pools"].([]any)
	tableFns := fnList(t["modifier"])
	for _, p := range pools {
		pm := p.(map[string]any)
		if c, ok := pm["condition"]; ok && !e.cond(c) {
			continue
		}
		poolFns := fnList(pm["modifier"])
		sink := func(s Stack) {
			s = e.applyAll(poolFns, s)
			s = e.applyAll(tableFns, s)
			if s.Count <= 0 {
				return
			}
			for s.Count > 64 { // 最大スタック数(64)で分ける
				c := s
				c.Count = 64
				out = append(out, c)
				s.Count -= 64
			}
			out = append(out, s)
		}
		rolls := e.intOf(pm["rolls"])
		for i := 0; i < rolls; i++ {
			e.addRandomItem(pm["entries"], sink)
		}
		if e.err != nil {
			return nil
		}
	}
	return out
}

type eval struct {
	ctx *Context
	err error
}

func (e *eval) fail(format string, a ...any) {
	if e.err == nil {
		e.err = fmt.Errorf(format, a...)
	}
}

// --- 数の提供 ---

func (e *eval) floatOf(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case map[string]any:
		switch typ(n) {
		case "constant":
			return e.floatOf(n["value"])
		case "uniform":
			lo, hi := e.floatOf(n["min"]), e.floatOf(n["max"])
			return lo + float64(e.ctx.Rand.NextFloat())*(hi-lo)
		}
	}
	e.fail("未対応の数の提供: %v", v)
	return 0
}

func (e *eval) intOf(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case map[string]any:
		switch typ(n) {
		case "constant":
			return e.intOf(n["value"])
		case "uniform": // Mth.nextInt(random, min, max)
			lo, hi := e.intOf(n["min"]), e.intOf(n["max"])
			if lo >= hi {
				return lo
			}
			return int(e.ctx.Rand.NextIntN(int32(hi-lo+1))) + lo
		case "binomial":
			cnt, p := e.intOf(n["n"]), float32(e.floatOf(n["p"]))
			r := 0
			for i := 0; i < cnt; i++ {
				if e.ctx.Rand.NextFloat() < p {
					r++
				}
			}
			return r
		}
	}
	e.fail("未対応の整数の提供: %v", v)
	return 0
}

func typ(m map[string]any) string {
	s, _ := m["type"].(string)
	return strings.TrimPrefix(s, "minecraft:")
}

// --- 条件 ---

func (e *eval) cond(c any) bool {
	if s, ok := c.(string); ok { // 参照(predicate/ のファイル)
		p, ok := d.Predicates[s]
		if !ok {
			e.fail("知らない条件の参照: %s", s)
			return false
		}
		return e.cond(p)
	}
	m, ok := c.(map[string]any)
	if !ok {
		e.fail("条件の形が不明: %v", c)
		return false
	}
	if e.ctx.Entity != nil {
		if r, ok := e.condEntity(m); ok {
			return r
		}
	}
	switch typ(m) {
	case "all_of":
		for _, t := range m["terms"].([]any) {
			if !e.cond(t) {
				return false
			}
		}
		return true
	case "any_of":
		for _, t := range m["terms"].([]any) {
			if e.cond(t) {
				return true
			}
		}
		return false
	case "inverted":
		return !e.cond(m["term"])
	case "survives_explosion":
		if r := e.ctx.Explosion; r != nil {
			return e.ctx.Rand.NextFloat() <= 1/(*r)
		}
		return true
	case "match_block":
		return e.matchBlock(m, e.ctx.Block, e.ctx.Props)
	case "match_tool":
		return e.matchTool(m["predicate"].(map[string]any))
	case "table_bonus":
		ch := m["chances"].([]any)
		lv := e.ctx.Tool.level(m["enchantment"].(string))
		return e.ctx.Rand.NextFloat() < float32(ch[min(lv, len(ch)-1)].(float64))
	case "random_chance":
		return e.ctx.Rand.NextFloat() < float32(e.floatOf(m["chance"]))
	case "location_check":
		pr, _ := m["predicate"].(map[string]any)
		b, _ := pr["block"].(map[string]any)
		if e.ctx.BlockAt == nil {
			e.fail("location_check に BlockAt がない")
			return false
		}
		name, props := e.ctx.BlockAt(int(num(m["offsetX"])), int(num(m["offsetY"])), int(num(m["offsetZ"])))
		return e.matchBlock(b, name, props)
	case "entity_properties":
		if m["entity"] != "this" {
			e.fail("未対応の entity_properties: %v", m["entity"])
			return false
		}
		if !e.ctx.HasEntity {
			return false // EntityPredicate.matches(null) は false
		}
		if len(m["predicate"].(map[string]any)) != 0 {
			e.fail("未対応の entity_properties の predicate")
		}
		return true
	}
	e.fail("未対応の条件: %s", typ(m))
	return false
}

func num(v any) float64 { f, _ := v.(float64); return f }

func asList(v any) []string {
	switch x := v.(type) {
	case string:
		return []string{x}
	case []any:
		var out []string
		for _, i := range x {
			out = append(out, i.(string))
		}
		return out
	}
	return nil
}

func (e *eval) matchBlock(m map[string]any, name string, props map[string]string) bool {
	if bl, ok := m["blocks"]; ok {
		hit := false
		for _, b := range asList(bl) {
			if strings.HasPrefix(b, "#") {
				e.fail("未対応のブロックタグ: %s", b)
			}
			if b == name {
				hit = true
			}
		}
		if !hit {
			return false
		}
	}
	if st, ok := m["state"].(map[string]any); ok {
		for k, v := range st {
			got, has := props[k]
			if !has {
				return false
			}
			switch w := v.(type) {
			case string:
				if got != w {
					return false
				}
			case map[string]any:
				var g int
				fmt.Sscanf(got, "%d", &g)
				if lo, ok := w["min"]; ok && float64(g) < num(lo) {
					return false
				}
				if hi, ok := w["max"]; ok && float64(g) > num(hi) {
					return false
				}
			default:
				e.fail("未対応のブロック状態の条件: %v", v)
			}
		}
	}
	return true
}

func (e *eval) matchTool(p map[string]any) bool {
	t := e.ctx.Tool
	if t == nil {
		return false
	}
	if it, ok := p["items"]; ok {
		hit := false
		for _, n := range asList(it) {
			if e.itemIn(n, t.Item) {
				hit = true
			}
		}
		if !hit {
			return false
		}
	}
	if pp, ok := p["predicates"].(map[string]any); ok {
		for k, v := range pp {
			if k != "minecraft:enchantments" {
				e.fail("未対応の道具の条件: %s", k)
				return false
			}
			for _, en := range v.([]any) {
				em := en.(map[string]any)
				lv := 0
				for _, name := range asList(em["enchantments"]) {
					lv = max(lv, t.level(name))
				}
				if lv == 0 {
					return false
				}
				if lo, ok := em["levels"].(map[string]any); ok {
					if float64(lv) < num(lo["min"]) {
						return false
					}
				}
			}
		}
	}
	return true
}

func (e *eval) itemIn(pat, item string) bool {
	if !strings.HasPrefix(pat, "#") {
		return pat == item
	}
	return InItemTag(pat[1:], item)
}

// InItemTag はアイテムがアイテムタグ(minecraft:axes など)に入っているか。
func InItemTag(tag, item string) bool {
	return inTag(d.ItemTags, tag, item, 0)
}

func inTag(tags map[string][]string, tag, name string, depth int) bool {
	if depth > 8 {
		return false
	}
	for _, v := range tags[tag] {
		if strings.HasPrefix(v, "#") {
			if inTag(tags, v[1:], name, depth+1) {
				return true
			}
		} else if v == name {
			return true
		}
	}
	return false
}

// --- 関数 ---

func fnList(v any) []map[string]any {
	switch x := v.(type) {
	case nil:
		return nil
	case map[string]any:
		return []map[string]any{x}
	case []any:
		var out []map[string]any
		for _, i := range x {
			out = append(out, i.(map[string]any))
		}
		return out
	}
	return nil
}

func (e *eval) applyAll(fns []map[string]any, s Stack) Stack {
	for _, f := range fns {
		s = e.apply(f, s)
	}
	return s
}

func (e *eval) apply(f map[string]any, s Stack) Stack {
	if c, ok := f["condition"]; ok && !e.cond(c) {
		return s
	}
	if e.ctx.Entity != nil {
		if r, ok := e.applyEntity(f, s); ok {
			return r
		}
	}
	switch typ(f) {
	case "set_count":
		base := 0
		if a, _ := f["add"].(bool); a {
			base = s.Count
		}
		s.Count = base + e.intOf(f["count"])
	case "explosion_decay":
		if r := e.ctx.Explosion; r != nil {
			chance := 1 / (*r)
			n := 0
			for i := 0; i < s.Count; i++ {
				if e.ctx.Rand.NextFloat() <= chance {
					n++
				}
			}
			s.Count = n
		}
	case "apply_bonus":
		if e.ctx.Tool == nil {
			break
		}
		lv := e.ctx.Tool.level(f["enchantment"].(string))
		par, _ := f["parameters"].(map[string]any)
		switch strings.TrimPrefix(f["formula"].(string), "minecraft:") {
		case "ore_drops":
			if lv > 0 {
				i := int(e.ctx.Rand.NextIntN(int32(lv+2))) - 1
				if i < 0 {
					i = 0
				}
				s.Count *= i + 1
			}
		case "uniform_bonus_count":
			s.Count += int(e.ctx.Rand.NextIntN(int32(int(num(par["bonusMultiplier"]))*lv + 1)))
		case "binomial_with_bonus_count":
			p := float32(num(par["probability"]))
			for i := 0; i < lv+int(num(par["extra"])); i++ {
				if e.ctx.Rand.NextFloat() < p {
					s.Count++
				}
			}
		default:
			e.fail("未対応の apply_bonus: %v", f["formula"])
		}
	case "limit_count":
		lim, _ := f["limit"].(map[string]any)
		if lo, ok := lim["min"]; ok && float64(s.Count) < num(lo) {
			s.Count = int(num(lo))
		}
		if hi, ok := lim["max"]; ok && float64(s.Count) > num(hi) {
			s.Count = int(num(hi))
		}
	case "copy_state":
		s.Props = map[string]string{}
		for _, p := range asList(f["properties"]) {
			if v, ok := e.ctx.Props[p]; ok {
				s.Props[p] = v
			}
		}
	case "copy_components":
		// ブロックエンティティの中身はまだ持っていないので何もしない
	default:
		var ok bool
		if s, ok = e.applyMore(f, s); !ok {
			e.fail("未対応の関数: %s", typ(f))
		}
	}
	return s
}

// --- プールとエントリ ---

type leaf struct {
	weight int
	item   string
	fns    []map[string]any
	empty  bool   // dynamic / empty(アイテムを出さない)
	sub    string // loot_table(別のテーブルを呼ぶ。乱数は呼び出し側のものを使う)
}

func (e *eval) addRandomItem(entries any, sink func(Stack)) {
	var ls []leaf
	total := 0
	for _, en := range entries.([]any) {
		e.expand(en.(map[string]any), func(l leaf) {
			if l.weight > 0 {
				ls = append(ls, l)
				total += l.weight
			}
		})
	}
	if len(ls) == 0 || total == 0 {
		return
	}
	pick := ls[0]
	if len(ls) > 1 {
		j := int(e.ctx.Rand.NextIntN(int32(total)))
		for _, l := range ls {
			j -= l.weight
			if j < 0 {
				pick = l
				break
			}
		}
	}
	if pick.empty {
		return
	}
	if pick.sub != "" {
		e.runRef(pick.sub, pick.fns, sink)
		return
	}
	sink(e.applyAll(pick.fns, Stack{Item: pick.item, Count: 1}))
}

func (e *eval) expand(en map[string]any, out func(leaf)) bool {
	if c, ok := en["condition"]; ok && !e.cond(c) {
		return false
	}
	switch typ(en) {
	case "alternatives":
		for _, c := range en["children"].([]any) {
			if e.expand(c.(map[string]any), out) {
				return true
			}
		}
		return false
	case "group":
		for _, c := range en["children"].([]any) {
			e.expand(c.(map[string]any), out)
		}
		return true
	case "sequence":
		for _, c := range en["children"].([]any) {
			if !e.expand(c.(map[string]any), out) {
				return false
			}
		}
		return true
	case "loot_table":
		out(leaf{weight: max(entryWeight(en), 0), fns: fnList(en["modifier"]), sub: refName(en["value"])})
		return true
	case "item", "dynamic", "empty":
		w := 1
		if v, ok := en["weight"]; ok {
			w = int(num(v))
		}
		l := leaf{weight: w, fns: fnList(en["modifier"])}
		l.weight = max(int(math.Floor(float64(w)+num(en["quality"])*0)), 0)
		switch typ(en) {
		case "item":
			l.item, _ = en["name"].(string)
		default:
			l.empty = true
		}
		out(l)
		return true
	}
	e.fail("未対応のエントリ: %s", typ(en))
	return false
}

func entryWeight(en map[string]any) int {
	if v, ok := en["weight"]; ok {
		return int(num(v))
	}
	return 1
}

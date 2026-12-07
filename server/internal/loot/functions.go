package loot

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"math"
	"strings"
)

// tools/gen_loot_data.py が作る、エンチャントの定義・タグ・アイテムの耐久とエンチャント値。
//
//go:embed lootdata.json.gz
var rawLootData []byte

type enchDef struct {
	Weight    int      `json:"weight"`
	Max       int      `json:"max"`
	MinCost   [2]int   `json:"min_cost"`
	MaxCost   [2]int   `json:"max_cost"`
	Supported []string `json:"supported"`
	Primary   []string `json:"primary"`
	Exclusive []string `json:"exclusive"`
}

type itemInfo struct {
	Enchantable int `json:"enchantable"`
	Dmg         int `json:"dmg"`
}

var lootData struct {
	Enchantments    map[string]*enchDef  `json:"enchantments"`
	EnchantmentTags map[string][]string  `json:"enchantment_tags"`
	InstrumentTags  map[string][]string  `json:"instrument_tags"`
	Items           map[string]*itemInfo `json:"items"`
}

func init() {
	zr, err := gzip.NewReader(bytes.NewReader(rawLootData))
	if err != nil {
		panic(err)
	}
	if err := json.NewDecoder(zr).Decode(&lootData); err != nil {
		panic(err)
	}
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func (d *enchDef) minCost(lv int) int { return d.MinCost[0] + d.MinCost[1]*(lv-1) }
func (d *enchDef) maxCost(lv int) int { return d.MaxCost[0] + d.MaxCost[1]*(lv-1) }

// areCompatible は Enchantment.areCompatible。
func areCompatible(a, b string) bool {
	return a != b && !contains(lootData.Enchantments[a].Exclusive, b) && !contains(lootData.Enchantments[b].Exclusive, a)
}

// enchOptions は options(タグ "#minecraft:..." か id か id のリスト。なければレジストリの全部)を順番つきで返す。
func (e *eval) enchOptions(v any) []string {
	var out []string
	var add func(any)
	add = func(x any) {
		switch o := x.(type) {
		case string:
			if strings.HasPrefix(o, "#") {
				for _, id := range lootData.EnchantmentTags[normID(o[1:])] {
					out = append(out, id)
				}
			} else {
				out = append(out, normID(o))
			}
		case []any:
			for _, y := range o {
				add(y)
			}
		}
	}
	if v == nil {
		for id := range lootData.Enchantments {
			out = append(out, id)
		}
		sortStrings(out)
		return out
	}
	add(v)
	return out
}

func normID(s string) string {
	if !strings.Contains(s, ":") {
		return "minecraft:" + s
	}
	return s
}

func sortStrings(l []string) {
	for i := 1; i < len(l); i++ {
		for j := i; j > 0 && l[j] < l[j-1]; j-- {
			l[j], l[j-1] = l[j-1], l[j]
		}
	}
}

// enchantOnto は ItemStack.enchant(upgrade: 既にあれば高いほう)。本は stored_enchantments に入る。
func (s *Stack) enchantOnto(id string, lv int) {
	key := "minecraft:enchantments"
	if s.Item == "minecraft:enchanted_book" {
		key = "minecraft:stored_enchantments"
	}
	cp := map[string]any{}
	for k, v := range s.Comp {
		cp[k] = v
	}
	m := map[string]any{}
	if old, ok := cp[key].(map[string]any); ok {
		for k, v := range old {
			m[k] = v
		}
	}
	if cur, ok := m[id].(int32); !ok || int(cur) < lv {
		m[id] = int32(lv)
	}
	cp[key] = m
	s.Comp = cp
}

func (s *Stack) setComp(k string, v any) {
	cp := map[string]any{}
	for kk, vv := range s.Comp {
		cp[kk] = vv
	}
	cp[k] = v
	s.Comp = cp
}

type enchInst struct {
	id string
	lv int
}

// weightedPick は WeightedRandom.getRandomItem(合計→nextInt→引き算)。
func (e *eval) weightedPick(l []enchInst) (enchInst, bool) {
	total := 0
	for _, x := range l {
		total += lootData.Enchantments[x.id].Weight
	}
	if total == 0 {
		return enchInst{}, false
	}
	n := int(e.ctx.Rand.NextIntN(int32(total)))
	for _, x := range l {
		n -= lootData.Enchantments[x.id].Weight
		if n < 0 {
			return x, true
		}
	}
	return enchInst{}, false
}

// enchantWithLevels は EnchantmentHelper.enchantItem(selectEnchantment と getAvailableEnchantmentResults)。
func (e *eval) enchantWithLevels(s Stack, levels int, opts []string) Stack {
	isBook := s.Item == "minecraft:book"
	info := lootData.Items[s.Item]
	var picked []enchInst
	if info != nil && info.Enchantable > 0 {
		v := info.Enchantable
		levels += 1 + int(e.ctx.Rand.NextIntN(int32(v/4+1))) + int(e.ctx.Rand.NextIntN(int32(v/4+1)))
		f := (e.ctx.Rand.NextFloat() + e.ctx.Rand.NextFloat() - 1) * 0.15
		levels = clampInt(int(math.Floor(float64(float32(levels)+float32(levels)*f)+0.5)), 1, math.MaxInt32)
		var list []enchInst
		for _, id := range opts {
			d := lootData.Enchantments[id]
			if d == nil || !(isBook || contains(d.Primary, s.Item)) {
				continue
			}
			for lv := d.Max; lv >= 1; lv-- {
				if levels >= d.minCost(lv) && levels <= d.maxCost(lv) {
					list = append(list, enchInst{id, lv})
					break
				}
			}
		}
		if len(list) > 0 {
			if x, ok := e.weightedPick(list); ok {
				picked = append(picked, x)
			}
			for int(e.ctx.Rand.NextIntN(50)) <= levels {
				if len(picked) > 0 {
					last := picked[len(picked)-1]
					out := list[:0:0]
					for _, x := range list {
						if areCompatible(x.id, last.id) {
							out = append(out, x)
						}
					}
					list = out
				}
				if len(list) == 0 {
					break
				}
				if x, ok := e.weightedPick(list); ok {
					picked = append(picked, x)
				}
				levels /= 2
			}
		}
	}
	if isBook {
		s = Stack{Item: "minecraft:enchanted_book", Count: s.Count, Props: s.Props, Comp: s.Comp}
	}
	for _, x := range picked {
		s.enchantOnto(x.id, x.lv)
	}
	return s
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// jsonToNBT は JSON のコンポーネントの値を NBT の形にする(整数は int、小数は float)。
func jsonToNBT(v any) any {
	switch x := v.(type) {
	case float64:
		if x == math.Trunc(x) {
			return int32(x)
		}
		return float32(x)
	case bool:
		if x {
			return int8(1)
		}
		return int8(0)
	case []any:
		out := make([]any, len(x))
		for i, y := range x {
			out[i] = jsonToNBT(y)
		}
		return out
	case map[string]any:
		out := map[string]any{}
		for k, y := range x {
			out[k] = jsonToNBT(y)
		}
		return out
	}
	return v
}

var instantEffects = map[string]bool{"minecraft:instant_health": true, "minecraft:instant_damage": true, "minecraft:saturation": true}

// applyMore は applyEntity・基本の関数のほかの関数。扱えなければ ok=false。
func (e *eval) applyMore(f map[string]any, s Stack) (Stack, bool) {
	switch typ(f) {
	case "enchant_randomly":
		isBook := s.Item == "minecraft:book"
		only := true
		if b, ok := f["only_compatible"].(bool); ok {
			only = b
		}
		var cands []string
		for _, id := range e.enchOptions(f["options"]) {
			d := lootData.Enchantments[id]
			if d == nil {
				continue
			}
			if !isBook && only && !contains(d.Supported, s.Item) {
				continue
			}
			cands = append(cands, id)
		}
		if len(cands) == 0 {
			return s, true // Couldn't find a compatible enchantment
		}
		id := cands[int(e.ctx.Rand.NextIntN(int32(len(cands))))]
		d := lootData.Enchantments[id]
		lv := 1
		if d.Max > 1 { // Mth.nextInt(random, min, max)
			lv = int(e.ctx.Rand.NextIntN(int32(d.Max))) + 1
		}
		if isBook {
			s = Stack{Item: "minecraft:enchanted_book", Count: s.Count, Props: s.Props, Comp: s.Comp}
		}
		s.enchantOnto(id, lv)
		return s, true
	case "enchant_with_levels":
		lv := e.intOf(f["levels"])
		return e.enchantWithLevels(s, lv, e.enchOptions(f["options"])), true
	case "set_enchantments":
		add, _ := f["add"].(bool)
		em, _ := f["enchantments"].(map[string]any)
		keys := make([]string, 0, len(em))
		for k := range em {
			keys = append(keys, k)
		}
		sortStrings(keys)
		key := "minecraft:enchantments"
		if s.Item == "minecraft:enchanted_book" {
			key = "minecraft:stored_enchantments"
		}
		cp := map[string]any{}
		for k, v := range s.Comp {
			cp[k] = v
		}
		m := map[string]any{}
		if old, ok := cp[key].(map[string]any); ok {
			for k, v := range old {
				m[k] = v
			}
		}
		for _, k := range keys {
			lv := int32(e.intOf(em[k]))
			if cur, ok := m[normID(k)].(int32); ok && add {
				lv += cur
			}
			if lv <= 0 {
				delete(m, normID(k))
			} else {
				m[normID(k)] = lv
			}
		}
		cp[key] = m
		s.Comp = cp
		return s, true
	case "set_potion":
		id, _ := f["id"].(string)
		s.setComp("minecraft:potion_contents", map[string]any{"potion": normID(id)})
		return s, true
	case "set_damage":
		info := lootData.Items[s.Item]
		if info == nil || info.Dmg <= 0 {
			return s, true // Couldn't set damage of loot item
		}
		base := float32(0)
		if a, _ := f["add"].(bool); a {
			cur := 0
			if v, ok := s.Comp["minecraft:damage"].(int32); ok {
				cur = int(v)
			}
			base = 1 - float32(cur)/float32(info.Dmg)
		}
		x := float32(e.floatOf(f["damage"])) + base
		if x < 0 {
			x = 0
		} else if x > 1 {
			x = 1
		}
		dmg := int32(math.Floor(float64((1 - x) * float32(info.Dmg))))
		s.setComp("minecraft:damage", dmg)
		return s, true
	case "set_stew_effect":
		if s.Item != "minecraft:suspicious_stew" {
			return s, true
		}
		eff, _ := f["effects"].([]any)
		if len(eff) == 0 {
			return s, true
		}
		en := eff[int(e.ctx.Rand.NextIntN(int32(len(eff))))].(map[string]any)
		id := normID(en["type"].(string))
		dur := e.intOf(en["duration"])
		if !instantEffects[id] {
			dur *= 20
		}
		var list []any
		if old, ok := s.Comp["minecraft:suspicious_stew_effects"].([]any); ok {
			list = append(list, old...)
		}
		list = append(list, map[string]any{"id": id, "duration": int32(dur)})
		s.setComp("minecraft:suspicious_stew_effects", list)
		return s, true
	case "set_ominous_bottle_amplifier":
		s.setComp("minecraft:ominous_bottle_amplifier", int32(e.intOf(f["amplifier"])))
		return s, true
	case "set_instrument":
		tag, _ := f["options"].(string)
		l := lootData.InstrumentTags[normID(strings.TrimPrefix(tag, "#"))]
		if len(l) > 0 {
			s.setComp("minecraft:instrument", l[int(e.ctx.Rand.NextIntN(int32(len(l))))])
		}
		return s, true
	case "set_name":
		target, _ := f["target"].(string)
		key := "minecraft:custom_name"
		if target == "item_name" {
			key = "minecraft:item_name"
		}
		s.setComp(key, jsonToNBT(f["name"]))
		return s, true
	case "set_components":
		cm, _ := f["components"].(map[string]any)
		for k, v := range cm {
			s.setComp(normID(k), jsonToNBT(v))
		}
		return s, true
	case "exploration_map":
		// 構造物を探せない(位置の探索がない)ので、map_id なしの地図のまま返す。直後の filtered が捨てる。
		return s, true
	case "filtered":
		pass := true
		if flt, ok := f["item_filter"].(map[string]any); ok {
			if pr, ok := flt["predicates"].(map[string]any); ok {
				for k, v := range pr {
					if m, ok := v.(map[string]any); ok && len(m) == 0 {
						if _, has := s.Comp[normID(k)]; !has {
							pass = false
						}
					} else {
						e.fail("未対応の filtered の条件: %s", k)
					}
				}
			}
		}
		key := "on_fail"
		if pass {
			key = "on_pass"
		}
		if g, ok := f[key].(map[string]any); ok {
			return e.apply(g, s), true
		}
		return s, true
	case "discard":
		s.Count = 0
		return s, true
	}
	return s, false
}

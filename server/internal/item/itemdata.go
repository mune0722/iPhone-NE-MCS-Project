package item

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"io"
	"sort"
)

// itemdata.json.gz は tools/gen_itemdata.py でバニラのデータ生成の出力から作ったもの:
// エンチャントの定義・修理に使う材料(minecraft:repairable)・エンチャントしやすさ(minecraft:enchantable)・鍛冶台のレシピ。

//go:embed itemdata.json.gz
var itemDataRaw []byte

// EnchDef は 1 つのエンチャントの定義(Enchantment.EnchantmentDefinition の必要な部分)。
type EnchDef struct {
	Name      string
	Anvil     int32    `json:"anvil"`
	Max       int32    `json:"max"`
	Weight    int32    `json:"weight"`
	Min       [2]int32 `json:"min"`  // minCost の base, per_level_above_first
	MaxC      [2]int32 `json:"maxc"` // maxCost
	Supported []string `json:"supported"`
	Primary   []string `json:"primary"`
	Exclusive []string `json:"exclusive"`
	supported map[string]bool
	primary   map[string]bool
	exclusive map[string]bool
}

// Smithing は鍛冶台のレシピ(smithing_transform / smithing_trim)。
type Smithing struct {
	ID       string   `json:"id"`
	Type     string   `json:"type"`
	Base     []string `json:"base"`
	Template []string `json:"template"`
	Addition []string `json:"addition"`
	Result   *struct {
		ID         string         `json:"id"`
		Count      int32          `json:"count"`
		Components map[string]any `json:"components"`
	} `json:"result"`
	Pattern string `json:"pattern"`
}

var itemData struct {
	Enchantments map[string]*EnchDef `json:"enchantments"`
	Items        map[string]struct {
		Rep  []string `json:"rep"`
		Ench int32    `json:"ench"`
	} `json:"items"`
	Potions  map[string][][3]any `json:"potions"`
	Brewing  [][5]string         `json:"brewing"`
	InTable  []string            `json:"in_table"`
	Curse    []string            `json:"curse"`
	Smithing []*Smithing         `json:"smithing"`
}

var (
	enchOrder    []string
	repairSet    = map[string]map[string]bool{}
	enchValue    = map[string]int32{}
	trimMaterial = map[string]string{}
)

func init() {
	zr, err := gzip.NewReader(bytes.NewReader(itemDataRaw))
	if err != nil {
		panic(err)
	}
	b, _ := io.ReadAll(zr)
	if err := json.Unmarshal(b, &itemData); err != nil {
		panic(err)
	}
	set := func(l []string) map[string]bool {
		m := make(map[string]bool, len(l))
		for _, x := range l {
			m[x] = true
		}
		return m
	}
	for n, d := range itemData.Enchantments {
		d.Name = n
		d.supported, d.primary, d.exclusive = set(d.Supported), set(d.Primary), set(d.Exclusive)
		enchOrder = append(enchOrder, n)
	}
	sort.Strings(enchOrder)
	for n, it := range itemData.Items {
		if it.Rep != nil {
			repairSet[n] = set(it.Rep)
		}
	}
	var raw struct {
		Items map[string]struct {
			Ench *int32 `json:"ench"`
			Trim string `json:"trim"`
		} `json:"items"`
	}
	json.Unmarshal(b, &raw)
	for n, it := range raw.Items {
		if it.Ench != nil {
			enchValue[n] = *it.Ench
		}
		if it.Trim != "" {
			trimMaterial[n] = it.Trim
		}
	}
}

// Enchant はエンチャントの定義(無ければ nil)。
func Enchant(name string) *EnchDef { return itemData.Enchantments[name] }

// CanEnchant は Enchantment.canEnchant(supportedItems に含まれるか)。
func (e *EnchDef) CanEnchant(itemName string) bool { return e.supported[itemName] }

// IsPrimary は primaryItems に含まれるか(エンチャント台で選ばれる対象)。
func (e *EnchDef) IsPrimary(itemName string) bool { return e.primary[itemName] }

// Compatible は Enchantment.areCompatible(自分自身でなく、どちらの排他の集合にも相手が入っていない)。
func Compatible(a, b string) bool {
	if a == b {
		return false
	}
	return !itemData.Enchantments[a].exclusive[b] && !itemData.Enchantments[b].exclusive[a]
}

// EnchantNames は全エンチャントの名前(登録の並びではなく名前順)。
func EnchantNames() []string { return enchOrder }

// InEnchantingTable は #minecraft:in_enchanting_table に含まれるか。
func InEnchantingTable(name string) bool {
	for _, n := range itemData.InTable {
		if n == name {
			return true
		}
	}
	return false
}

// IsValidRepairItem は Repairable.isValidRepairItem(item の修理材料に material が含まれるか)。
func IsValidRepairItem(itemName, material string) bool { return repairSet[itemName][material] }

// HasRepairable は minecraft:repairable を持つか。
func HasRepairable(itemName string) bool { _, ok := repairSet[itemName]; return ok }

// Enchantable は minecraft:enchantable の値(無ければ ok=false)。
func Enchantable(itemName string) (int32, bool) { v, ok := enchValue[itemName]; return v, ok }

// SmithingRecipes は鍛冶台のレシピ。
func SmithingRecipes() []*Smithing { return itemData.Smithing }

// IsCurse は #minecraft:curse に含まれるか。
func IsCurse(name string) bool {
	for _, n := range itemData.Curse {
		if n == name {
			return true
		}
	}
	return false
}

// MinCost は Enchantment.getMinCost(level)、MaxCost は getMaxCost(level)。
func (e *EnchDef) MinCost(level int32) int32 { return e.Min[0] + e.Min[1]*(level-1) }
func (e *EnchDef) MaxCost(level int32) int32 { return e.MaxC[0] + e.MaxC[1]*(level-1) }

// InEnchantingTableList は #minecraft:in_enchanting_table の中身(タグの並び順。重みつき抽選の順序に効く)。
func InEnchantingTableList() []string { return itemData.InTable }

// TrimMaterial は minecraft:provides_trim_material(防具の飾りの素材になる物)。
func TrimMaterial(itemName string) (string, bool) { m, ok := trimMaterial[itemName]; return m, ok }

// PotionEffect はポーションの効果 1 つ(Potion.getEffects の MobEffectInstance)。
type PotionEffect struct {
	ID        string
	Duration  int32
	Amplifier int32
}

// PotionEffects は ポーション(minecraft:swiftness など)の効果(javap の Potions から)。
func PotionEffects(name string) []PotionEffect {
	var out []PotionEffect
	for _, e := range itemData.Potions[name] {
		id, _ := e[0].(string)
		d, _ := e[1].(float64)
		a, _ := e[2].(float64)
		out = append(out, PotionEffect{id, int32(d), int32(a)})
	}
	return out
}

// Brew は醸造のレシピ(入力の容器 + ポーション + 材料 → 出力の容器 + ポーション)。
type Brew struct{ In, InPotion, Reagent, Out, OutPotion string }

// BrewingRecipes は data/minecraft/recipe/brewing の全レシピ。
func BrewingRecipes() []Brew {
	out := make([]Brew, len(itemData.Brewing))
	for i, b := range itemData.Brewing {
		out[i] = Brew{b[0], b[1], b[2], b[3], b[4]}
	}
	return out
}

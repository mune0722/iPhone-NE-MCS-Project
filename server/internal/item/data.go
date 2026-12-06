package item

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"io"
	"sort"
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

// items.json.gz は tools/gen_items.py でバニラのデータから作る(性質・アイテムタグ・作業台のレシピ)。
//
//go:embed items.json.gz
var itemsGz []byte

type info struct {
	Max    int32           `json:"max"`
	Slot   string          `json:"slot"`
	Dmg    int32           `json:"dmg"`
	DPB    int32           `json:"dpb"`    // minecraft:tool の damage_per_block(道具でなければ 0)
	OCE    json.RawMessage `json:"oce"`    // consumable の on_consume_effects
	Armor  float64         `json:"armor"`  // attribute_modifiers の minecraft:armor(add_value の合計)
	Tough  float64         `json:"tough"`  // minecraft:armor_toughness
	Resist string          `json:"resist"` // minecraft:damage_resistant の types(#minecraft:is_fire など)
	Food   []any           `json:"food"`   // [nutrition, saturation, can_always_eat]
	Use    float64         `json:"use"`    // consume_seconds(consumable がなければ 0)
	Rem    string          `json:"rem"`    // use_remainder
	// Fuel は minecraft:cooking_fuel をブロック(かまど・燻製器・溶鉱炉)ごとに解決した [燃焼時間, 速度倍率]。
	Fuel map[string][2]float64 `json:"fuel"`
}

// Food は minecraft:food(なければ ok=false)。
func Food(id int32) (nutrition int32, saturation float32, always bool, ok bool) {
	f := byName[names[id]].Food
	if len(f) != 3 {
		return 0, 0, false, false
	}
	n, _ := f[0].(float64)
	sat, _ := f[1].(float64)
	a, _ := f[2].(bool)
	return int32(n), float32(sat), a, true
}

// UseTicks は Consumable.consumeTicks((int)(秒×20))。食べ物・飲み物でなければ 0。
func UseTicks(id int32) int {
	return int(float32(byName[names[id]].Use) * 20)
}

// UseRemainder は使い終わったあとに残る物(シチューのボウルなど、なければ 0)。
func UseRemainder(id int32) int32 {
	if r := byName[names[id]].Rem; r != "" {
		return itemIDs[r]
	}
	return 0
}

var (
	byName  map[string]info
	itemIDs = vanilla.Registries["minecraft:item"]
	names   map[int32]string
	tagIDs  map[string]map[int32]bool
	Recipes []*Recipe // 作業台のレシピ(ID 順)
)

// craftRemainder は Item.Properties.craftRemainder を持つアイテム(26.3 の Items から)。
var craftRemainder = map[string]string{
	"minecraft:water_bucket":  "minecraft:bucket",
	"minecraft:lava_bucket":   "minecraft:bucket",
	"minecraft:milk_bucket":   "minecraft:bucket",
	"minecraft:dragon_breath": "minecraft:glass_bottle",
	"minecraft:honey_bottle":  "minecraft:glass_bottle",
}

func init() {
	r, err := gzip.NewReader(bytes.NewReader(itemsGz))
	if err != nil {
		panic(err)
	}
	b, _ := io.ReadAll(r)
	var d struct {
		Items   map[string]info              `json:"items"`
		Tags    map[string][]string          `json:"tags"`
		Recipes []map[string]json.RawMessage `json:"recipes"`
	}
	if err := json.Unmarshal(b, &d); err != nil {
		panic(err)
	}
	byName = d.Items
	names = map[int32]string{}
	for n, id := range itemIDs {
		names[id] = n
	}
	tagIDs = map[string]map[int32]bool{}
	for t, list := range d.Tags {
		m := map[int32]bool{}
		for _, n := range list {
			if id, ok := itemIDs[n]; ok {
				m[id] = true
			}
		}
		tagIDs[t] = m
	}
	for _, raw := range d.Recipes {
		if parseCooking(raw) {
			continue
		}
		if rc := parseRecipe(raw); rc != nil {
			Recipes = append(Recipes, rc)
		}
	}
	sort.SliceStable(Recipes, func(i, j int) bool { return Recipes[i].ID < Recipes[j].ID })
	sortCooking()
}

// ID はアイテム名の番号(なければ 0 = 空気)。
func ID(name string) int32 { return itemIDs[name] }

// Name はアイテム番号の名前。
func Name(id int32) string { return names[id] }

// MaxStack は minecraft:max_stack_size(既定 64)。
func MaxStack(id int32) int32 {
	if i, ok := byName[names[id]]; ok && i.Max > 0 {
		return i.Max
	}
	return 64
}

// EquipSlot は minecraft:equippable の slot("head" など、なければ "")。
func EquipSlot(id int32) string { return byName[names[id]].Slot }

// Remainder はクラフトで使ったあとに残るアイテム(なければ 0)。
func Remainder(id int32) int32 {
	if r, ok := craftRemainder[names[id]]; ok {
		return itemIDs[r]
	}
	return 0
}

// InTag はアイテムがタグ(minecraft:planks など、# なし)に入っているか。
func InTag(tag string, id int32) bool { return tagIDs[strings.TrimPrefix(tag, "#")][id] }

// MaxDamage は minecraft:max_damage(耐久値がなければ 0)。
func MaxDamage(id int32) int32 { return byName[names[id]].Dmg }

// DamagePerBlock は minecraft:tool の damage_per_block(道具でなければ 0)。
func DamagePerBlock(id int32) int32 { return byName[names[id]].DPB }

// Armor は防具の armor と armor_toughness(add_value)。
func Armor(id int32) (armor, toughness float64) { e := byName[names[id]]; return e.Armor, e.Tough }

// DamageResistant は minecraft:damage_resistant の types(なければ "")。
func DamageResistant(id int32) string { return byName[names[id]].Resist }

// ConsumeEffect は consumable の on_consume_effects の 1 つ。
type ConsumeEffect struct {
	Type        string          `json:"type"`
	Effects     json.RawMessage `json:"effects"` // apply_effects なら効果の配列、remove_effects なら id か id の配列かタグ
	Probability *float32        `json:"probability"`
	Diameter    *float32        `json:"diameter"` // teleport_randomly
}

// EffectSpec は MobEffectInstance のコーデック(省略時: ambient false、show_particles true、show_icon は show_particles と同じ)。
type EffectSpec struct {
	ID            string `json:"id"`
	Amplifier     int32  `json:"amplifier"`
	Duration      int32  `json:"duration"`
	Ambient       bool   `json:"ambient"`
	ShowParticles *bool  `json:"show_particles"`
	ShowIcon      *bool  `json:"show_icon"`
}

// ConsumeEffects は on_consume_effects(なければ nil)。
func ConsumeEffects(id int32) []ConsumeEffect {
	raw := byName[names[id]].OCE
	if len(raw) == 0 {
		return nil
	}
	var out []ConsumeEffect
	json.Unmarshal(raw, &out)
	return out
}

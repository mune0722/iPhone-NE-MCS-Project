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
	Max  int32  `json:"max"`
	Slot string `json:"slot"`
	Dmg  int32  `json:"dmg"`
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
		if rc := parseRecipe(raw); rc != nil {
			Recipes = append(Recipes, rc)
		}
	}
	sort.SliceStable(Recipes, func(i, j int) bool { return Recipes[i].ID < Recipes[j].ID })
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

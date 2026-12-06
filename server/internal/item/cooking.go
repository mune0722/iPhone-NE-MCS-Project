package item

import (
	"encoding/json"
	"sort"
	"strings"
)

// 調理(かまど・燻製器・溶鉱炉)のレシピと燃料。データは tools/gen_items.py がバニラから埋め込んだもの。

// CookRecipe は AbstractCookingRecipe(smelting / blasting / smoking)。
type CookRecipe struct {
	ID     string // "minecraft:iron_ingot_from_smelting_raw_iron"
	Type   string // "smelting" / "blasting" / "smoking"
	Input  Ingredient
	Result int32
	Count  int32
	Time   int32   // cookingtime
	XP     float32 // experience
}

// Cooking は種類ごとのレシピ(ID 順)。
var Cooking = map[string][]*CookRecipe{}

// cookerRecipeType は調理ブロックが使うレシピの種類。
var cookerRecipeType = map[string]string{
	"minecraft:furnace":       "smelting",
	"minecraft:smoker":        "smoking",
	"minecraft:blast_furnace": "blasting",
}

// parseCooking は調理のレシピなら登録して true を返す。
func parseCooking(m map[string]json.RawMessage) bool {
	var id, typ string
	json.Unmarshal(m["type"], &typ)
	typ = strings.TrimPrefix(typ, "minecraft:")
	if typ != "smelting" && typ != "blasting" && typ != "smoking" {
		return false
	}
	json.Unmarshal(m["id"], &id)
	var res struct {
		ID    string `json:"id"`
		Count int32  `json:"count"`
	}
	json.Unmarshal(m["result"], &res)
	if res.Count == 0 {
		res.Count = 1
	}
	in, ok := parseIngredient(m["ingredient"])
	rid, ok2 := itemIDs[res.ID]
	if !ok || !ok2 {
		return true
	}
	r := &CookRecipe{ID: id, Type: typ, Input: in, Result: rid, Count: res.Count, Time: 200}
	json.Unmarshal(m["cookingtime"], &r.Time)
	var xp float64
	json.Unmarshal(m["experience"], &xp)
	r.XP = float32(xp)
	Cooking[typ] = append(Cooking[typ], r)
	return true
}

func sortCooking() {
	for _, l := range Cooking {
		sort.SliceStable(l, func(i, j int) bool { return l[i].ID < l[j].ID })
	}
}

// CookingRecipe は調理ブロック(minecraft:furnace など)で、アイテムに合うレシピ(なければ nil)。
func CookingRecipe(block string, id int32) *CookRecipe {
	if id == 0 {
		return nil
	}
	for _, r := range Cooking[cookerRecipeType[block]] {
		if r.Input.Test(id) {
			return r
		}
	}
	return nil
}

// CookingRecipeByID は RecipesUsed に残るレシピ名から探す。
func CookingRecipeByID(rid string) *CookRecipe {
	for _, l := range Cooking {
		for _, r := range l {
			if r.ID == rid {
				return r
			}
		}
	}
	return nil
}

// IsCookInput は RecipePropertySet(furnace_input など)に相当:どれかの調理で材料になるか。
func IsCookInput(kind string, id int32) bool { return CookingRecipe(kind, id) != nil }

// IsFuel は minecraft:cooking_fuel を持つか(AbstractFurnaceMenu.isFuel)。
func IsFuel(id int32) bool { return len(byName[names[id]].Fuel) > 0 }

// BurnTime は getBurnDuration(block 上での cooking_fuel.burn_time。コンポーネントがなければ 0)。
func BurnTime(block string, id int32) int32 {
	return int32(byName[names[id]].Fuel[block][0])
}

// FuelSpeed は getSpeedMultiplier(cooking_fuel.speed_multiplier。なければ 1)。
func FuelSpeed(block string, id int32) float32 {
	f, ok := byName[names[id]].Fuel[block]
	if !ok {
		return 1
	}
	return float32(f[1])
}

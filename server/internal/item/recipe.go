package item

import (
	"encoding/json"
	"strings"
)

// Ingredient はレシピの材料(アイテムの集合)。空なら空欄。
type Ingredient struct {
	items map[int32]bool
	tag   string
}

func (g Ingredient) Empty() bool { return g.items == nil && g.tag == "" }

func (g Ingredient) Test(id int32) bool {
	if id == 0 {
		return false
	}
	if g.tag != "" {
		return InTag(g.tag, id)
	}
	return g.items[id]
}

func parseIngredient(raw json.RawMessage) (Ingredient, bool) {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		if strings.HasPrefix(s, "#") {
			return Ingredient{tag: s[1:]}, true
		}
		id, ok := itemIDs[s]
		return Ingredient{items: map[int32]bool{id: true}}, ok
	}
	var list []string
	if json.Unmarshal(raw, &list) == nil {
		g := Ingredient{items: map[int32]bool{}}
		for _, n := range list {
			if id, ok := itemIDs[n]; ok {
				g.items[id] = true
			}
		}
		return g, len(g.items) > 0
	}
	return Ingredient{}, false
}

// Recipe は作業台のレシピ(shaped / shapeless / transmute)。
type Recipe struct {
	ID     string
	Type   string
	W, H   int
	Grid   []Ingredient // shaped: H 行 W 列
	Parts  []Ingredient // shapeless
	Input  Ingredient   // transmute
	Mat    Ingredient
	Result int32
	Count  int32
}

func parseRecipe(m map[string]json.RawMessage) *Recipe {
	var id, typ string
	json.Unmarshal(m["id"], &id)
	json.Unmarshal(m["type"], &typ)
	var res struct {
		ID    string `json:"id"`
		Count int32  `json:"count"`
	}
	if err := json.Unmarshal(m["result"], &res); err != nil {
		var s string // transmute の result はアイテム名だけのことがある
		if json.Unmarshal(m["result"], &s) != nil {
			return nil
		}
		res.ID = s
	}
	if res.Count == 0 {
		res.Count = 1
	}
	rid, ok := itemIDs[res.ID]
	if !ok {
		return nil
	}
	r := &Recipe{ID: id, Type: strings.TrimPrefix(typ, "minecraft:"), Result: rid, Count: res.Count}
	switch r.Type {
	case "crafting_shaped":
		var pattern []string
		var key map[string]json.RawMessage
		json.Unmarshal(m["pattern"], &pattern)
		json.Unmarshal(m["key"], &key)
		r.H = len(pattern)
		for _, row := range pattern {
			r.W = max(r.W, len(row))
		}
		for _, row := range pattern {
			for i := 0; i < r.W; i++ {
				c := byte(' ')
				if i < len(row) {
					c = row[i]
				}
				if c == ' ' {
					r.Grid = append(r.Grid, Ingredient{})
					continue
				}
				g, ok := parseIngredient(key[string(c)])
				if !ok {
					return nil
				}
				r.Grid = append(r.Grid, g)
			}
		}
	case "crafting_shapeless":
		var parts []json.RawMessage
		json.Unmarshal(m["ingredients"], &parts)
		for _, p := range parts {
			g, ok := parseIngredient(p)
			if !ok {
				return nil
			}
			r.Parts = append(r.Parts, g)
		}
	case "crafting_transmute":
		var ok1, ok2 bool
		r.Input, ok1 = parseIngredient(m["input"])
		r.Mat, ok2 = parseIngredient(m["material"])
		if !ok1 || !ok2 {
			return nil
		}
	default:
		return nil
	}
	return r
}

// Craft はクラフト枠(w×h、行優先、0 は空)に合うレシピを探す。CraftingInput と同じく、まわりの空欄を詰めた形で比べる。
func Craft(grid []int32, w, h int) (*Recipe, bool) {
	// 詰めた範囲
	minX, minY, maxX, maxY := w, h, -1, -1
	n := 0
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if grid[y*w+x] != 0 {
				minX, minY = min(minX, x), min(minY, y)
				maxX, maxY = max(maxX, x), max(maxY, y)
				n++
			}
		}
	}
	if n == 0 {
		return nil, false
	}
	tw, th := maxX-minX+1, maxY-minY+1
	in := make([]int32, 0, tw*th)
	var list []int32
	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			in = append(in, grid[y*w+x])
			if grid[y*w+x] != 0 {
				list = append(list, grid[y*w+x])
			}
		}
	}
	for _, r := range Recipes {
		switch r.Type {
		case "crafting_shaped":
			if r.W == tw && r.H == th && (shapedMatch(r, in, false) || shapedMatch(r, in, true)) {
				return r, true
			}
		case "crafting_shapeless":
			if len(r.Parts) == len(list) && shapelessMatch(r.Parts, list) {
				return r, true
			}
		case "crafting_transmute":
			if len(list) == 2 && ((r.Input.Test(list[0]) && r.Mat.Test(list[1])) || (r.Input.Test(list[1]) && r.Mat.Test(list[0]))) {
				return r, true
			}
		}
	}
	return nil, false
}

func shapedMatch(r *Recipe, in []int32, mirror bool) bool {
	for y := 0; y < r.H; y++ {
		for x := 0; x < r.W; x++ {
			px := x
			if mirror {
				px = r.W - 1 - x
			}
			g := r.Grid[y*r.W+px]
			v := in[y*r.W+x]
			if g.Empty() {
				if v != 0 {
					return false
				}
			} else if !g.Test(v) {
				return false
			}
		}
	}
	return true
}

// shapelessMatch は材料と入力の対応が取れるか(二部グラフの完全マッチング)。
func shapelessMatch(parts []Ingredient, items []int32) bool {
	match := make([]int, len(parts)) // 材料 → 入力の番号+1
	var try func(i int, seen []bool) bool
	owner := make([]int, len(items))
	for i := range owner {
		owner[i] = -1
	}
	try = func(i int, seen []bool) bool {
		for j, it := range items {
			if seen[j] || !parts[i].Test(it) {
				continue
			}
			seen[j] = true
			if owner[j] < 0 || try(owner[j], seen) {
				owner[j] = i
				match[i] = j + 1
				return true
			}
		}
		return false
	}
	for i := range parts {
		if !try(i, make([]bool, len(items))) {
			return false
		}
	}
	return true
}

package server

import (
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

// 鍛冶台(SmithingMenu)。スロット: 0 テンプレート、1 素材、2 追加、3 結果、4..39 プレイヤー。

var menuSmithing = vanilla.Registries["minecraft:menu"]["minecraft:smithing"]

func inList(l []string, n string) bool {
	for _, x := range l {
		if x == n {
			return true
		}
	}
	return false
}

// smithingMatches は SmithingRecipe.matches(3 つの材料がレシピの材料に合う)。
func smithingMatches(r *item.Smithing, tpl, base, add stack) bool {
	return inList(r.Template, tpl.itemName()) && inList(r.Base, base.itemName()) && inList(r.Addition, add.itemName())
}

// smithingAssemble は SmithingTransformRecipe / SmithingTrimRecipe の assemble。
func smithingAssemble(r *item.Smithing, base, add stack) stack {
	if r.Type == "minecraft:smithing_trim" {
		mat, ok := item.TrimMaterial(add.itemName())
		if !ok {
			return stack{}
		}
		if v, ok := base.getComp("minecraft:trim"); ok {
			if t, _ := v.(map[string]any); t["material"] == mat && t["pattern"] == r.Pattern {
				return stack{}
			}
		}
		out := base
		out.n = 1
		out.setComp("minecraft:trim", map[string]any{"material": mat, "pattern": r.Pattern})
		return out
	}
	if r.Result == nil {
		return stack{}
	}
	out := base // TransmuteRecipe.createWithOriginalComponents(結果のアイテムで、元の部品を引き継ぐ)
	out.id = item.ID(r.Result.ID)
	out.n = max(r.Result.Count, 1)
	return out
}

// openSmithingTable は SmithingTableBlock.useWithoutItem。
func (s *Server) openSmithingTable(p *Player, bx, by, bz int) {
	if p.gamemode == 3 {
		return
	}
	x := &xmenu{kind: menuSmithing, title: "container.upgrade", slots: make([]stack, 4), results: map[int]bool{3: true}, pos: [3]int{bx, by, bz}}
	var tplSet, baseSet, addSet = map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, r := range item.SmithingRecipes() {
		for _, n := range r.Template {
			tplSet[n] = true
		}
		for _, n := range r.Base {
			baseSet[n] = true
		}
		for _, n := range r.Addition {
			addSet[n] = true
		}
	}
	x.mayPlaceIn = func(p *Player, i int, st stack) bool {
		switch i {
		case 0:
			return tplSet[st.itemName()]
		case 1:
			return baseSet[st.itemName()]
		case 2:
			return addSet[st.itemName()]
		}
		return false
	}
	x.changed = func(p *Player) {
		x.slots[3] = stack{}
		tpl, base, add := x.slots[0], x.slots[1], x.slots[2]
		for _, r := range item.SmithingRecipes() {
			if !tpl.empty() && !base.empty() && !add.empty() && smithingMatches(r, tpl, base, add) {
				x.slots[3] = smithingAssemble(r, base, add)
				return
			}
		}
	}
	x.onTake = func(p *Player, i int) {
		for k := 0; k < 3; k++ {
			if !x.slots[k].empty() {
				x.slots[k].n--
				if x.slots[k].n <= 0 {
					x.slots[k] = stack{}
				}
			}
		}
		mobWorld{s}.LevelEvent(1044, bx, by, bz, 0)
	}
	x.quick = func(p *Player, st *stack, i int) bool {
		switch {
		case i == 3:
			return p.moveItemStackTo(st, 4, 40, true)
		case i >= 0 && i < 3:
			return p.moveItemStackTo(st, 4, 40, false)
		case i >= 4 && i < 40 && x.canMoveIntoInput(*st):
			return p.moveItemStackTo(st, 0, 3, false)
		case i >= 4 && i < 31:
			return p.moveItemStackTo(st, 31, 40, false)
		case i >= 31 && i < 40:
			return p.moveItemStackTo(st, 4, 31, false)
		}
		return true
	}
	x.removed = func(p *Player) { x.slots[3] = stack{}; p.returnSlots(x, 0, 1, 2) }
	p.openX(x)
}

// canMoveIntoInput は SmithingMenu.canMoveIntoInputSlots(空いている入力のどれかに置けるか)。
func (x *xmenu) canMoveIntoInput(st stack) bool {
	for i := 0; i < 3; i++ {
		if x.slots[i].empty() && x.mayPlaceIn(nil, i, st) {
			return true
		}
	}
	return false
}

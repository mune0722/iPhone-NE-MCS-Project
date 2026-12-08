package server

import (
	"math"
	mrand "math/rand/v2"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

// 砥石(GrindstoneMenu)。スロット: 0・1 入力、2 結果、3..38 プレイヤー。

var menuGrindstone = vanilla.Registries["minecraft:menu"]["minecraft:grindstone"]

func hasAnyEnchantments(st stack) bool {
	if st.ench != "" {
		return true
	}
	v, _ := st.getComp("minecraft:stored_enchantments")
	m, _ := v.(map[string]any)
	return len(m) > 0
}

// updateCurses は removeNonCursesFrom の中身(呪い以外を外す)。残った数を返す。
func (st *stack) removeNonCurses() int {
	var keep []enchEntry
	for _, e := range st.craftEnchants() {
		if item.IsCurse(e.id) {
			keep = append(keep, e)
		}
	}
	st.setCraftEnchants(keep)
	return len(keep)
}

// grindRemoveNonCurses は GrindstoneMenu.removeNonCursesFrom。
func grindRemoveNonCurses(st stack) stack {
	n := st.removeNonCurses()
	if st.isBook() && n == 0 {
		st.id = item.ID("minecraft:book") // transmuteCopy(BOOK)(部品は引き継ぐが、本の stored_enchantments は空になる)
		st.delComp("minecraft:stored_enchantments")
	}
	cost := int32(0)
	for i := 0; i < n; i++ {
		cost = calculateIncreasedRepairCost(cost)
	}
	st.setComp("minecraft:repair_cost", cost)
	return st
}

func grindMerge(a, b stack) stack {
	if a.id != b.id {
		return stack{}
	}
	maxDamage := max(a.maxDamage(), b.maxDamage())
	remaining := (a.maxDamage() - a.dmg) + (b.maxDamage() - b.dmg) + maxDamage*5/100
	count := int32(1)
	if !a.isDamageable() {
		if item.MaxStack(a.id) < 2 || !sameItem(a, b) {
			return stack{}
		}
		count = 2
	}
	r := a
	r.n = count
	if r.isDamageable() {
		if maxDamage == item.MaxDamage(r.id) {
			r.delComp("minecraft:max_damage")
		} else {
			r.setComp("minecraft:max_damage", maxDamage)
		}
		r.setDamage(max(maxDamage-remaining, 0))
	}
	// mergeEnchantsFrom: 呪いは既にあれば足さない。upgrade(高い方を取る)
	cur := r.craftEnchants()
	for _, e := range b.craftEnchants() {
		idx := -1
		for i := range cur {
			if cur[i].id == e.id {
				idx = i
			}
		}
		if item.IsCurse(e.id) && idx >= 0 && cur[idx].level != 0 {
			continue
		}
		if idx >= 0 {
			cur[idx].level = max(cur[idx].level, e.level)
		} else {
			cur = append(cur, e)
		}
	}
	r.setCraftEnchants(cur)
	return grindRemoveNonCurses(r)
}

func grindCompute(a, b stack) stack {
	if a.empty() && b.empty() {
		return stack{}
	}
	if a.n > 1 && !a.empty() || b.n > 1 && !b.empty() {
		return stack{}
	}
	if a.empty() || b.empty() {
		single := a
		if single.empty() {
			single = b
		}
		if !hasAnyEnchantments(single) {
			return stack{}
		}
		return grindRemoveNonCurses(single)
	}
	return grindMerge(a, b)
}

func grindXP(st stack) int32 {
	var n int32
	for _, e := range st.craftEnchants() {
		if d := item.Enchant(e.id); d != nil && !item.IsCurse(e.id) {
			n += d.MinCost(e.level)
		}
	}
	return n
}

// openGrindstone は GrindstoneBlock.useWithoutItem。
func (s *Server) openGrindstone(p *Player, bx, by, bz int) {
	if p.gamemode == 3 {
		return
	}
	x := &xmenu{kind: menuGrindstone, title: "container.grindstone_title", slots: make([]stack, 3), results: map[int]bool{2: true}, pos: [3]int{bx, by, bz}}
	x.mayPlaceIn = func(p *Player, i int, st stack) bool {
		return i < 2 && (st.isDamageable() || hasAnyEnchantments(st))
	}
	x.changed = func(p *Player) { x.slots[2] = grindCompute(x.slots[0], x.slots[1]) }
	x.onTake = func(p *Player, i int) {
		amount := grindXP(x.slots[0]) + grindXP(x.slots[1])
		if amount > 0 {
			half := int32(math.Ceil(float64(amount) / 2.0))
			amount = half + int32(mrand.IntN(int(half)))
			s.awardExperience(float64(bx)+0.5, float64(by)+0.5, float64(bz)+0.5, int(amount))
		}
		mobWorld{s}.LevelEvent(1042, bx, by, bz, 0)
		x.slots[0], x.slots[1] = stack{}, stack{}
	}
	x.quick = func(p *Player, st *stack, i int) bool {
		switch {
		case i == 2:
			return p.moveItemStackTo(st, 3, 39, true)
		case i == 0 || i == 1:
			return p.moveItemStackTo(st, 3, 39, false)
		case x.slots[0].empty() || x.slots[1].empty():
			return p.moveItemStackTo(st, 0, 2, false)
		case i >= 3 && i < 30:
			return p.moveItemStackTo(st, 30, 39, false)
		case i >= 30 && i < 39:
			return p.moveItemStackTo(st, 3, 30, false)
		}
		return true
	}
	x.removed = func(p *Player) { x.slots[2] = stack{}; p.returnSlots(x, 0, 1) }
	p.openX(x)
}

package server

import (
	mrand "math/rand/v2"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/registry"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/worldgen/rng"
)

// エンチャント台(EnchantmentMenu)。スロット: 0 アイテム、1 ラピス、2..37 プレイヤー。
// データ: 0..2 費用(costs)、3 種(enchantmentSeed)、4..6 enchantClue、7..9 levelClue。

var menuEnchantment = vanilla.Registries["minecraft:menu"]["minecraft:enchantment"]

// enchantSeed は Player.getEnchantmentSeed(最初は乱数)。
func (p *Player) enchantSeed() int32 {
	if !p.sv.xpSeedOK {
		p.sv.xpSeed, p.sv.xpSeedOK = int32(mrand.Uint32()), true
	}
	return p.sv.xpSeed
}

type enchInst struct {
	id    string
	level int32
}

// isEnchantable は ItemStack.isEnchantable(enchantable を持ち、まだエンチャントされていない)。
func (st stack) isEnchantable() bool {
	_, ok := item.Enchantable(st.itemName())
	return ok && st.ench == ""
}

// enchantmentCost は EnchantmentHelper.getEnchantmentCost。
func enchantmentCost(r *rng.Xoroshiro, slot, power int32, st stack) int32 {
	if _, ok := item.Enchantable(st.itemName()); !ok {
		return 0
	}
	if power > 15 {
		power = 15
	}
	i := r.NextIntN(8) + 1 + (power >> 1) + r.NextIntN(power+1)
	switch slot {
	case 0:
		return max(i/3, 1)
	case 1:
		return i*2/3 + 1
	}
	return max(i, power*2)
}

// isPrimaryItem は Enchantment.isPrimaryItem(対象で、primaryItems があればそれにも含まれる)。
func isPrimaryItem(def *item.EnchDef, name string) bool {
	return def.CanEnchant(name) && (len(def.Primary) == 0 || def.IsPrimary(name))
}

// availableEnchantments は EnchantmentHelper.getAvailableEnchantmentResults。
func availableEnchantments(value int32, st stack) []enchInst {
	var out []enchInst
	book := st.itemName() == "minecraft:book"
	for _, n := range item.InEnchantingTableList() {
		def := item.Enchant(n)
		if def == nil || !(isPrimaryItem(def, st.itemName()) || book) {
			continue
		}
		for lv := def.Max; lv >= 1; lv-- {
			if value >= def.MinCost(lv) && value <= def.MaxCost(lv) {
				out = append(out, enchInst{n, lv})
				break
			}
		}
	}
	return out
}

// weightedPick は WeightedRandom.getRandomItem。
func weightedPick(r *rng.Xoroshiro, l []enchInst) (enchInst, bool) {
	total := int32(0)
	for _, e := range l {
		total += item.Enchant(e.id).Weight
	}
	if total == 0 {
		return enchInst{}, false
	}
	sel := r.NextIntN(total)
	for _, e := range l {
		sel -= item.Enchant(e.id).Weight
		if sel < 0 {
			return e, true
		}
	}
	return enchInst{}, false
}

// selectEnchantment は EnchantmentHelper.selectEnchantment。
func selectEnchantment(r *rng.Xoroshiro, st stack, value int32) []enchInst {
	var list []enchInst
	ev, ok := item.Enchantable(st.itemName())
	if !ok {
		return list
	}
	value += 1 + r.NextIntN(ev/4+1) + r.NextIntN(ev/4+1)
	span := (r.NextFloat() + r.NextFloat() - 1.0) * 0.15
	v := float32(value) + float32(value)*span
	value = int32(min(max(javaRound(v), 1), 2147483647))
	avail := availableEnchantments(value, st)
	if len(avail) > 0 {
		if e, ok := weightedPick(r, avail); ok {
			list = append(list, e)
		}
		for r.NextIntN(50) <= value {
			if len(list) > 0 { // filterCompatibleEnchantments
				last := list[len(list)-1]
				kept := avail[:0]
				for _, a := range avail {
					if item.Compatible(a.id, last.id) {
						kept = append(kept, a)
					}
				}
				avail = kept
			}
			if len(avail) == 0 {
				break
			}
			if e, ok := weightedPick(r, avail); ok {
				list = append(list, e)
			}
			value /= 2
		}
	}
	return list
}

// javaRound は Math.round(float)(floor(x + 0.5))。
func javaRound(f float32) int64 {
	x := float64(f) + 0.5
	n := int64(x)
	if float64(n) > x {
		n--
	}
	return n
}

// enchantmentList は EnchantmentMenu.getEnchantmentList。
func enchantmentList(seed int32, st stack, slot, cost int32) ([]enchInst, *rng.Xoroshiro) {
	r := rng.NewXoroshiro(int64(seed + slot))
	list := selectEnchantment(r, st, cost)
	if st.itemName() == "minecraft:book" && len(list) > 1 {
		i := r.NextIntN(int32(len(list)))
		list = append(list[:i], list[i+1:]...)
	}
	return list, r
}

// bookshelfCount は EnchantingTableBlock.BOOKSHELF_OFFSETS を数える(isValidBookShelf)。
func (s *Server) bookshelfCount(bx, by, bz int) int32 {
	var n int32
	for dx := -2; dx <= 2; dx++ {
		for dz := -2; dz <= 2; dz++ {
			if abs(dx) != 2 && abs(dz) != 2 {
				continue
			}
			for dy := 0; dy <= 1; dy++ {
				if blockstate.States[s.level.Get(bx+dx, by+dy, bz+dz)].Block != "minecraft:bookshelf" {
					continue
				}
				if blockstate.States[s.level.Get(bx+dx/2, by+dy, bz+dz/2)].Replaceable { // #minecraft:enchantment_power_transmitter = #minecraft:replaceable
					n++
				}
			}
		}
	}
	return n
}

func abs(a int) int {
	if a < 0 {
		return -a
	}
	return a
}

// openEnchantingTable は EnchantingTableBlock.useWithoutItem。
func (s *Server) openEnchantingTable(p *Player, bx, by, bz int) {
	if p.gamemode == 3 {
		return
	}
	x := &xmenu{kind: menuEnchantment, title: "container.enchant", slots: make([]stack, 2), data: make([]int32, 10), pos: [3]int{bx, by, bz}}
	x.data[3] = p.enchantSeed()
	x.mayPlaceIn = func(p *Player, i int, st stack) bool { return i == 0 || st.itemName() == "minecraft:lapis_lazuli" }
	x.slotLimit = func(i int, st stack) int32 {
		if i == 0 {
			return 1
		}
		return 64
	}
	x.changed = func(p *Player) {
		it := x.slots[0]
		if it.empty() || !it.isEnchantable() {
			for i := 0; i < 3; i++ {
				x.data[i], x.data[4+i], x.data[7+i] = 0, -1, -1
			}
			return
		}
		power := s.bookshelfCount(bx, by, bz)
		r := rng.NewXoroshiro(int64(x.data[3]))
		for i := int32(0); i < 3; i++ {
			x.data[i] = enchantmentCost(r, i, power, it)
			x.data[4+i], x.data[7+i] = -1, -1
			if x.data[i] < i+1 {
				x.data[i] = 0
			}
		}
		for i := int32(0); i < 3; i++ {
			if x.data[i] > 0 {
				var list []enchInst
				list, r = enchantmentList(x.data[3], it, i, x.data[i]) // 乱数は同じ(getEnchantmentList が setSeed し直す)
				if len(list) > 0 {
					e := list[r.NextIntN(int32(len(list)))]
					x.data[4+i] = registry.Entries["minecraft:enchantment"][e.id]
					x.data[7+i] = e.level
				}
			}
		}
	}
	x.button = func(p *Player, id int) bool {
		if id < 0 || id >= 3 {
			return false
		}
		it, lapis := x.slots[0], x.slots[1]
		cost := int32(id + 1)
		if (lapis.empty() || lapis.n < cost) && p.gamemode != 1 {
			return false
		}
		if x.data[id] > 0 && !it.empty() && (p.sv.xpLevel >= cost && p.sv.xpLevel >= x.data[id] || p.gamemode == 1) {
			list, _ := enchantmentList(x.data[3], it, int32(id), x.data[id])
			if len(list) > 0 {
				p.sv.xpLevel -= cost // Player.onEnchantmentPerformed
				if p.sv.xpLevel < 0 {
					p.sv.xpLevel, p.sv.xpProgress, p.sv.xpTotal = 0, 0, 0
				}
				p.sv.xpSeed, p.sv.xpSeedOK = int32(mrand.Uint32()), true
				p.sendExperience()
				if it.itemName() == "minecraft:book" {
					it.id = item.ID("minecraft:enchanted_book")
				}
				cur := it.craftEnchants()
				for _, e := range list {
					found := false
					for i := range cur {
						if cur[i].id == e.id {
							cur[i].level = max(cur[i].level, e.level)
							found = true
						}
					}
					if !found {
						cur = append(cur, enchEntry{e.id, e.level})
					}
				}
				it.setCraftEnchants(cur)
				x.slots[0] = it
				if p.gamemode != 1 { // ItemStack.consume(count, player)(クリエイティブは減らない)
					x.slots[1].n -= cost
					if x.slots[1].n <= 0 {
						x.slots[1] = stack{}
					}
				}
				x.data[3] = p.enchantSeed()
				x.changed(p)
				s.playSound("minecraft:block.enchantment_table.use", 2, float64(bx)+0.5, float64(by)+0.5, float64(bz)+0.5, 1, mrand.Float32()*0.1+0.9)
				return true
			}
		}
		return false
	}
	x.quick = func(p *Player, st *stack, i int) bool {
		switch {
		case i == 0 || i == 1:
			return p.moveItemStackTo(st, 2, 38, true)
		case st.itemName() == "minecraft:lapis_lazuli":
			return p.moveItemStackTo(st, 1, 2, true)
		default:
			if !x.slots[0].empty() {
				return false
			}
			single := *st
			single.n = 1
			st.n--
			x.slots[0] = single
		}
		return true
	}
	x.removed = func(p *Player) { p.returnSlots(x, 0, 1) }
	p.openX(x)
}

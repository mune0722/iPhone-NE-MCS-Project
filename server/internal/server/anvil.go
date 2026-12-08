package server

import (
	"math"
	mrand "math/rand/v2"
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

// 金床(AnvilMenu / ItemCombinerMenu)。スロット: 0 入力、1 追加、2 結果、3..38 プレイヤー(メイン 27 + ホットバー 9)。データ 0 は経験値の費用(cost)。

var menuAnvil = vanilla.Registries["minecraft:menu"]["minecraft:anvil"]

// calculateIncreasedRepairCost は AnvilMenu.calculateIncreasedRepairCost。
func calculateIncreasedRepairCost(c int32) int32 {
	return int32(min(int64(c)*2+1, math.MaxInt32))
}

// filterText は StringUtil.filterText(§・制御文字・DEL を取り除く)。
func filterText(s string) string {
	var sb strings.Builder
	for _, c := range s {
		if c != 167 && c >= 32 && c != 127 {
			sb.WriteRune(c)
		}
	}
	return sb.String()
}

func isBlank(s string) bool { return strings.TrimSpace(s) == "" }

// anvilDamage は AnvilBlock.damage(欠けた金床 → 壊れた金床 → なし)。戻りが 0 なら壊れる。
func anvilDamage(state uint16) uint16 {
	st := blockstate.States[state]
	var next string
	switch st.Block {
	case "minecraft:anvil":
		next = "minecraft:chipped_anvil"
	case "minecraft:chipped_anvil":
		next = "minecraft:damaged_anvil"
	default:
		return 0
	}
	id, ok := blockstate.ID(next, map[string]string{"facing": st.Props["facing"]})
	if !ok {
		return 0
	}
	return uint16(id)
}

// openAnvil は AnvilBlock.useWithoutItem。
func (s *Server) openAnvil(p *Player, bx, by, bz int) {
	if p.gamemode == 3 {
		return
	}
	x := &xmenu{kind: menuAnvil, title: "container.repair", slots: make([]stack, 3), results: map[int]bool{2: true}, data: []int32{0}, pos: [3]int{bx, by, bz}}
	var itemName *string
	repairItemCountCost := int32(0)
	onlyRenaming := false
	infinite := func(p *Player) bool { return p.gamemode == 1 }
	empty := func() { x.slots[2] = stack{}; x.data[0] = 0 }

	// AnvilMenu.createResult
	createResult := func(p *Player) {
		input := x.slots[0]
		onlyRenaming = false
		x.data[0] = 1
		var baseCost, nameCost int64
		var totalCost int64
		if input.empty() { // canStoreEnchantments は全アイテムが enchantments(本は stored_enchantments)を持つので常に真
			empty()
			return
		}
		result := input
		addition := x.slots[1]
		enchants := input.craftEnchants()
		get := func(id string) int32 {
			for _, e := range enchants {
				if e.id == id {
					return e.level
				}
			}
			return 0
		}
		set := func(id string, lv int32) {
			for i := range enchants {
				if enchants[i].id == id {
					enchants[i].level = lv
					return
				}
			}
			enchants = append(enchants, enchEntry{id, lv})
		}
		totalCost = int64(input.compInt("minecraft:repair_cost", 0))
		if !addition.empty() {
			totalCost += int64(addition.compInt("minecraft:repair_cost", 0))
		}
		repairItemCountCost = 0
		if !addition.empty() {
			usingBook := addition.isBook() || addition.hasComp("minecraft:stored_enchantments") // 本は既定で stored_enchantments を持つ
			if result.isDamageable() && result.isValidRepairItem(addition) {
				repairAmount := min(result.dmg, result.maxDamage()/4)
				if repairAmount <= 0 {
					empty()
					return
				}
				var c int32
				for ; repairAmount > 0 && c < addition.n; c++ {
					result.setDamage(result.dmg - repairAmount)
					baseCost++
					repairAmount = min(result.dmg, result.maxDamage()/4)
				}
				repairItemCountCost = c
			} else {
				if !usingBook && (result.id != addition.id || !result.isDamageable()) {
					empty()
					return
				}
				if result.isDamageable() && !usingBook {
					remaining1 := input.maxDamage() - input.dmg
					remaining2 := addition.maxDamage() - addition.dmg
					add := remaining2 + result.maxDamage()*12/100
					remaining := remaining1 + add
					newDamage := result.maxDamage() - remaining
					if newDamage < 0 {
						newDamage = 0
					}
					if newDamage < result.dmg {
						result.setDamage(newDamage)
						baseCost += 2
					}
				}
				isEnchantable, isNotCompatible := false, false
				for _, e := range addition.craftEnchants() {
					def := item.Enchant(e.id)
					if def == nil {
						continue
					}
					oldLevel := get(e.id)
					newLevel := e.level
					if oldLevel == newLevel {
						newLevel++
					} else {
						newLevel = max(newLevel, oldLevel)
					}
					canEnchant := def.CanEnchant(input.itemName())
					if infinite(p) || input.isBook() {
						canEnchant = true
					}
					for _, o := range enchants {
						if o.id != e.id && !item.Compatible(e.id, o.id) {
							canEnchant = false
							baseCost++
						}
					}
					if !canEnchant {
						isNotCompatible = true
						continue
					}
					isEnchantable = true
					if newLevel > def.Max {
						newLevel = def.Max
					}
					set(e.id, newLevel)
					fee := def.Anvil
					if usingBook {
						fee = max(1, fee/2)
					}
					baseCost += int64(fee * newLevel)
					if addition.n > 1 {
						baseCost = 40
					}
				}
				if isNotCompatible && !isEnchantable {
					empty()
					return
				}
			}
		}
		if itemName == nil || isBlank(*itemName) {
			if result.hasComp("minecraft:custom_name") {
				nameCost = 1
				baseCost += nameCost
				result.delComp("minecraft:custom_name")
			}
		} else if *itemName != result.hoverName() {
			nameCost = 1
			baseCost += nameCost
			result.setComp("minecraft:custom_name", *itemName)
		}
		var cost int64
		if baseCost > 0 {
			cost = min(max(totalCost+baseCost, 0), math.MaxInt32)
		}
		x.data[0] = int32(cost)
		if baseCost <= 0 {
			result = stack{}
		}
		if nameCost == baseCost && nameCost > 0 {
			if x.data[0] >= 40 {
				x.data[0] = 39
			}
			onlyRenaming = true
		}
		if x.data[0] >= 40 && !infinite(p) {
			result = stack{}
		}
		if !result.empty() {
			repairCost := result.compInt("minecraft:repair_cost", 0)
			if !addition.empty() && repairCost < addition.compInt("minecraft:repair_cost", 0) {
				repairCost = addition.compInt("minecraft:repair_cost", 0)
			}
			if nameCost != baseCost || nameCost == 0 {
				repairCost = calculateIncreasedRepairCost(repairCost)
			}
			result.setComp("minecraft:repair_cost", repairCost)
			result.setCraftEnchants(enchants)
		}
		x.slots[2] = result
	}
	x.changed = createResult
	x.mayPlaceIn = func(p *Player, i int, st stack) bool { return i < 2 }
	x.mayPickup = func(p *Player, i int) bool {
		if i != 2 {
			return true
		}
		return infinite(p) || (p.sv.xpLevel >= x.data[0] && x.data[0] > 0)
	}
	// ItemCombinerMenu.createResult の後に AnvilMenu.setItemName が呼ぶ(ServerboundRenameItemPacket)
	x.rename = func(p *Player, name string) {
		v := filterText(name)
		if len([]rune(v)) > 50 { // validateName: length() > 50 なら null(UTF-16 単位との差は要確認)
			return
		}
		if itemName != nil && *itemName == v {
			return
		}
		itemName = &v
		if r := &x.slots[2]; !r.empty() {
			if isBlank(v) {
				r.delComp("minecraft:custom_name")
			} else {
				r.setComp("minecraft:custom_name", v)
			}
		}
		createResult(p)
	}
	x.onTake = func(p *Player, i int) {
		if !infinite(p) {
			s.giveExperienceLevels(p, -x.data[0])
		}
		if repairItemCountCost > 0 {
			a := x.slots[1]
			if !a.empty() && a.n > repairItemCountCost {
				x.slots[1].n -= repairItemCountCost
			} else {
				x.slots[1] = stack{}
			}
		} else if !onlyRenaming {
			x.slots[1] = stack{}
		}
		x.data[0] = 0
		x.slots[0] = stack{}
		// AnvilMenu.lambda$onTake$0
		cur := s.level.Get(bx, by, bz)
		w := mobWorld{s}
		if !infinite(p) && strings.HasSuffix(blockstate.States[cur].Block, "anvil") && mrand.Float32() < 0.12 {
			if nx := anvilDamage(cur); nx == 0 {
				w.SetBlockState(bx, by, bz, 0) // Level.removeBlock(pos, false)
				w.LevelEvent(1029, bx, by, bz, 0)
			} else {
				w.SetBlockState(bx, by, bz, nx)
				w.LevelEvent(1030, bx, by, bz, 0)
			}
		} else {
			w.LevelEvent(1030, bx, by, bz, 0)
		}
	}
	// ItemCombinerMenu.quickMoveStack(入力 2 つ、結果 2、プレイヤー 3..38)
	x.quick = func(p *Player, st *stack, i int) bool {
		switch {
		case i == 2:
			return p.moveItemStackTo(st, 3, 39, true)
		case i >= 0 && i < 2:
			return p.moveItemStackTo(st, 3, 39, false)
		case i >= 3 && i < 39 && x.mayPlaceIn(p, 0, *st):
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

package server

import (
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/command"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
)

// /item 用のスロット(Player.getSlot / Inventory.getSlot / LivingEntity.createEquipmentSlotAccess / Container.getSlot)。

func stackToNBT(st stack) map[string]any {
	if st.empty() {
		return nil
	}
	return itemNBT(st)
}

func nbtToStack(m map[string]any) stack {
	if m == nil {
		return stack{}
	}
	st := nbtStack(m)
	if st.empty() {
		return stack{}
	}
	return st
}

// SlotAt は Player.getSlot。バニラの番号: 0-35 持ち物(0-8 ホットバー)、98 メインハンド、99 オフハンド、
// 100-103 足・脚・胴・頭、200-226 エンダーチェスト(未実装でスロットなし)、499 カーソル、500-503 クラフト。
// 105(body)・106(saddle)は持っていない。
func (c cmdPlayer) SlotAt(n int) *command.SlotAccess {
	p := c.p
	var ptr *stack
	slot := ""
	switch {
	case n >= 0 && n < 9:
		ptr = &p.inv[36+n]
	case n >= 9 && n < 36:
		ptr = &p.inv[n]
	case n == 98:
		ptr = &p.inv[36+p.held]
	case n == 99:
		ptr = &p.inv[45]
	case n == 100:
		ptr, slot = &p.inv[8], "feet"
	case n == 101:
		ptr, slot = &p.inv[7], "legs"
	case n == 102:
		ptr, slot = &p.inv[6], "chest"
	case n == 103:
		ptr = &p.inv[5]
	case n == 499:
		ptr = &p.carried
	case n >= 500 && n < 504:
		ptr = &p.inv[1+n-500]
	default:
		return nil
	}
	return &command.SlotAccess{
		Get: func() map[string]any { return stackToNBT(*ptr) },
		Set: func(m map[string]any) bool {
			st := nbtToStack(m)
			// createEquipmentSlotAccess: 頭・手以外は空か、そのスロットの装備だけ
			if slot != "" && !st.empty() && item.EquipSlot(st.id) != slot {
				return false
			}
			*ptr = st
			p.sendInventory()
			return true
		},
	}
}

// containerSize はブロックエンティティの種類のコンテナの大きさ(0 ならコンテナではない)。
func containerSize(kind string) int {
	switch kind {
	case "minecraft:chest", "minecraft:trapped_chest", "minecraft:barrel", "minecraft:shulker_box":
		return 27
	case "minecraft:dispenser", "minecraft:dropper", "minecraft:crafter":
		return 9
	case "minecraft:hopper", "minecraft:brewing_stand":
		return 5
	case "minecraft:furnace", "minecraft:smoker", "minecraft:blast_furnace":
		return 3
	case "minecraft:campfire":
		return 4
	case "minecraft:chiseled_bookshelf":
		return 6
	case "minecraft:decorated_pot", "minecraft:lectern", "minecraft:jukebox":
		return 1
	}
	return 0
}

func (c cmdWorld) ContainerSlotAt(x, y, z, n int) (*command.SlotAccess, bool) {
	s := c.s
	size := containerSize(blockstate.BlockEntityType(s.level.Get(x, y, z)))
	if size == 0 {
		return nil, false
	}
	if n < 0 || n >= size {
		return nil, true
	}
	ct := s.openContainer(x, y, z, size)
	return &command.SlotAccess{
		Get: func() map[string]any { return stackToNBT(ct.items[n]) },
		Set: func(m map[string]any) bool {
			ct.items[n] = nbtToStack(m)
			s.saveContainer(ct)
			for v := range ct.viewers {
				v.sendMenu()
			}
			return true
		},
	}, true
}

var (
	_ command.SlotHost       = cmdPlayer{}
	_ command.ContainerSlots = cmdWorld{}
)

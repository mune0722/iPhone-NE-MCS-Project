package server

import (
	"sort"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

// 石切り台(StonecutterMenu)とレシピの送信(ClientboundUpdateRecipesPacket)。
// スロット: 0 材料、1 結果、そのあとプレイヤーのメイン 27 とホットバー 9(2..38)。データ 0 は選んでいるレシピの番号。

type stonecutRecipe struct {
	id, in, out string
	count       int32
}

var (
	pUpdateRecipes       = vanilla.Packet("play", "clientbound", "update_recipes")
	menuStonecutter      = vanilla.Registries["minecraft:menu"]["minecraft:stonecutter"]
	slotDisplayItemStack = vanilla.Registries["minecraft:slot_display"]["minecraft:item_stack"]
)

// stonecutFor は SingleInputSet.selectByInput(材料に合うレシピをレシピの並び順で)。
func stonecutFor(id int32) []stonecutRecipe {
	var out []stonecutRecipe
	for _, r := range stonecutRecipes {
		if item.ID(r.in) == id {
			out = append(out, r)
		}
	}
	return out
}

func stonecutAccepts(id int32) bool {
	for _, r := range stonecutRecipes {
		if item.ID(r.in) == id {
			return true
		}
	}
	return false
}

// updateRecipesPacket は ClientboundUpdateRecipesPacket(itemSets は空、石切り台のレシピ)。
// itemSets(smithing_base など)はまだ送らない。
func updateRecipesPacket() []byte {
	pk := proto.NewPacket(pUpdateRecipes)
	pk.VarInt(0)
	pk.VarInt(int32(len(stonecutRecipes)))
	for _, r := range stonecutRecipes {
		pk.VarInt(2) // Ingredient(HolderSet): 個数 + 1
		pk.VarInt(item.ID(r.in))
		pk.VarInt(slotDisplayItemStack) // SlotDisplay.ItemStackSlotDisplay(ItemStackTemplate)
		pk.VarInt(item.ID(r.out))
		pk.VarInt(r.count)
		pk.VarInt(0) // 部品の追加
		pk.VarInt(0) // 部品の削除
	}
	return pk.Frame()
}

func init() {
	sort.SliceStable(stonecutRecipes, func(i, j int) bool { return stonecutRecipes[i].id < stonecutRecipes[j].id })
}

// openStonecutter は StonecutterBlock.useWithoutItem。
func (s *Server) openStonecutter(p *Player, bx, by, bz int) {
	if p.gamemode == 3 {
		return
	}
	var input stack // 前に見た材料(StonecutterMenu.input)
	var list []stonecutRecipe
	x := &xmenu{kind: menuStonecutter, title: "container.stonecutter", slots: make([]stack, 2), results: map[int]bool{1: true}, data: []int32{0}, pos: [3]int{bx, by, bz}}
	var lastSound int64 = -1
	setupResult := func(idx int) {
		if len(list) > 0 && idx >= 0 && idx < len(list) {
			r := list[idx]
			x.slots[1] = stack{id: item.ID(r.out), n: r.count}
		} else {
			x.slots[1] = stack{}
		}
	}
	x.mayPlaceIn = func(p *Player, i int, st stack) bool { return true }
	x.changed = func(p *Player) {
		in := x.slots[0]
		if in.id != input.id { // !itemstack.is(input.getItem())
			input = in
			x.data[0] = -1
			x.slots[1] = stack{}
			list = nil
			if !in.empty() {
				list = stonecutFor(in.id)
			}
		}
	}
	x.button = func(p *Player, id int) bool {
		if int32(id) == x.data[0] {
			return false
		}
		if id >= 0 && id < len(list) {
			x.data[0] = int32(id)
			setupResult(id)
		}
		return true
	}
	x.onTake = func(p *Player, i int) {
		in := &x.slots[0]
		if !in.empty() { // inputSlot.remove(1)
			in.n--
			if in.n <= 0 {
				*in = stack{}
			} else {
				setupResult(int(x.data[0]))
			}
		}
		if t := s.world.gameTime; t != lastSound {
			s.playSound("minecraft:ui.stonecutter.take_result", 4, float64(bx)+0.5, float64(by)+0.5, float64(bz)+0.5, 1, 1)
			lastSound = t
		}
	}
	x.quick = func(p *Player, st *stack, i int) bool {
		switch {
		case i == 1:
			return p.moveItemStackTo(st, 2, 38, true)
		case stonecutAccepts(st.id):
			return p.moveItemStackTo(st, 0, 1, false)
		case i >= 2 && i < 29:
			return p.moveItemStackTo(st, 29, 38, false)
		case i >= 29 && i < 38:
			return p.moveItemStackTo(st, 2, 29, false)
		}
		return true
	}
	x.removed = func(p *Player) { x.slots[1] = stack{}; p.returnSlots(x, 0) }
	p.openX(x)
}

package server

import (
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/command"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

// かまど・燻製器・溶鉱炉の画面(AbstractFurnaceMenu / FurnaceFuelSlot / FurnaceResultSlot)。
// スロット: 0 材料・1 燃料・2 結果、そのあとプレイヤーのメイン 27 とホットバー 9。

var pContainerData = vanilla.Packet("play", "clientbound", "container_set_data")

// furnaceMenu は開いている画面がかまど類ならその状態。
func (p *Player) furnaceMenu() *furnace {
	if m := p.cur(); len(m.conts) == 1 {
		return m.conts[0].f
	}
	return nil
}

// isFurnaceResult はかまどの結果スロットか。
func (p *Player) isFurnaceResult(i int) bool { return i == furnaceSlotResult && p.furnaceMenu() != nil }

// furnaceMayPlace は Slot.mayPlace(0 は何でも、1 は燃料かバケツ、2 は置けない)。
func furnaceMayPlace(i int, st stack) bool {
	switch i {
	case furnaceSlotFuel:
		return item.IsFuel(st.id) || st.id == idBucket
	case furnaceSlotResult:
		return false
	}
	return true
}

// takeFurnaceResult は結果スロットから取ったとき(checkTakeAchievements → awardUsedRecipesAndPopExperience)。
func (p *Player) takeFurnaceResult() {
	if f := p.furnaceMenu(); f != nil {
		p.s.popFurnaceExperience(f, p.x, p.y, p.z)
	}
}

// furnaceQuickMove は AbstractFurnaceMenu.quickMoveStack。動かせたかを返す。
func (p *Player) furnaceQuickMove(st *stack, i int) bool {
	canSmelt := func() bool { return item.IsCookInput(p.furnaceMenu().kind, st.id) }
	switch {
	case i == furnaceSlotResult:
		return p.moveItemStackTo(st, 3, 39, true)
	case i == furnaceSlotInput || i == furnaceSlotFuel:
		return p.moveItemStackTo(st, 3, 39, false)
	case canSmelt():
		return p.moveItemStackTo(st, 0, 1, false)
	case item.IsFuel(st.id):
		return p.moveItemStackTo(st, 1, 2, false)
	case i >= 3 && i < 30:
		return p.moveItemStackTo(st, 30, 39, false)
	case i >= 30 && i < 39:
		return p.moveItemStackTo(st, 3, 30, false)
	}
	return true
}

// openFurnace は AbstractFurnaceBlock.useWithoutItem(画面を開く)。
func (s *Server) openFurnace(p *Player, x, y, z int) {
	if p.gamemode == 3 {
		return
	}
	f := s.furnaceAt(x, y, z)
	if f == nil {
		return
	}
	p.closeMenu(false)
	nextContainer = nextContainer%100 + 1
	m := &menu{id: nextContainer, conts: []*container{f.c}}
	p.menu = m
	f.c.viewers[p] = true
	k := furnaceKinds[f.kind]
	pk := proto.NewPacket(pOpenScreen)
	pk.VarInt(m.id)
	pk.VarInt(vanilla.Registries["minecraft:menu"][k.menu])
	pk.Write(command.Encode(command.Msg{"translate": k.title}))
	p.send(pk.Frame())
	p.sendMenu()
}

// sendFurnaceData は変わった ContainerData だけ送る(開いた直後は全部)。
func (p *Player) sendFurnaceData() {
	f, m := p.furnaceMenu(), p.cur()
	if f == nil {
		return
	}
	d := f.data()
	for i, v := range d {
		if m.fdataOK && m.fdata[i] == v {
			continue
		}
		pk := proto.NewPacket(pContainerData)
		pk.VarInt(m.id)
		pk.I16(int16(i))
		pk.I16(int16(v))
		p.send(pk.Frame())
	}
	m.fdata, m.fdataOK = d, true
}

// syncFurnaceMenu は tick のあと、画面の中身とデータが変わっていれば送る(broadcastChanges)。
func (p *Player) syncFurnaceMenu() {
	f, m := p.furnaceMenu(), p.cur()
	if f == nil {
		return
	}
	for i, st := range f.items() {
		if m.fsent[i] != st {
			p.sendMenu()
			return
		}
	}
	p.sendFurnaceData()
}

// breakFurnace はブロックが消えたとき(preRemoveSideEffects):中身をばらまき、使ったレシピの経験値を中心から出す。
func (s *Server) breakFurnace(f *furnace, drop bool) {
	x, y, z := f.pos[0], f.pos[1], f.pos[2]
	for v := range f.c.viewers {
		id := v.cur().id
		v.closeMenu(false)
		cl := proto.NewPacket(pContainerCloseCB)
		cl.VarInt(id)
		v.send(cl.Frame())
	}
	if drop {
		for _, st := range f.items() {
			s.dropItemStack(float64(x), float64(y), float64(z), st)
		}
		s.popFurnaceExperience(f, float64(x)+0.5, float64(y)+0.5, float64(z)+0.5)
	}
	delete(s.furnaces, f.pos)
	delete(s.containers, f.pos)
}

package server

import (
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/command"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

// xmenu は自前のスロットを持つ画面(AbstractContainerMenu のうち、金床・砥石・石切り台・かまど以外のブロックの画面)。
// スロットは x.slots の先頭から、そのあとにプレイヤーのメイン 27 とホットバー 9 が続く。
type xmenu struct {
	kind    int32 // minecraft:menu の番号
	title   string
	slots   []stack
	results map[int]bool // 結果スロット(取ると onTake)

	mayPlaceIn func(p *Player, i int, st stack) bool // Slot.mayPlace(nil なら置ける)
	slotLimit  func(i int, st stack) int32           // Slot.getMaxStackSize(nil なら 99 まで)
	mayPickup  func(p *Player, i int) bool           // Slot.mayPickup
	onTake     func(p *Player, i int)                // 結果スロットから取ったとき
	changed    func(p *Player)                       // slotsChanged(クリックのあと)
	quick      func(p *Player, st *stack, i int) bool
	removed    func(p *Player) // 閉じたとき(入力を持ち主に返す)
	button     func(p *Player, id int) bool
	rename     func(p *Player, name string) // ServerboundRenameItemPacket(金床)

	data     []int32 // DataSlot
	dataSent []int32
	dataOK   bool
	pos      [3]int     // 開いたブロック(離れたら閉じる判定に使う)
	owner    *container // slots がコンテナの items そのもの(醸造台)のとき、そのコンテナ
	refresh  func()     // data をブロックエンティティの今の値にする(送る前に呼ぶ)
}

func (x *xmenu) slotsChanged(p *Player) {
	if x.changed != nil {
		x.changed(p)
	}
}

// quickMoveStack の共通部分: プレイヤー側(n..n+36)へ・から。
func (x *xmenu) playerStart() int { return len(x.slots) }

// openX は画面を開く(ServerPlayer.openMenu)。
func (p *Player) openX(x *xmenu) {
	p.closeMenu(false)
	nextContainer = nextContainer%100 + 1
	p.menu = &menu{id: nextContainer, x: x}
	pk := proto.NewPacket(pOpenScreen)
	pk.VarInt(p.menu.id)
	pk.VarInt(x.kind)
	pk.Write(command.Encode(command.Msg{"translate": x.title}))
	p.send(pk.Frame())
	x.slotsChanged(p)
	p.sendMenu()
}

// sendXData は ContainerData(変わったものだけ。最初は全部)。
func (p *Player) sendXData() {
	m := p.cur()
	x := m.x
	if x == nil {
		return
	}
	if x.refresh != nil {
		x.refresh()
	}
	if len(x.dataSent) != len(x.data) {
		x.dataSent, x.dataOK = make([]int32, len(x.data)), false
	}
	for i, v := range x.data {
		if x.dataOK && x.dataSent[i] == v {
			continue
		}
		pk := proto.NewPacket(pContainerData)
		pk.VarInt(m.id)
		pk.I16(int16(i))
		pk.I16(int16(v))
		p.send(pk.Frame())
		x.dataSent[i] = v
	}
	x.dataOK = true
}

// returnSlots は ItemCombinerMenu.removed / clearContainer: 入力のスロットの中身をプレイヤーへ返す。
func (p *Player) returnSlots(x *xmenu, idx ...int) {
	for _, i := range idx {
		st := x.slots[i]
		x.slots[i] = stack{}
		if st.empty() {
			continue
		}
		if !p.addToInventory(&st) {
			p.s.dropFromPlayer(p, st, false)
		}
	}
}

// containerButton は ServerboundContainerButtonClickPacket(画面ごとのボタン)。
func (s *Server) containerButton(p *Player, cid int32, id int) {
	m := p.cur()
	if m.x == nil || m.id != cid || p.gamemode == 3 || m.x.button == nil {
		return
	}
	if m.x.button(p, id) {
		m.x.slotsChanged(p)
		p.sendMenu()
	}
}

var (
	pContainerButton = vanilla.Packet("play", "serverbound", "container_button_click")
	pRenameItem      = vanilla.Packet("play", "serverbound", "rename_item")
)

// xQuickMove は quickMoveStack の定番: 入力のスロットとプレイヤー側の間で動かす。
func (p *Player) xMoveToPlayer(st *stack, reverse bool) bool {
	x := p.cur().x
	return p.moveItemStackTo(st, len(x.slots), len(x.slots)+36, reverse)
}

// renameItem は ServerboundRenameItemPacket(金床の画面のときだけ)。
func (s *Server) renameItem(p *Player, name string) {
	m := p.cur()
	if m.x == nil || m.x.rename == nil || p.gamemode == 3 {
		return
	}
	m.x.rename(p, name)
	m.x.slotsChanged(p)
	p.sendMenu()
}

package server

import (
	"crypto/rand"
	"math"
	mrand "math/rand/v2"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/command"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/entity"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

// インベントリ画面(InventoryMenu)と作業台(CraftingMenu)のクリック処理。
// バニラの AbstractContainerMenu.doClick / quickMoveStack / moveItemStackTo / Slot・ResultSlot に合わせてある。
// アイテムのコンポーネント(耐久値・エンチャントなど)はまだ持たないので、同じアイテムは同じものとして扱う。

var (
	pOpenScreen     = vanilla.Packet("play", "clientbound", "open_screen")
	pContainerClose = vanilla.Packet("play", "serverbound", "container_close")
	pContainerClick = vanilla.Packet("play", "serverbound", "container_click")
	menuCrafting    = vanilla.Registries["minecraft:menu"]["minecraft:crafting"]
)

const (
	clickPickup = iota
	clickQuickMove
	clickSwap
	clickClone
	clickThrow
	clickQuickCraft
	clickPickupAll
)

// menu は開いている画面。id 0 はいつも開いている自分のインベントリ。
type menu struct {
	id      int32
	table   bool     // 作業台
	grid    [9]stack // 作業台の 3×3(インベントリの 2×2 は p.inv[1..4])
	result  stack    // 作業台の結果
	stateID int32
	conts   []*container // チェストなど(2 つ続きなら 2 つ、上半分が先)
	x       *xmenu       // 金床・砥石・石切り台などの自前のスロットを持つ画面(xmenu.go)

	fsent   [3]stack // かまどの画面: 最後に送った中身
	fdata   [4]int32 // 同、ContainerData
	fdataOK bool

	qcStatus, qcType int
	qcSlots          []int
}

func (p *Player) cur() *menu {
	if p.menu == nil {
		p.menu = &menu{}
	}
	return p.menu
}

// --- スロットの対応 ---

// csize はコンテナ側のスロット数(チェストなら 27 か 54)。
func (m *menu) csize() int {
	n := 0
	for _, c := range m.conts {
		n += len(c.items)
	}
	return n
}

func (p *Player) nslots() int {
	if x := p.cur().x; x != nil {
		return len(x.slots) + 36
	}
	if m := p.cur(); len(m.conts) > 0 {
		return m.csize() + 36
	}
	return 46
}

// slotRef はメニューのスロット番号の中身(なければ nil)。
func (p *Player) slotRef(i int) *stack {
	m := p.cur()
	if x := m.x; x != nil {
		n := len(x.slots)
		switch {
		case i < 0:
			return nil
		case i < n:
			return &x.slots[i]
		case i < n+27:
			return &p.inv[i-n+9]
		case i < n+36:
			return &p.inv[i-n-27+36]
		}
		return nil
	}
	if len(m.conts) > 0 {
		n := m.csize()
		switch {
		case i < 0:
			return nil
		case i < n:
			for _, c := range m.conts {
				if i < len(c.items) {
					return &c.items[i]
				}
				i -= len(c.items)
			}
		case i < n+27:
			return &p.inv[i-n+9]
		case i < n+36:
			return &p.inv[i-n-27+36]
		}
		return nil
	}
	if m.table {
		switch {
		case i == 0:
			return &m.result
		case i >= 1 && i <= 9:
			return &m.grid[i-1]
		case i >= 10 && i <= 36:
			return &p.inv[i-10+9]
		case i >= 37 && i <= 45:
			return &p.inv[i-37+36]
		}
		return nil
	}
	if i >= 0 && i < 46 {
		return &p.inv[i]
	}
	return nil
}

func (p *Player) isResult(i int) bool {
	if x := p.cur().x; x != nil {
		return x.results[i]
	}
	return i == 0 && len(p.cur().conts) == 0
}

// takeResultAt は結果スロット i から取ったとき(ResultSlot.onTake / Slot.onTake)。
func (p *Player) takeResultAt(i int) {
	if x := p.cur().x; x != nil {
		if x.onTake != nil {
			x.onTake(p, i)
		}
		return
	}
	p.onTakeResult()
}

// mayPickup は Slot.mayPickup。
func (p *Player) mayPickup(i int) bool {
	if x := p.cur().x; x != nil && x.mayPickup != nil {
		return x.mayPickup(p, i)
	}
	return true
}

func (p *Player) isGrid(i int) bool {
	if p.cur().x != nil {
		return false
	}
	if len(p.cur().conts) > 0 {
		return false
	}
	if p.cur().table {
		return i >= 1 && i <= 9
	}
	return i >= 1 && i <= 4
}

var armorSlot = map[int]string{5: "head", 6: "chest", 7: "legs", 8: "feet"}

func (p *Player) mayPlace(i int, st stack) bool {
	if p.isResult(i) {
		return false
	}
	if x := p.cur().x; x != nil {
		if i < len(x.slots) && x.mayPlaceIn != nil {
			return x.mayPlaceIn(p, i, st)
		}
		return true
	}
	if m := p.cur(); !m.table && len(m.conts) == 0 {
		if want, ok := armorSlot[i]; ok {
			return item.EquipSlot(st.id) == want
		}
	}
	if p.furnaceMenu() != nil && i < 3 {
		return furnaceMayPlace(i, st)
	}
	return true
}

func (p *Player) slotMax(i int, st stack) int32 {
	m := item.MaxStack(st.id)
	if x := p.cur().x; x != nil && i < len(x.slots) && x.slotLimit != nil {
		m = min(m, x.slotLimit(i, st))
	}
	if mn := p.cur(); !mn.table && len(mn.conts) == 0 {
		if _, ok := armorSlot[i]; ok {
			return 1
		}
	}
	if i == furnaceSlotFuel && st.id == idBucket && p.furnaceMenu() != nil { // FurnaceFuelSlot.getMaxStackSize
		return 1
	}
	return min(m, 99)
}

func (p *Player) allowModification(i int) bool { return !p.isResult(i) && !p.isFurnaceResult(i) }

// --- クラフトの結果 ---

func (p *Player) gridItems() ([]int32, int) {
	m := p.cur()
	if m.table {
		g := make([]int32, 9)
		for i, s := range m.grid {
			if !s.empty() {
				g[i] = s.id
			}
		}
		return g, 3
	}
	g := make([]int32, 4)
	for i := 0; i < 4; i++ {
		if s := p.inv[1+i]; !s.empty() {
			g[i] = s.id
		}
	}
	return g, 2
}

func (p *Player) updateResult() {
	g, w := p.gridItems()
	res := p.slotRef(0)
	if r, ok := item.Craft(g, w, w); ok {
		*res = stack{id: r.Result, n: r.Count}
	} else {
		*res = stack{}
	}
}

// onTakeResult は ResultSlot.onTake:材料を 1 つずつ減らし、残る物(バケツなど)を置く。
func (p *Player) onTakeResult() {
	for i := 1; i <= 9; i++ {
		if !p.isGrid(i) {
			continue
		}
		st := p.slotRef(i)
		if st.empty() {
			continue
		}
		rem := item.Remainder(st.id)
		st.n--
		if st.n == 0 {
			*st = stack{}
		}
		if rem != 0 {
			r := stack{id: rem, n: 1}
			switch {
			case st.empty():
				*st = r
			case sameItem(*st, r):
				st.n += r.n
			default:
				if !p.addToInventory(&r) {
					p.s.dropFromPlayer(p, r, false)
				}
			}
		}
	}
}

// --- 小さな操作(Slot) ---

// safeInsert は Slot.safeInsert(st を最大 n 個入れる。残りを返す)。
func (p *Player) safeInsert(i int, st stack, n int32) stack {
	if st.empty() || !p.mayPlace(i, st) {
		return st
	}
	cur := p.slotRef(i)
	k := min(min(n, st.n), p.slotMax(i, st)-cur.n)
	if k <= 0 {
		return st
	}
	if cur.empty() {
		*cur = stack{id: st.id, n: k, dmg: st.dmg, ench: st.ench, chg: st.chg, comp: st.comp}
	} else if sameItem(*cur, st) {
		cur.n += k
	} else {
		return st
	}
	st.n -= k
	if st.n == 0 {
		st = stack{}
	}
	return st
}

// tryRemove は Slot.tryRemove(取り出せた分。結果スロットは丸ごと)。
func (p *Player) tryRemove(i int, n, decrement int32) (stack, bool) {
	cur := p.slotRef(i)
	if cur.empty() {
		return stack{}, false
	}
	if !p.mayPickup(i) {
		return stack{}, false
	}
	if !p.allowModification(i) && decrement < cur.n {
		return stack{}, false
	}
	if p.isResult(i) {
		out := *cur
		*cur = stack{}
		p.takeResultAt(i)
		return out, true
	}
	n = min(n, decrement)
	n = min(n, cur.n)
	if n <= 0 {
		return stack{}, false
	}
	out := stack{id: cur.id, n: n, dmg: cur.dmg, ench: cur.ench, chg: cur.chg, comp: cur.comp}
	cur.n -= n
	if cur.n == 0 {
		*cur = stack{}
	}
	if p.isFurnaceResult(i) {
		p.takeFurnaceResult()
	}
	return out, true
}

// moveItemStackTo は AbstractContainerMenu.moveItemStackTo。
func (p *Player) moveItemStackTo(st *stack, start, end int, reverse bool) bool {
	moved := false
	step := 1
	i := start
	if reverse {
		step, i = -1, end-1
	}
	in := func(i int) bool {
		if reverse {
			return i >= start
		}
		return i < end
	}
	if item.MaxStack(st.id) > 1 {
		for j := i; !st.empty() && in(j); j += step {
			cur := p.slotRef(j)
			if cur.empty() || !sameItem(*cur, *st) {
				continue
			}
			k := p.slotMax(j, *cur)
			if t := cur.n + st.n; t <= k {
				cur.n = t
				*st = stack{}
				moved = true
			} else if cur.n < k {
				st.n -= k - cur.n
				cur.n = k
				moved = true
			}
		}
	}
	if !st.empty() {
		for j := i; in(j); j += step {
			cur := p.slotRef(j)
			if cur.empty() && p.mayPlace(j, *st) {
				l := min(st.n, p.slotMax(j, *st))
				*cur = stack{id: st.id, n: l, dmg: st.dmg, ench: st.ench, chg: st.chg, comp: st.comp}
				st.n -= l
				if st.n == 0 {
					*st = stack{}
				}
				moved = true
				break
			}
		}
	}
	return moved
}

// quickMove は InventoryMenu / CraftingMenu の quickMoveStack。動かした元の中身(空なら動かず)を返す。
func (p *Player) quickMove(i int) stack {
	src := p.slotRef(i)
	if src == nil || src.empty() {
		return stack{}
	}
	if !p.mayPickup(i) {
		return stack{}
	}
	st := *src
	orig := st
	ok := true
	if x := p.cur().x; x != nil {
		ok = x.quick(p, &st, i)
	} else if p.furnaceMenu() != nil {
		ok = p.furnaceQuickMove(&st, i)
	} else if m := p.cur(); len(m.conts) > 0 {
		// ChestMenu.quickMoveStack
		n := m.csize()
		if i < n {
			ok = p.moveItemStackTo(&st, n, n+36, true)
		} else {
			ok = p.moveItemStackTo(&st, 0, n, false)
		}
	} else if p.cur().table {
		switch {
		case i == 0:
			ok = p.moveItemStackTo(&st, 10, 46, true)
		case i >= 10 && i < 46:
			if !p.moveItemStackTo(&st, 1, 10, false) {
				if i < 37 {
					ok = p.moveItemStackTo(&st, 37, 46, false)
				} else {
					ok = p.moveItemStackTo(&st, 10, 37, false)
				}
			}
		default:
			ok = p.moveItemStackTo(&st, 10, 46, false)
		}
	} else {
		eq := item.EquipSlot(st.id)
		armorIdx := map[string]int{"head": 5, "chest": 6, "legs": 7, "feet": 8}
		switch {
		case i == 0:
			ok = p.moveItemStackTo(&st, 9, 45, true)
		case i >= 1 && i < 5, i >= 5 && i < 9:
			ok = p.moveItemStackTo(&st, 9, 45, false)
		case armorIdx[eq] != 0 && p.inv[armorIdx[eq]].empty():
			a := armorIdx[eq]
			ok = p.moveItemStackTo(&st, a, a+1, false)
		case eq == "offhand" && p.inv[45].empty():
			ok = p.moveItemStackTo(&st, 45, 46, false)
		case i >= 9 && i < 36:
			ok = p.moveItemStackTo(&st, 36, 45, false)
		case i >= 36 && i < 45:
			ok = p.moveItemStackTo(&st, 9, 36, false)
		default:
			ok = p.moveItemStackTo(&st, 9, 45, false)
		}
	}
	if !ok {
		return stack{}
	}
	if p.isResult(i) {
		// 結果スロット: 移した分だけ作ったことになる(材料を減らす)
		*src = stack{}
		p.takeResultAt(i)
		if !st.empty() {
			p.s.dropFromPlayer(p, st, false)
		}
		return orig
	}
	if p.isFurnaceResult(i) {
		p.takeFurnaceResult() // onQuickCraft → checkTakeAchievements
	}
	*src = st
	if st.n == orig.n {
		return stack{}
	}
	return orig
}

// --- doClick ---

func (p *Player) resetQuickCraft() {
	m := p.cur()
	m.qcStatus = 0
	m.qcSlots = m.qcSlots[:0]
}

func (p *Player) doClick(slot int, button int, kind int) {
	m := p.cur()
	n := p.nslots()
	valid := func(i int) bool { return i >= 0 && i < n }
	switch {
	case kind == clickQuickCraft:
		prev := m.qcStatus
		m.qcStatus = button & 3
		switch {
		case (prev != 1 || m.qcStatus != 2) && prev != m.qcStatus:
			p.resetQuickCraft()
		case p.carried.empty():
			p.resetQuickCraft()
		case m.qcStatus == 0:
			m.qcType = (button >> 2) & 3
			if m.qcType == 0 || m.qcType == 1 || (m.qcType == 2 && p.gamemode == 1) {
				m.qcStatus = 1
				m.qcSlots = m.qcSlots[:0]
			} else {
				p.resetQuickCraft()
			}
		case m.qcStatus == 1:
			if !valid(slot) {
				return
			}
			cur := p.slotRef(slot)
			if (cur.empty() || sameItem(*cur, p.carried)) && p.mayPlace(slot, p.carried) && (m.qcType == 2 || p.carried.n > int32(len(m.qcSlots))) {
				for _, s := range m.qcSlots {
					if s == slot {
						return
					}
				}
				m.qcSlots = append(m.qcSlots, slot)
			}
		case m.qcStatus == 2:
			if len(m.qcSlots) > 0 {
				if len(m.qcSlots) == 1 {
					k := m.qcSlots[0]
					t := m.qcType
					p.resetQuickCraft()
					p.doClick(k, t, clickPickup)
					return
				}
				c := p.carried
				left := c.n
				for _, s := range m.qcSlots {
					cur := p.slotRef(s)
					if (cur.empty() || sameItem(*cur, c)) && p.mayPlace(s, c) && (m.qcType == 2 || p.carried.n >= int32(len(m.qcSlots))) {
						j := cur.n
						k := min(item.MaxStack(c.id), p.slotMax(s, c))
						var per int32
						switch m.qcType {
						case 0:
							per = int32(math.Floor(float64(c.n) / float64(len(m.qcSlots))))
						case 1:
							per = 1
						default:
							per = item.MaxStack(c.id)
						}
						mm := min(per+j, k)
						left -= mm - j
						*cur = stack{id: c.id, n: mm, dmg: c.dmg, ench: c.ench, chg: c.chg, comp: c.comp}
					}
				}
				c.n = left
				if c.n <= 0 {
					c = stack{}
				}
				p.carried = c
			}
			p.resetQuickCraft()
		default:
			p.resetQuickCraft()
		}
	case m.qcStatus != 0:
		p.resetQuickCraft()
	case (kind == clickPickup || kind == clickQuickMove) && (button == 0 || button == 1):
		primary := button == 0
		if slot == -999 {
			if !p.carried.empty() {
				if primary {
					p.s.dropFromPlayer(p, p.carried, true)
					p.carried = stack{}
				} else {
					p.s.dropFromPlayer(p, stack{id: p.carried.id, n: 1, dmg: p.carried.dmg, ench: p.carried.ench, chg: p.carried.chg, comp: p.carried.comp}, true)
					p.carried.n--
					if p.carried.n == 0 {
						p.carried = stack{}
					}
				}
			}
			return
		}
		if !valid(slot) {
			return
		}
		if kind == clickQuickMove {
			st := p.quickMove(slot)
			for !st.empty() && sameItem(*p.slotRef(slot), st) {
				st = p.quickMove(slot)
			}
			return
		}
		cur := *p.slotRef(slot)
		if cur.empty() {
			if !p.carried.empty() {
				c := p.carried.n
				if !primary {
					c = 1
				}
				p.carried = p.safeInsert(slot, p.carried, c)
			}
		} else if p.carried.empty() {
			c := cur.n
			if !primary {
				c = (cur.n + 1) / 2
			}
			if out, ok := p.tryRemove(slot, c, math.MaxInt32); ok {
				p.carried = out
			}
		} else if p.mayPlace(slot, p.carried) {
			if sameItem(cur, p.carried) {
				c := p.carried.n
				if !primary {
					c = 1
				}
				p.carried = p.safeInsert(slot, p.carried, c)
			} else if p.carried.n <= p.slotMax(slot, p.carried) {
				*p.slotRef(slot), p.carried = p.carried, cur
			}
		} else if sameItem(cur, p.carried) {
			if out, ok := p.tryRemove(slot, cur.n, item.MaxStack(p.carried.id)-p.carried.n); ok {
				p.carried.n += out.n
			}
		}
	case kind == clickSwap && ((button >= 0 && button < 9) || button == 40):
		if !valid(slot) {
			return
		}
		hb := &p.inv[45] // 40 はオフハンド
		if button < 9 {
			hb = &p.inv[36+button]
		}
		other := *hb
		cur := *p.slotRef(slot)
		if other.empty() && cur.empty() {
			return
		}
		switch {
		case other.empty():
			if p.isFurnaceResult(slot) {
				*hb = cur
				*p.slotRef(slot) = stack{}
				p.takeFurnaceResult()
			} else if p.isResult(slot) {
				if !p.mayPickup(slot) {
					return
				}
				*hb = cur
				*p.slotRef(slot) = stack{}
				p.takeResultAt(slot)
			} else {
				*hb = cur
				*p.slotRef(slot) = stack{}
			}
		case cur.empty():
			if p.mayPlace(slot, other) {
				j := p.slotMax(slot, other)
				if other.n > j {
					*p.slotRef(slot) = stack{id: other.id, n: j, dmg: other.dmg, ench: other.ench, chg: other.chg, comp: other.comp}
					hb.n -= j
				} else {
					*hb = stack{}
					*p.slotRef(slot) = other
				}
			}
		case !p.isResult(slot) && p.mayPlace(slot, other):
			k := p.slotMax(slot, other)
			if other.n > k {
				*p.slotRef(slot) = stack{id: other.id, n: k, dmg: other.dmg, ench: other.ench, chg: other.chg, comp: other.comp}
				hb.n -= k
				c := cur
				if !p.addToInventory(&c) {
					p.s.dropFromPlayer(p, c, true)
				}
			} else {
				*hb = cur
				*p.slotRef(slot) = other
			}
		}
	case kind == clickClone:
		if p.gamemode == 1 && p.carried.empty() && valid(slot) {
			if cur := *p.slotRef(slot); !cur.empty() {
				p.carried = stack{id: cur.id, n: item.MaxStack(cur.id), dmg: cur.dmg, ench: cur.ench, chg: cur.chg, comp: cur.comp}
			}
		}
	case kind == clickThrow:
		if !p.carried.empty() || !valid(slot) {
			return
		}
		cur := *p.slotRef(slot)
		if cur.empty() {
			return
		}
		j := int32(1)
		if button != 0 {
			j = cur.n
		}
		out, ok := p.tryRemove(slot, j, math.MaxInt32)
		if !ok {
			return
		}
		p.s.dropFromPlayer(p, out, true)
		if button == 1 {
			for !out.empty() && sameItem(*p.slotRef(slot), out) && !p.slotRef(slot).empty() {
				if out, ok = p.tryRemove(slot, j, math.MaxInt32); !ok {
					break
				}
				p.s.dropFromPlayer(p, out, true)
			}
		}
	case kind == clickPickupAll:
		if !valid(slot) || p.carried.empty() {
			return
		}
		if cur := p.slotRef(slot); !cur.empty() {
			return
		}
		j, k := 0, 1
		if button != 0 {
			j, k = n-1, -1
		}
		for pass := 0; pass < 2; pass++ {
			for i := j; i >= 0 && i < n && p.carried.n < item.MaxStack(p.carried.id); i += k {
				s := p.slotRef(i)
				if s.empty() || !sameItem(*s, p.carried) || p.isResult(i) {
					continue
				}
				if pass == 0 && s.n == item.MaxStack(s.id) {
					continue
				}
				if out, ok := p.tryRemove(i, s.n, item.MaxStack(p.carried.id)-p.carried.n); ok {
					p.carried.n += out.n
				}
			}
		}
	}
}

// addToInventory は Inventory.add(同じ物に足し、空きに入れる)。全部入れば true。st は残りに減る。
func (p *Player) addToInventory(st *stack) bool {
	max := item.MaxStack(st.id)
	for pass := 0; pass < 2 && !st.empty(); pass++ {
		for _, slot := range invOrder {
			cur := &p.inv[slot]
			if pass == 0 && (cur.empty() || !sameItem(*cur, *st) || cur.n >= max) {
				continue
			}
			if pass == 1 && !cur.empty() {
				continue
			}
			add := min(max-cur.n, st.n)
			if pass == 1 {
				*cur = stack{id: st.id, dmg: st.dmg, ench: st.ench, chg: st.chg, comp: st.comp}
			}
			cur.n += add
			st.n -= add
			if st.n == 0 {
				*st = stack{}
				return true
			}
		}
	}
	return st.empty()
}

// --- パケット ---

// handleClick は container_click を処理し、画面の中身を送り直す。
func (p *Player) handleClick(containerID int32, slot, button, kind int) {
	m := p.cur()
	if containerID != m.id {
		return
	}
	if p.gamemode == 3 {
		p.sendMenu()
		return
	}
	f := p.furnaceMenu()
	var old0 stack
	if f != nil {
		old0 = f.items()[furnaceSlotInput]
	}
	p.doClick(slot, button, kind)
	if f != nil && f.items()[furnaceSlotInput] != old0 {
		f.itemChanged(furnaceSlotInput, old0) // 材料が変わったら焼き時間をやり直す(setItem)
	}
	if m.x != nil {
		m.x.slotsChanged(p)
	} else if len(m.conts) > 0 {
		p.s.containerChanged(p)
	} else {
		p.updateResult()
	}
	p.sendMenu()
}

func (p *Player) sendMenu() {
	m := p.cur()
	m.stateID = (m.stateID + 1) & 32767
	pk := proto.NewPacket(proto.PWindowItems)
	pk.VarInt(m.id)
	pk.VarInt(m.stateID)
	n := p.nslots()
	pk.VarInt(int32(n))
	for i := 0; i < n; i++ {
		s := p.slotRef(i)
		writeStack(pk, *s)
	}
	writeStack(pk, p.carried)
	p.send(pk.Frame())
	if f := p.furnaceMenu(); f != nil {
		copy(m.fsent[:], f.items())
		p.sendFurnaceData()
	}
	if m.x != nil {
		p.sendXData()
	}
}

var nextContainer int32

// openCraftingTable は作業台の画面を開く。
func (p *Player) openCraftingTable() {
	p.closeMenu(false)
	nextContainer = nextContainer%100 + 1
	p.menu = &menu{id: nextContainer, table: true}
	pk := proto.NewPacket(pOpenScreen)
	pk.VarInt(p.menu.id)
	pk.VarInt(menuCrafting)
	pk.Write(command.Encode(command.Msg{"translate": "container.crafting"}))
	p.send(pk.Frame())
	p.sendMenu()
}

// closeMenu は画面を閉じる(AbstractContainerMenu.removed):持っているアイテムとクラフト枠の中身を戻す。
func (p *Player) closeMenu(fromClient bool) {
	m := p.cur()
	if !p.carried.empty() {
		c := p.carried
		p.carried = stack{}
		if !p.addToInventory(&c) {
			p.s.dropFromPlayer(p, c, false)
		}
	}
	for i := 1; i <= 9; i++ {
		if !p.isGrid(i) {
			continue
		}
		st := p.slotRef(i)
		if st.empty() {
			continue
		}
		c := *st
		*st = stack{}
		if !p.addToInventory(&c) {
			p.s.dropFromPlayer(p, c, false)
		}
	}
	if len(m.conts) > 0 {
		p.s.closeContainers(p, m)
	}
	if m.x != nil && m.x.removed != nil {
		m.x.removed(p)
	}
	if m.table || len(m.conts) > 0 || m.x != nil {
		p.menu = &menu{}
	}
	p.updateResult()
	p.sendInventory()
}

// dropFromPlayer は Player.drop:目の高さから前へ投げる。
func (s *Server) dropFromPlayer(p *Player, st stack, thrown bool) {
	if st.empty() {
		return
	}
	name := item.Name(st.id)
	it := &entity.Item{
		ID: s.nextEID, X: p.x, Y: p.y + 1.62 - 0.3, Z: p.z,
		Stack: entity.Stack{Item: name, Count: int(st.n), Damage: int(st.dmg), Ench: st.ench, Chg: st.chg, Comp: st.comp}, PickupDelay: 40, MaxStack: int(item.MaxStack(st.id)),
	}
	yaw, pitch := float64(p.yaw)*math.Pi/180, float64(p.pitch)*math.Pi/180
	sp, cp := math.Sin(pitch), math.Cos(pitch)
	sy, cy := math.Sin(yaw), math.Cos(yaw)
	a := mrand.Float64() * 2 * math.Pi
	f := 0.02 * mrand.Float64()
	_ = thrown // throwRandomly(死んだときのばらまき)以外は、どちらも前へ投げる
	it.VX = -sy*cp*0.3 + math.Cos(a)*f
	it.VY = -sp*0.3 + 0.1 + (mrand.Float64()-mrand.Float64())*0.1
	it.VZ = cy*cp*0.3 + math.Sin(a)*f
	rand.Read(it.UUID[:])
	s.nextEID++
	s.items[it.ID] = it
	s.broadcastJoined(s.itemSpawnPackets(it)...)
}

// dropFromPlayerRandom は Player.drop(stack, throwRandomly=true)(死んだときのばらまき)。
func (s *Server) dropFromPlayerRandom(p *Player, st stack) {
	if st.empty() {
		return
	}
	it := &entity.Item{
		ID: s.nextEID, X: p.x, Y: p.y + 1.62 - 0.3, Z: p.z,
		Stack: entity.Stack{Item: item.Name(st.id), Count: int(st.n), Damage: int(st.dmg), Ench: st.ench, Chg: st.chg, Comp: st.comp}, PickupDelay: 40, MaxStack: int(item.MaxStack(st.id)),
	}
	f := mrand.Float64() * 0.5
	a := mrand.Float64() * 2 * math.Pi
	it.VX, it.VY, it.VZ = -math.Sin(a)*f, 0.2, math.Cos(a)*f
	rand.Read(it.UUID[:])
	s.nextEID++
	s.items[it.ID] = it
	s.broadcastJoined(s.itemSpawnPackets(it)...)
}

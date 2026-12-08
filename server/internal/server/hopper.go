package server

import (
	"math"
	"sort"
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/chunk"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/command"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/entity"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

// ホッパー(HopperBlockEntity / HopperMenu)と、ホッパー・ドロッパーが触れるコンテナの共通の窓口(cview)。
// cview は Container / WorldlyContainer(getSlotsForFace・canPlaceItemThroughFace・canTakeItemThroughFace)に当たる。

const (
	hopperSize     = 5
	hopperMoveTime = 8 // HopperBlockEntity.MOVE_ITEM_SPEED
)

var menuHopper = vanilla.Registries["minecraft:menu"]["minecraft:hopper"]

// hopper は 1 つのホッパー。
type hopper struct {
	c        *container
	pos      [3]int
	cooldown int32 // TransferCooldown(なしは -1)
	ticked   int64 // tickedGameTime
}

func newHopper() *hopper {
	return &hopper{c: &container{kind: "minecraft:hopper", items: make([]stack, hopperSize), viewers: map[*Player]bool{}}, cooldown: -1}
}

func (h *hopper) isOnCooldown() bool       { return h.cooldown > 0 }
func (h *hopper) isOnCustomCooldown() bool { return h.cooldown > hopperMoveTime }

func (h *hopper) inventoryFull() bool {
	for _, st := range h.c.items {
		if st.empty() || st.n != item.MaxStack(st.id) {
			return false
		}
	}
	return true
}

func loadHopper(d map[string]any) *hopper {
	h := newHopper()
	if d == nil {
		return h
	}
	if list, ok := d["Items"].([]any); ok {
		for _, e := range list {
			m, _ := e.(map[string]any)
			if slot, ok := m["Slot"].(int8); ok && slot >= 0 && int(slot) < hopperSize {
				h.c.items[slot] = nbtStack(m)
			}
		}
	}
	h.cooldown = -1
	if v, ok := d["TransferCooldown"]; ok {
		h.cooldown = nbtInt(v)
	}
	return h
}

func (h *hopper) writeNBT(d map[string]any) { d["TransferCooldown"] = h.cooldown }

// hopperAt はその位置のホッパー(なければ保存データから作る)。ホッパーでなければ nil。
func (s *Server) hopperAt(x, y, z int) *hopper {
	k := [3]int{x, y, z}
	if c := s.containers[k]; c != nil {
		return c.hp
	}
	if s.beKind(x, y, z) != "minecraft:hopper" {
		return nil
	}
	h := loadHopper(s.beData(x, y, z))
	h.pos = k
	h.c.pos = k
	h.c.hp = h
	s.containers[k] = h.c
	return h
}

// --- コンテナの窓口 ---

// cview は 1 つのコンテナ(2 つ続きのチェストなら CompoundContainer)。
type cview struct {
	s  *Server
	cs []*container
}

func (v *cview) size() int {
	n := 0
	for _, c := range v.cs {
		n += len(c.items)
	}
	return n
}

func (v *cview) at(i int) *stack {
	for _, c := range v.cs {
		if i < len(c.items) {
			return &c.items[i]
		}
		i -= len(c.items)
	}
	return nil
}

func (v *cview) kind() string { return v.cs[0].kind }

func (v *cview) hopper() *hopper { return v.cs[0].hp }

func (v *cview) isEmpty() bool {
	for _, c := range v.cs {
		for _, st := range c.items {
			if !st.empty() {
				return false
			}
		}
	}
	return true
}

// worldly は WorldlyContainer か(かまど類・醸造台・シュルカーボックス)。
func (v *cview) worldly() bool {
	if v.cs[0].f != nil || v.cs[0].bs != nil {
		return true
	}
	return v.kind() == "minecraft:shulker_box"
}

// slots は getSlots(container, face)(WorldlyContainer なら getSlotsForFace、そうでなければ全部)。dir は 0 下 1 上 2〜5 横。
func (v *cview) slots(dir int) []int {
	var out []int
	switch {
	case v.cs[0].f != nil:
		switch dir {
		case 0:
			out = []int{2, 1}
		case 1:
			out = []int{0}
		default:
			out = []int{1}
		}
	case v.cs[0].bs != nil:
		switch dir {
		case 1:
			out = []int{3}
		case 0:
			out = []int{0, 1, 2, 3}
		default:
			out = []int{0, 1, 2, 4}
		}
	default:
		out = make([]int, v.size())
		for i := range out {
			out[i] = i
		}
	}
	return out
}

// canPlaceItem は Container.canPlaceItem(slot, stack)。
func (v *cview) canPlaceItem(i int, st stack) bool {
	if f := v.cs[0].f; f != nil {
		switch i {
		case furnaceSlotResult:
			return false
		case furnaceSlotFuel:
			return item.IsFuel(st.id) || (st.id == idBucket && f.items()[furnaceSlotFuel].id != idBucket)
		}
		return true
	}
	if b := v.cs[0].bs; b != nil {
		return b.canPlaceItem(i, st)
	}
	return true
}

// canPlaceItemInContainer は HopperBlockEntity.canPlaceItemInContainer(dir < 0 は null)。
func (v *cview) canPlaceItemInContainer(st stack, i, dir int) bool {
	if !v.canPlaceItem(i, st) {
		return false
	}
	if !v.worldly() {
		return true
	}
	if v.kind() == "minecraft:shulker_box" { // ShulkerBoxBlockEntity.canPlaceItemThroughFace
		return !strings.HasSuffix(item.Name(st.id), "shulker_box")
	}
	return true // かまど・醸造台は canPlaceItem と同じ
}

// canTakeItemFromContainer は HopperBlockEntity.canTakeItemFromContainer。
func (v *cview) canTakeItemFromContainer(st stack, i, dir int) bool {
	if v.cs[0].f != nil {
		if dir == 0 && i == 1 { // FURNACE_FUEL_BOTTOM_TAKEABLE
			return st.id == idWaterBucket || st.id == idBucket
		}
		return true
	}
	if b := v.cs[0].bs; b != nil {
		return b.canTakeThroughFace(i, st)
	}
	return true
}

// setItem は Container.setItem(かまどの材料は焼き時間をやり直す)。
func (v *cview) setItem(i int, st stack) {
	if st.empty() {
		st = stack{}
	}
	if f := v.cs[0].f; f != nil {
		f.setItem(i, st)
		return
	}
	*v.at(i) = st
}

// changed は setChanged:保存して、開いている人に送り直す。
func (v *cview) changed() {
	for _, c := range v.cs {
		v.s.saveContainer(c)
		for p := range c.viewers {
			p.sendMenu()
		}
	}
}

// release は一時的に開いたコンテナを手放す(誰も開いておらず、動き続けるものでもなければ)。
func (v *cview) release() {
	for _, c := range v.cs {
		if len(c.viewers) == 0 && !c.persistent() {
			v.s.saveContainer(c)
			delete(v.s.containers, c.pos)
		}
	}
}

func (c *container) persistent() bool { return c.f != nil || c.bs != nil || c.hp != nil }

// viewAt は HopperBlockEntity.getContainerAt(level, pos) のブロックのコンテナ(なければ nil。エンティティのコンテナは未実装)。
func (s *Server) viewAt(x, y, z int) *cview {
	cs := s.containersAt(x, y, z)
	if len(cs) == 0 {
		return nil
	}
	return &cview{s: s, cs: cs}
}

func (c *container) seenNow(tick int64) { c.seen = tick }

// --- 移す ---

func canMergeItems(a, b stack) bool { return a.n <= item.MaxStack(a.id) && sameItem(a, b) }

// hopperAddItem は HopperBlockEntity.addItem(from, into, stack, direction)。入りきらなかった分を返す。
func (s *Server) hopperAddItem(from, into *cview, st stack, dir int) stack {
	if into.worldly() && dir >= 0 {
		for _, sl := range into.slots(dir) {
			if st.empty() {
				break
			}
			st = s.tryMoveInItem(from, into, st, sl, dir)
		}
		return st
	}
	n := into.size()
	for i := 0; i < n && !st.empty(); i++ {
		st = s.tryMoveInItem(from, into, st, i, dir)
	}
	return st
}

// tryMoveInItem は HopperBlockEntity.tryMoveInItem。
func (s *Server) tryMoveInItem(from, into *cview, st stack, slot, dir int) stack {
	cur := into.at(slot)
	if !into.canPlaceItemInContainer(st, slot, dir) {
		return st
	}
	success := false
	wasEmpty := into.isEmpty()
	if cur.empty() {
		put := st
		if mx := item.MaxStack(put.id); put.n > mx { // setItem の limitSize
			put.n = mx
		}
		into.setItem(slot, put)
		st = stack{}
		success = true
	} else if canMergeItems(*cur, st) {
		space := item.MaxStack(st.id) - cur.n
		count := min(st.n, space)
		st.n -= count
		cur.n += count
		if st.n <= 0 {
			st = stack{}
		}
		success = count > 0
	}
	if success {
		if h := into.hopper(); wasEmpty && h != nil && !h.isOnCustomCooldown() {
			k := int32(0)
			if from != nil {
				if fh := from.hopper(); fh != nil && h.ticked >= fh.ticked {
					k = 1
				}
			}
			h.cooldown = hopperMoveTime - k
		}
		into.changed()
	}
	return st
}

// tryTakeInItemFromSlot は HopperBlockEntity.tryTakeInItemFromSlot。
func (s *Server) tryTakeInItemFromSlot(hv, src *cview, slot, dir int) bool {
	st := src.at(slot)
	if st.empty() || !src.canTakeItemFromContainer(*st, slot, dir) {
		return false
	}
	backup := *st
	one := *st
	one.n = 1
	st.n--
	if st.n <= 0 {
		*st = stack{}
	}
	if rest := s.hopperAddItem(src, hv, one, -1); rest.empty() {
		src.changed()
		return true
	}
	if backup.n == 1 {
		src.setItem(slot, backup)
	} else {
		src.at(slot).n = backup.n
	}
	return false
}

// itemEntityStack は ItemEntity の山を stack にする。
func itemEntityStack(it *entity.Item) stack { return stackFromEntity(it.Stack) }

func stackFromEntity(e entity.Stack) stack {
	return stack{id: item.ID(e.Item), n: int32(e.Count), dmg: int32(e.Damage), ench: e.Ench, chg: e.Chg, comp: e.Comp}
}

// discardItemEntity は ItemEntity.discard(すぐ消して、クライアントに知らせる)。
func (s *Server) discardItemEntity(it *entity.Item) {
	it.Removed = true
	pk := proto.NewPacket(proto.PEntityDestroy)
	pk.VarInt(1)
	pk.VarInt(it.ID)
	delete(s.items, it.ID)
	s.broadcastJoined(pk.Frame())
}

// hopperAddItemEntity は HopperBlockEntity.addItem(container, itemEntity)(全部入ったときだけ true)。
func (s *Server) hopperAddItemEntity(hv *cview, it *entity.Item) bool {
	rest := s.hopperAddItem(nil, hv, itemEntityStack(it), -1)
	if rest.empty() {
		s.discardItemEntity(it)
		return true
	}
	if int(rest.n) != it.Stack.Count {
		it.Stack.Count = int(rest.n)
		s.broadcastJoined(itemDataPacket(it))
	}
	return false
}

// suckAabb は Hopper.SUCK_AABB(ブロックの中の相対座標 0,11/16,0 〜 1,2,1)。
func hopperSuckBox(x, y, z int) entity.AABB {
	return entity.AABB{MinX: float64(x), MinY: float64(y) + 11.0/16, MinZ: float64(z), MaxX: float64(x + 1), MaxY: float64(y + 2), MaxZ: float64(z + 1)}
}

func aabbIntersects(a, b entity.AABB) bool {
	return a.MinX < b.MaxX && a.MaxX > b.MinX && a.MinY < b.MaxY && a.MaxY > b.MinY && a.MinZ < b.MaxZ && a.MaxZ > b.MinZ
}

// suckInItems は HopperBlockEntity.suckInItems。
func (s *Server) suckInItems(h *hopper) bool {
	x, y, z := h.pos[0], h.pos[1], h.pos[2]
	hv := &cview{s: s, cs: []*container{h.c}}
	if src := s.viewAt(x, y+1, z); src != nil {
		defer src.release()
		for _, sl := range src.slots(0) {
			if s.tryTakeInItemFromSlot(hv, src, sl, 0) {
				return true
			}
		}
		return false
	}
	above := &blockstate.States[s.level.Get(x, y+1, z)]
	blocks := above.FullCollision && above.Block != "minecraft:beehive" && above.Block != "minecraft:bee_nest" // isGridAligned && 完全なブロックの当たり判定 && DOES_NOT_BLOCK_HOPPERS でない
	if !blocks {
		box := hopperSuckBox(x, y, z)
		for _, it := range s.sortedItems() {
			if !it.Removed && aabbIntersects(it.Box(), box) && s.hopperAddItemEntity(hv, it) {
				return true
			}
		}
	}
	return false
}

// sortedItems は落ちているアイテムを ID 順に(バニラはエンティティの並び順)。
func (s *Server) sortedItems() []*entity.Item {
	out := make([]*entity.Item, 0, len(s.items))
	for _, it := range s.items {
		out = append(out, it)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// ejectItems は HopperBlockEntity.ejectItems。
func (s *Server) ejectItems(h *hopper, facing int) bool {
	step := dirStep[facing]
	dst := s.viewAt(h.pos[0]+step[0], h.pos[1]+step[1], h.pos[2]+step[2])
	if dst == nil {
		return false
	}
	defer dst.release()
	dir := facing ^ 1
	full := true
	for _, sl := range dst.slots(dir) {
		st := dst.at(sl)
		if st.empty() || st.n < item.MaxStack(st.id) {
			full = false
			break
		}
	}
	if full {
		return false
	}
	hv := &cview{s: s, cs: []*container{h.c}}
	for i := range h.c.items {
		cur := h.c.items[i]
		if cur.empty() {
			continue
		}
		one := cur
		one.n = 1
		h.c.items[i].n--
		if h.c.items[i].n <= 0 {
			h.c.items[i] = stack{}
		}
		if rest := s.hopperAddItem(hv, dst, one, dir); rest.empty() {
			dst.changed()
			return true
		}
		h.c.items[i] = cur
	}
	return false
}

var dirStep = [6][3]int{{0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0}}

// tryMoveItems は HopperBlockEntity.tryMoveItems(action は吸い込み)。
func (s *Server) tryMoveItems(h *hopper, state uint16, action func() bool) bool {
	st := &blockstate.States[state]
	if h.isOnCooldown() || st.Props["enabled"] != "true" {
		return false
	}
	changed := false
	hv := &cview{s: s, cs: []*container{h.c}}
	if !hv.isEmpty() {
		changed = s.ejectItems(h, dirByName[st.Props["facing"]])
	}
	if !h.inventoryFull() {
		if action() {
			changed = true
		}
	}
	if changed {
		h.cooldown = hopperMoveTime
		s.saveContainer(h.c)
		return true
	}
	return false
}

// pushItemsTick は HopperBlockEntity.pushItemsTick。
func (s *Server) pushItemsTick(h *hopper) {
	h.cooldown--
	h.ticked = s.world.gameTime
	if !h.isOnCooldown() {
		h.cooldown = 0
		state := s.level.Get(h.pos[0], h.pos[1], h.pos[2])
		s.tryMoveItems(h, state, func() bool { return s.suckInItems(h) })
	}
}

// hopperEntityInside は HopperBlockEntity.entityInside(落ちているアイテムがホッパーのブロックに触れたとき、その場で吸い込む)。
func (s *Server) hopperEntityInside(it *entity.Item) {
	b := it.Box()
	for x := int(math.Floor(b.MinX)); x <= int(math.Floor(b.MaxX)); x++ {
		for y := int(math.Floor(b.MinY)); y <= int(math.Floor(b.MaxY)); y++ {
			for z := int(math.Floor(b.MinZ)); z <= int(math.Floor(b.MaxZ)); z++ {
				if it.Removed {
					return
				}
				state := s.level.Get(x, y, z)
				if blockstate.States[state].Block != "minecraft:hopper" || !aabbIntersects(b, hopperSuckBox(x, y, z)) {
					continue
				}
				if h := s.hopperAt(x, y, z); h != nil && itemEntityStack(it).n > 0 {
					h.c.seen = s.tick
					s.tryMoveItems(h, state, func() bool { return s.hopperAddItemEntity(&cview{s: s, cs: []*container{h.c}}, it) })
				}
			}
		}
	}
}

// tickBlockEntities はメモリにある全チャンクのホッパーと醸造台を 1 tick 進める(BlockEntityTicker)。
func (s *Server) tickBlockEntities() {
	for _, col := range s.level.Columns() {
		if len(col.BlockEntities) == 0 {
			continue
		}
		// 動かしている間にブロックエンティティの表が変わるので、先に対象を集める
		type ent struct {
			k  [3]int
			id string
		}
		var list []ent
		for k, d := range col.BlockEntities {
			id, _ := d["id"].(string)
			if id == "minecraft:hopper" || id == "minecraft:brewing_stand" {
				list = append(list, ent{k, id})
			}
		}
		sort.Slice(list, func(i, j int) bool {
			a, b := list[i].k, list[j].k
			if a[1] != b[1] {
				return a[1] < b[1]
			}
			if a[2] != b[2] {
				return a[2] < b[2]
			}
			return a[0] < b[0]
		})
		for _, e := range list {
			s.tickBlockEntity(col, e.k, e.id)
		}
	}
	for k, c := range s.containers {
		if c.persistent() && c.f == nil && c.seen != s.tick && len(c.viewers) == 0 {
			s.saveContainer(c)
			delete(s.containers, k)
		}
	}
}

func (s *Server) tickBlockEntity(col *chunk.Column, k [3]int, id string) {
	if blockstate.BlockEntityType(col.Get(k[0]&15, k[1], k[2]&15)) != id {
		return // ブロックはもうない
	}
	switch id {
	case "minecraft:hopper":
		h := s.hopperAt(k[0], k[1], k[2])
		if h == nil {
			return
		}
		h.c.seen = s.tick
		s.pushItemsTick(h)
	case "minecraft:brewing_stand":
		b := s.brewStandAt(k[0], k[1], k[2])
		if b == nil {
			return
		}
		b.c.seen = s.tick
		s.tickBrewStandEntry(b, col)
	}
}

// ensureBlockEntity は置かれたホッパー・醸造台にブロックエンティティを作る(ティックの対象になるように)。
func (s *Server) ensureBlockEntity(x, y, z int) {
	kind := blockstate.BlockEntityType(s.level.Get(x, y, z))
	if kind != "minecraft:hopper" && kind != "minecraft:brewing_stand" {
		return
	}
	if s.beData(x, y, z) != nil {
		return
	}
	d := map[string]any{"id": kind, "x": int32(x), "y": int32(y), "z": int32(z)}
	if kind == "minecraft:hopper" {
		d["TransferCooldown"] = int32(-1)
	}
	s.level.Column(x>>4, z>>4).SetBlockEntity(x, y, z, d)
}

// openHopper は HopperBlock.useWithoutItem(generic の 5 スロットの画面)。
func (s *Server) openHopper(p *Player, x, y, z int) {
	if p.gamemode == 3 {
		return
	}
	h := s.hopperAt(x, y, z)
	if h == nil {
		return
	}
	p.closeMenu(false)
	nextContainer = nextContainer%100 + 1
	m := &menu{id: nextContainer, conts: []*container{h.c}}
	p.menu = m
	h.c.viewers[p] = true
	pk := proto.NewPacket(pOpenScreen)
	pk.VarInt(m.id)
	pk.VarInt(menuHopper)
	pk.Write(command.Encode(command.Msg{"translate": "container.hopper"}))
	p.send(pk.Frame())
	p.sendMenu()
}

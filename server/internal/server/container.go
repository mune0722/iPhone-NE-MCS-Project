package server

import (
	"crypto/rand"
	mrand "math/rand/v2"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/command"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/entity"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

// チェスト(ChestBlockEntity / ChestMenu)。中身はチャンクの block_entities(バニラと同じ Items の形)に置き、
// 開いている間はここで持つ。同じチェストを複数人が開くと中身は共有される。

var (
	pBlockEvent       = vanilla.Packet("play", "clientbound", "block_event")
	pContainerCloseCB = vanilla.Packet("play", "clientbound", "container_close")
	pSound            = vanilla.Packet("play", "clientbound", "sound")
	menuGeneric3      = vanilla.Registries["minecraft:menu"]["minecraft:generic_9x3"]
	menuGeneric6      = vanilla.Registries["minecraft:menu"]["minecraft:generic_9x6"]
	menuGeneric3x3    = vanilla.Registries["minecraft:menu"]["minecraft:generic_3x3"]
)

type container struct {
	pos     [3]int
	kind    string // ブロックエンティティの種類
	items   []stack
	viewers map[*Player]bool
	opened  int        // 前に知らせた人数
	f       *furnace   // かまど・燻製器・溶鉱炉なら、その状態(items は共有)
	bs      *brewStand // 醸造台ならその状態(items は共有)
	hp      *hopper    // ホッパーならその状態(items は共有)
	seen    int64      // 最後に tick したときの s.tick(bs・hp が動き続けるかの判定)
}

// beKind はその位置のブロックエンティティの種類(ブロックが消えたあとは、保存データの id)。
func (s *Server) beKind(x, y, z int) string {
	if k := blockstate.BlockEntityType(s.level.Get(x, y, z)); k != "" {
		return k
	}
	if d := s.beData(x, y, z); d != nil {
		id, _ := d["id"].(string)
		return id
	}
	return ""
}

func (s *Server) beData(x, y, z int) map[string]any {
	return s.level.Column(x>>4, z>>4).BlockEntity(x, y, z)
}

// openContainer は位置のコンテナを(なければ保存データから)用意する。
func (s *Server) openContainer(x, y, z int, size int) *container {
	k := [3]int{x, y, z}
	if c := s.containers[k]; c != nil {
		return c
	}
	if f := s.furnaceAt(x, y, z); f != nil {
		return f.c
	}
	switch s.beKind(x, y, z) {
	case "minecraft:brewing_stand":
		return s.brewStandAt(x, y, z).c
	case "minecraft:hopper":
		return s.hopperAt(x, y, z).c
	}
	c := &container{pos: k, kind: s.beKind(x, y, z), items: make([]stack, size), viewers: map[*Player]bool{}}
	if d := s.beData(x, y, z); d != nil {
		if list, ok := d["Items"].([]any); ok {
			for _, e := range list {
				m, _ := e.(map[string]any)
				slot, ok := m["Slot"].(int8)
				if ok && int(slot) >= 0 && int(slot) < size {
					c.items[slot] = nbtStack(m)
				}
			}
		}
	}
	s.containers[k] = c
	return c
}

// saveContainer は中身を block_entities に書き戻す(ContainerHelper.saveAllItems、空のスロットは書かない)。
func (s *Server) saveContainer(c *container) {
	x, y, z := c.pos[0], c.pos[1], c.pos[2]
	col := s.level.Column(x>>4, z>>4)
	d := col.BlockEntity(x, y, z)
	if d == nil {
		d = map[string]any{"id": c.kind, "x": int32(x), "y": int32(y), "z": int32(z)}
	}
	list := []any{}
	for i, st := range c.items {
		if !st.empty() {
			m := itemNBT(st)
			m["Slot"] = int8(i)
			list = append(list, m)
		}
	}
	if len(list) == 0 {
		delete(d, "Items")
	} else {
		d["Items"] = list
	}
	if c.f != nil {
		c.f.writeNBT(d)
	}
	if c.bs != nil {
		c.bs.writeNBT(d)
	}
	if c.hp != nil {
		c.hp.writeNBT(d)
	}
	col.SetBlockEntity(x, y, z, d)
}

// chestPartner は 2 つ続きのチェストのもう片方(ChestBlock.getConnectedDirection)。
func chestPartner(st *blockstate.State, x, y, z int) (int, int, int, bool) {
	t := st.Props["type"]
	if t == "" || t == "single" {
		return 0, 0, 0, false
	}
	dirs := map[string][2]int{"north": {0, -1}, "east": {1, 0}, "south": {0, 1}, "west": {-1, 0}}
	cw := map[string]string{"north": "east", "east": "south", "south": "west", "west": "north"}
	ccw := map[string]string{"north": "west", "west": "south", "south": "east", "east": "north"}
	f := st.Props["facing"]
	d := cw[f] // LEFT → 時計回り
	if t == "right" {
		d = ccw[f]
	}
	v := dirs[d]
	return x + v[0], y, z + v[1], true
}

// openChest は ChestBlock.useWithoutItem(上がふさがっていれば開かない)。
func (s *Server) openChest(p *Player, x, y, z int) {
	if p.gamemode == 3 {
		// スペクテイターは中身を見られるが、ここでは未対応
		return
	}
	st := &blockstate.States[s.level.Get(x, y, z)]
	blocked := func(x, y, z int) bool { return blockstate.States[s.level.Get(x, y+1, z)].Conductor } // isRedstoneConductor(猫は未対応)
	if blocked(x, y, z) {
		return
	}
	first := [3]int{x, y, z}
	var second *[3]int
	if px, py, pz, ok := chestPartner(st, x, y, z); ok {
		pst := &blockstate.States[s.level.Get(px, py, pz)]
		if pst.Block == st.Block && pst.Props["type"] != "" && pst.Props["type"] != st.Props["type"] {
			if blocked(px, py, pz) {
				return
			}
			other := [3]int{px, py, pz}
			// DoubleBlockCombiner: RIGHT が FIRST(上半分)
			if st.Props["type"] == "right" {
				second = &other
			} else {
				second, first = &first, other
			}
		}
	}
	p.closeMenu(false)
	nextContainer = nextContainer%100 + 1
	m := &menu{id: nextContainer}
	c1 := s.openContainer(first[0], first[1], first[2], 27)
	m.conts = []*container{c1}
	title := "container.chest"
	kind := menuGeneric3
	if second != nil {
		m.conts = append(m.conts, s.openContainer(second[0], second[1], second[2], 27))
		title, kind = "container.chestDouble", menuGeneric6
	}
	p.menu = m
	for _, c := range m.conts {
		c.viewers[p] = true
		s.chestOpenCount(c)
	}
	pk := proto.NewPacket(pOpenScreen)
	pk.VarInt(m.id)
	pk.VarInt(kind)
	pk.Write(command.Encode(command.Msg{"translate": title}))
	p.send(pk.Frame())
	p.sendMenu()
}

// chestOpenCount は ContainerOpenersCounter:開いている人数をふた(block_event 1)で知らせ、0↔1 で音を出す。
func (s *Server) chestOpenCount(c *container) {
	if c.kind == "minecraft:dispenser" || c.kind == "minecraft:dropper" || c.kind == "minecraft:hopper" {
		return // DispenserBlockEntity・HopperBlockEntity は開閉の通知も音もない
	}
	n := len(c.viewers)
	x, y, z := c.pos[0], c.pos[1], c.pos[2]
	v := s.level.Get(x, y, z)
	ev := proto.NewPacket(pBlockEvent)
	ev.Position(x, y, z)
	ev.U8(1)
	ev.U8(uint8(n))
	ev.VarInt(vanilla.Registries["minecraft:block"][blockstate.States[v].Block])
	s.broadcastJoined(ev.Frame())
	// ChestBlockEntity.playSound(2 つ続きなら LEFT 側から、つなぎ目の位置で鳴らす)
	prev := c.opened
	c.opened = n
	snd := ""
	if prev == 0 && n > 0 {
		snd = "minecraft:block.chest.open"
	} else if prev > 0 && n == 0 {
		snd = "minecraft:block.chest.close"
	}
	st := &blockstate.States[v]
	if snd == "" || st.Props["type"] == "right" {
		return
	}
	sx, sy, sz := float64(x)+0.5, float64(y)+0.5, float64(z)+0.5
	if px, _, pz, ok := chestPartner(st, x, y, z); ok {
		sx += float64(px-x) * 0.5
		sz += float64(pz-z) * 0.5
	}
	s.playSound(snd, 4, sx, sy, sz, 0.5, mrand.Float32()*0.1+0.9)
}

// playSound は ClientboundSoundPacket(source: 4 = BLOCKS)。
func (s *Server) playSound(name string, source int32, x, y, z float64, volume, pitch float32) {
	id, ok := vanilla.Registries["minecraft:sound_event"][name]
	if !ok {
		return
	}
	pk := proto.NewPacket(pSound)
	pk.VarInt(id + 1)
	pk.VarInt(source)
	pk.I32(int32(floorF(x * 8)))
	pk.I32(int32(floorF(y * 8)))
	pk.I32(int32(floorF(z * 8)))
	pk.F32(volume)
	pk.F32(pitch)
	pk.I64(mrand.Int64())
	s.broadcastJoined(pk.Frame())
}

// containerChanged は中身が変わったとき:保存し、ほかに開いている人に送り直す。
func (s *Server) containerChanged(p *Player) {
	m := p.cur()
	for _, c := range m.conts {
		s.saveContainer(c)
		for v := range c.viewers {
			if v != p {
				v.sendMenu()
			}
		}
	}
}

func (s *Server) closeContainers(p *Player, m *menu) {
	for _, c := range m.conts {
		delete(c.viewers, p)
		if !c.persistent() || c.hp != nil {
			s.chestOpenCount(c)
		}
		if len(c.viewers) == 0 {
			s.saveContainer(c)
			if !c.persistent() { // かまど・醸造台・ホッパーは開いていなくても動くので残す
				delete(s.containers, c.pos)
			}
		}
	}
}

// dropContainer は Containers.dropContents(ブロックを壊したとき、中身をばらまく)。
func (s *Server) dropContainer(x, y, z int) {
	k := [3]int{x, y, z}
	c := s.containers[k]
	if c == nil {
		d := s.beData(x, y, z)
		if d == nil {
			return
		}
		kind, _ := d["id"].(string)
		size := containerSize(kind)
		if size == 0 {
			size = 27
		}
		c = s.openContainer(x, y, z, size)
	}
	for v := range c.viewers {
		id := v.cur().id
		v.closeMenu(false)
		cl := proto.NewPacket(pContainerCloseCB)
		cl.VarInt(id)
		v.send(cl.Frame())
	}
	for _, st := range c.items {
		s.dropItemStack(float64(x), float64(y), float64(z), st)
	}
	delete(s.containers, k)
}

// dropItemStack は Containers.dropItemStack(10〜30 個ずつに分けて、少しずつ違う向きに飛ばす)。
func (s *Server) dropItemStack(x, y, z float64, st stack) {
	const w = 0.25 // EntityType.ITEM の幅
	tri := func(c, r float64) float64 { return c + r*(mrand.Float64()-mrand.Float64()) }
	for !st.empty() {
		n := min(st.n, int32(mrand.IntN(21)+10))
		st.n -= n
		it := &entity.Item{
			ID: s.nextEID,
			X:  floorF(x) + mrand.Float64()*(1-w) + w/2,
			Y:  floorF(y) + mrand.Float64()*(1-w),
			Z:  floorF(z) + mrand.Float64()*(1-w) + w/2,
			VX: tri(0, 0.11485000171139836), VY: tri(0.2, 0.11485000171139836), VZ: tri(0, 0.11485000171139836),
			Stack:       entity.Stack{Item: item.Name(st.id), Count: int(n), Damage: int(st.dmg), Ench: st.ench, Chg: st.chg, Comp: st.comp},
			PickupDelay: entity.DefaultPickupDelay,
			MaxStack:    int(item.MaxStack(st.id)),
		}
		rand.Read(it.UUID[:])
		s.nextEID++
		s.items[it.ID] = it
		s.broadcastJoined(s.itemSpawnPackets(it)...)
	}
}

func floorF(v float64) float64 {
	i := float64(int64(v))
	if v < i {
		i--
	}
	return i
}

// removeBlockEntity はブロックが消えたときに呼ぶ(コンテナなら中身をばらまく)。
func (s *Server) removeBlockEntity(x, y, z int, drop bool) {
	if f := s.furnaceAt(x, y, z); f != nil {
		s.breakFurnace(f, drop)
	} else if drop {
		s.dropContainer(x, y, z)
	} else {
		delete(s.containers, [3]int{x, y, z})
	}
	col := s.level.Column(x>>4, z>>4)
	if col.BlockEntity(x, y, z) != nil {
		col.SetBlockEntity(x, y, z, nil)
	}
}

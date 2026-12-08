package server

import (
	"crypto/rand"
	mrand "math/rand/v2"
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/command"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/entity"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
)

// ディスペンサー・ドロッパー(DispenserBlock.dispenseFrom / DropperBlock.dispenseFrom / DefaultDispenseItemBehavior)。
// 品物ごとの専用の動きは dispense_items.go(未実装の登録分は DEFAULT_BEHAVIOR の投げ出しになる)。

// spawnItemEntity は ItemEntity(level, x, y, z, stack) を速度つきで出す。
func (s *Server) spawnItemEntity(x, y, z, vx, vy, vz float64, st stack) {
	it := &entity.Item{
		ID: s.nextEID, X: x, Y: y, Z: z, VX: vx, VY: vy, VZ: vz,
		Stack:       entity.Stack{Item: item.Name(st.id), Count: int(st.n), Damage: int(st.dmg), Ench: st.ench, Chg: st.chg, Comp: st.comp},
		PickupDelay: entity.DefaultPickupDelay,
		MaxStack:    int(item.MaxStack(st.id)),
	}
	rand.Read(it.UUID[:])
	s.nextEID++
	s.items[it.ID] = it
	s.broadcastJoined(s.itemSpawnPackets(it)...)
}

// triangle は RandomSource.triangle(center, maxDeviation) = center + maxDeviation * (nextDouble - nextDouble)。
func triangle(c, d float64) float64 { return c + d*(mrand.Float64()-mrand.Float64()) }

// dispenseSpawnItem は DefaultDispenseItemBehavior.spawnItem(level, stack, 6, direction, position)。
func (s *Server) dispenseSpawnItem(st stack, dir int, px, py, pz float64) {
	if dir <= 1 { // Axis.Y
		py -= 0.125
	} else {
		py -= 0.15625
	}
	step := [6][3]float64{{0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0}}[dir]
	d4 := mrand.Float64()*0.1 + 0.2
	acc := 0.0172275 * 6
	s.spawnItemEntity(px, py, pz, triangle(step[0]*d4, acc), triangle(0.2, acc), triangle(step[2]*d4, acc), st)
}

var dirByName = map[string]int{"down": 0, "up": 1, "north": 2, "south": 3, "west": 4, "east": 5}

// dispenseFrom は DispenserBlock.dispenseFrom / DropperBlock.dispenseFrom。
func (s *Server) dispenseFrom(x, y, z int) {
	state := s.level.Get(x, y, z)
	st := &blockstate.States[state]
	dropper := st.Block == "minecraft:dropper"
	c := s.openContainer(x, y, z, 9)
	if blockstate.BlockEntityType(state) == "" {
		return
	}
	defer func() {
		s.saveContainer(c)
		for v := range c.viewers {
			v.sendMenu()
		}
		if len(c.viewers) == 0 {
			delete(s.containers, c.pos)
		}
	}()
	// DispenserBlockEntity.getRandomSlot:中身のあるスロットを等確率に 1 つ選ぶ(リザーバー抽選)
	slot, count := -1, 1
	for i := range c.items {
		if !c.items[i].empty() {
			n := count
			count++
			if mrand.IntN(n) == 0 {
				slot = i
			}
		}
	}
	if slot < 0 {
		mobWorld{s}.LevelEvent(1001, x, y, z, 0)
		return
	}
	dir := dirByName[st.Props["facing"]]
	step := [6][3]int{{0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0}}[dir]
	cur := c.items[slot]
	if dropper {
		if dst := s.containersAt(x+step[0], y+step[1], z+step[2]); dst != nil {
			one := cur
			one.n = 1
			rest := s.addItemTo(dst, one)
			cur.n--
			if !rest.empty() {
				cur.n++ // 入らなかったら減らさない(copy のまま)
			}
			if cur.n == 0 {
				cur = stack{}
			}
			c.items[slot] = cur
			return
		}
	}
	d := &dispenseCtx{c: c, slot: slot, x: x, y: y, z: z, dir: dir, step: step}
	if !dropper {
		if handled, ok := s.dispenseBehavior(d, &cur); handled {
			if cur.n <= 0 {
				cur = stack{}
			}
			c.items[slot] = cur
			if ok { // OptionalDispenseItemBehavior.playSound:成功 1000・失敗 1001、アニメーションは既定
				mobWorld{s}.LevelEvent(1000, x, y, z, 0)
			} else {
				mobWorld{s}.LevelEvent(1001, x, y, z, 0)
			}
			mobWorld{s}.LevelEvent(2000, x, y, z, int32(dir))
			return
		}
	}
	// DefaultDispenseItemBehavior.dispense(ドロッパーは DISPENSE_BEHAVIOUR = 同じ既定の動き)
	s.defaultDispense(d, &cur)
	c.items[slot] = cur
}

// dispenseCtx は 1 回の dispenseFrom の BlockSource(ディスペンサー・向き・中身)。
type dispenseCtx struct {
	c       *container
	slot    int
	x, y, z int
	dir     int
	step    [3]int
}

// front は前のマス(BlockPos.relative(facing))。
func (d *dispenseCtx) front() (int, int, int) {
	return d.x + d.step[0], d.y + d.step[1], d.z + d.step[2]
}

// defaultExecute は DefaultDispenseItemBehavior.execute:1 つ分けて、前に投げ出す。
func (s *Server) defaultExecute(d *dispenseCtx, cur *stack) {
	one := *cur
	one.n = 1
	cur.n--
	if cur.n == 0 {
		*cur = stack{}
	}
	fx, fy, fz := float64(d.x)+0.5+0.7*float64(d.step[0]), float64(d.y)+0.5+0.7*float64(d.step[1]), float64(d.z)+0.5+0.7*float64(d.step[2])
	s.dispenseSpawnItem(one, d.dir, fx, fy, fz)
}

// defaultDispense は DefaultDispenseItemBehavior.dispense(execute のあとに 1000 の音と向きのアニメーション 2000)。
func (s *Server) defaultDispense(d *dispenseCtx, cur *stack) {
	s.defaultExecute(d, cur)
	mobWorld{s}.LevelEvent(1000, d.x, d.y, d.z, 0)
	mobWorld{s}.LevelEvent(2000, d.x, d.y, d.z, int32(d.dir))
}

// containersAt は HopperBlockEntity.getContainerAt の、ブロックのコンテナ(2 つ続きのチェストは CompoundContainer の順)。無ければ nil。
func (s *Server) containersAt(x, y, z int) []*container {
	state := s.level.Get(x, y, z)
	st := &blockstate.States[state]
	switch {
	case st.Block == "minecraft:chest" || st.Block == "minecraft:trapped_chest":
		first := [3]int{x, y, z}
		var second *[3]int
		if px, py, pz, ok := chestPartner(st, x, y, z); ok {
			pst := &blockstate.States[s.level.Get(px, py, pz)]
			if pst.Block == st.Block && pst.Props["type"] != "" && pst.Props["type"] != st.Props["type"] {
				other := [3]int{px, py, pz}
				if st.Props["type"] == "right" {
					second = &other
				} else {
					second, first = &first, other
				}
			}
		}
		out := []*container{s.openContainer(first[0], first[1], first[2], 27)}
		if second != nil {
			out = append(out, s.openContainer(second[0], second[1], second[2], 27))
		}
		return out
	case st.Block == "minecraft:barrel" || strings.HasSuffix(st.Block, "shulker_box"):
		return []*container{s.openContainer(x, y, z, 27)}
	case st.Block == "minecraft:dispenser" || st.Block == "minecraft:dropper":
		return []*container{s.openContainer(x, y, z, 9)}
	}
	return nil
}

// addItemTo は HopperBlockEntity.addItem(src, dst, stack, direction) の、サイドなしのコンテナ版:
// 前のスロットから順に、空きなら入れ、同じ物なら最大スタックまで足す。入りきらなかった分を返す。
func (s *Server) addItemTo(dst []*container, st stack) stack {
	shulker := len(dst) == 1 && strings.HasSuffix(blockstate.States[s.level.Get(dst[0].pos[0], dst[0].pos[1], dst[0].pos[2])].Block, "shulker_box")
	if shulker && strings.HasSuffix(item.Name(st.id), "shulker_box") {
		return st // ShulkerBoxBlockEntity.canPlaceItem:シュルカーボックスは入れられない
	}
	maxs := item.MaxStack(st.id)
	changed := map[*container]bool{}
	for _, c := range dst {
		for i := range c.items {
			if st.empty() {
				break
			}
			cur := c.items[i]
			if cur.empty() {
				put := st
				if put.n > 64 {
					put.n = 64
				}
				c.items[i] = put
				st.n -= put.n
				changed[c] = true
			} else if sameItem(cur, st) && cur.n < maxs && cur.n < 64 {
				n := min(st.n, min(maxs, 64)-cur.n)
				cur.n += n
				st.n -= n
				c.items[i] = cur
				changed[c] = true
			}
		}
	}
	for c := range changed {
		s.saveContainer(c)
		for v := range c.viewers {
			v.sendMenu()
		}
		if len(c.viewers) == 0 {
			delete(s.containers, c.pos)
		}
	}
	if st.n <= 0 {
		return stack{}
	}
	return st
}

// openDispenser は DispenserBlock.useWithoutItem(中身を見る generic_3x3)。
func (s *Server) openDispenser(p *Player, x, y, z int) {
	if p.gamemode == 3 {
		return
	}
	st := &blockstate.States[s.level.Get(x, y, z)]
	p.closeMenu(false)
	nextContainer = nextContainer%100 + 1
	m := &menu{id: nextContainer}
	c := s.openContainer(x, y, z, 9)
	m.conts = []*container{c}
	p.menu = m
	c.viewers[p] = true
	title := "container.dispenser"
	if st.Block == "minecraft:dropper" {
		title = "container.dropper"
	}
	pk := proto.NewPacket(pOpenScreen)
	pk.VarInt(m.id)
	pk.VarInt(menuGeneric3x3)
	pk.Write(command.Encode(command.Msg{"translate": title}))
	p.send(pk.Frame())
	p.sendMenu()
}

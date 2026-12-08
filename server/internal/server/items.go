package server

import (
	"crypto/rand"
	mrand "math/rand/v2"
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/chunk"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/command"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/entity"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/item"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/level"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/loot"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

var (
	itemEntityType = vanilla.Registries["minecraft:entity_type"]["minecraft:item"]
	pTakeItem      = vanilla.Packet("play", "clientbound", "take_item_entity")
	pEntityData    = vanilla.Packet("play", "clientbound", "set_entity_data")
	pEntityMotion  = vanilla.Packet("play", "clientbound", "set_entity_motion")
)

// itemWorld はアイテムの動きに使う世界(読み込まれていないチャンクは固体の壁)。
type itemWorld struct{ l *level.Level }

var fullBox = [][6]float64{{0, 0, 0, 1, 1, 1}}

func (w itemWorld) state(x, y, z int) (uint16, bool) {
	if y < chunk.MinY || y >= chunk.MinY+chunk.Height {
		return 0, true
	}
	c := w.l.Peek(x>>4, z>>4)
	if c == nil {
		return 0, false
	}
	return c.Get(x&15, y, z&15), true
}

func (w itemWorld) Boxes(x, y, z int) [][6]float64 {
	v, ok := w.state(x, y, z)
	if !ok {
		return fullBox
	}
	return blockstate.States[v].Collision
}

// Friction は Block.getFriction(既定 0.6)。
func (w itemWorld) Friction(x, y, z int) float64 {
	v, _ := w.state(x, y, z)
	switch blockstate.States[v].Block {
	case "minecraft:ice", "minecraft:packed_ice", "minecraft:frosted_ice":
		return 0.98
	case "minecraft:blue_ice":
		return 0.989
	case "minecraft:slime_block":
		return 0.8
	}
	return 0.6
}

// Fluid は FluidState の種類と高さ(上が同じ液体なら 1、そうでなければ量/9)。
func (w itemWorld) Fluid(x, y, z int) (int, float64) {
	v, _ := w.state(x, y, z)
	f := blockstate.States[v].Fluid
	if f == nil {
		return 0, 0
	}
	kind := 1
	if strings.Contains(f.Type, "lava") {
		kind = 2
	}
	if u, _ := w.state(x, y+1, z); blockstate.States[u].Fluid != nil && (strings.Contains(blockstate.States[u].Fluid.Type, "lava") == (kind == 2)) {
		return kind, 1
	}
	return kind, float64(float32(f.Amount) / 9)
}

// dropBlockLoot は Block.dropResources:サバイバル・アドベンチャーで、道具が合っていればルートテーブルを引いて落とす。
func (s *Server) dropBlockLoot(p *Player, x, y, z int, old uint16) {
	if p.gamemode == 1 || p.gamemode == 3 || !s.rules.Bool("block_drops") {
		return
	}
	s.dropBlockLootWith(itemNames[p.inv[36+p.held].id], x, y, z, old)
}

// dropBlockLootNoTool は道具なし(素手)でのドロップ(/fill destroy など)。
func (s *Server) dropBlockLootNoTool(x, y, z int, old uint16) { s.dropBlockLootWith("", x, y, z, old) }

func (s *Server) dropBlockLootWith(held string, x, y, z int, old uint16) {
	st := &blockstate.States[old]
	if st.Air || !loot.HasTable(st.Block) {
		return
	}
	if !item.HasCorrectToolForDrops(held, st.Block, st.NeedsTool) {
		return
	}
	drops, err := loot.Drops(&loot.Context{
		Rand: s.lootSeq.Get(loot.SequenceName(st.Block)), Block: st.Block, Props: st.Props,
		Tool: &loot.Tool{Item: held}, HasEntity: true,
		BlockAt: func(dx, dy, dz int) (string, map[string]string) {
			b := &blockstate.States[s.level.Get(x+dx, y+dy, z+dz)]
			return b.Block, b.Props
		},
	})
	if err != nil {
		s.Logs.Err("ドロップの計算に失敗: %v", err)
		return
	}
	for _, d := range drops {
		s.popResource(x, y, z, d)
	}
}

// explosionDrops は爆発で壊れたブロックのドロップ(道具なし。道具の指定は見ない)。decay なら爆発の半径で減る。
func (s *Server) explosionDrops(x, y, z int, old uint16, radius *float32) []loot.Stack {
	st := &blockstate.States[old]
	if st.Air || !loot.HasTable(st.Block) {
		return nil
	}
	drops, err := loot.Drops(&loot.Context{
		Rand: s.lootSeq.Get(loot.SequenceName(st.Block)), Block: st.Block, Props: st.Props,
		Tool: &loot.Tool{}, HasEntity: true, Explosion: radius,
		BlockAt: func(dx, dy, dz int) (string, map[string]string) {
			b := &blockstate.States[s.level.Get(x+dx, y+dy, z+dz)]
			return b.Block, b.Props
		},
	})
	if err != nil {
		s.Logs.Err("ドロップの計算に失敗: %v", err)
		return nil
	}
	return drops
}

// popResource は Block.popResource:ブロックの中心付近にアイテム実体を出す。
func (s *Server) popResource(x, y, z int, st loot.Stack) {
	id, ok := vanilla.Registries["minecraft:item"][st.Item]
	if !ok || st.Count <= 0 {
		return
	}
	nd := func(lo, hi float64) float64 { return lo + mrand.Float64()*(hi-lo) }
	it := &entity.Item{
		ID: s.nextEID,
		X:  float64(x) + 0.5 + nd(-0.25, 0.25),
		Y:  float64(y) + 0.5 + nd(-0.25, 0.25) - entity.Height/2,
		Z:  float64(z) + 0.5 + nd(-0.25, 0.25),
		VX: mrand.Float64()*0.2 - 0.1, VY: 0.2, VZ: mrand.Float64()*0.2 - 0.1,
		Stack:       entity.Stack{Item: st.Item, Count: st.Count},
		PickupDelay: entity.DefaultPickupDelay,
		MaxStack:    int(command.MaxStack(id)),
	}
	rand.Read(it.UUID[:])
	s.nextEID++
	s.items[it.ID] = it
	s.broadcastJoined(s.itemSpawnPackets(it)...)
}

func (s *Server) broadcastJoined(pks ...[]byte) {
	for _, p := range s.players {
		if p.joined {
			for _, b := range pks {
				p.send(b)
			}
		}
	}
}

func (s *Server) itemSpawnPackets(it *entity.Item) [][]byte {
	pk := proto.NewPacket(proto.PSpawnEntity)
	pk.VarInt(it.ID)
	pk.UUID(it.UUID)
	pk.VarInt(itemEntityType)
	pk.F64(it.X)
	pk.F64(it.Y)
	pk.F64(it.Z)
	pk.LpVec3(it.VX, it.VY, it.VZ)
	pk.I8(0)
	pk.I8(0)
	pk.I8(0)
	pk.VarInt(0)
	return [][]byte{pk.Frame(), itemDataPacket(it)}
}

func itemDataPacket(it *entity.Item) []byte {
	pk := proto.NewPacket(pEntityData)
	pk.VarInt(it.ID)
	pk.U8(8)     // ItemEntity.DATA_ITEM
	pk.VarInt(7) // EntityDataSerializers.ITEM_STACK
	writeStack(pk, stack{id: vanilla.Registries["minecraft:item"][it.Stack.Item], n: int32(it.Stack.Count), dmg: int32(it.Stack.Damage), ench: it.Stack.Ench, chg: it.Stack.Chg, comp: it.Stack.Comp})
	pk.U8(0xff)
	return pk.Frame()
}

// tickItems は落ちているアイテムを 1 tick 動かし、合体・拾う・消えるを処理する。
func (s *Server) tickItems() {
	if len(s.items) == 0 {
		return
	}
	w := itemWorld{s.level}
	var gone []int32
	for _, it := range s.items {
		if it.Removed {
			continue
		}
		ox, oy, oz := it.X, it.Y, it.Z
		moves := !it.OnGround || it.VX*it.VX+it.VZ*it.VZ > float64(float32(1.0e-5)) || (it.TickCount+1+int(it.ID))%4 == 0 // Entity.move が呼ばれる(checkInsideBlocks)
		if it.Tick(w) {
			bb := it.Box().Inflate(0.5, 0, 0.5)
			for _, o := range s.items {
				if o != it && !o.Removed && o.Stack.Item == it.Stack.Item && o.Stack.Damage == it.Stack.Damage && o.Stack.Ench == it.Stack.Ench && o.Mergable() && it.Mergable() && bb.Intersects(o.Box()) {
					it.TryMerge(o)
					if o.Removed {
						gone = append(gone, o.ID)
					} else {
						s.broadcastJoined(itemDataPacket(o))
					}
					s.broadcastJoined(itemDataPacket(it))
				}
			}
		}
		if moves && !it.Removed {
			s.hopperEntityInside(it)
			if it.Removed {
				continue
			}
		}
		if it.HasImpulse {
			it.HasImpulse = false
			m := proto.NewPacket(pEntityMotion)
			m.VarInt(it.ID)
			m.LpVec3(it.VX, it.VY, it.VZ)
			s.broadcastJoined(m.Frame())
		}
		// 位置の補正(move_entity_pos)は 26.3 で形式が変わった(VecDelta)ので未対応。クライアントも同じ物理で動かす。
		_, _, _ = ox, oy, oz
		// 拾う(Player.touch → ItemEntity.playerTouch)
		if !it.Removed && it.PickupDelay == 0 {
			for _, p := range s.players {
				if !p.joined || p.gamemode == 3 || p.sv.dead {
					continue
				}
				pb := entity.AABB{MinX: p.x - 0.3, MinY: p.y, MinZ: p.z - 0.3, MaxX: p.x + 0.3, MaxY: p.y + 1.8, MaxZ: p.z + 0.3}.Inflate(1, 0.5, 1)
				if !pb.Intersects(it.Box()) {
					continue
				}
				id := vanilla.Registries["minecraft:item"][it.Stack.Item]
				n := p.giveStack(stack{id: id, dmg: int32(it.Stack.Damage), ench: it.Stack.Ench, chg: it.Stack.Chg, comp: it.Stack.Comp}, int32(it.MaxStack), int32(it.Stack.Count))
				if n <= 0 {
					continue
				}
				tk := proto.NewPacket(pTakeItem)
				tk.VarInt(it.ID)
				tk.VarInt(p.eid)
				tk.VarInt(n)
				s.broadcastJoined(tk.Frame())
				it.Stack.Count -= int(n)
				if it.Stack.Count <= 0 {
					it.Removed = true
				} else {
					s.broadcastJoined(itemDataPacket(it))
				}
				break
			}
		}
		if it.Removed {
			gone = append(gone, it.ID)
		}
	}
	if len(gone) > 0 {
		pk := proto.NewPacket(proto.PEntityDestroy)
		pk.VarInt(int32(len(gone)))
		for _, id := range gone {
			pk.VarInt(id)
			delete(s.items, id)
		}
		s.broadcastJoined(pk.Frame())
	}
}

// sendItems は参加したプレイヤーに、落ちているアイテムを見せる。
func (s *Server) sendItems(p *Player) {
	for _, it := range s.items {
		for _, b := range s.itemSpawnPackets(it) {
			p.send(b)
		}
	}
}

// digAction は ServerPlayerGameMode.handleBlockBreakAction:クリエイティブは即座に壊し、
// サバイバルは 1 tick で壊れるもの以外、掘り終わり(STOP)で進み具合を確かめてから壊す。
// 未対応の補正: 効率エンチャント・採掘速度上昇/低下・水中(水中採掘なし)。空中(足場なし)は 1/5。
func (s *Server) digAction(p *Player, status int32, x, y, z int) {
	if status == 5 { // RELEASE_USE_ITEM(食べるのをやめた・弓を離した)
		s.releaseUse(p)
		p.stopUsing()
		return
	}
	switch p.gamemode {
	case 1:
		if status == 0 {
			s.dig(p, x, y, z)
		}
		return
	case 2, 3: // アドベンチャー(can_break なし)・スペクテイターは壊せない
		if status == 0 || status == 2 {
			s.blockUpdate(x, y, z, nil)
		}
		return
	}
	progress := func() float32 {
		st := &blockstate.States[s.level.Get(x, y, z)]
		f := float32(1)
		if !p.onGround {
			f /= 5
		}
		return item.DestroyProgress(itemNames[p.inv[36+p.held].id], st.Block, st.Hardness, st.NeedsTool, f)
	}
	switch status {
	case 0: // START_DESTROY_BLOCK
		if blockstate.States[s.level.Get(x, y, z)].Air {
			return
		}
		if progress() >= 1 {
			s.dig(p, x, y, z)
			return
		}
		p.digging, p.digPos, p.digStart = true, [3]int{x, y, z}, s.tick
	case 1: // ABORT_DESTROY_BLOCK
		p.digging = false
	case 2: // STOP_DESTROY_BLOCK
		if p.digging && p.digPos == [3]int{x, y, z} {
			if !blockstate.States[s.level.Get(x, y, z)].Air {
				if progress()*float32(s.tick-p.digStart+1) >= 0.7 {
					p.digging = false
					s.dig(p, x, y, z)
					return
				}
				// ServerPlayerGameMode: サーバーの tick が遅れていても、壊し終わるまで待って壊す(hasDelayedDestroy)
				if !p.delayedDig {
					p.delayedDig, p.delayedPos, p.delayedStart = true, [3]int{x, y, z}, p.digStart
				}
			}
		} else {
			s.blockUpdate(x, y, z, nil)
		}
		p.digging = false
	}
}

// tickDelayedDig は ServerPlayerGameMode.tick の hasDelayedDestroy:進みが 1 に達したら壊す。
func (s *Server) tickDelayedDig(p *Player) {
	if !p.delayedDig {
		return
	}
	x, y, z := p.delayedPos[0], p.delayedPos[1], p.delayedPos[2]
	st := &blockstate.States[s.level.Get(x, y, z)]
	if st.Air {
		p.delayedDig = false
		return
	}
	f := float32(1)
	if !p.onGround {
		f /= 5
	}
	if item.DestroyProgress(itemNames[p.inv[36+p.held].id], st.Block, st.Hardness, st.NeedsTool, f)*float32(s.tick-p.delayedStart+1) >= 1 {
		p.delayedDig = false
		s.dig(p, x, y, z)
	}
}

var pTeleportEntity = vanilla.Packet("play", "clientbound", "teleport_entity")

// sendEntityTeleport は ClientboundTeleportEntityPacket(位置・速度・向き・地面にいるか。相対指定なし)。
func (s *Server) sendEntityTeleport(id int32, x, y, z, vx, vy, vz float64, yaw, pitch float32, onGround bool) {
	pk := proto.NewPacket(pTeleportEntity)
	pk.VarInt(id)
	pk.F64(x)
	pk.F64(y)
	pk.F64(z)
	pk.F64(vx)
	pk.F64(vy)
	pk.F64(vz)
	pk.F32(yaw)
	pk.F32(pitch)
	pk.U32(0)
	pk.Bool(onGround)
	s.broadcastJoined(pk.Frame())
}

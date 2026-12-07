package server

import (
	"crypto/rand"
	mrand "math/rand/v2"
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/chunk"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/command"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/entity"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

var fallingBlockEntityType = vanilla.Registries["minecraft:entity_type"]["minecraft:falling_block"]

// spawnFalling は FallingBlockEntity.fall のあとの addFreshEntity:ブロックの中心(x+0.5, y, z+0.5)に落下ブロックを出す。
func (s *Server) spawnFalling(x, y, z int, state uint16) {
	f := entity.NewFalling(s.nextEID, float64(x)+0.5, float64(y), float64(z)+0.5, state)
	rand.Read(f.UUID[:])
	s.nextEID++
	s.fallings[f.ID] = f
	s.broadcastJoined(s.fallingSpawnPacket(f))
}

// fallingSpawnPacket は FallingBlockEntity.getAddEntityPacket:data にブロックの状態の番号を入れる。
func (s *Server) fallingSpawnPacket(f *entity.Falling) []byte {
	pk := proto.NewPacket(proto.PSpawnEntity)
	pk.VarInt(f.ID)
	pk.UUID(f.UUID)
	pk.VarInt(fallingBlockEntityType)
	pk.F64(f.X)
	pk.F64(f.Y)
	pk.F64(f.Z)
	pk.LpVec3(f.VX, f.VY, f.VZ)
	pk.I8(0)
	pk.I8(0)
	pk.I8(0)
	pk.VarInt(int32(f.State))
	return pk.Frame()
}

func (s *Server) sendFallings(p *Player) {
	for _, f := range s.fallings {
		p.send(s.fallingSpawnPacket(f))
	}
}

// fallingDrop は spawnAtLocation(block):落下ブロックの位置にブロックのアイテムを出す。
func (s *Server) fallingDrop(f *entity.Falling) {
	if !f.DropItem || !s.rules.Bool("entity_drops") {
		return
	}
	name := blockstate.States[f.State].Item
	id, ok := vanilla.Registries["minecraft:item"][name]
	if !ok || name == "minecraft:air" {
		return
	}
	it := &entity.Item{
		ID: s.nextEID, X: f.X, Y: f.Y, Z: f.Z,
		VX: mrand.Float64()*0.2 - 0.1, VY: 0.2, VZ: mrand.Float64()*0.2 - 0.1,
		Stack:       entity.Stack{Item: name, Count: 1},
		PickupDelay: entity.DefaultPickupDelay,
		MaxStack:    int(command.MaxStack(id)),
	}
	rand.Read(it.UUID[:])
	s.nextEID++
	s.items[it.ID] = it
	s.broadcastJoined(s.itemSpawnPackets(it)...)
}

// tickFalling は FallingBlockEntity.tick:落ちて、着地したら置く(置けなければアイテムになる)。
func (s *Server) tickFalling() {
	if len(s.fallings) == 0 {
		return
	}
	w := itemWorld{s.level}
	var gone []int32
	for id, f := range s.fallings {
		if blockstate.States[f.State].Air {
			f.Removed = true
		}
		if !f.Removed {
			s.stepFalling(f, w)
		}
		if f.Removed {
			gone = append(gone, id)
		}
	}
	if len(gone) > 0 {
		pk := proto.NewPacket(proto.PEntityDestroy)
		pk.VarInt(int32(len(gone)))
		for _, id := range gone {
			pk.VarInt(id)
			delete(s.fallings, id)
		}
		s.broadcastJoined(pk.Frame())
	}
}

func (s *Server) stepFalling(f *entity.Falling, w itemWorld) {
	f.Time++
	f.Move(w)
	x, y, z := f.BlockPos()
	st := &blockstate.States[f.State]
	powder := strings.HasSuffix(st.Block, "_concrete_powder")
	convert := false
	if powder {
		if b := &blockstate.States[s.level.Get(x, y, z)]; b.Fluid != nil && (b.Fluid.Type == "minecraft:water" || b.Fluid.Type == "minecraft:flowing_water") {
			convert = true
		}
	}
	if !f.OnGround && !convert {
		if (f.Time > 100 && (y <= chunk.MinY || y > chunk.MinY+chunk.Height-1)) || f.Time > 600 {
			s.fallingDrop(f)
			f.Removed = true
		}
	} else {
		cur := &blockstate.States[s.level.Get(x, y, z)]
		f.Landed()
		if cur.Block != "minecraft:moving_piston" {
			if !f.CancelDrop {
				if s.fl.FallingLanded(x, y, z, f.State, convert) {
					f.Removed = true
					s.flushFluid()
					s.sendTransientBlock(x, y, z)             // ClientboundAddTransientBlockPacket(着地の見た目)
					if strings.HasSuffix(st.Block, "anvil") { // AnvilBlock.onLand
						mobWorld{s}.LevelEvent(1031, x, y, z, 0)
					}
				} else if f.DropItem && s.rules.Bool("entity_drops") {
					f.Removed = true
					if strings.HasSuffix(st.Block, "anvil") { // AnvilBlock.onBrokenAfterFall
						mobWorld{s}.LevelEvent(1029, x, y, z, 0)
					}
					s.fallingDrop(f)
				}
			} else {
				f.Removed = true
			}
		}
	}
	f.Drag()
}

var pAddTransientBlock = vanilla.Packet("play", "clientbound", "add_transient_block")

// sendTransientBlock は ClientboundAddTransientBlockPacket(pos, いまのブロックの状態)を、そのチャンクを持つ人へ。
func (s *Server) sendTransientBlock(x, y, z int) {
	pk := proto.NewPacket(pAddTransientBlock)
	pk.Position(x, y, z)
	pk.VarInt(int32(s.level.Get(x, y, z)))
	frame := pk.Frame()
	k := [2]int{x >> 4, z >> 4}
	for _, p := range s.players {
		if p.joined && p.chunks[k] {
			p.send(frame)
		}
	}
}

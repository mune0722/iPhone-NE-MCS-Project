package server

import (
	"crypto/rand"
	"math"
	mrand "math/rand/v2"
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/chunk"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/command"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/entity"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/mob"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/placement"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

var fallingBlockEntityType = vanilla.Registries["minecraft:entity_type"]["minecraft:falling_block"]

// spawnFalling は FallingBlockEntity.fall のあとの addFreshEntity:ブロックの中心(x+0.5, y, z+0.5)に落下ブロックを出す。
func (s *Server) spawnFalling(x, y, z int, state uint16) {
	f := entity.NewFalling(s.nextEID, float64(x)+0.5, float64(y), float64(z)+0.5, state)
	if strings.HasSuffix(blockstate.States[state].Block, "anvil") { // AnvilBlock.falling: setHurtsEntities(2.0F, 40)
		f.SetHurtsEntities(2, 40)
	}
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
	if landed := f.Move(w, s.fallingInWater(f)); landed > 0 {
		// Block.fallOn(着地面 = getOnPos)→ FallingBlockEntity.causeFallDamage(距離だけ使い、倍率は無視)
		fx, _, fz := f.BlockPos()
		plan := s.fallOnBlock(fx, int(math.Floor(f.Y-0.2)), fz, placement.FallEntity{}, landed)
		if plan.PreSound != "" {
			s.playSound(plan.PreSound, 4, f.X, f.Y, f.Z, plan.PreVol, plan.PrePitch)
		}
		if plan.EntityEvent != 0 {
			s.broadcastEntityEvent(f.ID, plan.EntityEvent)
		}
		if plan.Cause {
			s.fallingCauseFallDamage(f, plan.Dist)
		}
	}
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

// fallingInWater は Entity.isInWater(箱を少し縮めた範囲に水がある)。
func (s *Server) fallingInWater(f *entity.Falling) bool {
	b := f.Box()
	for x := floorI(b.MinX + 0.001); x <= floorI(b.MaxX-0.001); x++ {
		for y := floorI(b.MinY + 0.001); y <= floorI(b.MaxY-0.001); y++ {
			for z := floorI(b.MinZ + 0.001); z <= floorI(b.MaxZ-0.001); z++ {
				if st := &blockstate.States[s.level.Get(x, y, z)]; st.Fluid != nil && strings.HasSuffix(st.Fluid.Type, "water") {
					return true
				}
			}
		}
	}
	return false
}

// fallingCauseFallDamage は FallingBlockEntity.causeFallDamage:setHurtsEntities されていれば、箱の中の(クリエイティブ・スペクテイターでない)
// 生きている生き物に min(floor(ceil(距離 − 1) × 1 距離あたりのダメージ), 上限) を与える。金床はまれに傷む。
func (s *Server) fallingCauseFallDamage(f *entity.Falling, dist float64) {
	if !f.HurtEntities {
		return
	}
	i := int(math.Ceil(dist - 1))
	if i < 0 {
		return
	}
	st := &blockstate.States[f.State]
	anvil := strings.HasSuffix(st.Block, "anvil")
	typ := "minecraft:falling_block"
	if anvil { // AnvilBlock.getFallDamageSource: DamageSources.anvil = falling_anvil
		typ = "minecraft:falling_anvil"
	}
	amount := float32(min(int(floorF32(float32(i)*f.FallDamagePerDistance)), f.FallDamageMax))
	box := f.Box()
	for _, p := range s.players {
		if !p.joined || p.gamemode == 1 || p.gamemode == 3 || p.sv.dead {
			continue
		}
		h := 1.8
		if p.sneak {
			h = 1.5
		}
		if box.MaxX > p.x-0.3 && box.MinX < p.x+0.3 && box.MaxY > p.y && box.MinY < p.y+h && box.MaxZ > p.z-0.3 && box.MinZ < p.z+0.3 {
			s.hurt(p, typ, amount)
		}
	}
	for _, me := range s.mh.ents {
		m := me.m
		if m.Removed || m.IsDeadOrDying() {
			continue
		}
		if mb := m.Box(); box.MaxX > mb.MinX && box.MinX < mb.MaxX && box.MaxY > mb.MinY && box.MinY < mb.MaxY && box.MaxZ > mb.MinZ && box.MinZ < mb.MaxZ {
			m.Hurt(mob.DamageSource{Type: typ, Direct: f.ID}, amount)
		}
	}
	if anvil && amount > 0 && mrand.Float32() < float32(0.05)+float32(i)*float32(0.05) { // AnvilBlock.damage
		next := map[string]string{"minecraft:anvil": "minecraft:chipped_anvil", "minecraft:chipped_anvil": "minecraft:damaged_anvil"}[st.Block]
		if next == "" {
			f.CancelDrop = true
		} else if id, ok := blockstate.ID(next, map[string]string{"facing": st.Props["facing"]}); ok {
			f.State = uint16(id)
		}
	}
}

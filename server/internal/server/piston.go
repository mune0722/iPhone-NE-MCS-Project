package server

import (
	"bytes"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/blockstate"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/chunk"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/nbt"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/placement"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/vanilla"
)

var pBlockEntityData = vanilla.Packet("play", "clientbound", "block_entity_data")

// sendBlockEvent は ServerLevel.runBlockEvents の ClientboundBlockEventPacket(成功したブロックイベントを、近くの全員へ)。
func (s *Server) sendBlockEvent(x, y, z int, block string, typ, data int) {
	ev := proto.NewPacket(pBlockEvent)
	ev.Position(x, y, z)
	ev.U8(uint8(typ))
	ev.U8(uint8(data))
	ev.VarInt(vanilla.Registries["minecraft:block"]["minecraft:"+block])
	frame := ev.Frame()
	k := [2]int{x >> 4, z >> 4}
	for _, p := range s.players {
		if p.joined && p.chunks[k] {
			p.send(frame)
		}
	}
}

// sendMovingPiston は PistonMovingBlockEntity.getUpdateTag(saveCustomOnly)を ClientboundBlockEntityDataPacket で送る。
func (s *Server) sendMovingPiston(m *placement.MovingPiston) {
	s.pendingMoving = append(s.pendingMoving, m) // ブロックの更新を送ったあとに送る(flushFluid)
}

func (s *Server) flushMoving() {
	list := s.pendingMoving
	s.pendingMoving = nil
	for _, m := range list {
		if !m.Removed() {
			s.sendMovingBE(m)
		}
	}
}

func (s *Server) sendMovingBE(m *placement.MovingPiston) {
	b := func(v bool) int8 {
		if v {
			return 1
		}
		return 0
	}
	st := &blockstate.States[m.Moved]
	state := map[string]any{"Name": st.Block}
	if len(st.Props) > 0 {
		props := map[string]any{}
		for k, v := range st.Props {
			props[k] = v
		}
		state["Properties"] = props
	}
	tag := map[string]any{
		"blockState": state,
		"facing":     int32(m.Dir),
		"progress":   m.Progress,
		"extending":  b(m.Extending),
		"source":     b(m.Source),
	}
	var buf bytes.Buffer
	if err := nbt.WriteNetwork(&buf, tag); err != nil {
		return
	}
	pk := proto.NewPacket(pBlockEntityData)
	pk.Position(m.Pos[0], m.Pos[1], m.Pos[2])
	pk.VarInt(chunk.BlockEntityIDs["minecraft:piston"])
	pk.Write(buf.Bytes())
	frame := pk.Frame()
	k := [2]int{m.Pos[0] >> 4, m.Pos[2] >> 4}
	for _, p := range s.players {
		if p.joined && p.chunks[k] {
			p.send(frame)
		}
	}
}

// randomTickChunks はランダムティックを受けるチャンク:プレイヤーの近く(シミュレーション距離 10)で、読み込まれているもの。
func (s *Server) randomTickChunks() [][2]int {
	const dist = 10
	seen := map[[2]int]bool{}
	var out [][2]int
	// FORCED チケットはシミュレーション付き(flags 15)で、プレイヤーがいなくてもランダムティックを受ける。
	for k := range s.forced["minecraft:overworld"] {
		c := [2]int{int(int32(k)), int(int32(k >> 32))}
		if !seen[c] && s.level.Peek(c[0], c[1]) != nil {
			seen[c] = true
			out = append(out, c)
		}
	}
	for _, p := range s.players {
		if !p.joined {
			continue
		}
		cx, cz := chunkOf(p.x), chunkOf(p.z)
		for dx := -dist; dx <= dist; dx++ {
			for dz := -dist; dz <= dist; dz++ {
				k := [2]int{cx + dx, cz + dz}
				if !seen[k] && s.level.Peek(k[0], k[1]) != nil {
					seen[k] = true
					out = append(out, k)
				}
			}
		}
	}
	return out
}

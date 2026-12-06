package server

import (
	"fmt"
	"sort"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/command"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
)

// cmdEnv はコマンドから見たサーバー(tick ループの中だけで使う)。
type cmdEnv struct {
	s *Server
	p *Player
}

func (e cmdEnv) Self() command.Player {
	if e.p == nil {
		return consolePlayer{}
	}
	return cmdPlayer{e.p}
}

// Players は参加中のプレイヤーを参加順に返す。
func (e cmdEnv) Players() []command.Player {
	var ps []*Player
	for _, p := range e.s.players {
		if p.joined {
			ps = append(ps, p)
		}
	}
	sort.Slice(ps, func(i, j int) bool { return ps[i].eid < ps[j].eid })
	out := make([]command.Player, len(ps))
	for i, p := range ps {
		out[i] = cmdPlayer{p}
	}
	return out
}

func (e cmdEnv) Find(name string) command.Player {
	for _, p := range e.s.players {
		if p.joined && p.name == name {
			return cmdPlayer{p}
		}
	}
	return nil
}

func (e cmdEnv) Seed() int64 { return e.s.cfg.Seed }

func (e cmdEnv) Broadcast(m command.Msg) {
	e.s.broadcast(systemChat(m))
}

func (e cmdEnv) Reply(to command.Player, m command.Msg) {
	if _, ok := to.(consolePlayer); ok {
		e.s.Logs.Info("%s", plain(m))
		return
	}
	to.(cmdPlayer).p.send(systemChat(m))
}

// Disguised は発言として送る(バニラの disguised_chat と同じ形: 本文、チャットの種類、発言者の名前、送り先なし)。
func (e cmdEnv) Disguised(text string, chat int32, name command.Msg) {
	pk := proto.NewPacket(proto.PDisguisedChat)
	pk.TextNBT(text)
	pk.VarInt(chat)
	pk.Write(command.Encode(name))
	pk.Bool(false)
	e.s.broadcast(pk.Frame())
}

// Op は名前の OP を付ける(on)か外す。
func (e cmdEnv) Op(name string, on bool) bool {
	u := offlineUUID(name)
	for _, p := range e.s.players {
		if p.joined && p.name == name {
			u = p.uuid
		}
	}
	return e.s.setOp(name, u, on)
}

func (e cmdEnv) Engine() command.Engine { return cmdEngine{e.s} }

func systemChat(m command.Msg) []byte {
	pk := proto.NewPacket(proto.PSystemChat)
	pk.Write(command.Encode(m))
	pk.Bool(false)
	return pk.Frame()
}

// cmdPlayer は *Player を command.Player にしたもの。
type cmdPlayer struct{ p *Player }

func (c cmdPlayer) Name() string   { return c.p.name }
func (c cmdPlayer) UUID() [16]byte { return c.p.uuid }
func (c cmdPlayer) Pos() (float64, float64, float64) {
	return c.p.x, c.p.y, c.p.z
}
func (c cmdPlayer) GameMode() int { return c.p.gamemode }
func (c cmdPlayer) OpLevel() int  { return c.p.opLevel }

func (c cmdPlayer) Give(item, maxStack, count int32) int32 {
	return c.p.giveItems(item, maxStack, count)
}

func (c cmdPlayer) Clear(item, limit int32, test bool) int32 {
	return c.p.clearItems(item, limit, test)
}

func (c cmdPlayer) Teleport(x, y, z float64) {
	c.p.s.stopSleepInBed(c.p, true, true) // ServerPlayer.teleportTo
	c.p.x, c.p.y, c.p.z = x, y, z
	c.p.moved = true
	c.p.teleport()
}

// SetGameMode はバニラと同じ順に送る: game_event(reason 3)、全員への player_info(update_game_mode)、本人の能力。
func (c cmdPlayer) SetGameMode(mode int) {
	p := c.p
	p.gamemode = mode
	ge := proto.NewPacket(proto.PGameState)
	ge.U8(3)
	ge.F32(float32(mode))
	p.send(ge.Frame())

	info := proto.NewPacket(proto.PPlayerInfo)
	info.U8(0x04) // update_game_mode
	info.VarInt(1)
	info.UUID(p.uuid)
	info.VarInt(int32(mode))
	p.s.broadcast(info.Frame())

	ab := proto.NewPacket(proto.PAbilities)
	ab.I8(abilitiesFor(mode))
	ab.F32(0.05)
	ab.F32(0.1)
	p.send(ab.Frame())
}

// abilitiesFor は能力のフラグ(無敵 1・飛行中 2・飛べる 4・即破壊 8)。
func abilitiesFor(mode int) int8 {
	switch mode {
	case 1:
		return 0x0D
	case 3:
		return 0x07
	}
	return 0
}

// cmdEngine は計算エンジンの切り替え(/ne)。
type cmdEngine struct{ s *Server }

func (e cmdEngine) Name() string { return e.s.current().Name() }

func (e cmdEngine) UseCPU(cpu bool) {
	e.s.useCPU = cpu || e.s.main == e.s.cpu
	e.s.Logs.Info("エンジン: %s", e.s.current().Name())
}

func (e cmdEngine) Compare(on bool) {
	e.s.compare = on
	e.s.Logs.Info("比較モード: %v", on)
}

func (e cmdEngine) Stats() string {
	st := e.s.snapshot()
	return fmt.Sprintf("TPS %.1f / MSPT %.2fms / エンジン %s %.2fms", st.TPS, st.MSPT, st.Engine, st.EngineMs)
}

func (e cmdEnv) World() command.World { return cmdWorld{e.s} }

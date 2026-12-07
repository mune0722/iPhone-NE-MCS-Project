package server

import (
	"slices"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/command"
	"github.com/mune0722/iphone-ne-mcs-project/server/internal/proto"
)

// /bossbar のボスバー(ClientboundBossEventPacket: 0 追加 1 削除 2 割合 3 名前 4 見た目 5 フラグ)。

func (c cmdWorld) BossBars() *command.BossBars { return c.s.bossBars() }

func (s *Server) bossBars() *command.BossBars {
	if s.bossbars == nil {
		bb := command.NewBossBars()
		bb.OnEvent = s.sendBossEvent
		s.bossbars = bb
	}
	return s.bossbars
}

func bossFlags(b *command.BossBar) uint8 {
	var f uint8
	if b.DarkenScreen {
		f |= 1
	}
	if b.PlayMusic {
		f |= 2
	}
	if b.CreateFog {
		f |= 4
	}
	return f
}

func bossPacket(b *command.BossBar, op string) []byte {
	pk := proto.NewPacket(proto.PBossEvent)
	pk.UUID(b.UUID)
	color := int32(slices.Index([]string{"pink", "blue", "red", "green", "yellow", "purple", "white"}, b.Color))
	style := int32(slices.Index([]string{"progress", "notched_6", "notched_10", "notched_12", "notched_20"}, b.Style))
	switch op {
	case "add":
		pk.VarInt(0)
		pk.Write(command.Encode(b.Name))
		pk.F32(b.Progress())
		pk.VarInt(color)
		pk.VarInt(style)
		pk.U8(bossFlags(b))
	case "remove":
		pk.VarInt(1)
	case "progress":
		pk.VarInt(2)
		pk.F32(b.Progress())
	case "name":
		pk.VarInt(3)
		pk.Write(command.Encode(b.Name))
	case "style":
		pk.VarInt(4)
		pk.VarInt(color)
		pk.VarInt(style)
	case "flags":
		pk.VarInt(5)
		pk.U8(bossFlags(b))
	}
	return pk.Frame()
}

func (s *Server) sendBossEvent(b *command.BossBar, op string, to [][16]byte) {
	pkt := bossPacket(b, op)
	for _, p := range s.joinedPlayers() {
		if slices.Contains(to, p.uuid) {
			p.send(pkt)
		}
	}
}

// bossBarsOnJoin は参加したプレイヤーに、見えているボスバーを送る(CustomBossEvents.onPlayerConnect)。
func (s *Server) bossBarsOnJoin(p *Player) {
	if s.bossbars == nil {
		return
	}
	for _, b := range s.bossbars.Bars {
		if b.Visible && b.Players[p.uuid] {
			p.send(bossPacket(b, "add"))
		}
	}
}

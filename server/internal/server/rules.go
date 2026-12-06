package server

import (
	"strings"

	"github.com/mune0722/iphone-ne-mcs-project/server/internal/gamerule"
)

// hookRules はゲームルールが変わったときにサーバーの状態へ反映する。
func (s *Server) hookRules() {
	apply := func(name string, v int32) {
		switch strings.TrimPrefix(name, "minecraft:") {
		case "advance_time":
			s.world.advanceTime = v != 0
		case "advance_weather":
			s.world.advanceWeather = v != 0
		case "players_sleeping_percentage":
			s.world.playersSleepingPercentage = int(v)
		case "immediate_respawn": // ClientboundGameEventPacket.IMMEDIATE_RESPAWN
			s.broadcast(gameEvent(11, float32(v)))
		case "reduced_debug_info": // entity event 22(減らす)/ 23(元に戻す)
			for _, p := range s.players {
				if p.joined {
					p.sendEntityEvent(23 - int(v))
				}
			}
		case "limited_crafting":
			s.broadcast(gameEvent(12, float32(v)))
		}
	}
	s.rules.OnSet = apply
	for _, n := range gamerule.Names() {
		apply(n, s.rules.Int(n))
	}
}

func (s *Server) saveRules() {
	if s.cfg.WorldDir == "" {
		return
	}
	if err := s.rules.Save(s.cfg.WorldDir); err != nil {
		s.Logs.Err("ゲームルールの保存に失敗: %v", err)
	}
}

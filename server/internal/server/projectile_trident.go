package server

import "github.com/mune0722/iphone-ne-mcs-project/server/internal/entity"

func (s *Server) useTrident(p *Player, slot int, st stack)     {}
func (s *Server) tridentRelease(p *Player, slot, left int)     {}
func (s *Server) tickTridentHead(a *entity.Arrow)              {}
func (s *Server) tridentHitBlock(a *entity.Arrow, bh blockHit) {}
func (s *Server) tridentHitEntity(a *entity.Arrow, h entHit)   {}

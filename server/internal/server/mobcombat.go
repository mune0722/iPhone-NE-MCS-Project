package server

import "github.com/mune0722/iphone-ne-mcs-project/server/internal/mob"

// mobDied は LivingEntity.die のドロップと経験値(dropAllDeathLoot)。
func (s *Server) mobDied(m *mob.Mob, src mob.DamageSource) {}

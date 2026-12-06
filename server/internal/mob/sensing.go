package mob

// Sensing は ai.sensing.Sensing(見えるかどうかの 1 tick キャッシュ。実体番号で引く)。
type Sensing struct {
	m      *Mob
	seen   map[int32]bool
	unseen map[int32]bool
}

// Tick は Sensing.tick(キャッシュを空にする)。
func (s *Sensing) Tick() { s.seen, s.unseen = nil, nil }

// HasLineOfSight は Sensing.hasLineOfSight(Entity)。
func (s *Sensing) HasLineOfSight(id int32, x, eyeY, z float64) bool {
	if s.seen[id] {
		return true
	}
	if s.unseen[id] {
		return false
	}
	ok := s.m.hasLineOfSight(x, eyeY, z)
	if ok {
		if s.seen == nil {
			s.seen = map[int32]bool{}
		}
		s.seen[id] = true
	} else {
		if s.unseen == nil {
			s.unseen = map[int32]bool{}
		}
		s.unseen[id] = true
	}
	return ok
}

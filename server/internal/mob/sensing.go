package mob

// Sensing は ai.sensing.Sensing(見えるかどうかの 1 tick キャッシュ)。
type Sensing struct {
	m      *Mob
	seen   map[*Mob]bool
	unseen map[*Mob]bool
}

// Tick は Sensing.tick(キャッシュを空にする)。
func (s *Sensing) Tick() { s.seen, s.unseen = nil, nil }

package mob

func (m *Mob) initKind()           {}
func (m *Mob) customServerAiStep() {}
func (m *Mob) resetLove()          { m.LoveTime = 0 }
func (m *Mob) hurtSound() string   { return "" }
func (m *Mob) deathSound() string  { return "" }
func (m *Mob) soundPitch() float32 { return 1 }

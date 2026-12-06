package mob

func (m *Mob) initKind()           {}
func (m *Mob) customServerAiStep() {}
func (m *Mob) resetLove()          { m.LoveTime = 0 }
func (m *Mob) hurtSound() string   { return "" }
func (m *Mob) deathSound() string  { return "" }
func (m *Mob) soundPitch() float32 { return 1 }

// SheepData は羊の状態(色は DyeColor の名前、毛を刈られたか)。
type SheepData struct {
	Color   string
	Sheared bool
}

// SheepState は羊の色と毛を刈られたか。
func SheepState(m *Mob) (string, bool) {
	if s, ok := m.Kind.(*SheepData); ok {
		return s.Color, s.Sheared
	}
	return "white", false
}
